// Package collection resolves a client collection from provider metadata only.
// Decisions are inputs. Analysis never changes them or downloads JARs.
package collection

import (
	"context"
	"craftmind.local/nova/internal/constraints"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"craftmind.local/nova/internal/content"
)

type Catalog interface {
	Available(context.Context, content.File) error
	Project(context.Context, string, string) (content.Project, error)
	VersionProject(context.Context, string) (string, error)
}
type Target struct{ MC, Loader, Version string }
type Issue struct{ Level, Code, Reason, Related, Suggest string }
type Option struct{ ID, Number string }
type Node struct {
	RequiredBy                                      []string
	Published                                       string
	alternatives                                    []string
	ID, Original, Role, Title, Icon, Client, Server string
	Auto, Excluded, Unused, Pending                 bool
	Selected                                        Option
	Options                                         []Option
	File                                            content.File
	Edges                                           []content.Edge
	Issues                                          []Issue
}
type Report struct {
	Proposals               []Proposal
	Incomplete              bool
	Target                  Target
	Nodes                   []*Node
	Blocks, Warnings, Files int
}

func (n *Node) issue(level, code, why, other, solution string) {
	if level == "block" && (code == "error" || code == "unknown" || code == "pending") {
		n.Pending = true
	}
	i := Issue{level, code, why, other, solution}
	if !slices.Contains(n.Issues, i) {
		n.Issues = append(n.Issues, i)
	}
}
func (n *Node) block(code, why string) {
	if code == "error" || code == "unknown" {
		n.issue("block", code, why, "", "Повторите запрос или проверьте данные проекта.")
		return
	}
	n.issue("block", code, why, "", "Смените версию, загрузчик или состав сборки.")
}
func (n *Node) failed() bool {
	return slices.ContainsFunc(n.Issues, func(i Issue) bool { return i.Level == "block" })
}
func (n *Node) active() bool { return !n.Excluded && !n.Unused }
func (n *Node) priority() int {
	return map[string]int{"core": 4, "integration": 3, "addon": 2, "optional": 1, "": 2}[n.Role]
}

type lookup struct {
	p   content.Project
	err error
}
type solver struct {
	ctx      context.Context
	cat      Catalog
	target   Target
	items    []content.Item
	projects map[string]lookup
	owners   map[string]string
	prefer   map[string]string
}

func Analyze(ctx context.Context, cat Catalog, t Target, items []content.Item) (Report, error) {
	return analyze(ctx, cat, t, items, nil, true)
}
func analyze(ctx context.Context, cat Catalog, t Target, items []content.Item, prefer map[string]string, probe bool) (Report, error) {
	if t.MC == "" || t.Loader == "" || t.Version == "" {
		return Report{}, errors.New("Укажите версию Minecraft и загрузчик.")
	}
	s := solver{ctx, cat, t, items, map[string]lookup{}, map[string]string{}, prefer}
	pins := map[string]string{}
	// Rebuild reachability after a transitive constraint changes a selection.
	seen := map[string]bool{}
	for {
		key := fmt.Sprint(pins)
		if seen[key] {
			return Report{}, errors.New("Цикл ограничений версий. Закрепите версию или исключите конфликтующий мод.")
		}
		seen[key] = true
		g, err := s.expand(pins)
		if err != nil {
			return Report{}, err
		}
		next := g.constraints()
		if maps.Equal(next, pins) {
			if !probe {
				return g.finish(t), ctx.Err()
			}
			var wg sync.WaitGroup
			slots := make(chan struct{}, 6)
			for _, n := range g.nodes {
				if n.Selected.ID == "" {
					continue
				}
				if ctx.Err() != nil {
					break
				}
				slots <- struct{}{}
				wg.Go(func() {
					defer func() { <-slots }()
					if err := cat.Available(ctx, n.File); err != nil {
						if errors.Is(err, content.ErrMissing) {
							n.block("missing", "Файл версии удалён с CDN.")
						} else {
							n.block("error", "Не удалось подтвердить доступность или размер JAR. Повторите анализ.")
						}
					}
				})
			}
			wg.Wait()
			return g.finish(t), ctx.Err()
		}
		pins = next
	}
}

type graph struct {
	byID      map[string]*Node
	decisions map[string]content.Decision
	nodes     []*Node
	required  map[string][]*Node
}

