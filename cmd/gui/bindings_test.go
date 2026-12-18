package main

import (
	"context"
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/launch"
	"craftmind.local/nova/internal/launcher"
)

func TestBoundSurface(t *testing.T) {
	root := t.TempDir()
	app := &App{service: launcher.New(root)}
	cfg := desktop(app)
	if len(cfg.Bind) != 1 || cfg.Bind[0] != app || cfg.AssetServer.Handler != nil || cfg.AssetServer.Middleware != nil || cfg.BindingsAllowedOrigins != "" || cfg.HideWindowOnClose {
		t.Fatal("expected only embedded assets and local Wails bindings")
	}
	var methods []string
	for i := range reflect.TypeOf(app).NumMethod() {
		methods = append(methods, reflect.TypeOf(app).Method(i).Name)
	}
	if strings.Join(methods, ",") != "Analyze,Cancel,CancelAccount,CancelAnalysis,Candidates,Catalog,ChangeWishlist,Check,CreateProject,Details,DiscoverJava,EditWish,Editions,Initial,Inspect,Install,InstallCollection,InstallPack,Instances,Loaders,Notes,OpenInstance,PackVersions,Play,RefreshAccount,RemoveAccount,Rename,Search,SelectAccount,SignIn,SignOut,Stop,Target,Wishlist" {
		t.Fatal("review the exported desktop API", methods)
	}
	for _, file := range []string{"index.html", "app.css", "app.js", "bridge.js", "store.js", "view.js", "components/browse.js", "components/builder.js", "components/baskets.js", "components/accounts.js", "components/actions.js", "components/catalog.js", "components/java.js", "components/library.js", "components/progress.js", "components/details.js"} {
		data, err := fs.ReadFile(cfg.AssetServer.Assets, file)
		if err != nil || len(data) == 0 || strings.Contains(string(data), "fetch(") || strings.Contains(string(data), "XMLHttpRequest") {
			t.Fatal(file, err)
		}
	}
	s := app.Initial()
	if s.Status.Busy || s.Settings.Root != root || s.Settings.Microsoft != "enabled" || s.Settings.Memory.Default > s.Settings.Memory.Max {
		t.Fatal(s)
	}
	if _, err := app.Install(install.Request{Root: "relative"}); err == nil {
		t.Fatal("relative root accepted")
	}
	if _, err := app.Instances("relative"); err == nil {
		t.Fatal("read relative root")
	}
	if _, err := app.Loaders("..", "fabric"); err == nil {
		t.Fatal("invalid version accepted")
	}
	for _, action := range []func(launch.Request) (launcher.Status, error){app.Play, app.Check} {
		if _, err := action(launch.Request{Nickname: "-bad-"}); err == nil || !strings.Contains(cfg.ErrorFormatter(err).(string), "ник") {
			t.Fatal("unvalidated launch")
		}
	}
	if _, err := app.Stop(0, 0); err == nil {
		t.Fatal("stop accepted without PID")
	}
	if _, err := app.Cancel(0); err == nil {
		t.Fatal("idle cancellation")
	}
	if cfg.OnBeforeClose(t.Context()) {
		t.Fatal("window close blocked")
	}
	cfg.OnShutdown(t.Context())
	if _, err := app.DiscoverJava(); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	app.service.Wait()
}
