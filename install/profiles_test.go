package install

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestPrepareCachedGameAndRepair(t *testing.T) {
	for _, kind := range []string{"vanilla", "fabric", "quilt"} {
		t.Run(kind, func(t *testing.T) {
			mockProviders(t)
			r := novaRequest(t.TempDir())
			r.Loader, r.Mods = kind, kind == "fabric"
			if kind == "vanilla" {
				r.Version = ""
			}
			if err := Install(t.Context(), r, nil); err != nil {
				t.Fatal(err)
			}
			previous := Client
			mockHTTP(t, func(r *http.Request) (*http.Response, error) {
				t.Errorf("unexpected network request on Play: %s", r.URL)
				return nil, errors.New("offline")
			})
			game, err := Prepare(t.Context(), r.Root, r.Name, "", func(p Progress) {
				if p.Received != 0 {
					t.Error("redownloaded game files")
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			if game.Profile.MainClass != loaders[kind].Main || game.Client != clientPath(r.MC) || game.Profile.JavaVersion.MajorVersion != 21 || game.Profile.AssetIndex.ID != "17" || len(game.Libraries) == 0 {
				t.Fatal(game)
			}
			if game.Directory != filepath.Join(r.Root, "instances", r.Name) {
				t.Fatal(game.Directory)
			}
			Client = previous
			for _, name := range []string{profilePath(r.MC), game.Client, "libraries/host.jar", "assets/indexes/17.json"} {
				file := filepath.Join(r.Root, name)
				if err := os.WriteFile(file, []byte("bad"), 0600); err != nil {
					t.Fatal(err)
				}
				if _, err := Prepare(t.Context(), r.Root, r.Name, "", nil); err != nil {
					t.Fatal(err)
				}
				if b, err := os.ReadFile(file); err != nil || string(b) == "bad" {
					t.Fatal(file, err)
				}
			}
			if kind != "vanilla" {
				if err := os.WriteFile(filepath.Join(r.Root, profilePath(game.Profile.ID)), []byte("corrupt"), 0600); err != nil {
					t.Fatal(err)
				}
				if _, err := Prepare(t.Context(), r.Root, r.Name, "", nil); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err := Prepare(ctx, r.Root, r.Name, "", nil); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		})
	}
}

func TestRejectMismatchedProfilesAndInstances(t *testing.T) {
	base := Profile{ID: "1.21.1"}
	for _, child := range []Profile{
		{ID: "loader", InheritsFrom: "other", MainClass: "client"},
		{ID: "1.21.1", InheritsFrom: "1.21.1", MainClass: "client"},
		{ID: "loader", InheritsFrom: "1.21.1"},
	} {
		if _, err := inherit(base, child); err == nil {
			t.Fatal(child)
		}
	}
	root := t.TempDir()
	if _, err := Installed(root, "../bad"); err == nil {
		t.Fatal("traversal")
	}
	if err := os.MkdirAll(filepath.Join(root, "instances", "x"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{`{"Name":"other","Status":"installed"}`, `{"Name":"x","Status":"error"}`, `{"Name":"x","Status":"installed","MC":"../1","Loader":"vanilla"}`} {
		if err := os.WriteFile(filepath.Join(root, "instances", "x", "instance.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Installed(root, "x"); err == nil {
			t.Fatal(data)
		}
	}
}

func TestChildLibraryPrecedence(t *testing.T) {
	got := mergeLibraries([]Library{{Name: "org.asm:asm:2"}}, []Library{{Name: "org.asm:asm:1"}, {Name: "org.asm:asm:1:natives-windows"}})
	if len(got) != 2 || got[0].Name != "org.asm:asm:2" || got[1].Name != "org.asm:asm:1:natives-windows" {
		t.Fatal(got)
	}
}
