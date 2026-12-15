package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/launch"
)

func TestLaunchRequests(t *testing.T) {
	dir := t.TempDir()
	record := install.Instance{Name: "Test", MC: "1.21.1", Loader: "fabric", Version: "0.16.10", Status: "installed"}
	b, _ := json.Marshal(record)
	folder := filepath.Join(dir, "instances", record.Name)
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "instance.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	a := newApp(t.Context(), testHost, dir)
	h := a.routes()
	started := make(chan struct{})
	a.game = func(ctx context.Context, r launch.Request, prepareOnly bool) error {
		if r.Nickname != "Local_1" || r.Name != record.Name {
			return errors.New("wrong local profile")
		}
		if prepareOnly {
			return nil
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
	r := launch.Request{Root: dir, Name: record.Name, Nickname: "Local_1", MemoryMiB: 1024}
	body, _ := json.Marshal(r)
	check(t, h, localRequest("POST", "/play", strings.Replace(string(body), "Local_1", "--bad", 1)), 400)
	check(t, h, localRequest("POST", "/play", `{"MainClass":"unexpected"}`), 400)
	check(t, h, localRequest("POST", "/stop", "{}"), 409)
	request := localRequest("POST", "/play", string(body))
	request.Header.Set("Origin", "https://foreign.example")
	check(t, h, request, 403)
	check(t, h, localRequest("POST", "/check", string(body)), 202)
	a.jobs.Wait()
	if state := a.snapshot(); state.Result != "ready" || state.PID != 0 {
		t.Fatal(state)
	}
	check(t, h, localRequest("POST", "/play", string(body)), 202)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("did not start")
	}
	if s := a.snapshot(); s.PID != 25 || !s.LoaderConfirmed || !s.Busy {
		t.Fatal(s)
	}
	check(t, h, localRequest("POST", "/quit", "{}"), 409)
	check(t, h, localRequest("POST", "/check", string(body)), 409)
	check(t, h, localRequest("POST", "/cancel", "{}"), 409)
	check(t, h, localRequest("POST", "/stop", "{}"), 202)
	a.jobs.Wait()
	if s := a.snapshot(); s.PID != 0 || s.Result != "stopped" || s.Busy {
		t.Fatal(s)
	}
}

func TestBoundedConsole(t *testing.T) {
	s := status{}
	for i := range 400 {
		s.appendLog(strings.Repeat("x", i+1900))
	}
	if len(s.Log) != 200 || len([]rune(s.Log[199])) > 2049 {
		t.Fatal("unbounded console")
	}
}
