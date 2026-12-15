package launch

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func nativeArchive(t *testing.T, files map[string]os.FileMode) *zip.Reader {
	t.Helper()
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for name, mode := range files {
		h := &zip.FileHeader{Name: name}
		h.SetMode(mode)
		w, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("binary")); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return archive
}

func TestNativeExtraction(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	n := nativeSet{dir: root, seen: map[string]bool{}, remaining: 128}
	z := nativeArchive(t, map[string]os.FileMode{"win/x64/lwjgl.dll": 0700, "META-INF/data.dll": 0600, "ignore/test.dll": 0600, "abc.txt": 0600})
	if err := n.extract(t.Context(), z, []string{"ignore/"}); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 || files[0].Name() != "lwjgl.dll" {
		t.Fatal(files, err)
	}
	for name, mode := range map[string]os.FileMode{"../outside.dll": 0700, "/tmp/absolute.so": 0700, `x\..\bad.dll`: 0700, "C:/file.dll": 0700, "link.dll": os.ModeSymlink, "LWJGL.dll": 0700} {
		if err := n.extract(t.Context(), nativeArchive(t, map[string]os.FileMode{name: mode}), nil); err == nil {
			t.Fatal(name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "..", "outside.dll")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	n.remaining = 1
	if err := n.extract(t.Context(), nativeArchive(t, map[string]os.FileMode{"big.dll": 0700}), nil); err == nil {
		t.Fatal("size budget ignored")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := n.extract(ctx, z, nil); err != context.Canceled {
		t.Fatal(err)
	}
}
