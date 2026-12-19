package install

import (
	"context"
	"craftmind.local/nova/internal/content"
	"fmt"
	"net/url"
)

var manifests content.Memo[[]string]

// Releases returns the release order published by Mojang.
func Releases(ctx context.Context) ([]string, error) {
	return manifests.Get(ctx, "mojang", 512, func() ([]string, error) { return releases(ctx) })
}
func releases(ctx context.Context) ([]string, error) {
	m, err := Catalog(ctx)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, v := range m.Versions {
		if v.Type == "release" && valid(v.ID) {
			ids = append(ids, v.ID)
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("no Minecraft releases in catalog")
	}
	return ids, nil
}

// LoaderVersions asks the loader's metadata service about this game version.
func LoaderVersions(ctx context.Context, mc, kind string) ([]string, error) {
	return manifests.Get(ctx, "loader/"+kind+"/"+mc, 512, func() ([]string, error) { return versions(ctx, mc, kind) })
}
func versions(ctx context.Context, mc, kind string) ([]string, error) {
	if !valid(mc) {
		return nil, fmt.Errorf("invalid Minecraft version")
	}
	if isInstaller(kind) {
		return installerVersions(ctx, mc, kind)
	}
	base, err := loaderBase(kind)
	if err != nil {
		return nil, err
	}
	var entries []struct {
		Loader struct {
			Version string
			Stable  bool
		}
	}
	if err := JSON(ctx, base+"/versions/loader/"+url.PathEscape(mc), &entries); err != nil {
		return nil, err
	}
	var stable, other []string
	seen := map[string]bool{}
	for _, entry := range entries {
		v := entry.Loader.Version
		if !valid(v) || seen[v] {
			continue
		}
		seen[v] = true
		if entry.Loader.Stable {
			stable = append(stable, v)
		} else {
			other = append(other, v)
		}
	}
	if entries == nil || len(entries) > 0 && len(seen) == 0 {
		return nil, fmt.Errorf("incomplete %s loader metadata", kind)
	}
	if len(seen) == 0 {
		return nil, fmt.Errorf("%w: no %s loader for Minecraft %s", content.ErrMissing, kind, mc)
	}
	return append(stable, other...), nil
}
