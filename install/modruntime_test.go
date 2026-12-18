package install

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFabricRuntimePredicates(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "mods"), 0700)
	f, e := os.Create(filepath.Join(dir, "mods", "example.jar"))
	if e != nil {
		t.Fatal(e)
	}
	w := zip.NewWriter(f)
	r, _ := w.Create("fabric.mod.json")
	r.Write([]byte(`{"depends":{"java":">=25","fabricloader":">=0.19.5 <0.22"}}`))
	w.Close()
	f.Close()
	g := Game{Directory: dir, Instance: Instance{Version: "0.19.5"}, Profile: Profile{JavaVersion: JavaVersion{MajorVersion: 21}}}
	if e := checkFabricRuntime(t.Context(), g); e == nil || !strings.Contains(e.Error(), "java") {
		t.Fatal(e)
	}
	g.Profile.JavaVersion.MajorVersion = 25
	if e := checkFabricRuntime(t.Context(), g); e != nil {
		t.Fatal(e)
	}
	g.Instance.Version = "0.22.0"
	if e := checkFabricRuntime(t.Context(), g); e == nil || !strings.Contains(e.Error(), "fabricloader") {
		t.Fatal(e)
	}
}
