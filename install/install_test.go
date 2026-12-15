package install

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDownload(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("abc")) }))
	defer s.Close()
	d := t.TempDir()
	if e := Download(context.Background(), d, "a/b", s.URL, "a9993e364706816aba3e25717850c26c9cd0d89d", 3); e != nil {
		t.Fatal(e)
	}
	if e := Download(context.Background(), d, "bad", s.URL, "bad", 3); e == nil {
		t.Fatal("bad hash accepted")
	}
	if _, e := os.Stat(filepath.Join(d, "bad")); !os.IsNotExist(e) {
		t.Fatal("bad file saved")
	}
	if e := Download(context.Background(), d, "../escape", s.URL, "", 0); e == nil {
		t.Fatal("unsafe path accepted")
	}
}
func TestMaven(t *testing.T) {
	p, e := maven("net.fabricmc:fabric-loader:0.16.0")
	if e != nil || p != "net/fabricmc/fabric-loader/0.16.0/fabric-loader-0.16.0.jar" {
		t.Fatal(p, e)
	}
}
