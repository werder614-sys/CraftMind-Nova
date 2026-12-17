package install

import (
	"archive/zip"
	"bytes"
	"craftmind.local/nova/internal/collection"
	"craftmind.local/nova/internal/content"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestProjectAndIndependentWishlists(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"Первый", "Second"} {
		if e := CreateProject(dir, name); e != nil {
			t.Fatal(e)
		}
	}
	if CreateProject(dir, "Первый") == nil || CreateProject(dir, "../invalid") == nil {
		t.Fatal("overwriting project")
	}
	i := content.Item{Title: "Sample", Kind: "mod", Source: "modrinth", ID: "123"}
	for range 2 {
		if list, e := Wishlist(dir, "Первый", &i, false); e != nil || len(list) != 1 {
			t.Fatal(list, e)
		}
	}
	if list, e := Wishlist(dir, "Second", nil, false); e != nil || len(list) != 0 {
		t.Fatal(list, e)
	}
	if _, e := os.Stat(filepath.Join(dir, "instances", "Первый", "mods")); !os.IsNotExist(e) {
		t.Fatal("created mods directory")
	}
	i.Source = "curseforge"
	if list, e := Wishlist(dir, "Первый", &i, false); e != nil || len(list) != 2 {
		t.Fatal(list, e)
	}
	if list, e := Wishlist(dir, "Первый", &i, true); e != nil || len(list) != 1 || list[0].Source != "modrinth" {
		t.Fatal(list, e)
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	r, e := openRecord(root, "instances/Первый", Request{Name: "Первый", Root: dir, MC: "1.21.1", Loader: "vanilla"})
	if e != nil || r.save(root, "installing") != nil {
		t.Fatal("draft promotion", e)
	}
	if list, e := Wishlist(dir, "Первый", nil, false); e != nil || len(list) != 1 {
		t.Fatal("lost wishlist")
	}
}
func TestArchiveBoundaries(t *testing.T) {
	for _, name := range []string{"config/a.toml", "../evil", "saves/world/level.dat", "instance.json", "mods/evil.exe", "config/../../evil", "C:/file", "config/CON"} {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		index, _ := w.Create("modrinth.index.json")
		index.Write([]byte(`{"formatVersion":1,"game":"minecraft","dependencies":{"minecraft":"1.21.1","fabric-loader":"0.16.7"}}`))
		file, _ := w.Create("overrides/" + name)
		file.Write([]byte("option=true"))
		w.Close()
		idx, extra, e := packFiles(b.Bytes())
		if name != "config/a.toml" {
			if e == nil {
				t.Fatal(name)
			}
			continue
		}
		if e != nil || extra[name] == nil {
			t.Fatal("config", e)
		}
		cfg, e := idx.settings(PackRequest{Root: t.TempDir(), Name: "FPS"})
		if e != nil || cfg.MC != "1.21.1" || cfg.Version != "0.16.7" || cfg.Loader != "fabric" {
			t.Fatal(cfg, e)
		}
	}
}

func TestLocalSelection(t *testing.T) {
	dir := t.TempDir()
	if err := CreateProject(dir, "A"); err != nil {
		t.Fatal(err)
	}
	i := content.Item{ID: "abc", Source: "modrinth", Kind: "mod", Title: "Original"}
	if _, err := Wishlist(dir, "A", &i, false); err != nil {
		t.Fatal(err)
	}
	i.Title = "Changed"
	for _, role := range []string{"library", "core", "integration", "addon", "optional", ""} {
		i.Role = role
		i.Choice = &content.Decision{Pin: "v1", Parents: []string{"xyz"}}
		if _, err := EditWish(dir, "A", i); err != nil {
			t.Fatal(err)
		}
		l, err := Wishlist(dir, "A", nil, false)
		if err != nil || len(l) != 1 || l[0].Role != role || l[0].Choice.Pin != "v1" || l[0].Title != "Original" {
			t.Fatal(l, err)
		}
	}
	i.Role = "unknown"
	if _, err := EditWish(dir, "A", i); err == nil {
		t.Fatal("invalid category")
	}
	if files, _ := os.ReadDir(filepath.Join(dir, "instances", "A")); len(files) != 2 {
		t.Fatal(files)
	}
}

func TestBuilderTarget(t *testing.T) {
	dir := t.TempDir()
	if err := CreateProject(dir, "A"); err != nil {
		t.Fatal(err)
	}
	target := collection.Target{MC: "1.21.1", Loader: "fabric", Version: "0.16.10"}
	if _, err := ProjectTarget(dir, "A", &target); err != nil {
		t.Fatal(err)
	}
	if got, err := ProjectTarget(dir, "A", nil); err != nil || got != target {
		t.Fatal(got, err)
	}
	target.Version = "../bad"
	if _, err := ProjectTarget(dir, "A", &target); err == nil {
		t.Fatal("invalid version")
	}
}

func TestCollectionGuards(t *testing.T) {
	dir := t.TempDir()
	if e := CreateProject(dir, "source"); e != nil {
		t.Fatal(e)
	}
	target := collection.Target{MC: "1.21.1", Loader: "fabric", Version: "0.16.10"}
	if _, e := ProjectTarget(dir, "source", &target); e != nil {
		t.Fatal(e)
	}
	item := content.Item{Title: "Sample", Kind: "mod", ID: "abc", Source: "modrinth", Role: "core"}
	items, err := Wishlist(dir, "source", &item, false)
	if err != nil {
		t.Fatal(err)
	}
	p := CollectionPlan{Project: "source", Items: items, Report: collection.Report{Target: target, Files: 1}}
	if e := p.current(dir); e != nil {
		t.Fatal(e)
	}
	r := Request{Root: dir, Name: "source", MC: target.MC, Loader: target.Loader, Version: target.Version}
	if InstallCollection(t.Context(), r, p, nil) == nil {
		t.Fatal("overwrote source")
	}
	item.Role = "optional"
	if _, err := EditWish(dir, "source", item); err != nil {
		t.Fatal(err)
	}
	if p.current(dir) == nil {
		t.Fatal("accepted stale plan")
	}
}

func TestStageNetworkFailure(t *testing.T) {
	dir := t.TempDir()
	if e := CreateProject(dir, "source"); e != nil {
		t.Fatal(e)
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	old := Client
	defer func() { Client = old }()
	Client = &http.Client{Transport: collectionFailure{}}
	r := Request{Root: dir, Name: "game", MC: "1.21.1", Loader: "fabric", Version: "0.16.10"}
	if err := publishClient(t.Context(), root, r, ".collection-test", nil, Instance{}, nil, func() error { t.Fatal("published partial result"); return nil }); err == nil {
		t.Fatal("network error ignored")
	}
	if files, _ := Instances(dir); len(files) != 1 || files[0].Name != "source" || files[0].Status != "project" {
		t.Fatal(files)
	}
	if _, err := root.Stat(".collection-test"); !os.IsNotExist(err) {
		t.Fatal("stage retained")
	}
}

type collectionFailure struct{}

func (collectionFailure) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("network offline")
}
