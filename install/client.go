package install

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"craftmind.local/nova/internal/javaruntime"
	"craftmind.local/nova/internal/logsafe"
)

func (in *clientInstaller) output(name string, f *File) transfer {
	return transfer{name, in.url + "#" + in.sha, f.SHA1, f.Size}
}

func (in *clientInstaller) ready(ctx context.Context, root *os.Root) (bool, error) {
	for name, f := range in.outputs {
		ok, err := in.output(name, f).cached(ctx, root)
		if !ok || err != nil {
			return false, err
		}
	}
	return len(in.outputs) > 0, nil
}

func copyLocal(ctx context.Context, root *os.Root, src, dst string, expected *transfer) error {
	if err := checkPath(root, src); err != nil {
		return err
	}
	f, err := root.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	var receipt []byte
	err = atomicWrite(root, dst, func(w io.Writer) error {
		input := io.LimitReader(contextReader{ctx, f}, maxFileSize+1)
		if expected == nil {
			n, err := io.Copy(w, input)
			if err != nil {
				return err
			}
			if n == 0 || n > maxFileSize {
				return errors.New("invalid installer input size")
			}
			return ctx.Err()
		}
		h := hasher(expected.digest)
		n, err := io.Copy(io.MultiWriter(w, h), input)
		if err != nil {
			return err
		}
		sum := hex.EncodeToString(h.Sum(nil))
		if n == 0 || n > maxFileSize || expected.size > 0 && n != expected.size || expected.digest != "" && !strings.EqualFold(sum, expected.digest) {
			return errors.New("client installer output failed verification")
		}
		if expected.digest == "" {
			receipt = []byte(sum)
		}
		return ctx.Err()
	})
	if err == nil && receipt != nil {
		err = writeBytes(root, expected.receipt(), receipt)
	}
	return err
}

func (in *clientInstaller) stage(ctx context.Context, root *os.Root, stage string) error {
	// A temporary, empty launcher profile is required by the official CLI.
	// Always copy files. An installer may patch its inputs in place.
	if err := writeBytes(root, stage+"/launcher_profiles.json", []byte(`{"profiles":{},"version":3}`)); err != nil {
		return err
	}
	inputs := map[string]bool{clientPath(in.mc): true, profilePath(in.mc): true}
	for _, lib := range in.libraries {
		if in.outputs[lib.Path] == nil {
			inputs[lib.Path] = true
		}
	}
	for name := range inputs {
		if err := copyLocal(ctx, root, name, stage+"/"+name, nil); err != nil {
			return err
		}
	}
	return copyLocal(ctx, root, in.file, stage+"/installer.jar", &transfer{digest: in.sha})
}

func (in *clientInstaller) publish(ctx context.Context, root *os.Root, stage string) error {
	for name, f := range in.outputs {
		src := stage + "/" + name
		if err := checkPath(root, src); err != nil {
			return err
		}
		z, err := root.Open(src)
		if err != nil {
			return fmt.Errorf("missing patched client file %s: %w", name, err)
		}
		stat, err := z.Stat()
		if err != nil || stat.Size() > maxFileSize {
			z.Close()
			return errors.New("invalid client jar size")
		}
		archive, err := zip.NewReader(z, stat.Size())
		z.Close()
		if err != nil || len(archive.File) == 0 {
			return errors.New("installer produced an invalid client jar")
		}
		t := in.output(name, f)
		if err := copyLocal(ctx, root, src, name, &t); err != nil {
			return err
		}
	}
	return nil
}

// Preserve the last few installer lines for diagnostics, without retaining
// the full (potentially large) subprocess output in memory.
type installerTail struct{ data []byte }

func (w *installerTail) Write(b []byte) (int, error) {
	w.data = append(w.data, b...)
	if len(w.data) > 8192 {
		w.data = w.data[len(w.data)-8192:]
	}
	return len(b), nil
}

func installerArgs(source, dir string) []string {
	args := []string{"-Djava.awt.headless=true", "-Djava.net.useSystemProxies=true"}
	req, err := http.NewRequest(http.MethodGet, source, nil)
	if err == nil {
		proxy, err := http.ProxyFromEnvironment(req)
		if err == nil && proxy != nil && proxy.Scheme == "http" && proxy.User == nil && proxy.Port() != "" {
			args = append(args, "-Dhttps.proxyHost="+proxy.Hostname(), "-Dhttps.proxyPort="+proxy.Port())
		}
	}
	return append(args, "-jar", "installer.jar", "--installClient", dir)
}

func (in *clientInstaller) finish(ctx context.Context, p *plan) error {
	if ok, err := in.ready(ctx, p.root); ok || err != nil {
		return err
	}
	// A local receipt is sufficient to check an existing installation. Never
	// execute an installer solely on the strength of a local receipt.
	sha, err := in.upstreamDigest(ctx)
	if err != nil {
		return err
	}
	if sha != in.sha {
		return errors.New("installer checksum changed")
	}
	dir, err := filepath.Abs(p.root.Name())
	if err != nil {
		return err
	}
	java, err := Java(ctx, dir, p.requirement, p.javaPath, p.report)
	if err != nil {
		return err
	}
	p.stage("processing")
	stage := "cache/staging-" + rand.Text()
	if err := checkPath(p.root, stage); err != nil {
		return err
	}
	if err := p.root.Mkdir(stage, 0700); err != nil {
		return err
	}
	defer p.root.RemoveAll(stage)
	if err := in.stage(ctx, p.root, stage); err != nil {
		return err
	}
	work := filepath.Join(dir, stage)
	limited, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	cmd := javaruntime.Command(limited, java.Path, installerArgs(in.url, work)...)
	cmd.Dir = work
	var tail installerTail
	cmd.Stdout, cmd.Stderr = &tail, &tail
	cmd.WaitDelay = 3 * time.Second
	err = cmd.Run()
	if err == nil {
		err = in.publish(ctx, p.root, stage)
	}
	if err != nil {
		if limited.Err() != nil {
			return limited.Err()
		}
		filter := logsafe.New(dir)
		lines := strings.Split(strings.TrimSpace(string(tail.data)), "\n")
		var info []string
		for _, line := range lines[max(0, len(lines)-14):] {
			info = append(info, filter.Line(line))
		}
		return fmt.Errorf("%s installer: %w\n%s", in.kind, err, strings.Join(info, "\n"))
	}
	return nil
}
