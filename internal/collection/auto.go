package collection

import (
	"cmp"
	"context"
	"craftmind.local/nova/internal/content"
	"errors"
	"fmt"
	"maps"
	"slices"
)

type Progress func(string, int, int)
type Loaders func(context.Context, string, string) ([]string, error)
type Match struct {
	Report                   Report
	Total, Supported         map[string]int
	Count, All, CoreCoverage int
}
type Selection struct {
	Matches               []Match
	Notices               []string
	NoCommonCore, Partial bool
}

// A run owns both successful and failed lookups. The provider separately
// caches successful results across runs. Never sort a shared release history.
type history struct {
	Catalog
	projects map[string]lookup
	owners   map[string]lookup
	files    content.Memo[error]
}

// A failed HEAD in one graph must not be retried for every target.
func (h *history) Available(ctx context.Context, f content.File) error {
	e, err := h.files.Get(ctx, fmt.Sprintf("%s:%d:%s", f.URL, f.Size, f.Hashes.SHA512), 4096, func() (error, error) { return h.Catalog.Available(ctx, f), nil })
	if err != nil {
		return err
	}
	return e
}
func (h *history) Project(ctx context.Context, id, mc string) (content.Project, error) {
	a, ok := h.projects[id]
	if !ok {
		if len(h.projects) >= 300 {
			return content.Project{}, errors.New("Лимит проектов")
		}
		a.p, a.err = h.Catalog.Project(ctx, id, "")
		h.projects[id] = a
	}
	if mc != "" {
		return content.ForGame(a.p, mc), a.err
	}
	return a.p, a.err
}
func (h *history) VersionProject(ctx context.Context, id string) (string, error) {
	a, ok := h.owners[id]
	if !ok {
		a.p.ID, a.err = h.Catalog.VersionProject(ctx, id)
		h.owners[id] = a
	}
	return a.p.ID, a.err
}

func newHistory(c Catalog) *history {
	return &history{Catalog: c, projects: map[string]lookup{}, owners: map[string]lookup{}}
}
func summarize(r Report) Match {
	m := Match{Report: r, Total: map[string]int{}, Supported: map[string]int{}}
	for _, n := range r.Nodes {
		if n.Auto {
			continue
		}
		m.All++
		m.Total[n.Role]++
		if n.Selected.ID != "" && n.active() && !n.failed() {
			m.Count++
			m.Supported[n.Role]++
		}
	}
	m.CoreCoverage = m.Supported["core"]
	return m
}
func compare(a, b Match) int {
	// A single additional core beats any number of secondary mods.
	for _, d := range []int{b.CoreCoverage - a.CoreCoverage, b.Supported["core"] - a.Supported["core"], b.Count - a.Count,
		b.Supported["integration"] - a.Supported["integration"], b.Supported["addon"] - a.Supported["addon"],
		a.Report.Blocks - b.Report.Blocks, a.Report.Warnings - b.Report.Warnings} {
		if d != 0 {
			return d
		}
	}
	return 0
}

// Try older files when a release's dependency graph fails. Never override
// explicit pins or persist a speculative choice in the source wishlist.
func Resolve(ctx context.Context, c Catalog, t Target, items []content.Item) (Match, error) {
	return solve(ctx, c, t, items, true)
}

// Backtrack over distinct dependency sets in the failing subgraph. Version-
// specific incoming edges also make otherwise identical releases distinct.
func solve(ctx context.Context, c Catalog, t Target, items []content.Item, probe bool) (Match, error) {
	pinned := map[string]bool{}
	for _, it := range items {
		if it.Choice != nil && it.Choice.Pin != "" {
			pinned[effective(it)] = true
		}
	}
	r, err := analyze(ctx, c, t, items, nil, probe)
	if err != nil {
		return Match{}, err
	}
	best := summarize(r)
	tried := map[string]bool{}
	var walk func(Report, map[string]string)
	walk = func(current Report, choice map[string]string) {
		if best.Report.Blocks == 0 || ctx.Err() != nil {
			return
		}
		affected, exact := map[string]bool{}, map[string]bool{}
		for _, n := range current.Nodes {
			if n.failed() {
				affected[n.ID] = true
			}
			for _, d := range n.Edges {
				if d.Pin != "" || d.Range != "" {
					exact[d.ID] = true
					if n.failed() && d.Range != "" {
						affected[d.ID] = true
					}
				}
			}
		}
		for _, n := range current.Nodes {
			if !affected[n.ID] || pinned[n.ID] || choice[n.ID] != "" || len(n.Options) < 2 {
				continue
			}
			opts := n.alternatives
			if exact[n.ID] || probe && slices.ContainsFunc(n.Issues, func(i Issue) bool { return i.Code == "error" || i.Code == "missing" }) {
				opts = nil
				for _, o := range n.Options {
					opts = append(opts, o.ID)
				}
			}
			for _, id := range opts {
				if best.Report.Blocks == 0 || ctx.Err() != nil {
					return
				}
				if id == n.Selected.ID {
					continue
				}
				next := maps.Clone(choice)
				next[n.ID] = id
				key := fmt.Sprint(next)
				if tried[key] {
					continue
				}
				tried[key] = true
				trial, e := analyze(ctx, c, t, items, next, probe)
				if e != nil {
					continue
				}
				m := summarize(trial)
				if compare(m, best) < 0 {
					best = m
				}
				walk(trial, next)
			}
		}
	}
	walk(r, map[string]string{})
	return best, ctx.Err()
}
func effective(it content.Item) string {
	if it.Choice != nil && it.Choice.Replacement != "" {
		return it.Choice.Replacement
	}
	return it.ID
}

