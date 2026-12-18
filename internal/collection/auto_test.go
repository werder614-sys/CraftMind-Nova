package collection

import (
	"context"
	"craftmind.local/nova/internal/content"
	"errors"
	"fmt"

	"testing"
)

func release(id, game, loader string, edges ...content.Edge) content.Version {
	x := v(id, id+game+loader, edges...)
	x.Games = []string{game}
	x.Loaders = []string{loader}
	return x
}
func pick(t *testing.T, c catalog, items ...content.Item) Selection {
	t.Helper()
	r, e := Discover(t.Context(), c, items, []string{"2", "1"}, func(context.Context, string, string) ([]string, error) { return []string{"stable"}, nil }, nil)
	if e != nil || len(r.Matches) == 0 {
		t.Fatal(r, e)
	}
	return r
}
func TestAutomatic(t *testing.T) {
	a, b := mod("a", "core"), mod("b", "core")
	c := catalog{"a": {release("a", "2", "forge"), release("a", "1", "fabric")}, "b": {release("b", "1", "fabric")}}
	items := []content.Item{a, b}
	if m := pick(t, c, items...).Matches[0]; m.Count != 2 || m.Report.Target.MC != "1" {
		t.Fatal(m)
	}
	for i := range 32 {
		id := fmt.Sprintf("extra%d", i)
		c[id] = []content.Version{release(id, "2", "forge")}
		items = append(items, mod(id, ""))
	}
	r := pick(t, c, items...)
	if len(r.Matches) != 2 || r.Matches[0].Supported["core"] != 2 || r.Matches[1].Count != 33 || r.NoCommonCore {
		t.Fatal(r)
	}
	c["a"] = c["a"][:1]
	if !pick(t, c, a, b).NoCommonCore {
		t.Fatal("missing core")
	}
}
func TestSecondaryConflictKeepsCoreOption(t *testing.T) {
	c := catalog{"main": {release("main", "1", "fabric", edge("extra", "incompatible", ""))}, "extra": {release("extra", "1", "fabric")}}
	r := pick(t, c, mod("main", "core"), mod("extra", "optional"))
	m := r.Matches[0]
	if r.NoCommonCore || m.CoreCoverage != 1 || m.Report.Blocks == 0 || len(m.Report.Nodes) != 2 {
		t.Fatal(r)
	}
}

func TestAutomaticGraph(t *testing.T) {
	req := func(id, pin string) content.Edge { return edge(id, "required", pin) }
	f := func(id string, edges ...content.Edge) content.Version { return release(id, "1", "fabric", edges...) }
	a, b := mod("a", "core"), mod("b", "addon")
	c := catalog{"a": {f("a")}, "b": {f("b", req("a", "wrong"))}}
	if pick(t, c, a, b).Matches[0].Supported["addon"] != 0 {
		t.Fatal("bad addon")
	}
	c["a"] = []content.Version{f("a", req("lib", ""))}
	if !pick(t, c, a).NoCommonCore {
		t.Fatal("missing dependency")
	}
	c["lib"] = []content.Version{f("lib", req("a", ""))}
	m := pick(t, c, a).Matches[0]
	if m.Count != 1 || m.Report.Warnings == 0 || m.Report.Files != 2 {
		t.Fatal("cycle")
	}
	c["b"] = []content.Version{f("b", req("lib", "2"), req("a", ""))}
	c["a"] = []content.Version{f("a", req("lib", "1"))}
	if pick(t, c, a, b).Matches[0].Report.Blocks == 0 {
		t.Fatal("pins")
	}
	c["a"] = []content.Version{f("a", req("gone", "")), f("a")}
	c["a"][1].ID = "older"
	if m := pick(t, c, a).Matches[0]; m.Report.Nodes[0].Selected.ID != "older" || m.Report.Blocks != 0 {
		t.Fatal(m)
	}
	c["a"][1].Files = nil
	if m := pick(t, c, a, mod("broken", "optional")); !m.Partial || m.Matches[0].Count != 0 {
		t.Fatal(m)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Discover(ctx, c, []content.Item{a}, nil, nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