func (s *solver) expand(pins map[string]string) (*graph, error) {
	g := &graph{byID: map[string]*Node{}, decisions: map[string]content.Decision{}, required: map[string][]*Node{}}
	var queue []*Node
	for _, i := range s.items {
		if i.Kind != "mod" {
			continue
		}
		if !i.Valid() || i.Source != "modrinth" {
			return nil, content.ErrInvalid
		}
		var d content.Decision
		if i.Choice != nil {
			d = *i.Choice
		}
		id := i.ID
		if d.Replacement != "" {
			id = d.Replacement
		}
		n := &Node{ID: id, Original: i.ID, Title: i.Title, Icon: i.Icon, Role: i.Role, Excluded: d.Exclude, Unused: i.Role == "library" && !d.Keep}
		g.nodes = append(g.nodes, n)
		if n.Excluded {
			n.Unused = false
			continue
		}
		if prev := g.byID[id]; prev != nil {
			n.block("conflict", "Проект уже выбран в этой сборке: "+prev.Title)
			continue
		}
		g.byID[id] = n
		g.decisions[id] = d
		if d.Defer {
			n.block("deferred", "Решение отложено. Вернитесь к моду перед установкой.")
		}
		if !n.Unused {
			queue = append(queue, n)
		}
	}
	for len(queue) > 0 {
		if err := s.ctx.Err(); err != nil {
			return nil, err
		}
		n := queue[0]
		queue = queue[1:]
		pin := g.decisions[n.ID].Pin
		if pin == "" {
			pin = pins[n.ID]
		}
		if _, ok := s.projects[n.ID]; !ok && len(s.projects) >= 300 {
			return nil, errors.New("Превышен предел анализа в 300 проектов.")
		}
		if pin == "" {
			pin = s.prefer[n.ID]
		}
		s.selectCached(n, pin)
		for _, id := range g.decisions[n.ID].Parents {
			if dep := g.byID[id]; dep != nil && dep.Unused {
				dep.Unused = false
				queue = append(queue, dep)
			}
		}
		for j := range n.Edges {
			e := &n.Edges[j]
			if e.Kind == "embedded" {
				continue
			}
			if e.ID == "" && e.Pin != "" {
				if _, ok := s.owners[e.Pin]; !ok {
					id, err := s.cat.VersionProject(s.ctx, e.Pin)
					if err != nil {
						if errors.Is(err, content.ErrMissing) {
							n.block("missing", "Версия зависимости не найдена: "+e.Pin)
						} else {
							n.block("error", "Не удалось определить проект версии "+e.Pin)
						}
						continue
					}
					s.owners[e.Pin] = id
				}
				e.ID = s.owners[e.Pin]
			}
			if e.ID == "" {
				if e.Kind == "optional" {
					n.issue("warning", "unknown", "Дополнительная зависимость без идентификатора.", "", "Проверьте описание проекта.")
				} else {
					n.block("unknown", "Нет идентификатора зависимости.")
				}
				continue
			}
			switch e.Kind {
			case "optional", "incompatible":
				continue
			case "required":
			default:
				n.block("unknown", "Неизвестный тип зависимости.")
				continue
			}
			g.required[e.ID] = append(g.required[e.ID], n)
			dep := g.byID[e.ID]
			if dep == nil {
				if sibling := ports[e.ID]; sibling != "" && g.byID[sibling] != nil {
					n.issue("block", "dependency", "Требуется другая реализация родительского мода.", e.ID, "Выберите соответствующий порт и повторите анализ.")
					continue
				}
				// Do not silently add an explicitly excluded or replaced original.
				if slices.ContainsFunc(g.nodes, func(x *Node) bool { return x.Original == e.ID }) {
					n.issue("block", "dependency", "Исключена или заменена обязательная зависимость.", e.ID, "Верните исходный проект или смените версию родительского мода.")
					continue
				}
				dep = &Node{ID: e.ID, Title: e.ID, Auto: true, Role: "library", Unused: true}
				g.byID[e.ID] = dep
				g.nodes = append(g.nodes, dep)
			}
			if !slices.Contains(dep.RequiredBy, n.ID) {
				dep.RequiredBy = append(dep.RequiredBy, n.ID)
			}
			if dep.Unused {
				dep.Unused = false
				queue = append(queue, dep)
			}
		}
	}
	if len(g.nodes) == 0 {
		return nil, errors.New("В желаемом нет модов.")
	}
	return g, nil
}

