package collection

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"craftmind.local/nova/internal/content"
)

// Session retains successful inputs, independent release selections and
// complete solutions for retries. Failed lookups live for a single pass.
type Session struct {
	key     string
	expires time.Time
	h       *history
	loaders map[pair][]string
	matches map[solutionKey]Match
}
type solutionKey struct {
	target   Target
	projects string
}

func branchKey(t Target, items []content.Item) solutionKey {
	var ids strings.Builder
	for _, i := range items {
		ids.WriteString(effective(i))
		ids.WriteByte(0)
	}
	return solutionKey{t, ids.String()}
}
func (s *Session) begin(c Catalog, items []content.Item, games []string) *history {
	raw, _ := json.Marshal([]any{items, games})
	if s.key != string(raw) || !time.Now().Before(s.expires) {
		*s = Session{key: string(raw), expires: time.Now().Add(10 * time.Minute), h: newHistory(c), loaders: map[pair][]string{}, matches: map[solutionKey]Match{}}
	} else {
		s.h.Catalog = c
		failed := func(_ string, a lookup) bool { return a.err != nil && !errors.Is(a.err, content.ErrMissing) }
		maps.DeleteFunc(s.h.projects, failed)
		maps.DeleteFunc(s.h.owners, failed)
	}
	return s.h
}

type selectionKey struct {
	target  Target
	id, pin string
}

// Even when a missing core affects every graph, do not sort and select all
// other releases again. Cache only the version step, never graph decisions.
func (s *solver) selectCached(n *Node, pin string) {
	h, ok := s.cat.(*history)
	if !ok || h.selections == nil {
		s.selectVersion(n, pin)
		return
	}
	key := selectionKey{s.target, n.ID, pin}
	v, found := h.selections[key]
	if !found {
		v.ID = n.ID
		s.selectVersion(&v, pin)
		if !v.Pending {
			h.selections[key] = v
		}
	}
	if v.Title != "" {
		n.Title, n.Icon, n.Client, n.Server = v.Title, v.Icon, v.Client, v.Server
	}
	n.Selected, n.Options, n.File, n.Published = v.Selected, v.Options, v.File, v.Published
	n.alternatives = v.alternatives
	n.Edges = slices.Clone(v.Edges)
	n.Issues = append(n.Issues, v.Issues...)
	n.Pending = v.Pending
}
