package collection

import (
	"context"
	"slices"
	"strings"
	"sync"

	"craftmind.local/nova/internal/content"
)

// Curated search hints are directional, not a declaration of equivalence.
var suggestions = map[string]string{
	"sk9rgfiA":          "Sodium", // Embeddium
	"AANobbMI":          "Embeddium",
	"u6dRKJwZ":          "EMI",   // JEI
	"nvQzSEkH":          "WTHIT", // Jade
	"industrialcraft-2": "Industrial Foregoing",
}

type SearchCatalog interface {
	Catalog
	Search(context.Context, content.Query) (content.Page, error)
}
type Candidate struct {
	ID, Title, Icon, Version, Basis string
	Blocks, Warnings                int
}
type cacheEntry struct {
	mu sync.Mutex
	Catalog
	entries map[string]lookup
	files   map[string]error
}

func (c *cacheEntry) Available(ctx context.Context, f content.File) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err, ok := c.files[f.URL]; ok {
		return err
	}
	err := c.Catalog.Available(ctx, f)
	c.files[f.URL] = err
	return err
}

func (c *cacheEntry) Project(ctx context.Context, id, mc string) (content.Project, error) {
	if cached, ok := c.entries[id]; ok {
		return cached.p, cached.err
	}
	p, e := c.Catalog.Project(ctx, id, mc)
	c.entries[id] = lookup{p, e}
	return p, e
}

// Each candidate is evaluated in a temporary copy of the complete collection.
// Unrelated blockers remain visible in the preview.
func Candidates(ctx context.Context, cat SearchCatalog, t Target, items []content.Item, id, text string) ([]Candidate, error) {
	index := slices.IndexFunc(items, func(i content.Item) bool { return i.ID == id && i.Kind == "mod" && i.Source == "modrinth" })
	if index < 0 {
		return nil, content.ErrInvalid
	}
	cached := &cacheEntry{sync.Mutex{}, cat, map[string]lookup{}, map[string]error{}}
	q := content.Query{Text: strings.TrimSpace(text), Kind: "mod", MC: t.MC, Loader: t.Loader, Sort: "relevance", Source: "modrinth"}
	basis := "по вашему запросу"
	if q.Text == "" {
		q.Text = suggestions[id]
		basis = "по подсказке из таблицы"
		if q.Text == "" {
			p, e := cached.Project(ctx, id, t.MC)
			q.Text = suggestions[p.Slug]
			if q.Text == "" {
				if e == nil && len(p.Categories) > 0 {
					q.Category = p.Categories[0]
					basis = "общая категория " + q.Category
				} else {
					q.Text = items[index].Title
					basis = "по названию"
				}
			}
		}
	}
	page, err := cat.Search(ctx, q)
	if err != nil {
		return nil, err
	}
	out := []Candidate{}
	trial := slices.Clone(items)
	checked := 0
	for _, i := range page.Items {
		if i.ID == id || slices.ContainsFunc(items, func(m content.Item) bool { return m.ID == i.ID || m.Choice != nil && m.Choice.Replacement == i.ID }) {
			continue
		}
		checked++
		if checked > 5 {
			break
		}
		d := content.Decision{Replacement: i.ID}
		if old := items[index].Choice; old != nil {
			d.Parents = old.Parents
		}
		trial[index].Choice = &d
		r, err := Analyze(ctx, cached, t, trial)
		if err != nil {
			return nil, err
		}
		for _, n := range r.Nodes {
			if n.Original == id && n.Selected.ID != "" && n.ID == i.ID && cached.files[n.File.URL] == nil {
				out = append(out, Candidate{i.ID, n.Title, n.Icon, n.Selected.Number, basis, r.Blocks, r.Warnings})
			}
		}
	}
	return out, ctx.Err()
}