func (s *solver) selectVersion(n *Node, pin string) {
	l, ok := s.projects[n.ID]
	if !ok {
		l.p, l.err = s.cat.Project(s.ctx, n.ID, s.target.MC)
		s.projects[n.ID] = l
	}
	if errors.Is(l.err, content.ErrMissing) {
		n.block("missing", "Проект не найден в Modrinth.")
		return
	}
	if l.err != nil {
		n.block("error", "Ошибка получения метаданных. Повторите анализ.")
		return
	}
	p := l.p
	n.Title, n.Icon, n.Client, n.Server = p.Title, p.Icon, p.Client, p.Server
	if p.Client == "unsupported" {
		n.block("side", "Только сервер. Клиент не поддерживается.")
		return
	}
	if p.Client != "required" && p.Client != "optional" {
		n.issue("block", "unknown", "Не указана поддержка клиента.", "", "Проверьте документацию мода.")
	}
	if len(p.Versions) == 0 {
		n.block("game", "Нет версии для Minecraft "+s.target.MC)
		return
	}
	// Prefer a stable release and use the publication date within a channel.
	rank := func(v content.Version) int { return map[string]int{"release": 3, "beta": 2, "alpha": 1}[v.Type] }
	p.Versions = slices.Clone(p.Versions)
	slices.SortStableFunc(p.Versions, func(a, b content.Version) int {
		if rank(a) != rank(b) {
			return rank(b) - rank(a)
		}
		return strings.Compare(b.Date, a.Date)
	})
	signatures := map[string]bool{}
	matched := false
	for _, v := range p.Versions {
		if !slices.Contains(v.Loaders, s.target.Loader) {
			continue
		}
		if !constraints.Matches(s.target.Version, v.LoaderRange) {
			continue
		}
		matched = true
		f, ok := v.Artifact()
		if !ok {
			continue
		}
		o := Option{v.ID, v.Number}
		n.Options = append(n.Options, o)
		var relevant []content.Edge
		for _, d := range v.Dependencies {
			if d.Kind == "required" || d.Kind == "incompatible" {
				relevant = append(relevant, d)
			}
		}
		key := fmt.Sprint(relevant)
		if !signatures[key] {
			signatures[key] = true
			n.alternatives = append(n.alternatives, v.ID)
		}
		if n.Selected.ID != "" || pin != "" && pin != v.ID {
			continue
		}
		n.Published = v.Date
		n.Selected = o
		n.File = f
		n.Edges = slices.Clone(v.Dependencies)
		if v.Type != "release" {
			n.issue("warning", "unstable", "Предварительная версия "+v.Type, "", "Проверьте стабильность перед игрой.")
		}
	}
	switch {
	case !matched:
		n.block("loader", "Нет сборки для "+s.target.Loader+" на "+s.target.MC)
	case len(n.Options) == 0:
		n.block("unknown", "Нет доступного JAR с размером и SHA-512.")
	case n.Selected.ID == "":
		n.block("conflict", "Недоступна требуемая версия "+pin)
	}
}

func (g *graph) constraints() map[string]string {
	pins := map[string]string{}
	for _, n := range g.nodes {
		for _, e := range n.Edges {
			if e.Kind != "required" || e.Pin == "" || e.ID == "" {
				continue
			}
			prev := pins[e.ID]
			if prev == "" {
				pins[e.ID] = e.Pin
				prev = e.Pin
			}
			if prev != e.Pin || g.decisions[e.ID].Pin != "" && g.decisions[e.ID].Pin != e.Pin {
				n.issue("block", "conflict", "Конфликт "+n.Title+" → "+e.ID+" ("+prev+" / "+e.Pin+")", e.ID, "Смените версию или снимите закрепление.")
				if d := g.byID[e.ID]; d != nil {
					d.block("conflict", "Одновременно затребованы разные версии. Проверьте связанные моды.")
				}
			}
		}
	}
	return pins
}

