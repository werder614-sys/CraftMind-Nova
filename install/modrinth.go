package install

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

type modFile struct {
	Filename, URL string
	Size          int64
	Primary       bool
	Hashes        struct{ SHA512, SHA1 string }
}

type modRelease struct {
	Type      string    `json:"version_type"`
	Games     []string  `json:"game_versions"`
	Published time.Time `json:"date_published"`
	Loaders   []string
	Files     []modFile
}

func (r modRelease) jar() (modFile, bool) {
	for _, file := range r.Files {
		if file.Primary || len(r.Files) == 1 {
			if validName(file.Filename) && strings.HasSuffix(strings.ToLower(file.Filename), ".jar") &&
				strings.HasPrefix(file.URL, "https://cdn.modrinth.com/") && file.Size > 0 &&
				(len(file.Hashes.SHA512) == 128 || (file.Hashes.SHA512 == "" && len(file.Hashes.SHA1) == 40)) {
				return file, true
			}
		}
	}
	return modFile{}, false
}

// Prefer the compatible release already on disk. A newer provider listing
// must not silently add a second version to a player's mods folder.
func (p *plan) mod(ctx context.Context, dir, mc, project string) (pinnedMod, error) {
	query := url.Values{"loaders": {`["fabric"]`}, "game_versions": {`["` + mc + `"]`}}
	var releases []modRelease
	if err := JSON(ctx, "https://api.modrinth.com/v2/project/"+project+"/version?"+query.Encode(), &releases); err != nil {
		return pinnedMod{}, fmt.Errorf("Modrinth %s: %w", project, err)
	}
	if err := checkPath(p.root, dir); err != nil {
		return pinnedMod{}, err
	}
	entries, err := fs.ReadDir(p.root.FS(), dir)
	if err != nil && !os.IsNotExist(err) {
		return pinnedMod{}, err
	}
	existing := ""
	for _, entry := range entries {
		name := strings.ToLower(entry.Name())
		if strings.HasPrefix(name, project+"-") && strings.HasSuffix(name, ".jar") {
			if existing != "" {
				return pinnedMod{}, fmt.Errorf("multiple %s jars in %s", project, dir)
			}
			existing = entry.Name()
		}
	}
	var selected modFile
	var newest time.Time
	for _, r := range releases {
		if r.Type != "release" || !slices.Contains(r.Games, mc) || !slices.Contains(r.Loaders, "fabric") {
			continue
		}
		f, ok := r.jar()
		if !ok || (existing != "" && existing != f.Filename) {
			continue
		}
		if selected.Filename == "" || r.Published.After(newest) {
			selected, newest = f, r.Published
		}
	}
	if selected.Filename == "" {
		if existing != "" {
			return pinnedMod{}, fmt.Errorf("cannot safely replace existing %s mod in %s", project, dir)
		}
		return pinnedMod{}, fmt.Errorf("no compatible release of %s for Minecraft %s / Fabric", project, mc)
	}
	hash := selected.Hashes.SHA512
	if hash == "" {
		hash = selected.Hashes.SHA1
	}
	return pinnedMod{selected.Filename, selected.URL, hash, selected.Size}, nil
}

type pinnedMod struct {
	Path, URL, Digest string
	Size              int64
}

func (p *plan) preset(ctx context.Context, dir, mc string, cached bool) error {
	key := fmt.Sprintf("cache/presets/%x.json", sha256.Sum256([]byte(dir+"\x00"+mc)))
	projects := []string{"fabric-api", "sodium"}
	var files []pinnedMod
	if cached {
		b, err := readSmall(p.root, key, 16<<10)
		if err != nil || json.Unmarshal(b, &files) != nil || len(files) != len(projects) {
			files = nil
		}
	}
	if files == nil {
		for _, project := range projects {
			f, err := p.mod(ctx, dir, mc, project)
			if err != nil {
				return err
			}
			files = append(files, f)
		}
		cached = false
	}
	for i, f := range files {
		if !validName(f.Path) || !strings.HasPrefix(f.Path, projects[i]+"-") || !strings.HasSuffix(f.Path, ".jar") ||
			!strings.HasPrefix(f.URL, "https://cdn.modrinth.com/") || f.Digest == "" || f.Size <= 0 {
			return fmt.Errorf("invalid preset record")
		}
		if err := p.add(transfer{dir + "/" + f.Path, f.URL, f.Digest, f.Size}); err != nil {
			return err
		}
	}
	if cached {
		return nil
	}
	b, _ := json.Marshal(files)
	return writeBytes(p.root, key, b)
}

func (p *plan) prepare(ctx context.Context, mc, loader, version, modsDir string) error {
	if err := p.vanilla(ctx, mc); err != nil {
		return err
	}
	if loader != "vanilla" {
		if err := p.loader(ctx, mc, loader, version); err != nil {
			return err
		}
	}
	if modsDir != "" {
		return p.preset(ctx, modsDir, mc, false)
	}
	return nil
}

// Demo restores the standalone v0.2.1 CLI layout. The browser uses instances.
func Demo(ctx context.Context, root string) error {
	return runPlan(ctx, root, nil, func(p *plan) error {
		return p.prepare(ctx, "1.21.1", "fabric", "0.16.10", "mods")
	})
}
