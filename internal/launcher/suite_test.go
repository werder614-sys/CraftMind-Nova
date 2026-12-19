package launcher

import (
	"context"
	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/collection"
	"craftmind.local/nova/internal/content"
	"encoding/json"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func TestConceptSuite(t *testing.T) {
	if os.Getenv("NOVA_SUITE") != "1" {
		t.Skip("requires live provider APIs")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Minute)
	defer cancel()
	raw, e := os.ReadFile("testdata/concept.json")
	var items []content.Item
	if e != nil || json.Unmarshal(raw, &items) != nil || len(items) < 30 {
		t.Fatal("invalid fixture", e)
	}
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	var total, api atomic.Int64
	http.DefaultTransport = testCatalog(func(r *http.Request) (*http.Response, error) {
		total.Add(1)
		if r.URL.Host == "api.modrinth.com" {
			api.Add(1)
		}
		return old.RoundTrip(r)
	})
	for _, stage := range []string{"cold", "warm"} {
		api.Store(0)
		total.Store(0)
		start := time.Now()
		games, e := install.Releases(ctx)
		if e != nil {
			t.Fatal(e)
		}
		r, e := collection.Discover(ctx, content.Modrinth{}, items, games, install.LoaderVersions, func(phase string, n, all int) {
			if n%10 == 0 || n == all || os.Getenv("NOVA_VERBOSE") == "1" {
				t.Log(phase, n, all, total.Load())
			}
		})
		t.Log(stage, len(items), "items", time.Since(start), "Modrinth", api.Load(), "total", total.Load(), "pairs", r.Discovered, "checked", r.Checked, "rejected", r.Rejected, "unchecked", r.Unchecked, "variants", len(r.Matches), "partial", r.Partial, r.Notices)
		if e != nil || len(r.Matches) == 0 || r.Checked+r.Rejected+r.Unchecked != r.Discovered {
			t.Fatal(e)
		}
		port := false
		for i, m := range r.Matches {
			create := false
			for _, p := range m.Report.Proposals {
				if p.ID == "Xbc0uyRg" {
					create = true
				}
			}
			if i >= 4 && (port || !create) {
				continue
			}
			if create {
				port = true
			}
			t.Log(i, m.Report.Target, "incomplete", m.Report.Incomplete, "deps", m.Automatic, m.Count, m.Supported, m.Report.Blocks, m.Report.Warnings, m.Report.Proposals)
			for _, n := range m.Report.Nodes {
				if i == 0 {
					for _, d := range n.Issues {
						if d.Level == "block" {
							t.Log("block", n.Title, d.Reason, d.Related)
						}
					}
				}
				if n.Auto || n.Role == "integration" || n.Role == "core" {
					ok := n.Selected.ID != ""
					for _, issue := range n.Issues {
						if issue.Level == "block" {
							ok = false
						}
					}
					if ok {
						t.Log(n.Role, n.Title, n.Selected.ID, n.Auto)
					}
				}
			}
		}
	}
}
