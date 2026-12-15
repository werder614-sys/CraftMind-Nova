package install

import (
	"context"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var Client = &http.Client{Timeout: 5 * time.Minute}

func get(ctx context.Context, u string) (io.ReadCloser, error) {
	r, e := http.NewRequestWithContext(ctx, "GET", u, nil)
	if e != nil {
		return nil, e
	}
	r.Header.Set("User-Agent", "CraftmindNova/0.2.0 (development prototype)")
	s, e := Client.Do(r)
	if e != nil {
		return nil, e
	}
	if s.StatusCode != 200 {
		s.Body.Close()
		return nil, fmt.Errorf("HTTP %d: %s", s.StatusCode, u)
	}
	return s.Body, nil
}
func JSON(ctx context.Context, u string, v any) error {
	b, e := get(ctx, u)
	if e != nil {
		return e
	}
	defer b.Close()
	return json.NewDecoder(io.LimitReader(b, 64<<20)).Decode(v)
}
func Search(ctx context.Context, q string, v any) error {
	return JSON(ctx, "https://api.modrinth.com/v2/search?"+url.Values{"query": {q}, "facets": {`[["project_type:mod"]]`}, "limit": {"20"}}.Encode(), v)
}
func Versions(ctx context.Context, id string, v any) error {
	return JSON(ctx, "https://api.modrinth.com/v2/project/"+url.PathEscape(id)+"/version", v)
}

type File struct {
	URL, SHA1, Path string
	Size            int64
}

func safe(root, p string) (string, error) {
	if !filepath.IsLocal(filepath.FromSlash(p)) || strings.ContainsAny(p, `\:`) {
		return "", fmt.Errorf("unsafe path %q", p)
	}
	return filepath.Join(root, filepath.FromSlash(p)), nil
}
func Download(ctx context.Context, root, p, u, hash string, size int64) error {
	dst, e := safe(root, p)
	if e != nil {
		return e
	}
	check := func(r io.Reader) (bool, error) {
		h := sha1.New()
		var w io.Writer = h
		h2 := sha512.New()
		if len(hash) == 128 {
			w = h2
		}
		n, e := io.Copy(w, r)
		sum := hex.EncodeToString(h.Sum(nil))
		if len(hash) == 128 {
			sum = hex.EncodeToString(h2.Sum(nil))
		}
		return (hash == "" || strings.EqualFold(hash, sum)) && (size <= 0 || n == size), e
	}
	if f, e := os.Open(dst); e == nil {
		ok, _ := check(f)
		f.Close()
		if ok && hash != "" {
			return nil
		}
	}
	if e = os.MkdirAll(filepath.Dir(dst), 0755); e != nil {
		return e
	}
	b, e := get(ctx, u)
	if e != nil {
		return e
	}
	defer b.Close()
	f, e := os.CreateTemp(filepath.Dir(dst), ".download-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	ok, e := check(io.TeeReader(b, f))
	if e != nil {
		return e
	}
	if !ok {
		return fmt.Errorf("integrity failure: %s", p)
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), dst)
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
	Name, URL string
	Rules     []Rule
	Downloads struct {
		Artifact    File
		Classifiers map[string]File
	}
	Natives map[string]string
}
type Profile struct {
	ID          string
	Downloads   struct{ Client File }
	AssetIndex  File
	Libraries   []Library
	JavaVersion struct{ MajorVersion int }
	Logging     struct{ Client struct{ File File } }
}

func allowed(r []Rule) bool {
	ok := len(r) == 0
	for _, x := range r {
		if len(x.Features) > 0 || x.OS.Arch != "" && x.OS.Arch != "x86_64" || x.OS.Version != "" || x.OS.Name != "" && x.OS.Name != "windows" {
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
	suffix := ""
	if len(a) == 4 {
		suffix = "-" + a[3]
	}
	return strings.ReplaceAll(a[0], ".", "/") + "/" + a[1] + "/" + a[2] + "/" + a[1] + "-" + a[2] + suffix + ".jar", nil
}
func libs(ctx context.Context, root string, ls []Library) error {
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
			f = File{Path: p, URL: strings.TrimRight(l.URL, "/") + "/" + p}
		}
		if f.URL != "" {
			if e := Download(ctx, root, "libraries/"+f.Path, f.URL, f.SHA1, f.Size); e != nil {
				return e
			}
		}
		if n := l.Natives["windows"]; n != "" {
			f = l.Downloads.Classifiers[strings.ReplaceAll(n, "${arch}", "64")]
			if f.URL != "" {
				if e := Download(ctx, root, "libraries/"+f.Path, f.URL, f.SHA1, f.Size); e != nil {
					return e
				}
			}
		}
	}
	return nil
}

var ident = regexp.MustCompile(`^[A-Za-z0-9._+-]+$`)

func valid(s string) bool { return ident.MatchString(s) && s != "." && s != ".." }
func Vanilla(ctx context.Context, root, id string) error {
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
		if e = Download(ctx, root, p, v.URL, v.SHA1, 0); e != nil {
			return e
		}
		b, e := os.ReadFile(filepath.Join(root, p))
		if e != nil {
			return e
		}
		var x Profile
		if e = json.Unmarshal(b, &x); e != nil {
			return e
		}
		if e = Download(ctx, root, "versions/"+id+"/"+id+".jar", x.Downloads.Client.URL, x.Downloads.Client.SHA1, x.Downloads.Client.Size); e != nil {
			return e
		}
		if e = libs(ctx, root, x.Libraries); e != nil {
			return e
		}
		var idx struct{ ID string }
		_ = idx
		var raw struct{ AssetIndex struct{ ID string } }
		json.Unmarshal(b, &raw)
		if !valid(raw.AssetIndex.ID) {
			return fmt.Errorf("invalid asset index")
		}
		p = "assets/indexes/" + raw.AssetIndex.ID + ".json"
		if e = Download(ctx, root, p, x.AssetIndex.URL, x.AssetIndex.SHA1, x.AssetIndex.Size); e != nil {
			return e
		}
		b, e = os.ReadFile(filepath.Join(root, p))
		if e != nil {
			return e
		}
		var a struct {
			Objects map[string]struct {
				Hash string
				Size int64
			}
		}
		if e = json.Unmarshal(b, &a); e != nil {
			return e
		}
		for _, o := range a.Objects {
			if len(o.Hash) != 40 {
				return fmt.Errorf("invalid asset hash")
			}
			if _, e = hex.DecodeString(o.Hash); e != nil {
				return e
			}
			p = o.Hash[:2] + "/" + o.Hash
			if e = Download(ctx, root, "assets/objects/"+p, "https://resources.download.minecraft.net/"+p, o.Hash, o.Size); e != nil {
				return e
			}
		}
		return nil
	}
	return fmt.Errorf("unknown version %s", id)
}
func Loader(ctx context.Context, root, mc, kind, ver string) error {
	if !valid(mc) || !valid(ver) {
		return fmt.Errorf("invalid version")
	}
	base := ""
	switch kind {
	case "fabric":
		base = "https://meta.fabricmc.net/v2"
	case "quilt":
		base = "https://meta.quiltmc.org/v3"
	default:
		return fmt.Errorf("loader %s not implemented", kind)
	}
	var raw json.RawMessage
	if e := JSON(ctx, base+"/versions/loader/"+url.PathEscape(mc)+"/"+url.PathEscape(ver)+"/profile/json", &raw); e != nil {
		return e
	}
	var p Profile
	if e := json.Unmarshal(raw, &p); e != nil {
		return e
	}
	if !valid(p.ID) {
		return fmt.Errorf("invalid profile ID")
	}
	if e := libs(ctx, root, p.Libraries); e != nil {
		return e
	}
	d := filepath.Join(root, "versions", p.ID)
	if e := os.MkdirAll(d, 0755); e != nil {
		return e
	}
	return os.WriteFile(filepath.Join(d, p.ID+".json"), raw, 0644)
}
