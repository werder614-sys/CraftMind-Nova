package collection

import (
	"cmp"
	"context"
	"craftmind.local/nova/internal/constraints"
	"craftmind.local/nova/internal/content"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

type Progress func(string, int, int)
type Loaders func(context.Context, string, string) ([]string, error)
type Match struct {
	Automatic, Excluded       int
	newest                    string
	Report                    Report
	Total, Supported, Pending map[string]int
	Count, All, CoreCoverage  int
}
type Selection struct {
	Discovered, Checked, Rejected, Unchecked, Reused int
	Matches                                          []Match
	Notices                                          []string
	NoCommonCore, Partial                            bool
}

// A run owns both successful and failed lookups. The provider separately
// caches successful results across runs. Never sort a shared release history.
type history struct {
	Catalog
	projects   map[string]lookup
	owners     map[string]lookup
	files      content.Memo[error]
	selections map[selectionKey]Node
	uncertain  bool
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
		if a.err == nil && (a.p.ID != id || len(a.p.Versions) == 0) {
			a.err = content.ErrInvalid
		}
		h.projects[id] = a
	}
	if a.err != nil && !errors.Is(a.err, content.ErrMissing) {
		h.uncertain = true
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
	if a.err != nil && !errors.Is(a.err, content.ErrMissing) {
		h.uncertain = true
	}
	return a.p.ID, a.err
}

func newHistory(c Catalog) *history {
	return &history{Catalog: c, selections: map[selectionKey]Node{}, projects: map[string]lookup{}, owners: map[string]lookup{}}
}
func summarize(r Report) Match {
	m := Match{Report: r, Pending: map[string]int{}, Total: map[string]int{}, Supported: map[string]int{}}
	for _, n := range r.Nodes {
		if n.Auto {
			if !n.failed() && n.Selected.ID != "" {
				m.Automatic++
			}
			continue
		}
		m.All++
		m.Total[n.Role]++
		if n.Pending {
			m.Pending[n.Role]++
		}
		if n.Selected.ID != "" && n.active() && !n.failed() {
			m.Count++
			m.newest = max(m.newest, n.Published)
			m.Supported[n.Role]++
		}
	}
	m.Excluded = m.All - m.Count
	for _, count := range m.Pending {
		m.Excluded -= count
	}
	m.CoreCoverage = m.Supported["core"]
	return m
}
func compare(a, b Match) int {
	// A single additional core beats any number of secondary mods.
	viable := func(m Match) int {
		if m.Count > 0 || m.CoreCoverage > 0 {
			return 1
		}
		return 0
	}
	incomplete := func(m Match) int {
		if m.Report.Incomplete {
			return 1
		}
		return 0
	}
	for _, d := range []int{viable(b) - viable(a), b.CoreCoverage - a.CoreCoverage, b.Supported["core"] - a.Supported["core"], b.Supported["integration"] - a.Supported["integration"], b.Supported["addon"] - a.Supported["addon"], b.Supported[""] - a.Supported[""], b.Supported["optional"] - a.Supported["optional"], len(a.Report.Proposals) - len(b.Report.Proposals), incomplete(a) - incomplete(b), a.Report.Blocks - b.Report.Blocks, a.Report.Warnings - b.Report.Warnings, cmp.Compare(b.newest, a.newest)} {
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
	bestChoice := map[string]string{}
	var walk func(Report, map[string]string, string)
	walk = func(current Report, choice map[string]string, focus string) {
		if best.Report.Blocks == 0 || ctx.Err() != nil {
			return
		}
		// Vary a shared constraint once, then propagate it to all parents.
		// This avoids a Cartesian product over every mod using the same API.
		domains := map[string]map[string]bool{}
		for _, n := range current.Nodes {
			if n.Pending || !n.failed() {
				continue
			}
			p, _ := c.Project(ctx, n.ID, t.MC)
			for _, v := range p.Versions {
				if !slices.Contains(v.Loaders, t.Loader) {
					continue
				}
				for _, edge := range v.Dependencies {
					if edge.Kind == "required" && edge.ID != "" && edge.Pin != "" {
						if domains[edge.ID] == nil {
							domains[edge.ID] = map[string]bool{}
						}
						domains[edge.ID][edge.Pin] = true
					}
				}
			}
		}
		for _, dep := range slices.Sorted(maps.Keys(domains)) {
			if len(domains[dep]) < 2 || focus != "" && focus != dep {
				continue
			}
			for _, pin := range slices.Sorted(maps.Keys(domains[dep])) {
				next := maps.Clone(choice)
				changed := false
				for _, n := range current.Nodes {
					if pinned[n.ID] || len(n.Options) < 2 || !slices.ContainsFunc(n.Edges, func(e content.Edge) bool { return e.Kind == "required" && e.ID == dep && e.Pin != "" && e.Pin != pin }) {
						continue
					}
					p, _ := c.Project(ctx, n.ID, t.MC)
					byID := map[string]content.Version{}
					for _, v := range p.Versions {
						byID[v.ID] = v
					}
					for _, o := range n.Options {
						v := byID[o.ID]
						if !slices.ContainsFunc(v.Dependencies, func(e content.Edge) bool { return e.Kind == "required" && e.ID == dep && e.Pin != "" && e.Pin != pin }) && possible(ctx, c, t, n.ID, o.ID, items) {
							next[n.ID] = o.ID
							changed = true
							break
						}
					}
				}
				if !changed || ctx.Err() != nil {
					continue
				}
				key := fmt.Sprint(next)
				if tried[key] {
					continue
				}
				tried[key] = true
				trial, e := analyze(ctx, c, t, items, next, probe)
				if e == nil {
					if m := summarize(trial); compare(m, best) < 0 {
						best = m
						bestChoice = next
					}
				}
			}
		}
		affected, exact := map[string]bool{}, map[string]bool{}
		for _, n := range current.Nodes {
			if n.failed() && !n.Pending {
				affected[n.ID] = true
			}
			for _, d := range n.Edges {
				if d.Kind == "incompatible" && d.Pin != "" || d.Range != "" {
					exact[d.ID] = true
					if n.failed() && d.Range != "" {
						affected[d.ID] = true
					}
				}
			}
		}
		for _, n := range current.Nodes {
			if focus != "" && focus != n.ID || !affected[n.ID] || pinned[n.ID] || choice[n.ID] != "" || len(n.Options) < 2 {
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
				if id == n.Selected.ID || !possible(ctx, c, t, n.ID, id, items) {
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
					bestChoice = next
				}
				if trial.Blocks > 0 {
					// Recursively reconsider constraints first exposed by this release.
					for _, x := range trial.Nodes {
						if !x.failed() || x.ID == n.ID || choice[x.ID] != "" {
							continue
						}
						if !slices.ContainsFunc(current.Nodes, func(y *Node) bool { return y.ID == x.ID && y.failed() && y.Selected == x.Selected }) {
							walk(trial, next, x.ID)
						}
					}
				}
			}
		}
	}
	for ctx.Err() == nil {
		previous := best
		walk(best.Report, bestChoice, "")
		if compare(best, previous) >= 0 {
			break
		}
	}
	return best, ctx.Err()
}

// Discard an individual release only if a required edge cannot be met
// by any release in this domain. Transient errors stay visible in the graph.
func possible(ctx context.Context, c Catalog, t Target, project, id string, items []content.Item) bool {
	p, e := c.Project(ctx, project, t.MC)
	if e != nil {
		return true
	}
	for _, v := range p.Versions {
		if v.ID != id {
			continue
		}
		for _, d := range v.Dependencies {
			if d.Kind != "required" || d.ID == "" {
				continue
			}
			for _, it := range items {
				if it.ID == d.ID && it.Choice != nil && (it.Choice.Exclude || it.Choice.Replacement != "" || it.Choice.Pin != "" && d.Pin != "" && d.Pin != it.Choice.Pin) {
					return false
				}
			}
			dep, e := c.Project(ctx, d.ID, t.MC)
			if e != nil {
				if errors.Is(e, content.ErrMissing) {
					return false
				}
				continue
			}
			if !slices.ContainsFunc(dep.Versions, func(candidate content.Version) bool {
				return (d.Pin == "" || d.Pin == candidate.ID) && constraints.Matches(candidate.Number, d.Range) && slices.Contains(candidate.Loaders, t.Loader) && constraints.Matches(t.Version, candidate.LoaderRange)
			}) {
				return false
			}
		}
	}
	return true
}
func effective(it content.Item) string {
	if it.Choice != nil && it.Choice.Replacement != "" {
		return it.Choice.Replacement
	}
	return it.ID
}

type pair struct{ game, loader string }

// Hydrate required closure before loader lookup. Traverse only releases matching
// the incoming domain, so a dependency's unrelated history cannot grow the search.
func (h *history) closure(ctx context.Context, p pair, roots []string) []string {
	seen := map[string]bool{}
	ranges := []string{}
	for len(roots) > 0 && ctx.Err() == nil {
		id := roots[0]
		roots = roots[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		proj, e := h.Project(ctx, id, p.game)
		if e != nil {
			continue
		}
		for _, v := range proj.Versions {
			if !slices.Contains(v.Loaders, p.loader) {
				continue
			}
			if v.LoaderRange != "" && !slices.Contains(ranges, v.LoaderRange) {
				ranges = append(ranges, v.LoaderRange)
			}
			for _, d := range v.Dependencies {
				if d.Kind == "required" {
					dep := d.ID
					if dep == "" && d.Pin != "" {
						dep, _ = h.VersionProject(ctx, d.Pin)
					}
					if dep != "" && !seen[dep] {
						roots = append(roots, dep)
					}
				}
			}
		}
	}
	return ranges
}

// Equivalent loader releases admit exactly the same known constraints.
// Keep the provider's stable-first order within each equivalence class.
func representatives(versions, ranges []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range versions {
		if v == "" {
			continue
		}
		var bits strings.Builder
		for _, r := range ranges {
			if constraints.Matches(v, r) {
				bits.WriteByte('1')
			} else {
				bits.WriteByte('0')
			}
		}
		key := bits.String()
		if !seen[key] {
			seen[key] = true
			out = append(out, v)
		}
	}
	return out
}

type branch struct {
	index    int
	proposal Proposal
}

func Discover(ctx context.Context, c Catalog, items []content.Item, games []string, load Loaders, progress Progress) (Selection, error) {
	return new(Session).Discover(ctx, c, items, games, load, progress)
}

// Discover is serialized by the application analysis job. One short-lived
// session belongs to one project and one immutable wishlist snapshot.
func (s *Session) Discover(ctx context.Context, c Catalog, items []content.Item, games []string, load Loaders, progress Progress) (Selection, error) {
	out := Selection{}
	if progress == nil {
		progress = func(string, int, int) {}
	}
	h := s.begin(c, items, games)
	var primary, secondary []int
	var ids []string
	cores := 0
	for i, it := range items {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if it.Kind != "mod" || it.Choice != nil && it.Choice.Exclude {
			continue
		}
		if !it.Valid() || it.Source != "modrinth" {
			return out, content.ErrInvalid
		}
		ids = append(ids, effective(it))
		switch it.Role {
		case "core":
			cores++
			primary = append(primary, i)
		case "integration":
			primary = append(primary, i)
		default:
			secondary = append(secondary, i)
		}
	}
	slices.SortStableFunc(primary, func(a, b int) int { return strings.Compare(items[a].Role, items[b].Role) })
	progress("Получение метаданных", 0, len(ids))
	prefetch := func(indices []int) {
		if cache, ok := c.(interface {
			Prefetch(context.Context, []string)
		}); ok {
			var pending []string
			for _, i := range indices {
				id := effective(items[i])
				if _, ok := h.projects[id]; !ok {
					pending = append(pending, id)
				}
			}
			if len(pending) > 0 {
				cache.Prefetch(ctx, pending)
			}
		}
	}
	domain := map[pair][]string{}
	known := map[string]bool{}
	for _, g := range games {
		known[g] = true
	}
	add := func(id, pin string) {
		proj, e := h.Project(ctx, id, "")
		if errors.Is(e, content.ErrMissing) {
			out.Notices = append(out.Notices, id+" · проект отсутствует в каталоге")
			return
		}
		if e != nil || len(proj.Versions) == 0 {
			out.Partial = true
			out.Notices = append(out.Notices, id+" · не получена история релизов")
			return
		}
		for _, v := range proj.Versions {
			if pin != "" && pin != v.ID {
				continue
			}
			for _, l := range v.Loaders {
				if l != "fabric" && l != "quilt" && l != "forge" && l != "neoforge" {
					continue
				}
				for _, g := range v.Games {
					if known[g] {
						k := pair{g, l}
						if !slices.Contains(domain[k], id) {
							domain[k] = append(domain[k], id)
						}
					}
				}
			}
		}
	}
	read := func(list []int) {
		for j, i := range list {
			it := items[i]
			pin := ""
			if it.Choice != nil {
				pin = it.Choice.Pin
			}
			add(effective(it), pin)
			label := map[string]string{"core": "Анализ кор-модов", "integration": "Анализ связок"}[it.Role]
			if label == "" {
				label = "Остальные моды"
			}
			progress(label+" · "+it.Title, j+1, len(list))
			if ctx.Err() != nil {
				return
			}
		}
	}
	prefetch(primary)
	read(primary)
	progress("Разрешение зависимостей кор-модов и связок", 0, len(domain))
	n := 0
	for k, roots := range domain {
		h.closure(ctx, k, roots)
		n++
		progress("Обязательные зависимости", n, len(domain))
	}
	var variants []branch
	if cat, ok := c.(SearchCatalog); ok {
		for j, i := range primary {
			it := items[i]
			if it.Choice != nil && (it.Choice.Replacement != "" || it.Choice.Pin != "" || it.Choice.Defer) {
				continue
			}
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			progress("Поиск портов · "+it.Title, j, len(primary))
			proposals, e := alternatives(ctx, cat, h, Target{}, items, it, "")
			if e != nil {
				out.Partial = true
				out.Notices = append(out.Notices, it.Title+" · поиск альтернатив неполный")
			}
			for _, p := range proposals {
				variants = append(variants, branch{i, p})
				add(p.ID, "")
			}
		}
	}
	// Establish loader families, games and candidate loader releases for
	// the primary domain first. Secondary releases may still add new pairs.
	type catalogResult struct {
		versions []string
		err      error
	}
	loaded := map[pair]catalogResult{}
	lookupLoader := func(k pair) catalogResult {
		if res, ok := loaded[k]; ok {
			return res
		}
		versions := s.loaders[k]
		var err error
		if len(versions) == 0 {
			versions, err = load(ctx, k.game, k.loader)
		}
		if err == nil && len(versions) > 0 {
			s.loaders[k] = versions
		}
		loaded[k] = catalogResult{versions, err}
		return loaded[k]
	}
	for _, l := range []string{"fabric", "forge", "neoforge", "quilt"} {
		for _, game := range games {
			k := pair{game, l}
			if len(domain[k]) == 0 {
				continue
			}
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			progress("Версии загрузчика · "+l+" "+game, len(loaded), len(domain))
			h.closure(ctx, k, domain[k])
			lookupLoader(k)
		}
	}
	prefetch(secondary)
	read(secondary)
	var pairs []pair
	for _, l := range []string{"fabric", "forge", "neoforge", "quilt"} {
		for _, g := range games {
			k := pair{g, l}
			if len(domain[k]) > 0 {
				pairs = append(pairs, k)
			}
		}
	}
	out.Discovered = len(pairs)
	progress("Формирование конфигураций", len(pairs), len(pairs))
	if len(pairs) == 0 && !out.Partial {
		out.Notices = append(out.Notices, "Нет сочетаний релизов Minecraft и поддерживаемых загрузчиков. Проверьте закреплённые версии.")
	}
	for j, k := range pairs {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		label := k.loader + " " + k.game
		progress("Проверка · "+label, j, len(pairs))
		ranges := h.closure(ctx, k, domain[k])
		catalog := lookupLoader(k)
		versions, e := catalog.versions, catalog.err
		vs := representatives(versions, ranges)
		if e != nil || len(vs) == 0 {
			reason := "нет стабильного релиза загрузчика"
			if !errors.Is(e, content.ErrMissing) {
				out.Partial = true
				reason = "не удалось проверить каталог загрузчика"
				out.Unchecked++
			} else {
				out.Rejected++
			}
			out.Notices = append(out.Notices, label+" · "+reason)
			continue
		}
		out.Checked++
		trial := slices.Clone(items)
		var visit func(int, []Proposal)
		visit = func(pos int, swaps []Proposal) {
			if ctx.Err() != nil {
				return
			}
			if pos < len(variants) {
				b := variants[pos]
				visit(pos+1, swaps)
				if effective(trial[b.index]) != b.proposal.Original || !slices.Contains(domain[k], b.proposal.ID) {
					return
				}
				trial[b.index] = replaceItem(items[b.index], b.proposal.ID)
				visit(pos+1, append(swaps, b.proposal))
				trial[b.index] = items[b.index]
				return
			}
			for _, v := range vs {
				t := Target{k.game, k.loader, v}
				key := branchKey(t, trial)
				if cached, ok := s.matches[key]; ok {
					out.Matches = append(out.Matches, cached)
					out.Reused++
					continue
				}
				h.uncertain = false
				m, err := solve(ctx, h, t, trial, false)
				if err != nil {
					out.Partial = true
					out.Notices = append(out.Notices, label+" · "+err.Error())
					continue
				}
				if m.Report.Incomplete {
					out.Partial = true
					out.Notices = append(out.Notices, label+" · есть неполные данные о модах")
				}
				if len(swaps) > 0 && slices.ContainsFunc(swaps, func(s Proposal) bool {
					return !slices.ContainsFunc(m.Report.Nodes, func(n *Node) bool { return n.ID == s.ID && n.Selected.ID != "" && !n.failed() })
				}) {
					continue
				}
				m.Report.Proposals = slices.Clone(swaps)
				if m.CoreCoverage < cores {
					base := slices.DeleteFunc(slices.Clone(trial), func(i content.Item) bool {
						return i.Role != "core" && i.Role != "library" && (i.Choice == nil || !i.Choice.Exclude)
					})
					if len(base) < len(trial) {
						if isolated, e := solve(ctx, h, t, base, false); e == nil {
							m.CoreCoverage = max(m.CoreCoverage, isolated.Supported["core"])
						}
					}
				}
				if !h.uncertain && !m.Report.Incomplete {
					s.matches[key] = m
				}
				out.Matches = append(out.Matches, m)
			}
		}
		visit(0, nil)
		progress("Проверено · "+label, j+1, len(pairs))
	}
	for id, p := range h.projects {
		if p.err != nil && !errors.Is(p.err, content.ErrMissing) {
			out.Partial = true
			out.Notices = append(out.Notices, id+" · ошибка данных Modrinth")
		}
	}
	for id, p := range h.owners {
		if p.err != nil && !errors.Is(p.err, content.ErrMissing) {
			out.Partial = true
			out.Notices = append(out.Notices, id+" · не определён проект версии")
		}
	}
	progress("Ранжирование", len(out.Matches), len(out.Matches))
	slices.SortStableFunc(out.Matches, compare)
	out.NoCommonCore = !out.Partial && cores > 0 && (len(out.Matches) == 0 || out.Matches[0].CoreCoverage < cores)
	return out, ctx.Err()
}
