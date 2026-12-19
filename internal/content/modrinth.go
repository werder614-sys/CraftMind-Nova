package content

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

type Modrinth struct{}

const origin = "https://api.modrinth.com/v2/"

func searchURL(q Query) string {
	facets := [][]string{{"project_type:" + q.Kind}}
	for _, p := range [][2]string{{"versions", q.MC}, {"categories", q.Loader}, {"categories", q.Category}} {
		if p[1] != "" {
			facets = append(facets, []string{p[0] + ":" + p[1]})
		}
	}
	b, _ := json.Marshal(facets)
	return origin + "search?" + url.Values{"query": {q.Text}, "facets": {string(b)}, "limit": {strconv.Itoa(Limit)}, "index": {q.Sort}, "offset": {strconv.Itoa(q.Offset)}}.Encode()
}

var searches Memo[Page]

func (Modrinth) Search(ctx context.Context, q Query) (Page, error) {
	return searches.Get(ctx, searchURL(q), 128, func() (Page, error) { return search(ctx, q) })
}
func search(ctx context.Context, q Query) (Page, error) {
	if !q.Valid() {
		return Page{}, ErrInvalid
	}
	var data struct {
		Total int `json:"total_hits"`
		Hits  []struct {
			ID                         string `json:"project_id"`
			Icon                       string `json:"icon_url"`
			Title, Author, Description string
			Downloads                  int64
		}
	}
	err := read(ctx, searchURL(q), "", &data)
	if err != nil {
		return Page{}, err
	}
	if data.Hits == nil || data.Total < 0 || len(data.Hits) == 0 && data.Total > q.Offset {
		return Page{}, ErrInvalid
	}
	page := Page{Items: []Item{}, Total: data.Total}
	for _, h := range data.Hits {
		i := Item{ID: h.ID, Source: "modrinth", Kind: q.Kind, Title: h.Title, Author: h.Author, Icon: h.Icon, Description: h.Description, Downloads: h.Downloads}
		if i.Valid() {
			page.Items = append(page.Items, i)
		}
	}
	return page, err
}

type Release struct{ ID, Number, MC, Loader, Type string }

func Releases(ctx context.Context, id, mc, loader string) ([]Release, error) {
	if !ident.MatchString(id) || !filter.MatchString(mc) || !filter.MatchString(loader) {
		return nil, ErrInvalid
	}
	query := url.Values{}
	for k, v := range map[string]string{"loaders": loader, "game_versions": mc} {
		if v != "" {
			b, _ := json.Marshal([]string{v})
			query.Set(k, string(b))
		}
	}
	var data []struct {
		ID      string
		Number  string   `json:"version_number"`
		Games   []string `json:"game_versions"`
		Loaders []string
		Type    string `json:"version_type"`
		Files   []struct{ Filename string }
	}
	if e := read(ctx, origin+"project/"+id+"/version?"+query.Encode(), "", &data); e != nil {
		return nil, e
	}
	list := []Release{}
	for _, v := range data {
		for _, file := range v.Files {
			if strings.HasSuffix(file.Filename, ".mrpack") && ident.MatchString(v.ID) {
				list = append(list, Release{v.ID, v.Number, strings.Join(v.Games, ", "), strings.Join(v.Loaders, ", "), v.Type})
				break
			}
		}
	}
	return list, nil
}

// Re-resolve the file from its version ID, never trust a WebView download URL.
type Archive struct {
	URL, SHA512, Number string
	Size                int64
}

func Resolve(ctx context.Context, project, id string) (Archive, error) {
	var v struct {
		ID      string
		Project string `json:"project_id"`
		Number  string `json:"version_number"`
		Files   []struct {
			Filename, URL string
			Size          int64
			Hashes        struct{ SHA512 string }
		}
	}
	if !ident.MatchString(id) || !ident.MatchString(project) {
		return Archive{}, ErrInvalid
	}
	if e := read(ctx, origin+"version/"+id, "", &v); e != nil {
		return Archive{}, e
	}
	if v.Project != project || v.ID != id {
		return Archive{}, ErrInvalid
	}
	for _, f := range v.Files {
		if strings.HasSuffix(f.Filename, ".mrpack") && strings.HasPrefix(f.URL, "https://cdn.modrinth.com/data/"+project+"/") && len(f.Hashes.SHA512) == 128 && f.Size > 0 && f.Size <= 128<<20 {
			return Archive{f.URL, f.Hashes.SHA512, v.Number, f.Size}, nil
		}
	}
	return Archive{}, ErrInvalid
}
