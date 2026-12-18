package collection

import (
	"context"
	"craftmind.local/nova/internal/content"
	"errors"
	"fmt"
	"slices"
	"testing"
)

type discovery struct {
	catalog
	hits     []content.Item
	looked   map[string]bool
	searched bool
}

func (d *discovery) Project(ctx context.Context, id, mc string) (content.Project, error) {
	d.looked[id] = true
	return d.catalog.Project(ctx, id, mc)
}
func (d *discovery) Search(ctx context.Context, q content.Query) (content.Page, error) {
	if q.MC != "" || q.Loader != "" {
		return content.Page{}, errors.New("premature filtering")
	}
	d.searched = true
	return content.Page{Items: d.hits}, nil
}

func TestIndependentPortsAndAddons(t *testing.T) {
	for _, pair := range [][2]string{{"LNytGWDc", "Xbc0uyRg"}, {"Copper", "CopperFabric"}} {
		original, port := pair[0], pair[1]
		t.Run(original, func(t *testing.T) {
			f := func(id string, edges ...content.Edge) content.Version { return release(id, "1", "fabric", edges...) }
			cat := &discovery{catalog: catalog{
				original: {release(original, "1", "forge")}, port: {f(port)},
				"extension": {f("extension", edge(original, "required", ""))},
				"rails":     {f("rails", edge(original, "required", ""))},
				"bells":     {f("bells")}, "noise": {f("noise")},
			}, looked: map[string]bool{}, hits: []content.Item{
				{ID: port, Title: original + " Fabric"},
				{ID: "extension", Title: original + " Fabric", Description: "port of " + original},
				{ID: "bells", Title: original + " Bells", Description: "supports Fabric"},
				{ID: "noise", Title: "More Copper", Description: "equipment"},
			}}
			items := []content.Item{mod(original, "core"), mod("rails", "addon")}
			r, e := Discover(t.Context(), cat, items, []string{"1"}, func(_ context.Context, g, l string) ([]string, error) {
				if !cat.searched || !cat.looked[port] || g != "1" {
					t.Fatal("loader version queried too early")
				}
				return []string{"1"}, nil
			}, nil)
			if e != nil || r.Checked != 2 || items[0].Choice != nil {
				t.Fatal(e, r)
			}
			found := false
			for _, m := range r.Matches {
				for _, p := range m.Report.Proposals {
					if p.ID != port || p.Original != original || p.Basis == "" || m.Report.Target.Loader != "fabric" || m.Supported["addon"] != 0 {
						t.Fatal(p, m)
					}
					found = true
				}
			}
			if !found {
				t.Fatal("missing port branch")
			}
		})
	}
}
func TestEarlyIntegrationClosure(t *testing.T) {
	req := func(id string) content.Edge { return edge(id, "required", "") }
	versions := func(id string, edges ...content.Edge) []content.Version {
		return []content.Version{release(id, "2", "fabric", edges...), release(id, "1", "fabric", edges...)}
	}
	c := &discovery{catalog: catalog{
		"AppliedBotanics": versions("AppliedBotanics", req("AE2"), req("Botania")),
		"AE2":             versions("AE2", req("common")),
		"Botania":         versions("Botania", req("common")),
		"common":          {release("common", "1", "fabric")}}, looked: map[string]bool{}}
	r, e := Discover(t.Context(), c, []content.Item{mod("AppliedBotanics", "integration"), mod("AE2", "")}, []string{"2", "1"}, func(_ context.Context, g, l string) ([]string, error) {
		if !c.looked["Botania"] || !c.looked["common"] {
			t.Fatal("late dependency")
		}
		return []string{"1"}, nil
	}, nil)
	if e != nil || len(r.Matches) != 2 {
		t.Fatal(r, e)
	}
	m := r.Matches[0]
	if m.Report.Target.MC != "1" || m.Report.Files != 4 || m.Automatic != 2 || m.Count != 2 || m.Report.Blocks != 0 || has(m.Report.Nodes[0], "parent") {
		t.Fatal(m)
	}
}
func TestRevisitSharedPins(t *testing.T) {
	f := func(id, pin string) content.Version {
		x := release(id, "1", "forge", edge("api", "required", pin))
		x.ID = id + pin
		return x
	}
	a, b := release("api", "1", "forge"), release("api", "1", "forge")
	a.ID = "alpha"
	b.ID = "beta"
	c := catalog{"one": {f("one", "alpha"), f("one", "beta")}, "two": {f("two", "beta")}, "api": {a, b}}
	m := pick(t, c, mod("one", "core"), mod("two", "core")).Matches[0]
	if m.Count != 2 || m.Report.Files != 3 || m.Report.Nodes[0].Selected.ID != "onebeta" || len(m.Report.Nodes[2].RequiredBy) != 2 {
		t.Fatal(m)
	}
}
func TestNoPairShortlist(t *testing.T) {
	var games []string
	c := catalog{}
	for i := range 75 {
		g := fmt.Sprint(i)
		games = append(games, g)
		v := release("primary", g, "fabric")
		if i < 74 {
			v.Dependencies = []content.Edge{edge("missing", "required", "")}
		}
		c["primary"] = append(c["primary"], v)
	}
	r, e := Discover(t.Context(), c, []content.Item{mod("primary", "core")}, games, func(context.Context, string, string) ([]string, error) { return []string{"1"}, nil }, nil)
	if e != nil || r.Checked != 75 || r.Matches[0].Report.Target.MC != "74" || r.NoCommonCore {
		t.Fatal(e, r.Checked)
	}
}
func TestLoaderDomainAndDependencyRange(t *testing.T) {
	d := edge("api", "required", "")
	d.Range = "[1.5,2)"
	a := release("main", "1", "forge", d)
	b := release("api", "1", "forge")
	b.Number = "2.1"
	b.ID = "bad"
	good := b
	good.Number = "1.7"
	good.ID = "good"
	good.LoaderRange = ">=3 <5"
	r, e := Discover(t.Context(), catalog{"main": {a}, "api": {b, good}}, []content.Item{mod("main", "core")}, []string{"1"}, func(context.Context, string, string) ([]string, error) { return []string{"5", "4", "3"}, nil }, nil)
	if e != nil || len(r.Matches) != 2 || r.Matches[0].Count != 1 || r.Matches[0].Report.Target.Version != "4" || r.Matches[0].Report.Nodes[1].Selected.ID != "good" {
		t.Fatal(r, e)
	}
}
func TestIncompleteCatalog(t *testing.T) {
	items := []content.Item{mod("a", "core"), mod("broken", "optional")}
	r, e := Discover(t.Context(), catalog{"a": {release("a", "1", "fabric")}}, items, []string{"1"}, func(context.Context, string, string) ([]string, error) { return []string{"1"}, nil }, nil)
	if e != nil || !r.Partial || !has(r.Matches[0].Report.Nodes[1], "error") {
		t.Fatal(e, r)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	before := slices.Clone(items)
	_, e = Discover(ctx, catalog{}, items, nil, nil, func(string, int, int) { cancel() })
	if !errors.Is(e, context.Canceled) || !slices.Equal(before, items) {
		t.Fatal(e)
	}
}
func TestRoleOrdering(t *testing.T) {
	roles := []string{"integration", "addon", "", "optional"}
	for i := 0; i < len(roles)-1; i++ {
		a := Match{Supported: map[string]int{roles[i]: 1}, Count: 1}
		b := Match{Supported: map[string]int{roles[i+1]: 100}, Count: 100}
		if compare(a, b) >= 0 {
			t.Fatal(roles[i])
		}
	}
}
