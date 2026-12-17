package launcher

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/collection"
	"craftmind.local/nova/internal/content"
)

type Analysis struct {
	ID     string
	Result collection.Report
}
type snapshot struct {
	Analysis
	root, name string
	items      []content.Item
}

func (s *Service) CancelAnalysis() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancelAnalysis != nil {
		s.cancelAnalysis()
	}
}

func (s *Service) analysisContext() (context.Context, func(), error) {
	ctx, done, e := s.query(3 * time.Minute)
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

func (s *Service) Analyze(root, name string, t collection.Target) (Analysis, error) {
	ctx, done, e := s.analysisContext()
	if e != nil {
		return Analysis{}, e
	}
	defer done()
	if _, e := install.ProjectTarget(root, name, &t); e != nil {
		return Analysis{}, e
	}
	items, e := install.Wishlist(root, name, nil, false)
	if e != nil {
		return Analysis{}, e
	}
	result, e := collection.Analyze(ctx, content.Modrinth{}, t, items)
	if e != nil {
		return Analysis{}, e
	}
	a := Analysis{ID: rand.Text(), Result: result}
	s.mu.Lock()
	s.plan = snapshot{a, root, name, items}
	s.mu.Unlock()
	return a, nil
}

func (s *Service) Candidates(plan, id, text string) ([]collection.Candidate, error) {
	ctx, done, e := s.analysisContext()
	if e != nil {
		return nil, e
	}
	defer done()
	s.mu.Lock()
	p := s.plan
	s.mu.Unlock()
	if p.ID == "" || p.ID != plan {
		return nil, content.ErrInvalid
	}
	return collection.Candidates(ctx, content.Modrinth{}, p.Result.Target, p.items, id, text)
}

func (s *Service) InstallCollection(id, name, java string) error {
	s.mu.Lock()
	p := s.plan
	s.mu.Unlock()
	if id == "" || p.ID != id || p.Result.Blocks > 0 || p.Result.Files < 1 {
		return content.ErrInvalid
	}
	t := p.Result.Target
	req := install.Request{Root: p.root, Name: name, MC: t.MC, Loader: t.Loader, Version: t.Version, JavaPath: java}
	if e := req.Validate(); e != nil {
		return e
	}
	return s.begin("install", req, "", func(ctx context.Context) error {
		return install.InstallCollection(ctx, req, install.CollectionPlan{Project: p.name, Items: p.items, Report: p.Result}, s.progress)
	})
}