func (g *graph) conflict(a, b *Node) {
	if a.priority() < b.priority() {
		a, b = b, a
	}
	action := "Выберите, какой мод оставить, или смените версию."
	if a.Role == "core" && b.Role == "core" {
		action = "Конфликт кор-модов. Выберите один из них или измените версию."
	} else if a.priority() > b.priority() {
		action = "Сначала смените версию или исключите " + b.Title + "."
	}
	if len(g.required[b.ID]) > 0 {
		action = "Мод " + b.Title + " обязателен. Измените версии или пересмотрите родительские моды."
	}
	for _, pair := range [][2]*Node{{a, b}, {b, a}} {
		pair[0].issue("block", "conflict", "Объявлена несовместимость.", pair[1].ID, action)
	}
}
func (g *graph) inspect(n *Node) {
	if n.Excluded {
		return
	}
	if n.Unused {
		n.issue("info", "unused", "Возможно, библиотека не нужна. Проверьте исключение перед установкой.", "", "")
		return
	}
	if n.Role == "library" && len(n.RequiredBy) == 0 {
		n.issue("warning", "unused", "Включена вручную, обязательных связей нет.", "", "Проверьте необходимость библиотеки.")
	}
	if n.Selected.ID == "" {
		return
	}
	parents := map[string]bool{}
	for _, e := range n.Edges {
		dep := g.byID[e.ID]
		present := dep != nil && dep.active() && dep.Selected.ID != ""
		switch e.Kind {
		case "required":
			if e.ID == "" || dep != nil && dep.Pending {
				continue
			}
			if !present || e.Pin != "" && e.Pin != dep.Selected.ID || !constraints.Matches(dep.Selected.Number, e.Range) {
				n.issue("block", "dependency", "Не выполнено требование "+n.Title+" → "+e.ID+" "+e.Pin+e.Range, e.ID, "Проверьте связанные версии.")
			} else {
				parents[e.ID] = true
				if dep.Auto {
					n.issue("info", "required", "Добавлена в план.", e.ID, "")
				}
			}
		case "incompatible":
			if present && constraints.Matches(dep.Selected.Number, e.Range) && (e.Pin == "" || e.Pin == dep.Selected.ID) {
				g.conflict(n, dep)
			}
		case "optional":
			if !present || e.Pin != "" && dep.Selected.ID != e.Pin {
				n.issue("info", "optional", "Дополнительная зависимость не выбрана.", e.ID, "Добавьте при необходимости.")
			}
		}
	}
	for _, id := range g.decisions[n.ID].Parents {
		p := g.byID[id]
		if p != nil && p.Pending {
			continue
		}
		if p == nil || p.Selected.ID == "" {
			n.issue("block", "parent", "Отсутствует указанный кор-мод.", id, "Верните кор-мод или уточните связи.")
		} else {
			parents[id] = true
		}
	}
	if n.Pending {
		return
	}
	if n.Role == "integration" && len(parents) < 2 {
		n.issue("warning", "parent", "Связи подтверждены не полностью.", "", "Уточните необходимые проекты вручную.")
	}
	if n.Role == "addon" && len(parents) == 0 {
		n.issue("block", "parent", "Связь с родительским модом не подтверждена.", "", "Укажите родительский мод или проверьте категорию.")
	}
}
func (g *graph) cycles() {
	color := map[string]int{}
	var visit func(*Node)
	visit = func(n *Node) {
		color[n.ID] = 1
		for _, e := range n.Edges {
			d := g.byID[e.ID]
			if e.Kind != "required" || d == nil {
				continue
			}
			switch color[e.ID] {
			case 0:
				visit(d)
			case 1:
				n.issue("warning", "cycle", "Циклическая обязательная зависимость.", d.ID, "Оба проекта нужны. Проверьте запуск.")
			}
		}
		color[n.ID] = 2
	}
	for _, n := range g.nodes {
		if n.active() && color[n.ID] == 0 {
			visit(n)
		}
	}
}
func (g *graph) finish(t Target) Report {
	g.cycles()
	r := Report{Target: t, Nodes: g.nodes}
	names := map[string]*Node{}
	// A failed lookup is not evidence that the required project is absent.
	// Resolve this state transitively before checking parent counts and pins.
	for changed := true; changed; {
		changed = false
		for _, n := range g.nodes {
			if !n.active() || n.Pending {
				continue
			}
			wait := func(id string) {
				if d := g.byID[id]; d != nil && d.Pending {
					n.issue("block", "pending", "Нужны данные связанного проекта.", id, "Повторите запрос метаданных.")
					changed = true
				}
			}
			for _, e := range n.Edges {
				if e.Kind == "required" {
					wait(e.ID)
				}
			}
			for _, id := range g.decisions[n.ID].Parents {
				wait(id)
			}
		}
	}
	for _, n := range g.nodes {
		g.inspect(n)
		if id := ports[n.ID]; id != "" && n.active() {
			if other := g.byID[id]; other != nil && other.active() {
				g.conflict(n, other)
			}
		}
		if n.Selected.ID != "" {
			name := strings.ToLower(n.File.Filename)
			if prev := names[name]; prev != nil {
				n.block("conflict", fmt.Sprintf("Файл %s уже выбран для %s.", name, prev.Title))
			}
			names[name] = n
			r.Files++
		}
	}
	// Propagate failures to parents without recursive walks through cycles.
	for changed := true; changed; {
		changed = false
		for _, n := range r.Nodes {
			if !n.active() || n.failed() {
				continue
			}
			bad := func(id string) bool { d := g.byID[id]; return d == nil || d.failed() }
			for _, e := range n.Edges {
				if e.Kind == "required" && bad(e.ID) {
					n.issue("block", "dependency", "Зависимость несовместима.", e.ID, "Проверьте её требования.")
					changed = true
					break
				}
			}
			for _, id := range g.decisions[n.ID].Parents {
				if bad(id) {
					n.issue("block", "parent", "Кор-мод несовместим.", id, "Проверьте версию кор-мода.")
					changed = true
					break
				}
			}
		}
	}
	for _, n := range r.Nodes {
		if n.active() && !n.failed() {
			n.issue("info", "ok", "По объявленным данным.", "", "")
		}
		for _, i := range n.Issues {
			if n.Pending || i.Code == "error" || i.Code == "unknown" {
				r.Incomplete = true
			}
			if i.Level == "block" {
				r.Blocks++
			} else if i.Level == "warning" {
				r.Warnings++
			}
		}
	}
	return r
}
