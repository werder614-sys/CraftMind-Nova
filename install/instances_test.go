package install

import (
	"context"
	"crypto/sha512"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func novaRequest(dir string) Request {
	return Request{Root: dir, Name: "Nova Test", MC: "1.21.1", Loader: "fabric", Version: "0.16.10", Mods: true}
}

// Exercise the original Minecraft/Fabric paths together with Modrinth without
// network access or redistributing any game data.
func mockProviders(t *testing.T) {
	t.Helper()
	asset := digest("audio")
	index := fmt.Sprintf(`{"objects":{"one":{"hash":%q,"size":5},"two":{"hash":%q,"size":5}}}`, asset, asset)
	version := fmt.Sprintf(`{
		"id":"1.21.1",
		"mainClass":"net.minecraft.client.main.Main",
		"javaVersion":{"component":"java-runtime-delta","majorVersion":21},
		"arguments":{"jvm":["-cp","${classpath}"],"game":["--demo"]},
		"downloads":{"client":{"url":"%sclient","sha1":%q,"size":3}},
		"assetIndex":{"id":"17","url":"%sindex","sha1":%q,"size":%d},
		"libraries":[
			{"rules":[{"action":"allow","os":{"name":"other"}}],"downloads":{"artifact":{"path":"skip","url":"%sother"}}},
			{"rules":[{"action":"allow","os":{"name":%q}}],"downloads":{"artifact":{"path":"host.jar","url":"%shost","sha1":%q,"size":3}}}
		]
	}`, origin, digest("jar"), origin, digest(index), len(index), origin, Host().OS, origin, digest("lib"))
	catalog := fmt.Sprintf(`{"versions":[{"id":"beta","type":"snapshot"},{"id":"1.21.1","type":"release","url":"%smc","sha1":%q}]}`, origin, digest(version))
	mockHTTP(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/mc/game/version_manifest_v2.json":
			return response(catalog), nil
		case "/mc":
			return response(version), nil
		case "/client":
			return response("jar"), nil
		case "/index":
			return response(index), nil
		case "/host":
			return response("lib"), nil
		case "/" + asset[:2] + "/" + asset:
			return response("audio"), nil
		case "/v2/versions/loader/1.21.1", "/v3/versions/loader/1.21.1":
			return response(`[{"loader":{"version":"other"}},{"loader":{"version":"0.16.10","stable":true}},{"loader":{"version":"0.16.10","stable":true}},{"loader":{"version":".."}}]`), nil
		case "/v2/versions/loader/1.21.1/0.16.10/profile/json", "/v3/versions/loader/1.21.1/0.16.10/profile/json":
			kind := "fabric"
			if strings.HasPrefix(r.URL.Path, "/v3/") {
				kind = "quilt"
			}
			spec := loaders[kind]
			return response(fmt.Sprintf(`{"id":"%s-loader-0.16.10-1.21.1","inheritsFrom":"1.21.1","mainClass":%q,"libraries":[{"name":"%s:0.16.10","url":"https://maven.fabricmc.net/","sha1":%q,"size":3}]}`, kind, spec.Main, spec.Artifact, digest("lib"))), nil
		case "/net/fabricmc/fabric-loader/0.16.10/fabric-loader-0.16.10.jar", "/org/quiltmc/quilt-loader/0.16.10/quilt-loader-0.16.10.jar":
			return response("lib"), nil
		case "/v2/project/fabric-api/version", "/v2/project/sodium/version":
			project := strings.Split(r.URL.Path, "/")[3]
			if r.URL.Query().Get("game_versions") != `["1.21.1"]` || r.URL.Query().Get("loaders") != `["fabric"]` {
				return nil, errors.New("missing version filter")
			}
			return response(fmt.Sprintf(`[
				{"version_type":"beta","game_versions":["1.21.1"],"loaders":["fabric"]},
				{"version_type":"release","game_versions":["1.21.1"],"loaders":["forge"]},
				{"version_type":"release","game_versions":["1.21.1"],"loaders":["fabric"],"files":[
					{"filename":"other.jar"},
					{"primary":true,"filename":"%s-1.jar","url":"https://cdn.modrinth.com/%s","hashes":{"sha512":"%x"},"size":3}]}
			]`, project, project, sha512.Sum512([]byte("mod")))), nil
		case "/sodium", "/fabric-api":
			return response("mod"), nil
		default:
			return nil, fmt.Errorf("unexpected request %s", r.URL)
		}
	})
}

