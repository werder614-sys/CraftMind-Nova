package install

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const Version = "0.2.4-reconstructed.1"
const maxMetadata = 64 << 20

var Client = &http.Client{
	Timeout: 5 * time.Minute,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !providerURL(req.URL.String()) {
			return fmt.Errorf("unexpected redirect from download provider")
		}
		return nil
	},
}

// URLs obtained from third-party metadata must resolve to known providers.
func providerURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" {
		return false
	}
	switch strings.ToLower(u.Host) {
	case "piston-meta.mojang.com", "piston-data.mojang.com", "launchermeta.mojang.com", "launcher.mojang.com",
		"resources.download.minecraft.net", "libraries.minecraft.net", "meta.fabricmc.net", "maven.fabricmc.net",
		"meta.quiltmc.org", "maven.quiltmc.org", "repo.maven.apache.org", "repo1.maven.org", "api.modrinth.com", "cdn.modrinth.com":
		return true
	}
	return false
}

func get(ctx context.Context, u string) (*http.Response, error) {
	return request(ctx, http.MethodGet, u)
}

func request(ctx context.Context, method, u string) (*http.Response, error) {
	r, e := http.NewRequestWithContext(ctx, method, u, nil)
	if e != nil {
		return nil, e
	}
	r.Header.Set("User-Agent", "CraftmindNova/"+Version+" (github.com/werder614-sys/CraftMind-Nova)")
	s, e := Client.Do(r)
	if e != nil {
		return nil, e
	}
	if s.StatusCode != 200 {
		s.Body.Close()
		return nil, fmt.Errorf("%s returned HTTP %d", r.URL.Hostname(), s.StatusCode)
	}
	return s, nil
}
func JSON(ctx context.Context, u string, v any) error {
	b, e := get(ctx, u)
	if e != nil {
		return e
	}
	defer b.Body.Close()
	data, e := io.ReadAll(io.LimitReader(b.Body, maxMetadata+1))
	if e != nil {
		return e
	}
	if len(data) > maxMetadata {
		return fmt.Errorf("metadata exceeds size limit")
	}
	return json.Unmarshal(data, v)
}
func Search(ctx context.Context, q string, v any) error {
	return JSON(ctx, "https://api.modrinth.com/v2/search?"+url.Values{"query": {q}, "facets": {`[["project_type:mod"]]`}, "limit": {"20"}}.Encode(), v)
}
func Versions(ctx context.Context, id string, v any) error {
	return JSON(ctx, "https://api.modrinth.com/v2/project/"+url.PathEscape(id)+"/version", v)
}

type File struct {
	ID, URL, SHA1, Path string
	Size                int64
}

type Manifest struct {
	Versions []struct{ ID, Type, URL, SHA1 string }
}

func Catalog(ctx context.Context) (Manifest, error) {
	var m Manifest
	e := JSON(ctx, "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json", &m)
	return m, e
}

type Rule struct {
	Action   string
	OS       struct{ Name, Arch, Version string }
	Features map[string]bool
}
type Library struct {
	Name, URL, SHA1 string
	Size            int64
	Rules           []Rule
	Downloads       struct {
		Artifact    File
		Classifiers map[string]File
	}
	Natives map[string]string
}
type Profile struct {
	ID, InheritsFrom string
	Downloads        struct{ Client File }
	AssetIndex       File
	Libraries        []Library
	JavaVersion      struct{ MajorVersion int }
	Logging          struct{ Client struct{ File File } }
}

func allowed(r []Rule) bool {
	ok := len(r) == 0
	for _, x := range r {
		if len(x.Features) > 0 || x.OS.Arch != "" && x.OS.Arch != "x86_64" && x.OS.Arch != "amd64" || x.OS.Version != "" || x.OS.Name != "" && x.OS.Name != "windows" {
			continue
		}
		ok = x.Action == "allow"
	}
	return ok
}
func maven(n string) (string, error) {
	a := strings.Split(n, ":")
	if len(a) < 3 || len(a) > 4 {
		return "", fmt.Errorf("invalid coordinate %s", n)
	}
	for _, part := range a {
		if !valid(part) {
			return "", fmt.Errorf("invalid Maven coordinate %q", n)
		}
	}
	suffix := ""
	if len(a) == 4 {
		suffix = "-" + a[3]
	}
	return strings.ReplaceAll(a[0], ".", "/") + "/" + a[1] + "/" + a[2] + "/" + a[1] + "-" + a[2] + suffix + ".jar", nil
}
func (plan *plan) libs(ls []Library) error {
	for _, l := range ls {
		if !allowed(l.Rules) {
			continue
		}
		f := l.Downloads.Artifact
		if f.URL == "" && l.URL != "" {
			p, e := maven(l.Name)
			if e != nil {
				return e
			}
			f = File{Path: p, URL: strings.TrimRight(l.URL, "/") + "/" + p, SHA1: l.SHA1, Size: l.Size}
		}
		if f.URL != "" {
			if e := plan.add(transfer{"libraries/" + f.Path, f.URL, f.SHA1, f.Size}); e != nil {
				return e
			}
		}
		if n := l.Natives["windows"]; n != "" {
			f = l.Downloads.Classifiers[strings.ReplaceAll(n, "${arch}", "64")]
			if f.URL != "" {
				if e := plan.add(transfer{"libraries/" + f.Path, f.URL, f.SHA1, f.Size}); e != nil {
					return e
				}
			}
		}
	}
	return nil
}

