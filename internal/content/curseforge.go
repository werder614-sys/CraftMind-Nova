package content

import (
	"context"
	"net/url"
	"strconv"
)

// The API key belongs to the provider, never to the WebView or game data.
type CurseForge struct{ Key string }

func (cf CurseForge) Search(ctx context.Context, q Query) (Page, error) {
	if cf.Key == "" {
		return Page{}, ErrKey
	}
	if !q.Valid() {
		return Page{}, ErrInvalid
	}
	class := map[string]string{"mod": "6", "modpack": "4471", "resourcepack": "12", "shader": "6552"}[q.Kind]
	order := map[string]string{"relevance": "1", "downloads": "6", "updated": "3", "newest": "11"}[q.Sort]
	params := url.Values{"gameId": {"432"}, "classId": {class}, "searchFilter": {q.Text}, "index": {strconv.Itoa(q.Offset)}, "pageSize": {"12"}, "sortField": {order}, "sortOrder": {"desc"}}
	if q.MC != "" {
		params.Set("gameVersion", q.MC)
	}
	if q.Category != "" {
		if _, e := strconv.ParseUint(q.Category, 10, 32); e != nil {
			return Page{}, ErrInvalid
		}
		params.Set("categoryId", q.Category)
	}
	if q.Loader != "" {
		params.Set("modLoaderType", map[string]string{"forge": "1", "fabric": "4", "quilt": "5", "neoforge": "6"}[q.Loader])
	}
	var data struct {
		Pagination struct{ TotalCount int }
		Data       []struct {
			ID            int
			Name, Summary string
			Authors       []struct{ Name string }
			Logo          struct{ ThumbnailURL string }
			DownloadCount float64
		}
	}
	err := read(ctx, "https://api.curseforge.com/v1/mods/search?"+params.Encode(), cf.Key, &data)
	p := Page{Items: []Item{}, Total: data.Pagination.TotalCount}
	for _, h := range data.Data {
		i := Item{ID: strconv.Itoa(h.ID), Kind: q.Kind, Source: "curseforge", Title: h.Name, Icon: h.Logo.ThumbnailURL, Description: h.Summary, Downloads: int64(h.DownloadCount)}
		if len(h.Authors) > 0 {
			i.Author = h.Authors[0].Name
		}
		if i.Valid() {
			p.Items = append(p.Items, i)
		}
	}
	return p, err
}
