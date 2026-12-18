package install

import (
	"craftmind.local/nova/internal/collection"
	"craftmind.local/nova/internal/content"
	"crypto/sha512"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestIncrementalRebuild(t *testing.T) {
	r := novaRequest(t.TempDir())
	r.Mods = false
	root, err := os.OpenRoot(r.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	base := "instances/" + r.Name
	put := func(path, s string) {
		t.Helper()
		if err := writeBytes(root, path, []byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	check := func(file, want string) {
		t.Helper()
		b, err := root.ReadFile(base + "/" + file)
		if err != nil || string(b) != want {
			t.Fatal(file, err, string(b))
		}
	}
	put(base+"/instance.json", `{"Name":"Nova Test","Status":"installed","MC":"1.21.1","Loader":"fabric","Version":"0.16.10","Custom":17}`)
	if Rename(r.Root, r.Name, "../bad") == nil || Rename(r.Root, r.Name, "Орион") != nil {
		t.Fatal("rename")
	}
	for _, p := range []string{"saves/world/level.dat", "config/a", "screenshots/b", "resourcepacks/c", "shaderpacks/d", "options.txt"} {
		put(base+"/"+p, p)
	}
	bookmark := content.Item{ID: "unrelated", Kind: "mod", Source: "modrinth", Title: "Original"}
	if _, err = Wishlist(r.Root, r.Name, &bookmark, false); err != nil {
		t.Fatal(err)
	}
	plan := func(id string) CollectionPlan {
		n := &collection.Node{ID: id, Original: id, Title: id, Role: "core", Selected: collection.Option{ID: id}, File: content.File{Filename: id + ".jar", URL: "https://cdn.modrinth.com/data/" + id + "/versions/v/" + id + ".jar", Size: int64(len(id))}}
		n.File.Hashes.SHA512 = fmt.Sprintf("%x", sha512.Sum512([]byte(id)))
		return CollectionPlan{Project: r.Name, Report: collection.Report{Target: collection.Target{MC: r.MC, Loader: r.Loader, Version: r.Version}, Files: 1, Nodes: []*collection.Node{n}}}
	}
	old := plan("first")
	b, _ := json.Marshal(old)
	put(base+"/collection.json", string(b))
	put(base+"/mods/first.jar", "first")
	inv, err := Inspect(t.Context(), r.Root, r.Name, nil)
	if err != nil || len(inv.Items) != 1 || inv.Items[0].Role != "core" {
		t.Fatal(inv, err)
	}
	next := plan("next")
	c := inv.Preview(next.Report)
	if len(c.Add) != 1 || len(c.Remove) != 1 {
		t.Fatal(c)
	}
	inv.index["first"] = installedMod{File: "first.jar", External: true}
	if inv.Apply(t.Context(), r, next, false, false, nil) == nil {
		t.Fatal("external deletion without consent")
	}
	put("cache/collection/"+next.Report.Nodes[0].File.Hashes.SHA512+".jar", "next")
	put(base+"/mods/extra.jar", "manual")
	if inv.Apply(t.Context(), r, next, false, true, nil) == nil {
		t.Fatal("stale inventory")
	}
	check("mods/extra.jar", "manual")
	inv.hashes["extra.jar"] = fmt.Sprintf("%x", sha512.Sum512([]byte("manual")))
	clone := r
	clone.Name = "Copy"
	if e := inv.Apply(t.Context(), clone, next, false, true, nil); e != nil {
		t.Fatal(e)
	}
	check("mods/first.jar", "first")
	if _, e := Installed(r.Root, clone.Name); e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{"saves/world/level.dat", "config/a", "screenshots/b", "mods/next.jar", "mods/extra.jar"} {
		if _, e := root.Stat("instances/Copy/" + p); e != nil {
			t.Fatal(e)
		}
	}
	if inv.Apply(t.Context(), clone, next, false, true, nil) == nil {
		t.Fatal("copy overwritten")
	}
	if err = inv.Apply(t.Context(), r, next, false, true, nil); err != nil {
		t.Fatal(err)
	}
	check("mods/extra.jar", "manual")
	check("mods/next.jar", "next")
	if paths, _ := filepath.Glob(filepath.Join(r.Root, "backups", r.Name, "*", "mods", "first.jar")); len(paths) != 1 {
		t.Fatal(paths)
	}
	if _, err = root.Stat(base + "/mods/first.jar"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, p := range []string{"saves/world/level.dat", "config/a", "screenshots/b", "resourcepacks/c", "shaderpacks/d", "options.txt"} {
		check(p, p)
	}
	if inst, e := Installed(r.Root, r.Name); e != nil || inst.DisplayName != "Орион" || inst.Name != r.Name {
		t.Fatal(inst, e)
	}
	if w, e := Wishlist(r.Root, r.Name, nil, false); e != nil || len(w) != 1 || w[0].ID != "unrelated" {
		t.Fatal(w, e)
	}
	// Simulate failure after originals have been backed up and a new file published.
	put("stage/mods/next.jar", "changed")
	if e := commitChanges(t.Context(), root, base, "stage", "backup", []string{"mods/next.jar", "instance.json"}, []string{"mods/next.jar", "missing"}); e == nil {
		t.Fatal("expected failure")
	}
	check("mods/next.jar", "next")
	if _, e := Installed(r.Root, r.Name); e != nil {
		t.Fatal(e)
	}
}
