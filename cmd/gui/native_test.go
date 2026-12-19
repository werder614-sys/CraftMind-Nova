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
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/accounts"
	"craftmind.local/nova/internal/auth"
	"craftmind.local/nova/internal/auth/microsoft"
	"craftmind.local/nova/internal/launcher"
	"craftmind.local/nova/internal/vault"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/zalando/go-keyring"
)

// WebView2 initializes COM on the initial OS thread. Keep the fixture on
// that thread and give the parent test ownership of the temporary profile.
// WebView2 can retain open files until the host process has exited.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "--native-fixture" {
		if err := runNativeFixture(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// This test-only transport keeps all metadata and payloads in memory. The
// first transfer waits for a real cancellation from the native window.
type fixtureTransport struct {
	downloads   atomic.Int32
	portQueries atomic.Int32
	loopback    http.RoundTripper
}

func (f *fixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	const index = `{"objects":{}}`
	const payload = "test"
	profile := fmt.Sprintf(`{"id":"1.21.1","mainClass":"net.minecraft.client.main.Main",
		"downloads":{"client":{"url":"https://piston-data.mojang.com/client","sha1":"%x","size":4}},
		"assetIndex":{"id":"17","url":"https://piston-meta.mojang.com/index","sha1":"%x","size":%d}}`,
		sha1.Sum([]byte(payload)), sha1.Sum([]byte(index)), len(index))
	var body string
	if req.URL.Hostname() == "localhost" {
		return f.loopback.RoundTrip(req)
	}
	switch req.URL.Path {
	case "/v2/search":
		if req.URL.Query().Get("query") == "Sample mod" && f.portQueries.Add(1) == 1 {
			body = `{"total_hits":1}` // Missing hits must not be cached as no alternatives.
			break
		}
		body = `{"hits":[{"project_id":"Example","title":"Sample mod"}],"total_hits":1}`
	case "/v2/project/Example":
		body = `{"id":"Example","title":"Sample mod","project_type":"mod","client_side":"required","body":"| X | Y |\n|---|---|\n| a | b |","gallery":[{"url":"https://cdn.modrinth.com/fixture.png","title":"Gallery"}]}`
	case "/v2/project/Example/members":
		body = `[{"role":"Owner","user":{"username":"Author"}}]`
	case "/v2/project/Example/version":
		body = `[{"project_id":"Example","id":"release","version_number":"v1","changelog":"## Patched","dependencies":[{"project_id":"Example","dependency_type":"optional"}],"version_type":"release","loaders":["fabric"],"game_versions":["1.21.1"],"files":[{"url":"https://cdn.modrinth.com/data/Example/x.jar","filename":"x.jar","size":3,"hashes":{"sha512":"` + strings.Repeat("a", 128) + `"}}]}]`
	case "/data/Example/x.jar":
		body = "jar"
	case "/mc/game/version_manifest_v2.json":
		body = fmt.Sprintf(`{"versions":[{"id":"1.21.1","type":"release","url":"https://piston-meta.mojang.com/profile","sha1":"%x"}]}`, sha1.Sum([]byte(profile)))
	case "/v2/versions/loader/1.21.1":
		body = `[{"loader":{"version":"0.16.10","stable":true}}]`
	case "/profile":
		body = profile
	case "/index":
		body = index
	case "/client":
		switch f.downloads.Add(1) {
		case 2:
			return &http.Response{StatusCode: 503, Body: http.NoBody, Request: req}, nil
		case 1:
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
type NativeProbe struct {
	result   chan string
	accounts *accountTransport
}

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
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, "--native-fixture", dir)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	t.Log("Native UI, simulated account lifecycle, Wails bindings, project selection, wishlist, cancellation, installation, cache and clean window close verified")
}

func runNativeFixture(dir string) error {
	data := filepath.Join(dir, "NovaData")
	transport := &fixtureTransport{loopback: http.DefaultTransport}
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = transport.loopback }()
	install.Client = &http.Client{Transport: transport, Timeout: 15 * time.Second}
	keyring.MockInit()
	defer keyring.MockRestore()
	probe := &NativeProbe{result: make(chan string, 1), accounts: &accountTransport{}}
	app := &App{}
	manager, err := accounts.Open(filepath.Join(dir, "Accounts"), vault.System(), microsoft.Client{
		Open: probe.accounts.open, HTTP: auth.HTTP{Transport: probe.accounts}, Returned: app.returnFromBrowser,
	})
	if err != nil {
		return err
	}
	app.service = launcher.NewWithAccounts(data, manager, nil)
	cfg := desktop(app)
	cfg.Windows.WebviewUserDataPath = filepath.Join(dir, "WebView")
	cfg.Bind = append(cfg.Bind, probe)
	cfg.OnDomReady = func(ctx context.Context) {
		runtime.WindowExecJS(ctx, nativeScript)
	}
	err = wails.Run(cfg)
	app.close()
	app.service.Wait()
	if err != nil {
		return err
	}
	select {
	case message := <-probe.result:
		if message != "ok" {
			return fmt.Errorf("native assertion failed: %s", message)
		}
	default:
		return fmt.Errorf("window exited before the native test finished")
	}
	last := app.service.Status()
	if probe.accounts.attempts.Load() != 5 || probe.accounts.profiles.Load() != 8 || probe.accounts.checks.Load() != 9 || len(manager.Snapshot().Accounts) != 0 {
		return fmt.Errorf("account actions did not finish as expected")
	}
	if !app.closed || transport.downloads.Load() != 3 || transport.portQueries.Load() != 2 || last.Result != "installed" || last.Overall.Cached != 1 {
		return fmt.Errorf("unexpected final result %s, cached %d, transfers %d", last.Result, last.Overall.Cached, transport.downloads.Load())
	}
	return nil
}
