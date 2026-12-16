package launcher

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/launch"
)

func testService(t *testing.T) (*Service, install.Request) {
	t.Helper()
	r := install.Request{Root: t.TempDir(), Name: "Nova Test", MC: "1.21.1", Loader: "fabric", Version: "0.16.10", Mods: true}
	a := New(r.Root)
	t.Cleanup(func() { a.Close(); a.Wait() })
	return a, r
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for job")
		var value T
		return value
	}
}

func TestProgressAndFinalEvent(t *testing.T) {
	a, r := testService(t)
	events := make(chan Status, 10)
	done := make(chan bool, 1)
	go func() { a.Watch(func(s Status) { events <- s }); done <- true }()
	r.JavaPath = "do-not-expose"
	release := make(chan struct{})
	a.run = func(ctx context.Context, got install.Request, report func(install.Progress)) error {
		if got != r {
			return errors.New("request changed")
		}
		for i := 1; i <= 2000; i++ {
			report(install.Progress{Phase: "downloading", Count: 5, Total: 4000, Received: int64(i)})
		}
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err := a.Install(r); err != nil {
		t.Fatal(err)
	}
	var last Status
	for last.Overall.Received != 2000 {
		next := receive(t, events)
		if next.Revision <= last.Revision || !next.Busy || next.Request.JavaPath != "" {
			t.Fatal(next)
		}
		last = next
	}
	last.Log[0] = "changed"
	if a.Status().Log[0] == "changed" {
		t.Fatal("mutable log in snapshot")
	}
	if a.Install(r) == nil || a.Interrupt(last.ID+1, 0) == nil || a.Interrupt(last.ID, 22) == nil {
		t.Fatal("conflicting action accepted")
	}
	close(release)
	final := receive(t, events)
	if final.ID != last.ID || final.Revision <= last.Revision || final.Busy || final.Result != "installed" {
		t.Fatal(final)
	}
	a.Close()
	receive(t, done)
	if a.Install(r) == nil {
		t.Fatal("started after close")
	}
}

func TestCancelAndWindowClose(t *testing.T) {
	for _, action := range []string{"cancel", "close"} {
		t.Run(action, func(t *testing.T) {
			a, r := testService(t)
			started := make(chan struct{})
			a.run = func(ctx context.Context, _ install.Request, _ func(install.Progress)) error {
				close(started)
				<-ctx.Done()
				if err := a.starting(ctx); !errors.Is(err, context.Canceled) {
					return errors.New("started after cancel")
				}
				return ctx.Err()
			}
			if err := a.Install(r); err != nil {
				t.Fatal(err)
			}
			receive(t, started)
			if action == "cancel" {
				if err := a.Interrupt(a.Status().ID, 0); err != nil {
					t.Fatal(err)
				}
			} else {
				q, done, err := a.query(time.Minute)
				if err != nil {
					t.Fatal(err)
				}
				a.Close()
				a.Close()
				receive(t, q.Done())
				done()
				if _, err := a.Catalog(); !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			}
			a.Wait()
			if got := a.Status(); got.Busy || got.Canceling || got.Result != "canceled" {
				t.Fatal(got)
			}
		})
	}
}

func installed(t *testing.T, r install.Request) launch.Request {
	t.Helper()
	dir := filepath.Join(r.Root, "instances", r.Name)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data := []byte(`{"Name":"Nova Test","MC":"1.21.1","Loader":"fabric","Version":"0.16.10","Mods":true,"Status":"installed","Extra":"preserve"}`)
	filename := filepath.Join(dir, "instance.json")
	if err := os.WriteFile(filename, data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		after, err := os.ReadFile(filename)
		if err != nil || string(after) != string(data) {
			t.Error("legacy instance was modified", err)
		}
	})
	return launch.Request{Root: r.Root, Name: r.Name, Nickname: "Local_1", MemoryMiB: 1024}
}

