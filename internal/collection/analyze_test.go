package collection

import (
	"context"
	"craftmind.local/nova/internal/content"
	"errors"
	"strings"
	"testing"
)

type catalog map[string][]content.Version

func (c catalog) Available(ctx context.Context, f content.File) error {
	if f.Filename == "gone.jar" {
		return content.ErrMissing
	}
	return ctx.Err()
}

func TestUnavailableArtifact(t *testing.T) {
	r := run(t, catalog{"gone": {v("gone", "1")}}, mod("gone", "core"))
	if r.Blocks != 1 || !has(r.Nodes[0], "missing") {
		t.Fatal(r)
	}
}

func (c catalog) Project(ctx context.Context, id, mc string) (content.Project, error) {
	if id == "broken" {
		return content.Project{}, errors.New("network")
	}
	vs, ok := c[id]
	if !ok {
		return content.Project{}, content.ErrMissing
	}
	return content.Project{ID: id, Title: id, Versions: vs, Client: "required"}, nil
}
func (c catalog) VersionProject(ctx context.Context, id string) (string, error) { return "lib", nil }
func mod(id, role string) content.Item {
	return content.Item{ID: id, Title: id, Source: "modrinth", Kind: "mod", Role: role}
}
func edge(id, kind, pin string) content.Edge { return content.Edge{ID: id, Kind: kind, Pin: pin} }
func v(id, pin string, edges ...content.Edge) content.Version {
	f := content.File{URL: "https://cdn.modrinth.com/data/" + id + "/versions/" + pin + "/file.jar", Filename: id + ".jar", Size: 25}
	f.Hashes.SHA512 = strings.Repeat("a", 128)
	return content.Version{ID: pin, Number: pin, Project: id, Loaders: []string{"fabric"}, Files: []content.File{f}, Type: "release", Dependencies: edges}
}
func run(t *testing.T, c catalog, items ...content.Item) Report {
	t.Helper()
	r, e := Analyze(t.Context(), c, Target{"1.21.1", "fabric", "0.16.10"}, items)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func has(n *Node, code string) bool {
	for _, i := range n.Issues {
		if i.Code == code {
			return true
		}
	}
	return false
}
func TestReachabilityPinCycleAndRebuild(t *testing.T) {
	c := catalog{"main": {v("main", "v", edge("", "required", "old"), edge("opt", "optional", ""))},
		"lib":   {v("lib", "new"), v("lib", "old", edge("third", "required", ""))},
		"third": {v("third", "v", edge("lib", "required", "old"))}}
	a, b := mod("main", "core"), mod("extra", "library")
	r := run(t, c, a, b)
	if r.Files != 3 || r.Blocks != 0 || !has(r.Nodes[1], "unused") || !has(r.Nodes[0], "optional") || !has(r.Nodes[3], "cycle") || r.Nodes[2].Selected.ID != "old" {
		t.Fatal(r)
	}
	a.Choice = &content.Decision{Exclude: true}
	if run(t, c, a, b).Files != 0 {
		t.Fatal("orphan dependency")
	}
}
func TestPriorityAndMissingCore(t *testing.T) {
	c := catalog{"a": {v("a", "1", edge("b", "incompatible", ""))}, "b": {v("b", "2")}}
	for _, role := range []string{"optional", "addon", "core", "integration"} {
		r := run(t, c, mod("a", "core"), mod("b", role))
		a, b := r.Nodes[0], r.Nodes[1]
		if !has(a, "conflict") || !has(b, "conflict") || r.Blocks < 2 {
			t.Fatal(r)
		}
		if role == "integration" && !has(b, "parent") {
			t.Fatal("missing integration")
		}
		if role == "core" && !strings.Contains(a.Issues[0].Suggest, "кор-модов") {
			t.Fatal(a)
		}
		if role != "core" && !strings.Contains(a.Issues[0].Suggest, "исключите b") {
			t.Fatal(a)
		}
	}
}
func TestPinsAndBrokenDependencies(t *testing.T) {
	c := catalog{"a": {v("a", "1", edge("lib", "required", "1"))}, "b": {v("b", "2", edge("lib", "required", "2"))}, "lib": {v("lib", "1"), v("lib", "2")}}
	a, b, lib := mod("a", "core"), mod("b", "core"), mod("lib", "library")
	r := run(t, c, a, b, lib)
	if r.Blocks == 0 || r.Files != 3 || !has(r.Nodes[2], "conflict") {
		t.Fatal(r)
	}
	if run(t, c, a, lib).Files != 2 {
		t.Fatal("shared dependency pruned")
	}
	lib.Choice = &content.Decision{Exclude: true}
	if run(t, c, a, lib).Blocks == 0 {
		t.Fatal("ignored exclusion")
	}
	delete(c, "lib")
	if run(t, c, a).Blocks == 0 {
		t.Fatal("no dependency")
	}
	if run(t, c, a, a).Blocks == 0 {
		t.Fatal("duplicate")
	}
}
func TestDistinctFailures(t *testing.T) {
	x := v("x", "1")
	x.Loaders = []string{"forge"}
	y := v("y", "1")
	y.Files = nil
	c := catalog{"game": {}, "x": {x}, "y": {y}}
	for id, code := range map[string]string{"missing": "missing", "broken": "error", "game": "game", "x": "loader", "y": "unknown"} {
		if !has(run(t, c, mod(id, "core")).Nodes[0], code) {
			t.Fatal(id)
		}
	}
}

func TestParentChoicesSurviveReanalysis(t *testing.T) {
	a, b, link := mod("a", "core"), mod("b", "core"), mod("link", "integration")
	link.Choice = &content.Decision{Parents: []string{"a", "b"}}
	cat := catalog{"a": {v("a", "1")}, "b": {v("b", "2")}, "link": {v("link", "3")}}
	if run(t, cat, a, b, link).Blocks != 0 {
		t.Fatal("valid integration")
	}
	b.Choice = &content.Decision{Exclude: true}
	if r := run(t, cat, a, b, link); r.Blocks == 0 || !has(r.Nodes[2], "parent") {
		t.Fatal("missing parent accepted")
	}
}

func TestExplicitPinAndOptionalRemoval(t *testing.T) {
	a, b := mod("a", "core"), mod("b", "optional")
	cat := catalog{"a": {v("a", "1", edge("b", "incompatible", "bad"))}, "b": {v("b", "bad", edge("lib", "required", "")), v("b", "good")}, "lib": {v("lib", "1")}}
	if r := run(t, cat, a, b); r.Blocks == 0 || r.Files != 3 {
		t.Fatal(r)
	}
	b.Choice = &content.Decision{Pin: "good"}
	if r := run(t, cat, a, b); r.Blocks != 0 || r.Files != 2 {
		t.Fatal(r)
	}
	b.Choice = &content.Decision{Defer: true}
	if r := run(t, cat, a, b); !has(r.Nodes[1], "deferred") {
		t.Fatal(r)
	}
	b.Choice = &content.Decision{Exclude: true}
	if r := run(t, cat, a, b); r.Files != 1 || r.Blocks != 0 {
		t.Fatal(r)
	}
}

func TestOscillationIsBounded(t *testing.T) {
	a := mod("a", "core")
	cat := catalog{"a": {v("a", "1", edge("a", "required", "2")), v("a", "2", edge("a", "required", "1"))}}
	if _, err := Analyze(t.Context(), cat, Target{"1.21.1", "fabric", "1"}, []content.Item{a}); err == nil {
		t.Fatal("oscillation accepted")
	}
}
