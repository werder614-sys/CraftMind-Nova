package content

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

var ErrMissing = errors.New("Проект или версия не найдены на Modrinth.")

// Probe only headers. Never fetch a mod body during analysis.
func (Modrinth) Available(ctx context.Context, f File) error {
	if !strings.HasPrefix(f.URL, "https://cdn.modrinth.com/data/") {
		return ErrInvalid
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, f.URL, nil)
	if err != nil {
		return ErrInvalid
	}
	req.Header.Set("User-Agent", "CraftMind-Nova/0.6.0 (github.com/werder614-sys/CraftMind-Nova)")
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 || resp.StatusCode == 410 {
		return ErrMissing
	}
	if resp.StatusCode != 200 || resp.ContentLength >= 0 && resp.ContentLength != f.Size {
		return ErrInvalid
	}
	return nil
}

type Edge struct {
	ID   string `json:"project_id"`
	Pin  string `json:"version_id"`
	Kind string `json:"dependency_type"`
}
type File struct {
	Filename, URL string
	Size          int64
	Primary       bool
	Hashes        struct{ SHA512 string }
}
type Version struct {
	ID           string
	Project      string   `json:"project_id"`
	Number       string   `json:"version_number"`
	Type         string   `json:"version_type"`
	Date         string   `json:"date_published"`
	Games        []string `json:"game_versions"`
	Loaders      []string
	Dependencies []Edge
	Files        []File
}
type Project struct {
	ID, Title, Slug string
	Icon            string `json:"icon_url"`
	Kind            string `json:"project_type"`
	Client          string `json:"client_side"`
	Server          string `json:"server_side"`
	Categories      []string
	Versions        []Version `json:"-"`
}

func (v Version) Artifact() (File, bool) {
	for _, f := range v.Files {
		if !f.Primary && len(v.Files) > 1 {
			continue
		}
		sum, err := hex.DecodeString(f.Hashes.SHA512)
		u, e := url.Parse(f.URL)
		if err == nil && len(sum) == 64 && e == nil && u.Scheme == "https" && u.Host == "cdn.modrinth.com" && u.User == nil && strings.HasPrefix(u.Path, "/data/"+v.Project+"/") && !strings.Contains(u.Path, "..") && f.Size > 0 && f.Size <= 1<<30 && !strings.ContainsAny(f.Filename, "/\\:\x00") && strings.HasSuffix(strings.ToLower(f.Filename), ".jar") {
			return f, true
		}
	}
	return File{}, false
}

// Fetch metadata only. File contents are fetched after plan confirmation.
func (Modrinth) Project(ctx context.Context, id, mc string) (Project, error) {
	var p Project
	if !ident.MatchString(id) || mc == "" || !filter.MatchString(mc) {
		return p, ErrInvalid
	}
	if err := read(ctx, origin+"project/"+id, "", &p); err != nil {
		return p, err
	}
	if p.ID != id || p.Kind != "mod" || p.Title == "" {
		return p, ErrInvalid
	}
	games, _ := json.Marshal([]string{mc})
	var versions []Version
	if err := read(ctx, origin+"project/"+id+"/version?game_versions="+url.QueryEscape(string(games)), "", &versions); err != nil {
		return p, err
	}
	for _, v := range versions {
		if v.Project != id || !ident.MatchString(v.ID) || !slices.Contains(v.Games, mc) {
			return p, ErrInvalid
		}
		p.Versions = append(p.Versions, v)
	}
	return p, nil
}
func (Modrinth) VersionProject(ctx context.Context, id string) (string, error) {
	var v Version
	if !ident.MatchString(id) {
		return "", ErrInvalid
	}
	if err := read(ctx, origin+"version/"+id, "", &v); err != nil {
		return "", err
	}
	if v.ID != id || !ident.MatchString(v.Project) {
		return "", ErrInvalid
	}
	return v.Project, nil
}
