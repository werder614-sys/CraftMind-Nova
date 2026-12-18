package launcher

import (
	"craftmind.local/nova/internal/content"
	"time"
)

func (s *Service) Details(id, pin string) (content.Details, error) {
	ctx, done, e := s.query(time.Minute)
	if e != nil {
		return content.Details{}, e
	}
	defer done()
	if id == "" {
		id, e = (content.Modrinth{}).VersionProject(ctx, pin)
		if e != nil {
			return content.Details{}, e
		}
	}
	return content.DetailsFor(ctx, id)
}
func (s *Service) Editions(id string) ([]content.Edition, error) {
	ctx, done, e := s.query(time.Minute)
	if e != nil {
		return nil, e
	}
	defer done()
	return content.Editions(ctx, id)
}
func (s *Service) Notes(id, v string) ([]content.Part, error) {
	ctx, done, e := s.query(time.Minute)
	if e != nil {
		return nil, e
	}
	defer done()
	return content.Notes(ctx, id, v)
}
