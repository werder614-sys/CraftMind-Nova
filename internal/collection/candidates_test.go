package collection

import (
	"context"
	"craftmind.local/nova/internal/content"
	"testing"
)

type searchable struct{ catalog }

func (c searchable) Search(ctx context.Context, q content.Query) (content.Page, error) {
	if q.Text != "Sodium" || q.Loader != "fabric" {
		return content.Page{}, content.ErrInvalid
	}
	return content.Page{Items: []content.Item{mod("bad", ""), mod("good", "")}}, nil
}
func TestCandidatesCheckWithoutReplacing(t *testing.T) {
	bad := v("bad", "v")
	bad.Loaders = []string{"forge"}
	cat := searchable{catalog{"bad": {bad}, "good": {v("good", "v", edge("missing", "required", ""))}}}
	items := []content.Item{mod("sk9rgfiA", "core")}
	out, e := Candidates(t.Context(), cat, Target{"1.21.1", "fabric", "1"}, items, items[0].ID, "")
	if e != nil || len(out) != 1 || out[0].ID != "good" || out[0].Blocks == 0 || items[0].Choice != nil {
		t.Fatal(out, e)
	}
}
