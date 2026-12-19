package install

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"craftmind.local/nova/internal/content"
)

type PackInfo struct{ ID, Source, Title, Author, Icon, ReleaseID, Number string }
type PackRequest struct {
	Root, Name, ReleaseID, JavaPath string
	Item                            content.Item
}
type packIndex struct {
	FormatVersion int
	Game          string
	Dependencies  map[string]string
	Files         []struct {
		Path      string
		Hashes    struct{ SHA512 string }
		FileSize  int64
		Downloads []string
		Env       struct{ Client string }
	}
}

var errPack = errors.New("Неподдерживаемый или небезопасный архив Modrinth.")

// The format defines destinations relative to the game directory. Protect
// launcher state, personal data and executable launch surfaces, not a list
// of known mod names or file formats.
func allowedPackPath(p string) bool {
	if safe(p) != nil || len(p) > 400 {
		return false
	}
	first, _, nested := strings.Cut(strings.ToLower(p), "/")
	switch first {
	case "instance.json", "collection.json", "wishlist.json", "builder.json", "changes.json", "saves", "screenshots", "logs", "crash-reports", "natives", "desktop.ini", "autorun.inf":
		return false
	case "mods", "config", "resourcepacks":
		if !nested {
			return false
		}
	}
	if strings.HasPrefix(first, ".nova") || strings.HasPrefix(first, ".download-") {
		return false
	}
	switch strings.ToLower(path.Ext(p)) {
	case ".exe", ".dll", ".bat", ".cmd", ".com", ".lnk", ".ps1", ".scr", ".msi", ".url", ".so", ".dylib":
		return false
	}
	return true
}

// Record every prefix, so case aliases and file-vs-directory collisions
// cannot change the extraction result on a case-insensitive filesystem.
type packTree map[string]string

func (tree packTree) add(name string) bool {
	if !allowedPackPath(name) {
		return false
	}
	for prefix := name; prefix != "."; prefix = path.Dir(prefix) {
		key := strings.ToUpper(prefix)
		entry := prefix
		if prefix != name {
			entry += "/"
		}
		if prev := tree[key]; prev != "" && prev != entry {
			return false
		}
		tree[key] = entry
	}
	return true
}

func packFiles(data []byte) (packIndex, map[string]*zip.File, error) {
	var idx packIndex
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) > 12000 {
		return idx, nil, errPack
	}
	var manifest *zip.File
	extra := map[string]*zip.File{}
	paths := packTree{}
	seen := map[string]bool{}
	var bytesTotal uint64
	for _, f := range z.File {
		if f.Mode()&os.ModeSymlink != 0 {
			return idx, nil, errPack
		}
		if f.FileInfo().IsDir() {
			if safe(strings.TrimSuffix(f.Name, "/")) != nil {
				return idx, nil, errPack
			}
			continue
		}
		if !f.Mode().IsRegular() || safe(f.Name) != nil || f.UncompressedSize64 > 64<<20 {
			return idx, nil, errPack
		}
		bytesTotal += f.UncompressedSize64
		if bytesTotal > 512<<20 || seen[strings.ToLower(f.Name)] {
			return idx, nil, errPack
		}
		seen[strings.ToLower(f.Name)] = true
		if f.Name == "modrinth.index.json" {
			manifest = f
			continue
		}
		dir, rel, _ := strings.Cut(f.Name, "/")
		if dir != "overrides" && dir != "client-overrides" {
			continue
		}
		if !paths.add(rel) {
			return idx, nil, fmt.Errorf("Неподдерживаемый путь модпака %q", rel)
		}
		if extra[rel] == nil || dir == "client-overrides" {
			extra[rel] = f
		}
	}
	if manifest == nil || manifest.UncompressedSize64 > 8<<20 {
		return idx, nil, errPack
	}
	r, err := manifest.Open()
	if err != nil {
		return idx, nil, errPack
	}
	defer r.Close()
	raw, err := io.ReadAll(io.LimitReader(r, 8<<20+1))
	if err != nil || len(raw) > 8<<20 || json.Unmarshal(raw, &idx) != nil || idx.FormatVersion != 1 || idx.Game != "minecraft" || len(idx.Files) > 5000 {
		return idx, nil, errPack
	}
	return idx, extra, nil
}

func (idx packIndex) settings(r PackRequest) (Request, error) {
	config := Request{Root: r.Root, Name: r.Name, MC: idx.Dependencies["minecraft"], Loader: "vanilla", JavaPath: r.JavaPath}
	for key, v := range idx.Dependencies {
		if key == "minecraft" {
			continue
		}
		loader := map[string]string{"fabric-loader": "fabric", "quilt-loader": "quilt", "forge": "forge", "neoforge": "neoforge"}[key]
		if loader == "" || config.Loader != "vanilla" {
			return config, errPack
		}
		config.Loader, config.Version = loader, v
	}
	return config, config.Validate()
}

