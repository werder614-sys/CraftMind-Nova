package install

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestInstallerCatalog(t *testing.T) {
	mockHTTP(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "maven.minecraftforge.net" && r.URL.Host != "maven.neoforged.net" {
			t.Fatal(r.URL)
		}
		return response(`<metadata><versioning><versions>
		 <version>1.21.1-52.1.9</version><version>1.21.1-52.1.10</version>
		 <version>1.21.11-61.0.0</version><version>1.21.1-52.1.10</version>
		 <version>21.1.5</version><version>21.1.268</version><version>21.1.12-beta</version>
		 <version>21.10.2</version><version>26.2.0.58</version><version>26.2.1.1</version><version>26.2.0.111-beta</version>
		</versions></versioning></metadata>`), nil
	})
	for kind, want := range map[string][]string{"forge": {"52.1.10", "52.1.9"}, "neoforge": {"21.1.268", "21.1.5"}} {
		got, err := LoaderVersions(t.Context(), "1.21.1", kind)
		if err != nil || !slices.Equal(got, want) {
			t.Fatal(kind, got, err)
		}
	}
	if got, e := LoaderVersions(t.Context(), "26.2", "neoforge"); e != nil || !slices.Equal(got, []string{"26.2.0.58"}) {
		t.Fatal(got, e)
	}
	if _, err := installerFor("1.21.1", "neoforge", "21.10.0"); err == nil {
		t.Fatal("mismatched version")
	}
}

func syntheticInstaller(t *testing.T, in *clientInstaller, version string) string {
	t.Helper()
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	coord := loaders[in.kind].Artifact + ":" + version + ":client"
	dataFiles := map[string]any{"PATCHED": map[string]string{"client": "[" + coord + "]"}}
	if in.kind == "neoforge" {
		dataFiles["MC_EXTRA"] = map[string]string{"client": "[net.minecraft:client:1.21.1-build:extra]"}
		dataFiles["MC_SRG"] = map[string]string{"client": "[net.minecraft:client:1.21.1-build:srg]"}
	}
	manifest := map[string]any{"spec": 1, "version": in.id, "minecraft": in.mc, "json": "/version.json", "data": dataFiles}
	child := Profile{ID: in.id, InheritsFrom: in.mc, MainClass: loaders[in.kind].Main}
	child.Libraries = []Library{{Name: coord}}
	child.Libraries[0].Downloads.Artifact.Path, _ = maven(coord)
	for file, src := range map[string]any{"install_profile.json": manifest, "version.json": child} {
		w, err := z.Create(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.NewEncoder(w).Encode(src); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return data.String()
}

func TestOfficialInstallerStagingAndRepair(t *testing.T) {
	for kind, version := range map[string]string{"forge": "52.1.21", "neoforge": "21.1.268"} {
		t.Run(kind, func(t *testing.T) {
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			in, err := installerFor("1.21.1", kind, version)
			if err != nil {
				t.Fatal(err)
			}
			if kind == "forge" {
				version = in.mc + "-" + version
			}
			archive := syntheticInstaller(t, in, version)
			mockHTTP(t, func(r *http.Request) (*http.Response, error) {
				switch r.URL.String() {
				case in.url + ".sha1":
					return response(digest(archive)), nil
				case in.url:
					return response(archive), nil
				}
				return nil, fmt.Errorf("unexpected request %s", r.URL)
			})
			p := plan{root: root, dest: map[string]transfer{}}
			child, err := p.readInstaller(t.Context(), in.mc, kind, strings.TrimPrefix(version, in.mc+"-"))
			if err != nil || child.ID != in.id || child.MainClass != loaders[kind].Main {
				t.Fatal(child, err)
			}
			in = p.installer
			want := 1
			if kind == "neoforge" {
				want = 3
			}
			if len(in.outputs) != want {
				t.Fatal(in.outputs)
			}
			stage := "isolated"
			for _, name := range []string{profilePath(in.mc), clientPath(in.mc), "launcher_profiles.json"} {
				if err := writeBytes(root, name, []byte("original")); err != nil {
					t.Fatal(err)
				}
			}
			if err := in.stage(t.Context(), root, stage); err != nil {
				t.Fatal(err)
			}
			if got, err := root.ReadFile("launcher_profiles.json"); err != nil || string(got) != "original" {
				t.Fatal(err)
			}
			if err := in.publish(t.Context(), root, stage); err == nil {
				t.Fatal("empty installer output accepted")
			}
			for name := range in.outputs {
				if err := writeBytes(root, stage+"/"+name, []byte(archive)); err != nil {
					t.Fatal(err)
				}
			}
			for name := range in.outputs {
				if err := writeBytes(root, stage+"/"+name, []byte("invalid")); err != nil {
					t.Fatal(err)
				}
				if err := in.publish(t.Context(), root, stage); err == nil {
					t.Fatal("invalid installer output accepted")
				}
				if err := writeBytes(root, stage+"/"+name, []byte(archive)); err != nil {
					t.Fatal(err)
				}
				if err := in.publish(t.Context(), root, stage); err != nil {
					t.Fatal(err)
				}
				if ok, err := in.ready(t.Context(), root); !ok || err != nil {
					t.Fatal(ok, err)
				}
				if err := os.WriteFile(filepath.Join(root.Name(), name), []byte("corrupt"), 0600); err != nil {
					t.Fatal(err)
				}
				if ok, err := in.ready(t.Context(), root); ok || err != nil {
					t.Fatal(ok, err)
				}
			}
		})
	}
}
