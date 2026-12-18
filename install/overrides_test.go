package install

import (
	"archive/zip"
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestClientOverrides(t *testing.T) {
	for _, unsafe := range []string{"", "../file", "/tmp/x", "Z:/a", "config/AUX.ini", "config/COM¹.txt", "config/COM1 .txt", "config/ads:d", "config/a.", "config/link", "config/..\\foo"} {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		for p, s := range map[string]string{
			"modrinth.index.json": `{"formatVersion":1,"game":"minecraft","files":[{"path":"icon.png","fileSize":3,"hashes":{"sha512":"` + strings.Repeat("a", 128) + `"}},{"path":"server.jar","env":{"client":"unsupported"}}]}`,
			"overrides/icon.png":  "default", "client-overrides/icon.png": "client", "server-overrides/icon.png": "server", "overrides/defaultconfigs/common.toml": "a", "overrides/kubejs/client_scripts/test.js": "b", "overrides/options.txt": "c"} {
			f, _ := w.Create(p)
			f.Write([]byte(s))
		}
		if unsafe != "" {
			h := &zip.FileHeader{Name: "overrides/" + unsafe}
			if unsafe == "config/link" {
				h.SetMode(os.ModeSymlink | 0777)
			}
			w.CreateHeader(h)
		}
		w.Close()
		idx, extra, e := packFiles(buf.Bytes())
		if unsafe != "" {
			if e == nil {
				t.Fatal(unsafe)
			}
			continue
		}
		if e != nil || len(extra) != 4 || extra["icon.png"].Name != "client-overrides/icon.png" {
			t.Fatal(e, extra)
		}
		if files, e := idx.payloads("stage", extra); e != nil || len(files) != 0 {
			t.Fatal(e, files)
		}
	}
	if _, _, e := packFiles([]byte("broken")); e == nil {
		t.Fatal("corrupt archive")
	}
}
