package content

import (
	"context"
	"encoding/hex"

	"errors"
	"net/http"
	"net/url"
	"strconv"

	"strings"
	"time"
)

var ErrMissing = errors.New("Проект или версия не найдены на Modrinth.")

// Probe only headers. Never fetch a mod body during analysis.
var checks Memo[bool]

func (Modrinth) Available(ctx context.Context, f File) error {
	_, err := checks.Get(ctx, f.URL+"#"+f.Hashes.SHA512+":"+strconv.FormatInt(f.Size, 10), 2048, func() (bool, error) { return true, probe(ctx, f) })
	return err
}
func probe(ctx context.Context, f File) error {
	if !strings.HasPrefix(f.URL, "https://cdn.modrinth.com/data/") {
		return ErrInvalid
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, f.URL, nil)
	if err != nil {
		return ErrInvalid
	}
	req.Header.Set("User-Agent", "CraftMind-Nova/0.7.0-dev (github.com/werder614-sys/CraftMind-Nova)")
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
	Range string `json:"version_range,omitempty"`
	ID    string `json:"project_id"`
	Pin   string `json:"version_id"`
	Kind  string `json:"dependency_type"`
}
type File struct {
	Filename, URL string
	Size          int64
	Primary       bool
	Hashes        struct{ SHA512 string }
}
type Version struct {
	LoaderRange  string `json:"loader_range,omitempty"`
	ID           string
	Project      string   `json:"project_id"`
	Number       string   `json:"version_number"`
	Type         string   `json:"version_type"`
	Date         string   `json:"date_published"`
	Games        []string `json:"game_versions"`
	Loaders      []string
	Changelog    string
	Dependencies []Edge
	Files        []File
}
type Project struct {
	SourceURL                                string `json:"source_url"`
	ID, Title, Slug, Description, Body, Team string
	Downloads                                int64
	Games                                    []string `json:"game_versions"`
	Loaders                                  []string
	Gallery                                  []struct{ URL, Title, Description string }
	Icon                                     string `json:"icon_url"`
	Kind                                     string `json:"project_type"`
	Client                                   string `json:"client_side"`
	Server                                   string `json:"server_side"`
	Categories                               []string
	Versions                                 []Version `json:"-"`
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

var projects Memo[Project]
var histories Memo[[]Version]
var owners Memo[string]

func validMod(p Project) bool {
	return p.Kind == "mod" && ident.MatchString(p.ID) && p.Title != "" && p.Client != ""
}

func Metadata(ctx context.Context, id string) (Project, error) {
	if !ident.MatchString(id) {
		return Project{}, ErrInvalid
	}
	return projects.Get(ctx, id, 300, func() (Project, error) {
		var p Project
		if err := read(ctx, origin+"project/"+id, "", &p); err != nil {
			return p, err
		}
		if !validMod(p) || p.ID != id {
			return p, ErrInvalid
		}
		return p, nil
	})
}

func History(ctx context.Context, id string) ([]Version, error) {
	if !ident.MatchString(id) {
		return nil, ErrInvalid
	}
	return histories.Get(ctx, id, 300, func() ([]Version, error) {
		var vs []Version
		if err := read(ctx, origin+"project/"+id+"/version", "", &vs); err != nil {
			return nil, err
		}
		if len(vs) == 0 {
			return nil, ErrInvalid
		}
		for _, v := range vs {
			if v.Project != id || !ident.MatchString(v.ID) || len(v.Games) == 0 || len(v.Loaders) == 0 || v.Number == "" || len(v.Files) == 0 {
				return nil, ErrInvalid
			}
		}
		return vs, nil
	})
}

func (Modrinth) Project(ctx context.Context, id, mc string) (Project, error) {
	p, err := Metadata(ctx, id)
	if err != nil {
		return p, err
	}
	p.Versions, err = History(ctx, id)
	if err != nil {
		return p, err
	}
	if mc != "" {
		p = ForGame(p, mc)
	}
	return p, nil
}
func ForGame(p Project, mc string) Project {
	all := p.Versions
	p.Versions = nil
	for _, v := range all {
		for _, game := range v.Games {
			if game == mc {
				p.Versions = append(p.Versions, v)
				break
			}
		}
	}
	return p
}
func (Modrinth) VersionProject(ctx context.Context, id string) (string, error) {
	return owners.Get(ctx, id, 2048, func() (string, error) { return versionOwner(ctx, id) })
}
func versionOwner(ctx context.Context, id string) (string, error) {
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
