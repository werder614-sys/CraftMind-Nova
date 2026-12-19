package install

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"craftmind.local/nova/internal/javaruntime"
)

const Version = "0.7.0-dev"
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
		"meta.quiltmc.org", "maven.quiltmc.org", "repo.maven.apache.org", "repo1.maven.org", "api.modrinth.com", "cdn.modrinth.com",
		"maven.minecraftforge.net", "maven.neoforged.net":
		return true
	}
	return false
}

func get(ctx context.Context, u string) (*http.Response, error) {
	return request(ctx, http.MethodGet, u)
}

func openRequest(ctx context.Context, method, u string, offset int64) (*http.Response, error) {
	r, e := http.NewRequestWithContext(ctx, method, u, nil)
	if e != nil {
		return nil, e
	}
	r.Header.Set("User-Agent", "CraftmindNova/"+Version+" (github.com/werder614-sys/CraftMind-Nova)")
	if offset > 0 {
		r.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	r.Header.Set("Accept-Encoding", "identity")
	s, e := Client.Do(r)
	if e != nil {
		return nil, e
	}
	if s.StatusCode != 200 && !(offset > 0 && s.StatusCode == 206) {
		s.Body.Close()
		e = fmt.Errorf("%s returned HTTP %d", r.URL.Hostname(), s.StatusCode)
		if s.StatusCode == 416 && offset > 0 {
			return nil, errRange
		}
		if s.StatusCode == 408 || s.StatusCode == 429 || s.StatusCode >= 500 && s.StatusCode <= 599 {
			return nil, retryable{e, retryAfter(s.Header.Get("Retry-After"), time.Now())}
		}
		return nil, e
	}
	return s, nil
}
func readMetadata(ctx context.Context, u string, limit int64, decode func([]byte) error) error {
	return retry(ctx, "", func() error {
		b, e := openRequest(ctx, http.MethodGet, u, 0)
		if e != nil {
			return e
		}
		defer b.Body.Close()
		data, e := io.ReadAll(io.LimitReader(b.Body, limit+1))
		if e != nil {
			return e
		}
		if int64(len(data)) > limit {
			return fmt.Errorf("metadata exceeds size limit")
		}
		return decode(data)
	})
}
func JSON(ctx context.Context, u string, v any) error {
	return readMetadata(ctx, u, maxMetadata, func(data []byte) error {
		if !json.Valid(data) {
			return retryable{fmt.Errorf("invalid metadata response"), 0}
		}
		return json.Unmarshal(data, v)
	})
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
	Extract struct{ Exclude []string }
}

type JavaVersion = javaruntime.Requirement

type Profile struct {
	// Computed only by inherit. A downloaded profile cannot set its own trust boundary.
	BaseJVM                           int `json:"-"`
	ID, InheritsFrom, MainClass, Type string
	Downloads                         struct{ Client File }
	AssetIndex                        File
	Libraries                         []Library
	JavaVersion                       JavaVersion
	Arguments                         struct{ JVM, Game []json.RawMessage }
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
	_, err := plan.libraries(ls, Host())
	return err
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
	ctx = context.WithValue(ctx, retryKey{}, notice(plan.transferEvent))
	if err := t.ensure(ctx, plan.root, maxMetadata); err != nil {
		return err
	}
	data, err := readSmall(plan.root, t.path, maxMetadata)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dest)
}

func (p *plan) vanilla(ctx context.Context, id string) error {
	base, err := p.readBase(ctx, id, false)
	if err != nil {
		return err
	}
	if err = p.payload(ctx, base); err != nil {
		return err
	}
	return p.libs(base.Libraries)
}

func Loader(ctx context.Context, root, mc, kind, ver string) error {
	return runPlan(ctx, root, nil, func(p *plan) error {
		if isInstaller(kind) {
			if err := p.vanilla(ctx, mc); err != nil {
				return err
			}
		}
		return p.loader(ctx, mc, kind, ver)
	})
}

func (p *plan) loader(ctx context.Context, mc, kind, ver string) error {
	child, err := p.readLoader(ctx, mc, kind, ver, false)
	if err != nil {
		return err
	}
	return p.libs(child.Libraries)
}