var ident = regexp.MustCompile(`^[A-Za-z0-9._+-]+$`)

func valid(s string) bool { return ident.MatchString(s) && validName(s) }
func Vanilla(ctx context.Context, root, id string) error {
	return runPlan(ctx, root, nil, func(p *plan) error { return p.vanilla(ctx, id) })
}

func (plan *plan) metadata(ctx context.Context, t transfer, dest any) error {
	if !providerURL(t.url) || len(t.digest) != 40 || t.size > maxMetadata {
		return fmt.Errorf("invalid metadata for %s", t.path)
	}
	if err := t.ensure(ctx, plan.root, maxMetadata); err != nil {
		return err
	}
	data, err := readSmall(plan.root, t.path, maxMetadata)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dest)
}

func (plan *plan) vanilla(ctx context.Context, id string) error {
	if !valid(id) {
		return fmt.Errorf("invalid version")
	}
	m, e := Catalog(ctx)
	if e != nil {
		return e
	}
	for _, v := range m.Versions {
		if v.ID != id {
			continue
		}
		p := "versions/" + id + "/" + id + ".json"
		var x Profile
		if e = plan.metadata(ctx, transfer{p, v.URL, v.SHA1, 0}, &x); e != nil {
			return e
		}
		if x.ID != id {
			return fmt.Errorf("unexpected game profile %q", x.ID)
		}
		client := x.Downloads.Client
		if e = plan.add(transfer{"versions/" + id + "/" + id + ".jar", client.URL, client.SHA1, client.Size}); e != nil {
			return e
		}
		if e = plan.libs(x.Libraries); e != nil {
			return e
		}
		if !valid(x.AssetIndex.ID) {
			return fmt.Errorf("invalid asset index")
		}
		p = "assets/indexes/" + x.AssetIndex.ID + ".json"
		var a struct {
			Objects map[string]struct {
				Hash string
				Size int64
			}
		}
		if e = plan.metadata(ctx, transfer{p, x.AssetIndex.URL, x.AssetIndex.SHA1, x.AssetIndex.Size}, &a); e != nil {
			return e
		}
		if a.Objects == nil {
			return fmt.Errorf("missing asset list")
		}
		for _, o := range a.Objects {
			if len(o.Hash) != 40 {
				return fmt.Errorf("invalid asset hash")
			}
			if _, e = hex.DecodeString(o.Hash); e != nil {
				return e
			}
			p = o.Hash[:2] + "/" + o.Hash
			if e = plan.add(transfer{"assets/objects/" + p, "https://resources.download.minecraft.net/" + p, o.Hash, o.Size}); e != nil {
				return e
			}
		}
		return nil
	}
	return fmt.Errorf("unknown version %s", id)
}
func Loader(ctx context.Context, root, mc, kind, ver string) error {
	return runPlan(ctx, root, nil, func(p *plan) error { return p.loader(ctx, mc, kind, ver) })
}

func loaderBase(kind string) (string, error) {
	switch kind {
	case "fabric":
		return "https://meta.fabricmc.net/v2", nil
	case "quilt":
		return "https://meta.quiltmc.org/v3", nil
	default:
		return "", fmt.Errorf("loader %s not implemented", kind)
	}
}

func (plan *plan) loader(ctx context.Context, mc, kind, ver string) error {
	if !valid(mc) || !valid(ver) {
		return fmt.Errorf("invalid version")
	}
	base, err := loaderBase(kind)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	if e := JSON(ctx, base+"/versions/loader/"+url.PathEscape(mc)+"/"+url.PathEscape(ver)+"/profile/json", &raw); e != nil {
		return e
	}
	var p Profile
	if e := json.Unmarshal(raw, &p); e != nil {
		return e
	}
	if !valid(p.ID) || p.ID == mc || p.InheritsFrom != mc {
		return fmt.Errorf("invalid profile ID")
	}
	if e := plan.libs(p.Libraries); e != nil {
		return e
	}
	plan.profile = raw
	plan.profilePath = "versions/" + p.ID + "/" + p.ID + ".json"
	return nil
}
