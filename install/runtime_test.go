package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func runtimeFile(name, body string) File {
	return File{URL: origin + "v1/objects/" + digest(body) + "/" + name, SHA1: digest(body), Size: int64(len(body))}
}

func TestRuntimeCacheAndRepair(t *testing.T) {
	for _, osName := range []string{"windows", "linux"} {
		t.Run(osName, func(t *testing.T) {
			host := Platform{OS: osName, Arch: "amd64"}
			platform, exe, err := runtimePlatform(host)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			req := JavaVersion{MajorVersion: 21, Component: "java-runtime-delta"}
			entry := runtimeEntry{Type: "file", Executable: true}
			entry.Downloads.Raw = runtimeFile("java", "contents")
			m := runtimeManifest{Files: map[string]runtimeEntry{"bin": {Type: "directory"}, exe: entry, "doc/copy": {Type: "link", Target: "../" + exe}}}
			data, _ := json.Marshal(m)
			ref := File{URL: "https://piston-meta.mojang.com/v1/packages/" + digest(string(data)) + "/manifest.json", SHA1: digest(string(data)), Size: int64(len(data))}
			manifest, _ := json.Marshal(ref)
			catalog := fmt.Sprintf(`{"%s":{"java-runtime-delta":[{"manifest":%s}]}}`, platform, manifest)
			var count atomic.Int32
			mockHTTP(t, func(r *http.Request) (*http.Response, error) {
				count.Add(1)
				switch r.URL.String() {
				case runtimeCatalog:
					return response(catalog), nil
				case ref.URL:
					return response(string(data)), nil
				case entry.Downloads.Raw.URL:
					return response("contents"), nil
				}
				return nil, errors.New("unexpected download")
			})
			for i, want := range []int32{3, 3, 4} {
				file, err := provisionJava(t.Context(), dir, req, host, nil)
				if err != nil || count.Load() != want {
					t.Fatal(err, count.Load())
				}
				for _, p := range []string{file, filepath.Join(filepath.Dir(filepath.Dir(file)), "doc", "copy")} {
					b, err := os.ReadFile(p)
					if err != nil || string(b) != "contents" {
						t.Fatal(p, err)
					}
				}
				if i == 1 {
					if err := os.WriteFile(file, []byte("changed!"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

func TestRuntimeRejectsUntrustedContent(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, _, err := runtimePlatform(Platform{OS: "linux", Arch: "386"}); err == nil {
		t.Fatal("unsupported arch")
	}
	f := runtimeEntry{Type: "file", Executable: true}
	f.Downloads.Raw = runtimeFile("java", "data")
	bad := f
	bad.Downloads.Raw.URL = strings.Replace(bad.Downloads.Raw.URL, "piston-data.mojang.com", "cdn.modrinth.com", 1)
	for name, entry := range map[string]runtimeEntry{
		"../escape": f, "bad": bad, "link": {Type: "link", Target: "../../other"}, "other": {Type: "unknown"},
	} {
		m := runtimeManifest{Files: map[string]runtimeEntry{"bin/java": f, name: entry}}
		p := plan{root: root, dest: map[string]transfer{}}
		if err := m.plan(&p, "runtime", "bin/java"); err == nil {
			t.Fatal(name)
		}
	}
	mockHTTP(t, func(*http.Request) (*http.Response, error) { return nil, errors.New("network offline") })
	_, err = provisionJava(t.Context(), dir, JavaVersion{Component: "java-runtime-delta", MajorVersion: 21}, Platform{OS: "windows", Arch: "amd64"}, nil)
	if err == nil || !strings.Contains(err.Error(), "network offline") {
		t.Fatal(err)
	}
}
