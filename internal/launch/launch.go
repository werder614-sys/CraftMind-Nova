// Package launch builds and runs a verified Minecraft client in an existing
// instance. The UI can request settings, never arbitrary command arguments.
package launch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/auth"
	"craftmind.local/nova/internal/javaruntime"
)

type Request struct {
	Root, Name, Nickname, JavaPath string
	MemoryMiB                      int
}

func (r Request) Validate() error {
	if _, err := (auth.Demo{Nickname: r.Nickname}).Identity(context.Background()); err != nil {
		return err
	}
	if err := Budget().Validate(r.MemoryMiB); err != nil {
		return err
	}
	if r.JavaPath != "" {
		if _, err := javaruntime.Executable(r.JavaPath); err != nil {
			return err
		}
	}
	return nil
}

// Info is safe to show in the UI even after credentials are added. Never
// serialize the command line, runtime path or account object.
type Info struct {
	MC, Loader, Version, MainClass, Java, Arch string
	MemoryMiB, ClasspathEntries, Natives       int
}

type Client struct {
	Info      Info
	dir, java string
	args      []string
	root      *os.Root
	temp      string
}

func (c *Client) Close() error {
	if c.root == nil {
		return nil
	}
	defer c.root.Close()
	if c.temp != "" {
		return c.root.RemoveAll(c.temp)
	}
	return nil
}

// Prepare is shared by the readiness check and Play. It never starts the game.
func Prepare(ctx context.Context, r Request, report func(install.Progress)) (*Client, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	var provider auth.Provider = auth.Demo{Nickname: r.Nickname}
	player, err := provider.Identity(ctx)
	if err != nil {
		return nil, err
	}
	game, err := install.Prepare(ctx, r.Root, r.Name, r.JavaPath, report)
	if err != nil {
		return nil, err
	}
	j, err := install.Java(ctx, r.Root, game.Profile.JavaVersion, r.JavaPath, report)
	if err != nil {
		return nil, err
	}
	if report != nil {
		report(install.Progress{Phase: "natives"})
	}
	return prepareClient(ctx, r, game, player, j)
}

func prepareClient(ctx context.Context, r Request, game install.Game, player auth.Identity, j javaruntime.Runtime) (*Client, error) {
	root, err := os.OpenRoot(game.Directory)
	if err != nil {
		return nil, err
	}
	temp, err := os.MkdirTemp(game.Directory, ".nova-natives-")
	if err != nil {
		root.Close()
		return nil, err
	}
	c := &Client{dir: game.Directory, java: j.Path, root: root, temp: filepath.Base(temp)}
	ready := false
	defer func() {
		if !ready {
			c.Close()
		}
	}()
	count, err := extractNatives(ctx, r.Root, temp, game.Libraries)
	if err != nil {
		return nil, err
	}
	args, entries, err := commandArgs(game, r.Root, temp, player, r.MemoryMiB, install.Host())
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	// The Win32 process command line is limited to 32,767 UTF-16 units.
	// Use a short-lived JDK 9+ response file for long classpaths.
	if runtime.GOOS == "windows" && len(j.Path)+len(strings.Join(args, " ")) > 24000 {
		if j.Major < 9 {
			return nil, errors.New("data path too long for this Java version")
		}
		file := filepath.Join(temp, "launch.args")
		if err := os.WriteFile(file, responseFile(args), 0600); err != nil {
			return nil, err
		}
		args = []string{"@" + file}
	}
	c.args = args
	c.Info = Info{MC: game.Instance.MC, Loader: game.Instance.Loader, Version: game.Instance.Version,
		MainClass: game.Profile.MainClass, Java: j.Version, Arch: j.Arch, MemoryMiB: r.MemoryMiB, ClasspathEntries: entries, Natives: count}
	ready = true
	return c, nil
}

func responseFile(args []string) []byte {
	var b strings.Builder
	escape := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	for _, arg := range args {
		fmt.Fprintf(&b, "\"%s\"\n", escape.Replace(arg))
	}
	return []byte(b.String())
}
