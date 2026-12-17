package launcher

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/javaruntime"
	"craftmind.local/nova/internal/launch"
)

// DataFolder preserves the search order from the original installer.
func DataFolder() (string, error) {
	if runtime.GOOS == "windows" {
		const old = `C:\Craftmind\NovaData`
		if info, err := os.Stat(old); err == nil && info.IsDir() {
			return old, nil
		}
		if local := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(local) {
			return filepath.Join(local, "Craftmind", "NovaData"), nil
		}
	}
	dir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Craftmind", "NovaData"), nil
}

type Settings struct {
	Root, Version, Microsoft string
	Memory                   launch.Memory
	CurseForge               bool
}

type JavaOptions struct {
	Runtimes []javaruntime.Runtime
	Memory   launch.Memory
}

func (a *Service) Settings() Settings {
	return Settings{Root: a.root, Version: install.Version, Memory: launch.Budget(), Microsoft: "enabled", CurseForge: a.curseForgeKey != ""}
}

// Wails runs bindings asynchronously. Give each read its own deadline and
// cancel outstanding metadata requests and Java probes on window close.
func (a *Service) query(timeout time.Duration) (context.Context, context.CancelFunc, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing {
		return nil, nil, context.Canceled
	}
	ctx, cancel := context.WithTimeout(a.ctx, timeout)
	a.jobs.Add(1)
	return ctx, func() { cancel(); a.jobs.Done() }, nil
}

func (a *Service) DiscoverJava() (JavaOptions, error) {
	ctx, done, err := a.query(20 * time.Second)
	if err != nil {
		return JavaOptions{}, err
	}
	defer done()
	runtimes := javaruntime.Discover(ctx)
	return JavaOptions{Runtimes: runtimes, Memory: launch.Budget()}, ctx.Err()
}

func (a *Service) Catalog() ([]string, error) {
	ctx, done, err := a.query(25 * time.Second)
	if err != nil {
		return nil, err
	}
	defer done()
	return install.Releases(ctx)
}

func (a *Service) Loaders(mc, loader string) ([]string, error) {
	ctx, done, err := a.query(25 * time.Second)
	if err != nil {
		return nil, err
	}
	defer done()
	return install.LoaderVersions(ctx, mc, loader)
}

func (a *Service) Instances(root string) ([]install.Instance, error) {
	if err := a.ctx.Err(); err != nil {
		return nil, err
	}
	return install.Instances(root)
}