func TestLaunchRequests(t *testing.T) {
	a, r := testService(t)
	req := installed(t, r)
	items, err := a.Instances(r.Root)
	if err != nil || len(items) != 1 || items[0].Name != r.Name || !items[0].Mods {
		t.Fatal(items, err)
	}
	bad := req
	bad.Nickname = "--bad"
	if a.Launch(bad, false) == nil || a.Interrupt(1, 0) == nil {
		t.Fatal("invalid request accepted")
	}
	started := make(chan struct{})
	a.game = func(ctx context.Context, got launch.Request, check bool) error {
		if got != req {
			return errors.New("profile changed")
		}
		if check {
			return nil
		}
		if err := a.starting(ctx); err != nil {
			return err
		}
		a.event(launch.Event{PID: 25})
		a.event(launch.Event{Line: "[stdout] test", LoaderConfirmed: true})
		close(started)
		select {
		case <-ctx.Done():
			a.mu.Lock()
			a.state.Outcome = &launch.Outcome{Started: true}
			a.mu.Unlock()
			return ctx.Err()
		case <-time.After(5 * time.Second):
			return errors.New("timeout")
		}
	}
	if err := a.Launch(req, true); err != nil {
		t.Fatal(err)
	}
	a.Wait()
	ready := a.Status()
	if ready.Result != "ready" || ready.PID != 0 {
		t.Fatal(ready)
	}
	if err := a.Launch(req, false); err != nil {
		t.Fatal(err)
	}
	receive(t, started)
	s := a.Status()
	if s.ID <= ready.ID || s.PID != 25 || !s.LoaderConfirmed || !s.Busy || !s.Request.Mods {
		t.Fatal(s)
	}
	if a.Launch(req, true) == nil || a.Interrupt(s.ID, 0) == nil || a.Interrupt(ready.ID, 25) == nil || a.Interrupt(s.ID, 24) == nil {
		t.Fatal("stale or conflicting request accepted")
	}
	if err := a.Interrupt(s.ID, 25); err != nil {
		t.Fatal(err)
	}
	a.Wait()
	if s := a.Status(); s.PID != 0 || s.Result != "stopped" || s.Busy {
		t.Fatal(s)
	}
}

// A real child waits on stdin, then writes a final line. No JVM, game data
// or credentials are needed to check the lifetime of the game context.
func TestWindowCloseChild(t *testing.T) {
	if len(os.Args) < 2 || os.Args[len(os.Args)-1] != "nova-child" {
		return
	}
	if _, err := io.ReadFull(os.Stdin, make([]byte, 1)); err != nil {
		os.Exit(2)
	}
	_, _ = os.Stdout.WriteString("child finished")
	os.Exit(0)
}

func TestWindowCloseKeepsGameAlive(t *testing.T) {
	for _, phase := range []string{"starting", "running"} {
		t.Run(phase, func(t *testing.T) {
			a, r := testService(t)
			req := installed(t, r)
			started := make(chan io.WriteCloser, 1)
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			a.game = func(ctx context.Context, _ launch.Request, _ bool) error {
				if err := a.starting(ctx); err != nil {
					return err
				}
				childCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				cmd := exec.CommandContext(childCtx, exe, "-test.run=^TestWindowCloseChild$", "--", "nova-child")
				input, err := cmd.StdinPipe()
				if err != nil {
					return err
				}
				var output strings.Builder
				cmd.Stdout = &output
				if err = cmd.Start(); err != nil {
					return err
				}
				if phase == "running" {
					a.event(launch.Event{PID: cmd.Process.Pid})
				}
				started <- input
				if err := cmd.Wait(); err != nil {
					return err
				}
				a.event(launch.Event{Line: output.String()})
				return ctx.Err()
			}
			if err := a.Launch(req, false); err != nil {
				t.Fatal(err)
			}
			in := receive(t, started)
			if a.Interrupt(a.Status().ID, 0) == nil {
				t.Fatal("cancel affected a game")
			}
			a.Close()
			if _, err := in.Write([]byte{1}); err != nil {
				t.Fatal(err)
			}
			in.Close()
			a.Wait()
			if s := a.Status(); s.Result != "exited" || !strings.Contains(strings.Join(s.Log, " "), "child finished") {
				t.Fatal(s)
			}
		})
	}
}

func TestLaunchErrors(t *testing.T) {
	a, r := testService(t)
	a.run = func(context.Context, install.Request, func(install.Progress)) error {
		return &url.Error{Op: "Get", URL: "https://cdn.example/?key=sensitive", Err: errors.New("bad gateway")}
	}
	if err := a.Install(r); err != nil {
		t.Fatal(err)
	}
	a.Wait()
	s := a.Status()
	serialized, _ := json.Marshal(s)
	if s.Result != "error" || s.Error == "" || strings.Contains(string(serialized), "sensitive") {
		t.Fatal(s)
	}
}

func TestBoundedConsole(t *testing.T) {
	s := Status{}
	for i := range 400 {
		s.appendLog(strings.Repeat("x", i+1900))
	}
	if len(s.Log) != 200 || len([]rune(s.Log[199])) > 2049 {
		t.Fatal("unbounded console")
	}
}

func TestLogDoesNotExposeURLOrUserDirectory(t *testing.T) {
	for _, err := range []error{
		&url.Error{Op: "Get", URL: "https://cdn.example/?key=sensitive", Err: errors.New("bad gateway")},
		&os.PathError{Path: "/home/sensitive/file", Op: "open", Err: os.ErrPermission},
	} {
		if strings.Contains(userError(err), "sensitive") {
			t.Fatal("private details in log")
		}
	}
}
