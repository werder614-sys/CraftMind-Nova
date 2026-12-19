package collection

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"craftmind.local/nova/internal/content"
)

type interruptedCatalog struct {
	catalog
	down  map[string]bool
	calls map[string]int
}

func (c *interruptedCatalog) Project(ctx context.Context, id, mc string) (content.Project, error) {
	c.calls[id]++
	if c.down[id] {
		return content.Project{}, context.DeadlineExceeded
	}
	return c.catalog.Project(ctx, id, mc)
}

func TestIdenticalWishlistRecovery(t *testing.T) {
	const game = "1.19.2"
	core := []string{"Create", "AE2", "Mekanism", "Polymorph", "Other"}
	c := &interruptedCatalog{catalog: catalog{}, calls: map[string]int{}}
	items := []content.Item{}
	for i := range 30 {
		id, role := fmt.Sprint("extra", i), "optional"
		mc := game
		var edges []content.Edge
		if i < len(core) {
			id, role = core[i], "core"
			if id == "Other" {
				mc = "1.20.1"
			}
		} else if i == 5 {
			role = "addon"
			edges = []content.Edge{edge("Create", "required", "")}
		} else if i == 6 {
			role = "integration"
			edges = []content.Edge{edge("extra5", "required", ""), edge("Mekanism", "required", "")}
		}
		items = append(items, mod(id, role))
		c.catalog[id] = []content.Version{release(id, mc, "forge", edges...)}
	}
	loaderCalls := 0
	load := func(context.Context, string, string) ([]string, error) { loaderCalls++; return []string{"43.5.2"}, nil }
	run := func(s *Session) Selection {
		r, e := s.Discover(t.Context(), c, items, []string{game}, load, nil)
		if e != nil || len(r.Matches) != 1 {
			t.Fatal(e, r)
		}
		return r
	}
	baseline := run(new(Session))
	if baseline.Matches[0].Supported["core"] != 4 || !baseline.NoCommonCore {
		t.Fatal(baseline)
	}
	c.calls = map[string]int{}
	c.down = map[string]bool{"Create": true, "AE2": true}
	var s Session
	partial := run(&s)
	m := partial.Matches[0]
	if !partial.Partial || partial.NoCommonCore || m.Supported["core"] != 2 || m.Pending["core"] != 2 || m.Pending["addon"] != 1 || m.Pending["integration"] != 1 || m.Excluded != 1 {
		t.Fatal(partial)
	}
	for _, idx := range []int{5, 6} {
		n := m.Report.Nodes[idx]
		if !has(n, "pending") || has(n, "dependency") || has(n, "parent") {
			t.Fatal(n.Issues)
		}
	}
	c.down = nil
	recovered := run(&s)
	if !reflect.DeepEqual(recovered, baseline) || loaderCalls != 2 {
		t.Fatal(recovered, baseline, loaderCalls)
	}
	for _, it := range items {
		want := 1
		if it.ID == "Create" || it.ID == "AE2" {
			want++
		}
		if c.calls[it.ID] != want {
			t.Fatal(it.ID, c.calls)
		}
	}
}

func TestOnlyIncompleteGraphRecomputed(t *testing.T) {
	c := &interruptedCatalog{catalog: catalog{"main": {release("main", "1", "forge", edge("dep", "required", "")), release("main", "2", "fabric")}, "dep": {release("dep", "1", "forge")}}, down: map[string]bool{"dep": true}, calls: map[string]int{}}
	var session Session
	run := func(it content.Item) Selection {
		r, e := session.Discover(t.Context(), c, []content.Item{it}, []string{"1", "2"}, func(context.Context, string, string) ([]string, error) { return []string{"1"}, nil }, nil)
		if e != nil || r.Checked != 2 {
			t.Fatal(e, r)
		}
		return r
	}
	if r := run(mod("main", "core")); !r.Partial || r.NoCommonCore {
		t.Fatal(r)
	}
	c.down = nil
	if r := run(mod("main", "core")); r.Partial || r.Reused != 1 || r.Matches[1].Count != 1 {
		t.Fatal(r)
	}
	if r := run(mod("main", "optional")); r.Reused != 0 || c.calls["main"] != 2 {
		t.Fatal("stale decisions")
	}
}
