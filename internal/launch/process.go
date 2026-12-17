package launch

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"craftmind.local/nova/internal/javaruntime"
	"craftmind.local/nova/internal/logsafe"
)

type Event struct {
	PID             int
	Line            string
	LoaderConfirmed bool
}

type Outcome struct {
	Started, LoaderConfirmed bool
	ExitCode                 int
	Log, CrashReport         string
}

type console struct {
	mu        sync.Mutex
	filter    logsafe.Filter
	log       *os.File
	left      int
	info      Info
	confirmed bool
	send      func(Event)
	err       error
}

func (c *console) line(stream, s string) {
	s = c.filter.Line(s)
	if s == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.confirmed && c.info.Version != "" {
		switch c.info.Loader {
		case "fabric":
			c.confirmed = strings.Contains(s, "Loading Minecraft "+c.info.MC+" with Fabric Loader "+c.info.Version)
		case "quilt":
			c.confirmed = strings.Contains(s, "Loading Minecraft "+c.info.MC+" with Quilt Loader "+c.info.Version)
		case "forge":
			c.confirmed = strings.Contains(s, "Forge mod loading, version "+c.info.Version)
		case "neoforge":
			c.confirmed = strings.Contains(s, "NeoForge mod loading, version "+c.info.Version) ||
				strings.Contains(s, "NeoForge "+c.info.Version+" (neoforge)")
		}
	}
	message := "[" + stream + "] " + s
	if c.log != nil && c.left > 0 && c.err == nil {
		c.left -= len(message) + 1
		record := message
		if c.left <= 0 {
			record = "[nova] log size limit reached"
		}
		_, c.err = c.log.WriteString(record + "\n")
	}
	if c.send != nil {
		c.send(Event{Line: message, LoaderConfirmed: c.confirmed})
	}
}

// Each stream has its own partial line buffer. Do not retain or leak the
// unfiltered tail of an oversize line split across pipe writes.
type lines struct {
	sink    *console
	stream  string
	buf     []byte
	discard bool
}

func (w *lines) Write(data []byte) (int, error) {
	n := len(data)
	for len(data) > 0 {
		b, rest, found := bytes.Cut(data, []byte{'\n'})
		if len(w.buf)+len(b) > 8192 {
			w.discard = true
		}
		if !w.discard {
			w.buf = append(w.buf, b...)
		}
		if found {
			w.flush()
		}
		data = rest
	}
	return n, nil
}

func (w *lines) flush() {
	if w.discard {
		w.sink.line(w.stream, "[long line omitted]")
	} else {
		w.sink.line(w.stream, string(w.buf))
	}
	w.buf = w.buf[:0]
	w.discard = false
}

func crashFiles(root *os.Root) map[string]time.Time {
	files := map[string]time.Time{}
	for _, dir := range []string{"crash-reports", "."} {
		list, err := fs.ReadDir(root.FS(), dir)
		if err != nil {
			continue
		}
		for _, entry := range list {
			if entry.Type()&os.ModeSymlink != 0 || entry.IsDir() {
				continue
			}
			name := entry.Name()
			if dir == "crash-reports" && strings.HasPrefix(name, "crash-") && strings.HasSuffix(name, ".txt") {
				name = dir + "/" + name
			} else if dir != "." || !strings.HasPrefix(name, "hs_err_pid") || !strings.HasSuffix(name, ".log") {
				continue
			}
			if stat, err := entry.Info(); err == nil {
				files[name] = stat.ModTime()
			}
		}
	}
	return files
}

func latestCrash(before, after map[string]time.Time) string {
	var name string
	for file, modified := range after {
		if modified != before[file] && (name == "" || modified.After(after[name])) {
			name = file
		}
	}
	return name
}

// Run waits for process exit and drains both pipes before returning. Command
// cancellation requests a normal close, then bounds the wait for a hung JVM.
func (c *Client) Run(ctx context.Context, send func(Event)) (Outcome, error) {
	result := Outcome{ExitCode: -1}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	args, err := c.processArgs()
	if err != nil {
		return result, err
	}
	defer clear(args)
	before := crashFiles(c.root)
	result.Log = "logs/nova-" + time.Now().Format("20060102-150405") + "-" + rand.Text()[:6] + ".log"
	file, err := c.root.OpenFile(result.Log, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return result, err
	}
	defer file.Close()
	sink := &console{log: file, left: 16 << 20, info: c.Info, filter: logsafe.New(c.dir, filepath.Dir(filepath.Dir(c.dir))).WithSecret(c.access.Value()), send: send}
	cmd := javaruntime.Command(ctx, c.java, args...)
	cmd.Dir = c.dir
	cmd.Cancel = func() error { return stopProcess(cmd.Process) }
	cmd.WaitDelay = 15 * time.Second
	out, stderr := &lines{sink: sink, stream: "stdout"}, &lines{sink: sink, stream: "stderr"}
	cmd.Stdout, cmd.Stderr = out, stderr
	mode := "demo"
	if c.Info.Online {
		mode = "Microsoft"
	}
	sink.line("nova", fmt.Sprintf("Minecraft %s | %s %s | Java %s %s | %d MiB | %s", c.Info.MC, c.Info.Loader, c.Info.Version, c.Info.Java, c.Info.Arch, c.Info.MemoryMiB, mode))
	if err = cmd.Start(); err != nil {
		sink.line("nova", "Could not start Java")
		return result, err
	}
	result.Started = true
	clear(args)
	clear(cmd.Args)
	if send != nil {
		sink.mu.Lock()
		send(Event{PID: cmd.Process.Pid})
		sink.mu.Unlock()
	}
	err = cmd.Wait()
	out.flush()
	stderr.flush()
	result.LoaderConfirmed = sink.confirmed
	result.ExitCode = cmd.ProcessState.ExitCode()
	result.CrashReport = latestCrash(before, crashFiles(c.root))
	if result.CrashReport != "" {
		result.CrashReport = sink.filter.Line(result.CrashReport)
	}
	sink.line("nova", fmt.Sprintf("Exit code %d", result.ExitCode))
	if result.CrashReport != "" {
		sink.line("nova", "Crash report: "+result.CrashReport)
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if err != nil {
		return result, fmt.Errorf("Minecraft: %w", err)
	}
	if result.CrashReport != "" {
		return result, errors.New("Minecraft wrote a crash report")
	}
	if sink.err != nil {
		return result, fmt.Errorf("could not save the game log: %w", sink.err)
	}
	return result, nil
}
