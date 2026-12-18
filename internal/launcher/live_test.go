package launcher

import (
	"context"
	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/collection"
	"craftmind.local/nova/internal/content"
	"os"
	"testing"
	"time"
)

func TestLiveModrinth(t *testing.T) {
	if os.Getenv("NOVA_LIVE") != "1" {
		t.Skip("opt in to real Modrinth metadata")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	mod := func(id, r string) content.Item {
		return content.Item{ID: id, Source: "modrinth", Title: id, Kind: "mod", Role: r}
	}
	items := []content.Item{mod("EsAfCjCV", "core"), mod("AANobbMI", "")}
	for range 2 {
		r, e := collection.Discover(ctx, content.Modrinth{}, items, []string{"1.21.1", "1.20.1"}, install.LoaderVersions, nil)
		if e != nil || len(r.Matches) == 0 {
			t.Fatal(e, r.Notices)
		}
		m := r.Matches[0]
		for _, n := range m.Report.Nodes {
			t.Log(m.Report.Target, n.Title, n.Selected, n.Issues)
		}
		if m.Count != 2 || m.Report.Blocks != 0 {
			t.Fatal("no real pair")
		}
	}
}
