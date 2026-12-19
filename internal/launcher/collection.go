package launcher

import (
	"context"
	"crypto/rand"
	"errors"
	"reflect"
	"slices"
	"time"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/collection"
	"craftmind.local/nova/internal/content"
)

type Analysis struct {
	ID                        string
	Result                    collection.Report
	Total, Supported, Pending map[string]int
	Count, All, CoreCoverage  int
	Changes                   *install.Changes
}
type snapshot struct {
	Analysis
	root, name string
	items      []content.Item
	inventory  *install.Inventory
}

func (s *Service) CancelAnalysis() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancelAnalysis != nil {
		s.cancelAnalysis()
	}
}

func (s *Service) analysisContext() (context.Context, func(), error) {
	ctx, done, e := s.query(20 * time.Minute)
	if e != nil {
		return nil, nil, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancelAnalysis != nil || s.state.Busy {
		done()
		return nil, nil, errors.New("Дождитесь окончания операции.")
	}
	ctx, cancel := context.WithCancel(ctx)
	s.cancelAnalysis = cancel
	return ctx, func() {
		s.mu.Lock()
		s.cancelAnalysis = nil
		s.mu.Unlock()
		cancel()
		done()
	}, nil
}

type Suggestions struct {
	Partial                                          bool
	Discovered, Checked, Rejected, Unchecked, Reused int
	Choices                                          []Analysis
	Notices                                          []string
	NoCommonCore                                     bool
}

func (s *Service) Inspect(root, name string, progress collection.Progress) (*install.Inventory, error) {
	ctx, done, err := s.analysisContext()
	if err != nil {
		return nil, err
	}
	defer done()
	inv, err := install.Inspect(ctx, root, name, progress)
	if err == nil {
		s.mu.Lock()
		s.inventory = inv
		s.plans = nil
		s.mu.Unlock()
	}
	return inv, err
}

func (s *Service) Analyze(root, name string, t collection.Target, edit string, items []content.Item, progress collection.Progress) (Suggestions, error) {
	var out Suggestions
	ctx, done, e := s.analysisContext()
	if e != nil {
		return out, e
	}
	defer done()
	var inv *install.Inventory
	if edit != "" {
		s.mu.Lock()
		inv = s.inventory
		s.mu.Unlock()
		if !inv.Matches(root, name, edit) || len(items) > 300 {
			return out, content.ErrInvalid
		}
		for _, it := range items {
			if it.Kind != "mod" || !it.Valid() {
				return out, content.ErrInvalid
			}
		}
	} else {
		items, e = install.Wishlist(root, name, nil, false)
		if e != nil {
			return out, e
		}
	}
	if progress == nil {
		progress = func(string, int, int) {}
	}
	var matches []collection.Match
	switch {
	case inv != nil && len(items) == 0:
		matches = []collection.Match{{Report: collection.Report{Target: inv.Current, Nodes: []*collection.Node{}}}}
	case t == (collection.Target{}):
		progress("Каталог Minecraft", 0, 1)
		games, err := install.Releases(ctx)
		if err != nil {
			return out, err
		}
		// analysisContext serializes access, including retries in the same editor.
		scope := [3]string{root, name, edit}
		if s.retryScope != scope {
			s.retrySession = collection.Session{}
			s.retryScope = scope
		}
		sel, err := s.retrySession.Discover(ctx, content.Modrinth{}, items, games, install.LoaderVersions, progress)
		if err != nil {
			return out, err
		}
		matches = sel.Matches
		out.Partial = sel.Partial
		out.Unchecked, out.Reused = sel.Unchecked, sel.Reused
		if !sel.Partial {
			s.retrySession = collection.Session{}
		}
		out.Discovered = sel.Discovered
		out.Checked = sel.Checked
		out.Rejected = sel.Rejected
		out.NoCommonCore = sel.NoCommonCore
		out.Notices = sel.Notices
	default:
		progress("Проверяем загрузчик", 0, 1)
		if inv == nil || inv.Current != t {
			versions, err := install.LoaderVersions(ctx, t.MC, t.Loader)
			if err != nil {
				return out, err
			}
			if !slices.Contains(versions, t.Version) {
				return out, content.ErrInvalid
			}
		}
		progress("Проверяем версии и зависимости", 1, 1)
		match, err := collection.Resolve(ctx, content.Modrinth{}, t, items)
		if err != nil {
			return out, err
		}
		matches = []collection.Match{match}
		if inv == nil {
			if _, err = install.ProjectTarget(root, name, &t); err != nil {
				return out, err
			}
		}
	}
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	plans := map[string]snapshot{}
	for _, m := range matches {
		a := Analysis{ID: rand.Text(), Result: m.Report, Total: m.Total, Supported: m.Supported, Pending: m.Pending, Count: m.Count, All: m.All, CoreCoverage: m.CoreCoverage}
		if inv != nil {
			c := inv.Preview(m.Report)
			a.Changes = &c
		}
		plans[a.ID] = snapshot{a, root, name, items, inv}
		out.Choices = append(out.Choices, a)
	}
	s.mu.Lock()
	s.plans = plans
	s.mu.Unlock()
	return out, nil
}

func (s *Service) Candidates(plan, id, text string, global bool) ([]collection.Candidate, error) {
	ctx, done, e := s.analysisContext()
	if e != nil {
		return nil, e
	}
	defer done()
	s.mu.Lock()
	p := s.plans[plan]
	s.mu.Unlock()
	if p.ID == "" || p.ID != plan {
		return nil, content.ErrInvalid
	}
	if global {
		p.Result.Target = collection.Target{}
	}
	return collection.Candidates(ctx, content.Modrinth{}, p.Result.Target, p.items, id, text)
}

func (s *Service) InstallCollection(id, name, java string, target, external bool) error {
	s.mu.Lock()
	p := s.plans[id]
	s.mu.Unlock()
	if id == "" || p.ID != id || p.Result.Blocks > 0 || len(p.Result.Proposals) > 0 || p.inventory == nil && p.Result.Files < 1 {
		return content.ErrInvalid
	}
	t := p.Result.Target
	req := install.Request{Root: p.root, Name: name, MC: t.MC, Loader: t.Loader, Version: t.Version, JavaPath: java}
	if e := req.Validate(); e != nil {
		return e
	}
	return s.begin("install", req, "", func(ctx context.Context) error {
		plan := install.CollectionPlan{Project: p.name, Items: p.items, Report: p.Result}
		if p.inventory != nil {
			return p.inventory.Apply(ctx, req, plan, target, external, s.progress)
		}
		current, err := install.Wishlist(p.root, p.name, nil, false)
		if err != nil || !reflect.DeepEqual(current, p.items) {
			return errors.New("Список изменился. Повторите анализ.")
		}
		if _, err = install.ProjectTarget(p.root, p.name, &t); err != nil {
			return err
		}
		return install.InstallCollection(ctx, req, plan, s.progress)
	})
}
