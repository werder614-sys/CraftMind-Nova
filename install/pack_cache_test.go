package install

import (
	"archive/zip"
	"bytes"
	"craftmind.local/nova/internal/content"
	"crypto/sha512"
	"fmt"
	"os"
	"testing"
)

func TestVerifiedPackRecovery(t *testing.T) {
	mockProviders(t)
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var buf bytes.Buffer
	zipw := zip.NewWriter(&buf)
	w, _ := zipw.Create("modrinth.index.json")
	hash := fmt.Sprintf("%x", sha512.Sum512([]byte("mod")))
	fmt.Fprintf(w, `{"formatVersion":1,"game":"minecraft","dependencies":{"minecraft":"1.21.1","fabric-loader":"0.16.10"},"files":[{"path":"mods/example.jar","fileSize":3,"hashes":{"sha512":"%s"},"downloads":["https://cdn.modrinth.com/fixture"]}]}`, hash)
	for p, value := range map[string]string{"overrides/icon.png": "base", "client-overrides/icon.png": "client", "server-overrides/icon.png": "server"} {
		entry, _ := zipw.Create(p)
		entry.Write([]byte(value))
	}
	if err := zipw.Close(); err != nil {
		t.Fatal(err)
	}
	pack := content.Archive{URL: "https://cdn.modrinth.com/test.mrpack", Size: int64(buf.Len()), SHA512: fmt.Sprintf("%x", sha512.Sum512(buf.Bytes()))}
	req := PackRequest{Root: root.Name(), Name: "First", Item: content.Item{Kind: "modpack", Source: "modrinth", Title: "Test", ID: "test"}}
	cache := "cache/collection/" + hash + ".jar"
	if e := writeBytes(root, "cache/modpacks/"+pack.SHA512+".mrpack", buf.Bytes()); e != nil {
		t.Fatal(e)
	}
	if e := writeBytes(root, cache, []byte("bad")); e != nil {
		t.Fatal(e)
	}
	run := func() error { return unpack(t.Context(), root, req, pack, func(Progress) {}) }
	if run() == nil {
		t.Fatal("corrupt payload accepted with unavailable network")
	}
	if _, err := root.Stat("instances/First"); !os.IsNotExist(err) {
		t.Fatal("false publication", err)
	}
	if e := writeBytes(root, cache, []byte("mod")); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"First", "Second"} {
		req.Name = name
		if err := run(); err != nil {
			t.Fatal(err)
		}
		if icon, e := root.ReadFile("instances/" + name + "/icon.png"); e != nil || string(icon) != "client" {
			t.Fatal(e, string(icon))
		}
		if mod, e := root.ReadFile("instances/" + name + "/mods/example.jar"); e != nil || string(mod) != "mod" {
			t.Fatal(e, string(mod))
		}
		if e := writeBytes(root, "instances/"+name+"/mods/example.jar", []byte("local")); e != nil {
			t.Fatal(e)
		}
	}
}