type pair struct{ game, loader string }
type potential struct {
	pair
	core, all int
}

func Discover(ctx context.Context, c Catalog, items []content.Item, games []string, load Loaders, progress Progress) (Selection, error) {
	out := Selection{}
	if progress == nil {
		progress = func(string, int, int) {}
	}
	h := &history{Catalog: c, projects: map[string]lookup{}, owners: map[string]lookup{}}
	order := map[string]int{}
	for i, g := range games {
		order[g] = i
	}
	choices := map[pair]*potential{}
	cores := 0
	for i, it := range items {
		if err := ctx.Err(); err != nil {
			return Selection{}, err
		}
		if it.Kind != "mod" || it.Choice != nil && it.Choice.Exclude {
			continue
		}
		if !it.Valid() || it.Source != "modrinth" {
			return out, content.ErrInvalid
		}
		if it.Role == "core" {
			cores++
		}
		progress("История версий · "+it.Title, i+1, len(items))
		id := it.ID
		pin := ""
		if d := it.Choice; d != nil {
			pin = d.Pin
			if d.Replacement != "" {
				id = d.Replacement
			}
		}
		p, err := h.Project(ctx, id, "")
		if err != nil || len(p.Versions) == 0 {
			out.Partial = true
			out.Notices = append(out.Notices, it.Title+" · нет доступных метаданных версий")
			continue
		}
		seen := map[pair]bool{}
		for _, v := range p.Versions {
			if pin != "" && pin != v.ID {
				continue
			}
			for _, g := range v.Games {
				if _, ok := order[g]; !ok {
					continue
				}
				for _, l := range v.Loaders {
					if l != "fabric" && l != "quilt" && l != "forge" && l != "neoforge" {
						continue
					}
					k := pair{g, l}
					if seen[k] {
						continue
					}
					seen[k] = true
					if choices[k] == nil {
						choices[k] = &potential{pair: k}
					}
					if it.Role != "library" {
						choices[k].all++
					}
					if it.Role == "core" {
						choices[k].core++
					}
				}
			}
		}
	}
	var list []*potential
	for _, p := range choices {
		list = append(list, p)
	}
	slices.SortFunc(list, func(a, b *potential) int {
		return cmp.Or(b.core-a.core, b.all-a.all, order[a.game]-order[b.game], cmp.Compare(a.loader, b.loader))
	})
	if len(list) == 0 {
		out.Notices = append(out.Notices, "Нет сочетаний релизов Minecraft и поддерживаемых загрузчиков. Проверьте закреплённые версии.")
	}
	for i, p := range list {
		if err := ctx.Err(); err != nil {
			return Selection{}, err
		}
		// Bound expensive CDN and graph checks. Keep looking for a complete
		// core match even when the first twelve graphs had broken dependencies.
		if i >= 40 || len(out.Matches) >= 12 && (p.core < cores || out.Matches[0].CoreCoverage == cores) {
			out.Partial = true
			out.Notices = append(out.Notices, fmt.Sprintf("Проверено %d из %d пар с наибольшим покрытием. Для остальных доступен ручной режим.", i, len(list)))
			break
		}
		progress("Загрузчик и зависимости · "+p.game+" "+p.loader, i+1, min(len(list), 40))
		loaders, err := load(ctx, p.game, p.loader)
		if err != nil || len(loaders) == 0 || loaders[0] == "" {
			out.Notices = append(out.Notices, p.game+" "+p.loader+" · загрузчик не подтверждён")
			out.Partial = true
			continue
		}
		m, err := Resolve(ctx, h, Target{p.game, p.loader, loaders[0]}, items)
		if err != nil {
			out.Partial = true
			out.Notices = append(out.Notices, p.game+" "+p.loader+" · "+err.Error())
			continue
		}
		// A secondary conflict must not hide a viable core configuration.
		// Keep the full graph and require explicit decisions before installation.
		if p.core == cores && m.CoreCoverage < cores {
			base := slices.DeleteFunc(slices.Clone(items), func(i content.Item) bool {
				return i.Role != "core" && i.Role != "library" && (i.Choice == nil || !i.Choice.Exclude)
			})
			if len(base) < len(items) {
				if isolated, e := Resolve(ctx, h, m.Report.Target, base); e == nil {
					m.CoreCoverage = max(m.CoreCoverage, isolated.Supported["core"])
				}
			}
		}
		out.Matches = append(out.Matches, m)
		slices.SortStableFunc(out.Matches, compare)
	}
	out.NoCommonCore = cores > 0 && (len(out.Matches) == 0 || out.Matches[0].CoreCoverage < cores)
	return out, ctx.Err()
}