func TestInstanceInstallAndRepair(t *testing.T) {
	mockProviders(t)
	ctx := t.Context()
	req := novaRequest(t.TempDir())
	var progress Progress
	report := func(p Progress) { progress = p }
	if err := Install(ctx, req, report); err != nil {
		t.Fatal(err)
	}
	if progress.Count != 6 || progress.Done != 6 || progress.Total != 20 || progress.Received != 20 {
		t.Fatalf("%+v", progress)
	}
	base := filepath.Join(req.Root, "instances", req.Name)
	for _, s := range []string{"mods/fabric-api-1.jar", "mods/sodium-1.jar", "config", "saves", "resourcepacks", "logs"} {
		if _, err := os.Stat(filepath.Join(base, s)); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []string{"libraries/host.jar", profilePath("fabric-loader-0.16.10-1.21.1"), "versions/1.21.1/1.21.1.jar", "assets/indexes/17.json"} {
		if _, err := os.Stat(filepath.Join(req.Root, s)); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []string{"saves/world", "config/user.ini"} {
		if err := os.WriteFile(filepath.Join(base, s), []byte("mine"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	metadata := filepath.Join(base, "instance.json")
	legacy := `{"Name":"Nova Test","MC":"1.21.1","Loader":"fabric","Version":"0.16.10","Status":"installed","Extra":"preserve"}`
	if err := os.WriteFile(metadata, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Install(ctx, req, report); err != nil {
		t.Fatal(err)
	}
	if progress.Cached != 6 || progress.Received != 0 || progress.Total != 0 {
		t.Fatal(progress)
	}
	b, err := os.ReadFile(metadata)
	var data map[string]any
	if err != nil || json.Unmarshal(b, &data) != nil || data["Extra"] != "preserve" || data["Status"] != "installed" {
		t.Fatal(string(b), err)
	}
	for _, s := range []string{"saves/world", "config/user.ini"} {
		b, err := os.ReadFile(filepath.Join(base, s))
		if err != nil || string(b) != "mine" {
			t.Fatalf("user data changed: %s", s)
		}
	}
	req.MC = "1.20.1"
	if err := Install(ctx, req, nil); err == nil {
		t.Fatal("overwrote a different configuration")
	}
	req.MC = "1.21.1"
	req.Name = "Другая сборка"
	if err := Install(ctx, req, report); err != nil {
		t.Fatal(err)
	}
	if progress.Cached != 4 || progress.Received != 6 {
		t.Fatalf("expected only per-instance mods, got %+v", progress)
	}
	all, err := Instances(req.Root)
	if err != nil || len(all) != 2 || all[0].Name != "Nova Test" || all[1].Name != req.Name {
		t.Fatal(all, err)
	}
}

func TestRestoredDemoAndLoaders(t *testing.T) {
	mockProviders(t)
	ctx := t.Context()
	releases, err := Releases(ctx)
	if err != nil || !slices.Equal(releases, []string{"1.21.1"}) {
		t.Fatal(releases, err)
	}
	for _, loader := range []string{"fabric", "quilt"} {
		got, err := LoaderVersions(ctx, "1.21.1", loader)
		if err != nil || !slices.Equal(got, []string{"0.16.10", "other"}) {
			t.Fatal(got, err)
		}
		if err := Loader(ctx, t.TempDir(), "1.21.1", loader, "0.16.10"); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	if err := Demo(ctx, dir); err != nil {
		t.Fatal(err)
	}
	for _, mod := range []string{"fabric-api-1.jar", "sodium-1.jar"} {
		if _, err := os.Stat(filepath.Join(dir, "mods", mod)); err != nil {
			t.Fatal(err)
		}
	}
	req := novaRequest(t.TempDir())
	req.Loader = "vanilla"
	req.Mods = false
	req.Version = ""
	if err := Install(ctx, req, nil); err != nil {
		t.Fatal(err)
	}
}

func TestProtectInstanceOnErrors(t *testing.T) {
	mockProviders(t)
	req := novaRequest(t.TempDir())
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := Install(ctx, req, func(p Progress) {
		if p.Phase == "checking" {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	list, err := Instances(req.Root)
	if err != nil || len(list) != 1 || list[0].Status != "canceled" {
		t.Fatal(list, err)
	}
	path := filepath.Join(req.Root, "instances", req.Name, "mods", "sodium-1.jar")
	if err = os.WriteFile(path, []byte("custom"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = Install(t.Context(), req, nil); err == nil {
		t.Fatal("replaced a custom file")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "custom" {
		t.Fatal(string(b), err)
	}
	list, err = Instances(req.Root)
	if err != nil || len(list) != 1 || list[0].Status != "error" {
		t.Fatal(list, err)
	}
}

func TestRejectInvalidSettings(t *testing.T) {
	base := novaRequest(t.TempDir())
	for _, name := range []string{"", "..", "a/b", "a\\b", "CON", "com1.json", "name.", "  name", ":", "a\x00b"} {
		req := base
		req.Name = name
		if req.Validate() == nil {
			t.Error("accepted name", name)
		}
	}
	for _, apply := range []func(*Request){
		func(r *Request) { r.Root = "relative" },
		func(r *Request) { r.Loader = "forge" },
		func(r *Request) { r.Loader = "quilt" },
		func(r *Request) { r.MC = "../older" },
		func(r *Request) { r.Version = "" },
	} {
		req := base
		apply(&req)
		if req.Validate() == nil {
			t.Errorf("accepted %+v", req)
		}
	}
}
