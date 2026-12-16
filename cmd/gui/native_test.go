//go:build desktop && production && nativecheck

package main

import (
	"context"
	"crypto/sha1"
	_ "embed"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/launcher"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// WebView2 initializes its COM apartment on the initial OS thread in init.
// testing runs each test on another goroutine, so dispatch Wails back to
// the same thread used by the production main function.
var runWindow = make(chan func())

func TestMain(m *testing.M) {
	goruntime.LockOSThread()
	result := make(chan int)
	go func() { result <- m.Run() }()
	for {
		select {
		case run := <-runWindow:
			run()
		case code := <-result:
			os.Exit(code)
		}
	}
}

// This test-only transport keeps all metadata and payloads in memory. The
// first transfer waits for a real cancellation from the native window.
type fixtureTransport struct {
	downloads atomic.Int32
}

func (f *fixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	const index = `{"objects":{}}`
	const payload = "test"
	profile := fmt.Sprintf(`{"id":"1.21.1","mainClass":"net.minecraft.client.main.Main",
		"downloads":{"client":{"url":"https://piston-data.mojang.com/client","sha1":"%x","size":4}},
		"assetIndex":{"id":"17","url":"https://piston-meta.mojang.com/index","sha1":"%x","size":%d}}`,
		sha1.Sum([]byte(payload)), sha1.Sum([]byte(index)), len(index))
	var body string
	switch req.URL.Path {
	case "/mc/game/version_manifest_v2.json":
		body = fmt.Sprintf(`{"versions":[{"id":"1.21.1","type":"release","url":"https://piston-meta.mojang.com/profile","sha1":"%x"}]}`, sha1.Sum([]byte(profile)))
	case "/v2/versions/loader/1.21.1":
		body = `[{"loader":{"version":"0.16.10","stable":true}}]`
	case "/profile":
		body = profile
	case "/index":
		body = index
	case "/client":
		if f.downloads.Add(1) == 1 {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}
		body = payload
	default:
		return nil, fmt.Errorf("unexpected provider path %q", req.URL.Path)
	}
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Request: req}, nil
}

//go:embed testdata/native.js
var nativeScript string

// NativeProbe exists only in this test binary. The shipped App has no hooks
// for evaluating code, redirecting providers, or returning diagnostic data.
type NativeProbe struct{ result chan string }

func (p *NativeProbe) Finish(message string) { p.result <- message }

func TestNativeWindow(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "NovaData")
	folder := filepath.Join(data, "instances", "Smoke")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	record := `{"Name":"Smoke","Status":"installed","Loader":"fabric","Version":"0.16.10","MC":"1.21.1"}`
	if err := os.WriteFile(filepath.Join(folder, "instance.json"), []byte(record), 0600); err != nil {
		t.Fatal(err)
	}
	old := install.Client
	transport := &fixtureTransport{}
	install.Client = &http.Client{Transport: transport, Timeout: 15 * time.Second}
	defer func() { install.Client = old }()
	app := &App{service: launcher.New(data)}
	cfg := desktop(app)
	cfg.Windows.WebviewUserDataPath = filepath.Join(dir, "WebView")
	probe := &NativeProbe{result: make(chan string, 1)}
	cfg.Bind = append(cfg.Bind, probe)
	cfg.OnDomReady = func(ctx context.Context) {
		runtime.WindowExecJS(ctx, nativeScript)
	}
	finished := make(chan error, 1)
	runWindow <- func() { finished <- wails.Run(cfg) }
	err := <-finished
	app.close()
	app.service.Wait()
	if err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-probe.result:
		if message != "ok" {
			t.Fatal(message)
		}
	default:
		t.Fatal("window exited before the native test finished")
	}
	last := app.service.Status()
	if !app.closed || transport.downloads.Load() != 2 || last.Result != "installed" || last.Overall.Cached != 1 {
		t.Fatalf("unexpected final result %s, cached %d, transfers %d", last.Result, last.Overall.Cached, transport.downloads.Load())
	}
	t.Log("Native UI, Wails bindings, cancellation, installation, cache and clean window close verified")
}
