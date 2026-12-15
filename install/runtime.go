package install

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"craftmind.local/nova/internal/javaruntime"
)

const runtimeCatalog = "https://launchermeta.mojang.com/v1/products/java-runtime/2ec0cc96c44e5a76b9c8b7c39df7210883d12871/all.json"

type runtimeEntry struct {
	Type, Target string
	Executable   bool
	Downloads    struct{ Raw File }
}
type runtimeManifest struct{ Files map[string]runtimeEntry }

func runtimePlatform(p Platform) (string, string, error) {
	if p.Arch == "amd64" {
		switch p.OS {
		case "windows":
			return "windows-x64", "bin/java.exe", nil
		case "linux":
			return "linux", "bin/java", nil
		}
	}
	return "", "", fmt.Errorf("automatic Java installation is unavailable for %s/%s", p.OS, p.Arch)
}

func runtimeSource(f File, manifest bool) bool {
	if f.Size <= 0 || len(f.SHA1) != 40 || !providerURL(f.URL) {
		return false
	}
	if _, err := hex.DecodeString(f.SHA1); err != nil {
		return false
	}
	if manifest {
		return f.Size <= maxMetadata && f.URL == "https://piston-meta.mojang.com/v1/packages/"+f.SHA1+"/manifest.json"
	}
	return strings.HasPrefix(f.URL, "https://piston-data.mojang.com/v1/objects/"+f.SHA1+"/")
}

// Pin the selected manifest locally. No catalog request is needed to verify
// or repair this runtime again. Each revision has a separate Java home.
func runtimeRef(ctx context.Context, root *os.Root, component, platform, ref string) (File, error) {
	var file File
	data, err := readSmall(root, ref, 4096)
	if err == nil && json.Unmarshal(data, &file) == nil && runtimeSource(file, true) {
		return file, nil
	}
	if err != nil && !os.IsNotExist(err) {
		return File{}, err
	}
	var index map[string]map[string][]struct{ Manifest File }
	if err := JSON(ctx, runtimeCatalog, &index); err != nil {
		return File{}, err
	}
	for _, entry := range index[platform][component] {
		if runtimeSource(entry.Manifest, true) {
			b, err := json.Marshal(entry.Manifest)
			if err != nil {
				return File{}, err
			}
			return entry.Manifest, writeBytes(root, ref, b)
		}
	}
	return File{}, fmt.Errorf("Mojang has no %s runtime for %s", component, platform)
}

func (m runtimeManifest) plan(p *plan, home, exe string) error {
	if len(m.Files) == 0 || len(m.Files) > 10000 || m.Files[exe].Type != "file" || !m.Files[exe].Executable {
		return errors.New("incomplete Java runtime manifest")
	}
	var total int64
	for name, entry := range m.Files {
		if err := safe(name); err != nil {
			return err
		}
		switch entry.Type {
		case "directory":
			if err := checkPath(p.root, home+"/"+name); err != nil {
				return err
			}
			if err := p.root.MkdirAll(home+"/"+name, 0755); err != nil {
				return err
			}
		case "link":
			target := path.Join(path.Dir(name), entry.Target)
			if path.IsAbs(entry.Target) || safe(target) != nil || m.Files[target].Type != "file" {
				return errors.New("unsafe Java runtime link")
			}
			total += m.Files[target].Downloads.Raw.Size
		case "file":
			f := entry.Downloads.Raw
			if !runtimeSource(f, false) {
				return fmt.Errorf("unverified Java file %s", name)
			}
			if err := p.add(transfer{home + "/" + name, f.URL, f.SHA1, f.Size}); err != nil {
				return err
			}
			total += f.Size
		default:
			return errors.New("unknown Java runtime entry type")
		}
		if total > 1<<30 {
			return errors.New("oversized Java runtime")
		}
	}
	return nil
}

// Materialize relative links as verified file copies. This works without
// symlink privileges and cannot redirect later writes outside Java home.
func (m runtimeManifest) finalize(ctx context.Context, root *os.Root, home string) error {
	for name, e := range m.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		dest := home + "/" + name
		if e.Type == "file" && e.Executable && runtime.GOOS != "windows" {
			if err := root.Chmod(dest, 0700); err != nil {
				return err
			}
		}
		if e.Type != "link" {
			continue
		}
		target := path.Join(path.Dir(name), e.Target)
		f := m.Files[target].Downloads.Raw
		t := transfer{dest, f.URL, f.SHA1, f.Size}
		ok, err := t.cached(ctx, root)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		err = atomicWrite(root, dest, func(w io.Writer) error {
			src, err := root.Open(home + "/" + target)
			if err != nil {
				return err
			}
			defer src.Close()
			_, err = io.Copy(w, contextReader{ctx, src})
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func provisionJava(ctx context.Context, dir string, req JavaVersion, platform Platform, report func(Progress)) (string, error) {
	if err := req.Validate(); err != nil {
		return "", err
	}
	osKey, exe, err := runtimePlatform(platform)
	if err != nil {
		return "", err
	}
	root, err := openRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	base := "runtimes/" + req.Component + "/" + osKey
	var manifest runtimeManifest
	var home string
	err = withPlan(ctx, root, report, func(p *plan) error {
		f, err := runtimeRef(ctx, root, req.Component, osKey, base+"/index.json")
		if err != nil {
			return err
		}
		home = base + "/" + f.SHA1
		if err := p.metadata(ctx, transfer{home + ".json", f.URL, f.SHA1, f.Size}, &manifest); err != nil {
			return err
		}
		return manifest.plan(p, home, exe)
	})
	if err != nil {
		return "", err
	}
	if err = manifest.finalize(ctx, root, home); err != nil {
		return "", err
	}
	return filepath.Join(dir, home, exe), nil
}

func Java(ctx context.Context, dir string, req JavaVersion, manual string, report func(Progress)) (javaruntime.Runtime, error) {
	if err := validateRoot(dir); err != nil {
		return javaruntime.Runtime{}, err
	}
	if report != nil {
		report(Progress{Phase: "java"})
	}
	return javaruntime.Resolve(ctx, req, manual, func() (string, error) {
		return provisionJava(ctx, dir, req, Host(), func(p Progress) {
			p.Phase = "java-" + p.Phase
			if report != nil {
				report(p)
			}
		})
	})
}