func (idx packIndex) payloads(dir string, extra map[string]*zip.File) ([]transfer, error) {
	tree := packTree{}
	for name := range extra {
		if !tree.add(name) {
			return nil, errPack
		}
	}
	var files []transfer
	manifest := map[string]bool{}
	var total int64
	for _, f := range idx.Files {
		switch f.Env.Client {
		case "unsupported", "optional":
			continue
		case "", "required":
		default:
			return nil, errPack
		}
		key := strings.ToUpper(f.Path)
		if !tree.add(f.Path) || manifest[key] || f.FileSize <= 0 || f.FileSize > maxFileSize || len(f.Hashes.SHA512) != 128 {
			return nil, errPack
		}
		manifest[key] = true
		if extra[f.Path] != nil {
			continue
		}
		total += f.FileSize
		if total > 8<<30 {
			return nil, errPack
		}

		var src string
		for _, u := range f.Downloads {
			if strings.HasPrefix(u, "https://cdn.modrinth.com/") && providerURL(u) {
				src = u
				break
			}
		}
		if src == "" {
			return nil, errors.New("Сборка требует файл вне поддерживаемого CDN Modrinth.")
		}
		t := transfer{dir + "/" + f.Path, src, f.Hashes.SHA512, f.FileSize}
		if t.validate() != nil {
			return nil, errPack
		}
		files = append(files, t)
	}
	return files, nil
}

func installOverride(ctx context.Context, root *os.Root, name string, f *zip.File) error {
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	return atomicWrite(root, name, func(out io.Writer) error {
		n, err := io.Copy(out, io.LimitReader(contextReader{ctx, in}, int64(f.UncompressedSize64)+1))
		if err != nil {
			return err
		}
		if uint64(n) != f.UncompressedSize64 {
			return errPack
		}
		return ctx.Err()
	})
}

// InstallPack only publishes a fresh instance after the complete client is ready.
// The shared game cache may retain verified downloads on cancel.
func InstallPack(ctx context.Context, r PackRequest, report func(Progress)) error {
	if err := validateRoot(r.Root); err != nil {
		return err
	}
	if !validInstanceName(r.Name) {
		return errors.New("invalid instance name")
	}
	i := r.Item
	if !i.Valid() || i.Source != "modrinth" || i.Kind != "modpack" {
		return content.ErrInvalid
	}
	root, err := openRoot(r.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	dst := "instances/" + r.Name
	if err = checkPath(root, dst); err != nil {
		return err
	}
	if _, err = root.Lstat(dst); !os.IsNotExist(err) {
		return errors.New("Сборка уже существует. Выберите другое название.")
	}
	if report != nil {
		report(Progress{Phase: "preparing", Path: "Modrinth · " + i.Title})
	}
	a, err := content.Resolve(ctx, i.ID, r.ReleaseID)
	if err != nil {
		return err
	}
	return unpack(ctx, root, r, a, report)
}

func packCache(f transfer) string {
	if strings.HasSuffix(strings.ToLower(f.path), ".jar") {
		return "cache/collection/" + f.digest + ".jar"
	}
	return "cache/modpack-files/" + f.digest
}

func unpack(ctx context.Context, root *os.Root, r PackRequest, a content.Archive, report func(Progress)) error {
	archive := "cache/modpacks/" + a.SHA512 + ".mrpack"
	t := transfer{archive, a.URL, a.SHA512, a.Size}
	p := &plan{report: report, progress: Progress{Phase: "preparing"}}
	ctx = context.WithValue(ctx, retryKey{}, notice(p.transferEvent))
	if err := t.ensure(ctx, root, 128<<20); err != nil {
		return err
	}
	data, err := readSmall(root, archive, 128<<20)
	if err != nil {
		return err
	}
	sum := sha512.Sum512(data)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), a.SHA512) {
		return errPack
	}
	idx, extra, err := packFiles(data)
	if err != nil {
		return err
	}
	config, err := idx.settings(r)
	if err != nil {
		return err
	}
	stage := ".pack-" + rand.Text()
	files, err := idx.payloads(stage, extra)
	if err != nil {
		return err
	}
	i := r.Item
	info := &PackInfo{ID: i.ID, Source: i.Source, Title: i.Title, Author: i.Author, Icon: i.Icon, ReleaseID: r.ReleaseID, Number: a.Number}
	record := Instance{Name: r.Name, MC: config.MC, Loader: config.Loader, Version: config.Version, Status: "installed", Pack: info}
	// Cache by content, never hardlink mutable client files to the shared cache.
	var downloads []transfer
	seen := map[string]bool{}
	for _, f := range files {
		f.path = packCache(f)
		if !seen[f.path] {
			seen[f.path] = true
			downloads = append(downloads, f)
		}
	}
	return publishClient(ctx, root, config, stage, downloads, record, report, func() error {
		for _, f := range files {
			if e := copyChecked(ctx, root, packCache(f), f.path, f.digest); e != nil {
				return e
			}
		}
		for name, file := range extra {
			if err := installOverride(ctx, root, stage+"/"+name, file); err != nil {
				return err
			}
		}
		return nil
	})
}

// publishClient exposes the instance only after every transfer and sidecar succeeds.
func publishClient(ctx context.Context, root *os.Root, config Request, stage string, files []transfer, record Instance, report func(Progress), finalize func() error) error {
	var err error
	if err = root.Mkdir(stage, 0700); err != nil {
		return err
	}
	defer root.RemoveAll(stage)
	if err = ensureInstanceDirs(root, stage); err != nil {
		return err
	}
	err = withPlan(ctx, root, report, func(p *plan) error {
		p.javaPath = config.JavaPath
		if e := p.prepare(ctx, config.MC, config.Loader, config.Version, ""); e != nil {
			return e
		}
		for _, f := range files {
			if e := p.add(f); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err = finalize(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	if err = writeBytes(root, stage+"/instance.json", raw); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	target := "instances/" + config.Name
	if err = checkPath(root, target); err != nil {
		return err
	}
	if err = root.MkdirAll("instances", 0755); err != nil {
		return err
	}
	if _, err = root.Lstat(target); !os.IsNotExist(err) {
		return errors.New("Сборка уже существует.")
	}
	return root.Rename(stage, target)
}
