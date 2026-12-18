package launcher

import (
	"context"
	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/collection"
	"craftmind.local/nova/internal/content"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

type testCatalog func(*http.Request) (*http.Response, error)

func (fn testCatalog) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }
func TestAutomaticCacheAndProviderErrors(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	var calls atomic.Int32
	http.DefaultTransport = testCatalog(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		var data string
		switch req.URL.Path {
		case "/v2/project/CacheCheck":
			data = `{"id":"CacheCheck","title":"CacheCheck","client_side":"required","project_type":"mod"}`
		case "/v2/project/CacheCheck/version":
			data = `[{"project_id":"CacheCheck","id":"v1","version_number":"v1","version_type":"release","loaders":["fabric"],"game_versions":["1","2"],"files":[{"url":"https://cdn.modrinth.com/data/CacheCheck/a.jar","filename":"a.jar","size":3,"hashes":{"sha512":"` + strings.Repeat("3", 128) + `"}}]}]`
		case "/data/CacheCheck/a.jar":
			data = "jar"
		default:
			return nil, errors.New("offline")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data)), ContentLength: int64(len(data)), Header: http.Header{}}, nil
	})
	load := func(context.Context, string, string) ([]string, error) { return []string{"1"}, nil }
	items := []content.Item{{ID: "CacheCheck", Title: "x", Kind: "mod", Source: "modrinth"}}
	for range 2 {
		r, e := collection.Discover(t.Context(), content.Modrinth{}, items, []string{"1", "2"}, load, nil)
		if e != nil || len(r.Matches) != 2 || r.Matches[0].Count != 1 {
			t.Fatal(r, e)
		}
	}
	if calls.Load() != 3 {
		t.Fatal("duplicate reads", calls.Load())
	}
	if _, err := content.DetailsFor(t.Context(), "Unavailable"); err == nil {
		t.Fatal("offline details")
	}
}
func TestCancelAnalysisLeavesWishlist(t *testing.T) {
	dir := t.TempDir()
	if err := install.CreateProject(dir, "Draft"); err != nil {
		t.Fatal(err)
	}
	item := content.Item{Title: "x", ID: "abc", Kind: "mod", Source: "modrinth"}
	if _, err := install.Wishlist(dir, "Draft", &item, false); err != nil {
		t.Fatal(err)
	}
	service := New(dir)
	defer service.Close()
	_, err := service.Analyze(dir, "Draft", collection.Target{}, "", nil, func(string, int, int) { service.CancelAnalysis() })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if list, e := install.Wishlist(dir, "Draft", nil, false); e != nil || len(list) != 1 || list[0].ID != "abc" {
		t.Fatal(e, list)
	}
}
