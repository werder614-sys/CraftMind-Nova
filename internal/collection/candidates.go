package collection

import (
	"context"
	"regexp"
	"slices"
	"strings"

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

// Registry entries establish a relationship, never binary compatibility.
var ports = map[string]string{"LNytGWDc": "Xbc0uyRg", "Xbc0uyRg": "LNytGWDc"}

type Proposal struct{ Original, From, ID, Title, Basis string }

var portDescription = regexp.MustCompile(`(?i)\bport(ed|ing)?\b`)
var portTitle = regexp.MustCompile(`(?i)\b(neoforge|fabric|quilt|forge|reforged)\b`)
var decorations = regexp.MustCompile(`(?i)\b(neoforge|fabric|quilt|forge|port|fork|unofficial|for|on|edition|reforged|forked)\b|[^a-zA-Z0-9]+`)

func stem(s string) string { return strings.ToLower(decorations.ReplaceAllString(s, "")) }
func hint(p content.Project, i content.Item) string {
	if i.ID == p.ID {
		return ""
	}
	text := strings.ToLower(i.Title + " " + i.Description)
	for _, negative := range []string{"addon", "add-on", "add on", "library for", "extension for", "requires " + strings.ToLower(p.Title)} {
		if strings.Contains(text, negative) {
			return ""
		}
	}
	if i.ID == ports[p.ID] {
		return "порт · реестр проектов"
	}
	for _, name := range []string{suggestions[p.ID], suggestions[p.Slug]} {
		if name != "" && strings.EqualFold(i.Title, name) {
			return "возможный аналог · подсказка"
		}
	}
	same := stem(p.Title) != "" && stem(i.Title) == stem(p.Title)
	ref := strings.Contains(text, strings.ToLower(p.Title))
	if same || ref && (strings.Contains(text, " of "+strings.ToLower(p.Title)) || strings.Contains(text, " from "+strings.ToLower(p.Title))) {
		if strings.Contains(text, "fork") {
			return "предполагаемый форк"
		}
		if portDescription.MatchString(text) || same && portTitle.MatchString(i.Title) && !strings.EqualFold(p.Title, i.Title) {
			return "предполагаемый порт"
		}
	}
	return ""
}
func alternatives(ctx context.Context, cat SearchCatalog, h *history, t Target, items []content.Item, it content.Item, text string) ([]Proposal, error) {
	p, err := h.Project(ctx, it.ID, "")
	if err != nil {
		if suggestions[it.ID] == "" {
			return nil, err
		}
		p = content.Project{ID: it.ID, Title: it.Title}
	}
	q := content.Query{Text: strings.TrimSpace(text), Kind: "mod", MC: t.MC, Loader: t.Loader, Sort: "relevance", Source: "modrinth"}
	if q.Text == "" {
		q.Text = suggestions[it.ID]
		if q.Text == "" {
			q.Text = suggestions[p.Slug]
		}
		if q.Text == "" {
			q.Text = p.Title
		}
	}
	page, err := cat.Search(ctx, q)
	hits := slices.Clone(page.Items)
	if id := ports[p.ID]; id != "" {
		hits = append(hits, content.Item{ID: id})
	}
	var out []Proposal
	seen := map[string]bool{}
	for _, hit := range hits {
		basis := hint(p, hit)
		if basis == "" || seen[hit.ID] || slices.ContainsFunc(items, func(m content.Item) bool { return m.ID == hit.ID || m.Choice != nil && m.Choice.Replacement == hit.ID }) {
			continue
		}
		seen[hit.ID] = true
		a, e := h.Project(ctx, hit.ID, "")
		if e != nil {
			err = e
			continue
		}
		if a.Client == "unsupported" || slices.Contains(a.Categories, "library") {
			continue
		}
		if a.SourceURL != "" && a.SourceURL == p.SourceURL || a.Team != "" && a.Team == p.Team {
			basis += " · общий репозиторий или команда"
		}
		if p.Slug != "" && strings.Contains(a.Body, "/mod/"+p.Slug) {
			basis += " · ссылка на оригинал"
		}
		viable := false
		addon := false
		for _, v := range a.Versions {
			if t.Loader != "" && (!slices.Contains(v.Loaders, t.Loader) || !slices.Contains(v.Games, t.MC)) {
				continue
			}
			if _, ok := v.Artifact(); !ok {
				continue
			}
			viable = true
			for _, d := range v.Dependencies {
				if d.Kind == "required" && d.ID == p.ID {
					addon = true
				}
			}
		}
		if viable && !addon {
			out = append(out, Proposal{p.ID, p.Title, a.ID, a.Title, basis})
		}
	}
	return out, err
}

func replaceItem(i content.Item, id string) content.Item {
	d := content.Decision{Replacement: id}
	if i.Choice != nil {
		d.Parents = i.Choice.Parents
	}
	i.Choice = &d
	return i
}

func Candidates(ctx context.Context, cat SearchCatalog, t Target, items []content.Item, id, text string) ([]Candidate, error) {
	index := slices.IndexFunc(items, func(i content.Item) bool { return i.ID == id && i.Kind == "mod" && i.Source == "modrinth" })
	if index < 0 {
		return nil, content.ErrInvalid
	}
	h := newHistory(cat)
	proposals, err := alternatives(ctx, cat, h, t, items, items[index], text)
	if err != nil {
		return nil, err
	}
	out := []Candidate{}
	trial := slices.Clone(items)
	for _, p := range proposals {
		a, _ := h.Project(ctx, p.ID, "")
		if t.Loader == "" {
			var pairs []string
			for _, v := range a.Versions {
				if _, ok := v.Artifact(); !ok {
					continue
				}
				for _, l := range v.Loaders {
					for _, g := range v.Games {
						key := l + " " + g
						if !slices.Contains(pairs, key) {
							pairs = append(pairs, key)
						}
					}
				}
			}
			out = append(out, Candidate{p.ID, p.Title, a.Icon, strings.Join(pairs, ", "), p.Basis, 0, 0})
			continue
		}
		trial[index] = replaceItem(items[index], p.ID)
		m, e := Resolve(ctx, h, t, trial)
		if e != nil {
			return nil, e
		}
		for _, n := range m.Report.Nodes {
			if n.Original == id && n.Selected.ID != "" && !slices.ContainsFunc(n.Issues, func(i Issue) bool { return i.Code == "missing" || i.Code == "error" }) {
				out = append(out, Candidate{p.ID, p.Title, n.Icon, n.Selected.Number, p.Basis, m.Report.Blocks, m.Report.Warnings})
			}
		}
	}
	return out, ctx.Err()
}
