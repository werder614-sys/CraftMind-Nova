package content

import (
	"errors"
	"net/url"
	"testing"
)

func TestFacetsAndSources(t *testing.T) {
	q := Query{Kind: "modpack", Loader: "fabric", MC: "1.21.1", Category: "optimization", Sort: "updated", Text: "FPS & QoL", Offset: 12}
	u, _ := url.Parse(searchURL(q))
	if !q.Valid() || u.Query().Get("query") != q.Text || u.Query().Get("facets") != `[["project_type:modpack"],["versions:1.21.1"],["categories:fabric"],["categories:optimization"]]` || u.Query().Get("offset") != "12" {
		t.Fatal(u)
	}
	if _, err := (CurseForge{}).Search(t.Context(), q); !errors.Is(err, ErrKey) {
		t.Fatal(err)
	}
	q.Loader = "../"
	if q.Valid() {
		t.Fatal("unsafe filter")
	}
	i := Item{Source: "modrinth", Title: "Sodium", ID: "A1", Kind: "mod", Icon: "https://cdn.modrinth.com/x.png"}
	if !i.Valid() {
		t.Fatal("valid item")
	}
	i.Icon = "https://cdn.modrinth.com@localhost/test"
	if i.Valid() {
		t.Fatal("untrusted icon")
	}
}
