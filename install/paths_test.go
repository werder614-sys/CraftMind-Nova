package install

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func TestClientDestinationPolicy(t *testing.T) {
	for _, name := range []string{"default-server.properties", "local/mod/file.xyz", "mods/notes.unknown", "icon.png", "custom/无扩展名"} {
		if !allowedPackPath(name) {
			t.Error(name)
		}
	}
	for _, name := range []string{"../escape", "/absolute", `\\server\share`, "//server/file", "C:relative", "D:/root", "config/a:b", "mods/CON.txt", "instance.JSON", "Collection.json/other", "wishlist.json", ".nova-state", "mods/start.exe", "saves/world/data"} {
		if allowedPackPath(name) {
			t.Error(name)
		}
	}
	for _, other := range []string{"local/X.ext", "local/x.ext", "local/X.ext/child", "Local/other", "local"} {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		f, _ := w.Create("modrinth.index.json")
		_, _ = f.Write([]byte(`{"formatVersion":1,"game":"minecraft","files":[{"path":"` + other + `","hashes":{"sha512":"` + strings.Repeat("a", 128) + `"},"fileSize":9,"downloads":["https://cdn.modrinth.com/test"]},{"path":"server-only","env":{"client":"unsupported"}}]}`))
		for _, p := range []string{"server-overrides/private", "client-overrides/local/X.ext", "overrides/local/X.ext", "overrides/default-server.properties"} {
			_, _ = w.Create(p)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		idx, extra, err := packFiles(buf.Bytes())
		if err != nil || len(extra) != 2 || extra["local/X.ext"].Name != "client-overrides/local/X.ext" {
			t.Fatal(extra, err)
		}
		files, err := idx.payloads("stage", extra)
		if (err == nil) != (other == "local/X.ext") || len(files) != 0 {
			t.Fatal(other, err, files)
		}
		delete(extra, "local/X.ext")
		if other == "local/X.ext" {
			files, err = idx.payloads("stage", extra)
			if err != nil || len(files) != 1 || files[0].path != "stage/local/X.ext" {
				t.Fatal(files, err)
			}
		}
	}
}
