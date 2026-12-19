// Package content normalizes catalog metadata. Search never downloads game files.
package content

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Item struct {
	ID, Source, Kind, Title, Author, Icon, Description string
	Downloads                                          int64
	Role                                               string    `json:",omitempty"`
	Choice                                             *Decision `json:",omitempty"`
}

// Role and Choice belong to a local wishlist, never to the provider.
type Decision struct {
	Exclude, Defer   bool
	Keep             bool `json:",omitempty"`
	Replacement, Pin string
	Parents          []string
}

func (i Item) validSelection() bool {
	if i.Role == "" && i.Choice == nil {
		return true
	}
	if i.Kind != "mod" || !slices.Contains([]string{"", "core", "addon", "library", "integration", "optional"}, i.Role) {
		return false
	}
	c := i.Choice
	if c == nil {
		return true
	}
	if c.Exclude && c.Defer || len(c.Parents) > 64 || c.Replacement == i.ID {
		return false
	}
	for _, id := range []string{c.Pin, c.Replacement} {
		if id != "" && !ident.MatchString(id) {
			return false
		}
	}
	for j, id := range c.Parents {
		if id == i.ID || !ident.MatchString(id) || slices.Contains(c.Parents[:j], id) {
			return false
		}
	}
	return true
}

type Query struct {
	Text, Kind, Source, MC, Loader, Category, Sort string
	Offset                                         int
}
type Page struct {
	Items []Item
	Total int
}
type Source interface {
	Search(context.Context, Query) (Page, error)
}

var ident = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)
var filter = regexp.MustCompile(`^[a-zA-Z0-9._+-]{0,80}$`)
var kinds = []string{"mod", "modpack", "resourcepack", "shader"}
var loaders = []string{"", "fabric", "forge", "quilt", "neoforge"}
var sorts = []string{"relevance", "downloads", "updated", "newest"}

const Limit = 12

var ErrInvalid = errors.New("Проверьте параметры поиска или данные проекта.")
var ErrKey = errors.New("CurseForge отключён. Требуется ключ официального API.")

func (q Query) Valid() bool {
	return len(q.Text) <= 500 && q.Offset >= 0 && q.Offset <= 9900 && slices.Contains(kinds, q.Kind) && slices.Contains(sorts, q.Sort) && slices.Contains(loaders, q.Loader) && filter.MatchString(q.MC) && filter.MatchString(q.Category)
}
func (i Item) Valid() bool {
	if !i.validSelection() {
		return false
	}
	if !ident.MatchString(i.ID) || !slices.Contains(kinds, i.Kind) || !slices.Contains([]string{"modrinth", "curseforge"}, i.Source) || strings.TrimSpace(i.Title) == "" || len(i.Title) > 512 || len(i.Author) > 256 || len(i.Description) > 4096 || len(i.Icon) > 1024 {
		return false
	}
	if i.Icon == "" {
		return true
	}
	u, e := url.Parse(i.Icon)
	if e != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	if i.Source == "modrinth" {
		return u.Host == "cdn.modrinth.com"
	}
	return u.Host == "mediafilez.forgecdn.net" || u.Host == "media.forgecdn.net"
}

func read(ctx context.Context, address, key string, target any) error {
	req, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil {
		return ErrInvalid
	}
	req.Header.Set("User-Agent", "CraftMind-Nova/0.7.0-dev (github.com/werder614-sys/CraftMind-Nova)")
	if key != "" {
		req.Header.Set("x-api-key", key)
	}
	c := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	modrinth := req.URL.Host == "api.modrinth.com"
	var res *http.Response
	if modrinth {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	for attempt := 0; ; attempt++ {
		if modrinth {
			if e = waitAPI(ctx); e != nil {
				return e
			}
		}
		res, e = c.Do(req)
		if modrinth && e == nil {
			observeAPI(res)
		}
		var problem error
		again := false
		switch {
		case e != nil:
			problem = errors.New("Каталог недоступен. Проверьте подключение.")
			again = true
		case res.StatusCode == 200:
			const limit = 32 << 20
			raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
			res.Body.Close()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if len(raw) > limit {
				return errors.New("Ответ каталога превышает лимит 32 МиБ.")
			}
			if err == nil && json.Valid(raw) {
				if json.Unmarshal(raw, target) != nil {
					return errors.New("Неизвестный формат ответа каталога.")
				}
				return nil
			}
			problem = errors.New("Не удалось получить полный ответ каталога. Повторите запрос.")
			again = true
		default:
			res.Body.Close()
			if res.StatusCode == 404 {
				return ErrMissing
			}
			again = res.StatusCode == 408 || res.StatusCode == 429 || res.StatusCode >= 500
			problem = errors.New("Каталог отклонил запрос. Проверьте фильтры и повторите попытку.")
			if res.StatusCode == 429 {
				problem = errors.New("Превышен лимит запросов. Повторите позже.")
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !modrinth || !again || attempt == 2 {
			return problem
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After((time.Second / 2 << attempt) + rand.N(150*time.Millisecond)):
		}
	}
}
