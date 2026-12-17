package launcher

import (
	"context"
	"errors"
	"time"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/content"
)

// ConfigureCurseForge is called once before the desktop starts serving bindings.
func (s *Service) ConfigureCurseForge(key string) { s.curseForgeKey = key }

func (s *Service) Search(q content.Query) (content.Page, error) {
	ctx, done, err := s.query(25 * time.Second)
	if err != nil {
		return content.Page{}, err
	}
	defer done()
	var provider content.Source
	switch q.Source {
	case "modrinth":
		provider = content.Modrinth{}
	case "curseforge":
		provider = content.CurseForge{Key: s.curseForgeKey}
	default:
		return content.Page{}, content.ErrInvalid
	}
	return provider.Search(ctx, q)
}

func (s *Service) PackVersions(id, mc, loader string) ([]content.Release, error) {
	ctx, done, err := s.query(25 * time.Second)
	if err != nil {
		return nil, err
	}
	defer done()
	return content.Releases(ctx, id, mc, loader)
}

func (s *Service) InstallPack(p install.PackRequest) error {
	req := install.Request{Root: p.Root, Name: p.Name}
	return s.begin("install", req, "", func(ctx context.Context) error { return install.InstallPack(ctx, p, s.progress) })
}

func (s *Service) CreateProject(dir, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.state.Busy || s.accounts.status.Busy {
		return errors.New("Дождитесь окончания операции.")
	}
	return install.CreateProject(dir, name)
}
