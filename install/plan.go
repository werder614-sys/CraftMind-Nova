package install

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Progress counts unique payloads. Done includes cached files. Received and
// Total count unique payload bytes (including reused prefixes), excluding metadata used to build the plan.
type Progress struct {
	Phase, Path         string
	Count, Done, Cached int
	Received, Total     int64
	Unknown             bool
	Retry, WaitMS       int
	Resumed             int64
}

type plan struct {
	root        *os.Root
	files       []transfer
	dest        map[string]transfer
	profilePath string
	profile     []byte
	report      func(Progress)
	javaPath    string
	requirement JavaVersion
	installer   *clientInstaller

	mu       sync.Mutex
	progress Progress
	unknown  int
}

func runPlan(ctx context.Context, dir string, report func(Progress), prepare func(*plan) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := openRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return withPlan(ctx, root, report, prepare)
}

func withPlan(ctx context.Context, root *os.Root, report func(Progress), prepare func(*plan) error) error {
	p := &plan{root: root, report: report, dest: make(map[string]transfer)}
	ctx = context.WithValue(ctx, retryKey{}, notice(p.transferEvent))
	p.stage("preparing")
	if err := prepare(p); err != nil {
		return err
	}
	return p.run(ctx)
}

func (p *plan) add(t transfer) error {
	if err := t.validate(); err != nil {
		return err
	}
	if !providerURL(t.url) {
		return fmt.Errorf("untrusted download source for %s", t.path)
	}
	key := strings.ToLower(t.path)
	if old, ok := p.dest[key]; ok {
		if old != t {
			return fmt.Errorf("conflicting files for %s", t.path)
		}
		return nil
	}
	if len(p.files) >= 200000 {
		return fmt.Errorf("too many files in download plan")
	}
	p.dest[key] = t
	p.files = append(p.files, t)
	return nil
}

func (p *plan) transferEvent(name string, attempt int, wait time.Duration, resumed int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.report != nil {
		event := p.progress
		event.Path, event.Retry, event.WaitMS, event.Resumed = name, attempt, int(wait.Milliseconds()), resumed
		event.Unknown = p.unknown != 0
		p.report(event)
	}
}

func (p *plan) notify() {
	p.progress.Unknown = p.unknown != 0
	if p.report != nil {
		p.report(p.progress)
	}
}

func (p *plan) stage(s string) {
	p.progress.Phase = s
	p.progress.Path = ""
	p.notify()
}

func (p *plan) run(ctx context.Context) error {
	p.progress.Count = len(p.files)
	if err := p.libraryMetadata(ctx); err != nil {
		return err
	}
	p.stage("checking")
	queue := make([]transfer, 0, len(p.files))
	var unknown []transfer
	for _, f := range p.files {
		if err := ctx.Err(); err != nil {
			return err
		}
		ok, err := f.cached(ctx, p.root)
		if err != nil {
			return err
		}
		if ok {
			p.progress.Cached++
			p.progress.Done++
		} else {
			// A user's mod may have the same name as a catalog file.
			if strings.Contains("/"+f.path, "/mods/") {
				if _, err := p.root.Lstat(f.path); !os.IsNotExist(err) {
					return fmt.Errorf("existing mod differs from catalog: %s", f.path)
				}
			}
			if f.size == 0 {
				unknown = append(unknown, f)
				p.unknown++
			} else {
				queue = append(queue, f)
			}
			p.progress.Total += f.size
		}
		p.progress.Path = f.path
		p.notify()
	}
	p.stage("downloading")
	// If HEAD was unavailable, get these response headers before the bulk
	// of the queue, so byte progress becomes determinate as early as possible.
	if err := p.download(ctx, append(unknown, queue...)); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p.stage("installing")
	if p.installer != nil {
		if err := p.installer.finish(ctx, p); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if p.profilePath != "" {
		if err := writeBytes(p.root, p.profilePath, p.profile); err != nil {
			return err
		}
		return writeBytes(p.root, profileReceipt(p.profilePath), checksum(p.profile))
	}
	return nil
}

// Some loader profiles list bare Maven coordinates. Prefer published hashes
// and lengths, but leave the total unknown when the server omits a size.
func (p *plan) libraryMetadata(ctx context.Context) error {
	probe, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	slots := make(chan struct{}, 6)
	var wg sync.WaitGroup
	defer wg.Wait()
	for i := range p.files {
		f := &p.files[i]
		if !strings.HasPrefix(f.path, "libraries/") || (f.size > 0 && f.digest != "") {
			continue
		}
		select {
		case <-probe.Done():
			return ctx.Err()
		case slots <- struct{}{}:
		}
		wg.Go(func() {
			defer func() { <-slots }()
			// Old Fabric and Quilt profiles omit digests. Remember the
			// provider's checksum so subsequent offline starts can verify
			// the artifact without a Maven HEAD or checksum request.
			if f.digest == "" {
				if b, err := readSmall(p.root, f.receipt()+".sha1", 40); err == nil && len(b) == 40 {
					if _, err := hex.DecodeString(string(b)); err == nil {
						f.digest = string(b)
					}
				}
			}
			if ok, _ := f.cached(probe, p.root); ok {
				return
			}
			if f.size == 0 {
				if res, err := request(probe, http.MethodHead, f.url); err == nil {
					res.Body.Close()
					if res.ContentLength > 0 && res.ContentLength <= maxFileSize {
						f.size = res.ContentLength
					}
				}
			}
			if f.digest == "" && !strings.Contains(f.url, "?") {
				if res, err := get(probe, f.url+".sha1"); err == nil {
					defer res.Body.Close()
					b, err := io.ReadAll(io.LimitReader(res.Body, 512))
					fields := strings.Fields(string(b))
					if err == nil && len(fields) > 0 && len(fields[0]) == 40 {
						if _, err := hex.DecodeString(fields[0]); err == nil {
							f.digest = fields[0]
							_ = writeBytes(p.root, f.receipt()+".sha1", []byte(f.digest))
						}
					}
				}
			}
		})
	}
	return nil
}

func (p *plan) download(ctx context.Context, queue []transfer) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	for range min(len(queue), 6) {
		wg.Go(func() {
			for {
				p.mu.Lock()
				if len(queue) == 0 || ctx.Err() != nil {
					p.mu.Unlock()
					return
				}
				file := queue[0]
				queue = queue[1:]
				p.mu.Unlock()
				if err := p.receive(ctx, file); err != nil {
					cancel(fmt.Errorf("%s: %w", file.path, err))
					return
				}
			}
		})
	}
	wg.Wait()
	return context.Cause(ctx)
}

func (p *plan) receive(ctx context.Context, file transfer) error {
	var bytes int64
	unknown := file.size == 0
	known := func(n int64) {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.unknown--
		unknown = false
		p.progress.Total += n
		p.notify()
	}
	received := func(n int64) {
		p.mu.Lock()
		defer p.mu.Unlock()
		bytes += n
		p.progress.Received += n
		p.progress.Path = file.path
		p.notify()
	}
	if err := file.fetch(ctx, p.root, maxFileSize, known, received); err != nil {
		return err
	}
	// A chunked response may have no Content-Length. Its size is known now.
	if unknown {
		known(bytes)
	}
	p.mu.Lock()
	p.progress.Done++
	p.notify()
	p.mu.Unlock()
	return nil
}
