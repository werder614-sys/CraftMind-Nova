package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"craftmind.local/nova/install"
)

const testHost = "127.0.0.1:41000"

func localRequest(method, path, body string) *http.Request {
	r := httptest.NewRequest(method, "http://"+testHost+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Nova-Request", "1")
	r.Header.Set("Origin", "http://"+testHost)
	return r
}

func check(t *testing.T, h http.Handler, r *http.Request, code int) string {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != code {
		t.Fatalf("%s %s: %d / %s", r.Method, r.URL, w.Code, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatal(w.Header())
	}
	return w.Body.String()
}

func TestBrowserEndpoints(t *testing.T) {
	a := newApp(t.Context(), testHost, t.TempDir())
	h := a.routes()
	for path, contains := range map[string]string{"/": "CRAFTMIND", "/app.css": ".layout", "/app.js": "/install", "/settings": install.Version, "/status": `"Busy":false`} {
		if !strings.Contains(check(t, h, localRequest("GET", path, ""), 200), contains) {
			t.Fatal(path)
		}
	}
	check(t, h, localRequest("GET", "/quit", ""), 405)
	check(t, h, localRequest("GET", "/install", ""), 405)
	check(t, h, localRequest("GET", "/other", ""), 404)
	check(t, h, localRequest("POST", "/install", `{"Root":"relative"}`), 400)
	check(t, h, localRequest("POST", "/instances", `{}{}`), 400)
	check(t, h, localRequest("POST", "/instances", `{"unknown":"value"}`), 400)
	check(t, h, localRequest("POST", "/instances", strings.Repeat(" ", 17000)+"{}"), 400)
	check(t, h, localRequest("POST", "/cancel", "{}"), 409)
}

func TestOnlyLocalRequests(t *testing.T) {
	a := newApp(t.Context(), testHost, t.TempDir())
	h := a.routes()
	for _, change := range []func(*http.Request){
		func(r *http.Request) { r.Host = "foreign.example" },
		func(r *http.Request) { r.Header.Set("Origin", "https://foreign.example") },
		func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") },
		func(r *http.Request) { r.Header.Del("X-Nova-Request") },
	} {
		r := localRequest("POST", "/quit", "{}")
		change(r)
		check(t, h, r, 403)
	}
	select {
	case <-a.quit:
		t.Fatal("foreign page stopped the app")
	default:
	}
}

func TestBusyCancelAndExit(t *testing.T) {
	a := newApp(t.Context(), testHost, t.TempDir())
	started := make(chan struct{})
	a.run = func(ctx context.Context, r install.Request, report func(install.Progress)) error {
		report(install.Progress{Phase: "downloading", Total: 10, Received: 2, Count: 5})
		close(started)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(4 * time.Second):
			return errors.New("timeout")
		}
	}
	h := a.routes()
	raw, _ := json.Marshal(install.Request{Root: a.root, Name: "Test", MC: "1.21.1", Loader: "vanilla"})
	check(t, h, localRequest("POST", "/install", string(raw)), 202)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("did not start")
	}
	check(t, h, localRequest("POST", "/install", string(raw)), 409)
	check(t, h, localRequest("POST", "/quit", "{}"), 409)
	var s status
	if err := json.Unmarshal([]byte(check(t, h, localRequest("GET", "/status", ""), 200)), &s); err != nil || !s.Busy || s.Overall.Received != 2 {
		t.Fatal(s, err)
	}
	check(t, h, localRequest("POST", "/cancel", "{}"), 202)
	a.jobs.Wait()
	if got := a.snapshot(); got.Busy || got.Canceling || got.Result != "canceled" {
		t.Fatal(got)
	}
	check(t, h, localRequest("POST", "/quit", "{}"), 200)
	check(t, h, localRequest("POST", "/install", string(raw)), 409)
	select {
	case <-a.quit:
	default:
		t.Fatal("app did not exit")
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
