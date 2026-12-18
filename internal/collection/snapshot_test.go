package collection

import (
	"context"
	"craftmind.local/nova/internal/content"
	"encoding/json"
	"os"
	"testing"
)

// Replay real release IDs and edges only. Artifact placeholders in release()
// are local test data. These tests never contact a CDN or install files.
func TestRecordedModrinthRelations(t *testing.T) {
	read := func(name string, v any) {
		b, e := os.ReadFile("../launcher/testdata/" + name + ".json")
		if e != nil || json.Unmarshal(b, v) != nil {
			t.Fatal(name, e)
		}
	}
	var items []content.Item
	read("concept", &items)
	var rows []struct {
		ID, Game, Loader, Version string
		Edges                     [][3]string
	}
	read("relations", &rows)
	c := &discovery{catalog: catalog{}, looked: map[string]bool{}}
	for _, r := range rows {
		v := release(r.ID, r.Game, r.Loader)
		v.ID = r.Version
		for _, d := range r.Edges {
			v.Dependencies = append(v.Dependencies, edge(d[1], d[0], d[2]))
		}
		c.catalog[r.ID] = append(c.catalog[r.ID], v)
	}
	r, e := Discover(t.Context(), c, items, []string{"1.20.4", "1.20.1", "1.19.2"}, func(context.Context, string, string) ([]string, error) { return []string{"fixture"}, nil }, nil)
	if e != nil || len(items) != 39 || r.Checked != 4 {
		t.Fatal(e, r.Checked)
	}
	botania, port := false, false
	for _, m := range r.Matches {
		for _, n := range m.Report.Nodes {
			if n.Auto && n.ID == "pfjLUfGv" && n.Selected.ID != "" && !n.failed() {
				botania = true
			}
			if n.Original == "LNytGWDc" && n.ID == "Xbc0uyRg" && !n.failed() && m.Report.Target.Loader == "fabric" {
				port = true
			}
		}
	}
	if !botania || !port {
		t.Fatal(botania, port)
	}
}
