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
	"slices"
	"strings"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/auth"
	"craftmind.local/nova/internal/javaruntime"
)

type Request struct {
	Root, Name, Nickname, JavaPath string
	AccountID                      string
	MemoryMiB                      int
}

func (r Request) Validate() error {
	if r.AccountID == "" {
		if _, err := (auth.Demo{Nickname: r.Nickname}).Identity(context.Background()); err != nil {
			return err
		}
	} else if !auth.ValidUUID(r.AccountID) || r.Nickname != "" {
		return auth.ErrAccountMismatch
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
	Online                                     bool
}

type Client struct {
	Info      Info
	dir, java string
	args      []string
	access    auth.Secret
	root      *os.Root
	temp      string
}

func (c *Client) Close() error {
	c.access = auth.Secret{}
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
	return PrepareWithAccount(ctx, r, report, nil)
}

// PrepareWithAccount resolves an online identity only after possibly long
// downloads. A missing provider never downgrades the request to demo mode.
func PrepareWithAccount(ctx context.Context, r Request, report func(install.Progress), provider auth.Provider) (*Client, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	if r.AccountID == "" {
		provider = auth.Demo{Nickname: r.Nickname}
	} else if provider == nil {
		return nil, auth.ErrSession
	}
	game, err := install.Prepare(ctx, r.Root, r.Name, r.JavaPath, report)
	if err != nil {
		return nil, err
	}
	j, err := install.Java(ctx, r.Root, game.Profile.JavaVersion, r.JavaPath, report)
	if err != nil {
		return nil, err
	}
	if report != nil && r.AccountID != "" {
		report(install.Progress{Phase: "account"})
	}
	player, err := provider.Identity(ctx)
	if err != nil {
		return nil, err
	}
	if r.AccountID != "" && (player.Demo || player.UUID != r.AccountID) {
		return nil, auth.ErrAccountMismatch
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
	for _, child := range []string{"java", "jna", "lwjgl", "netty"} {
		if e := os.Mkdir(filepath.Join(temp, child), 0700); e != nil {
			return nil, e
		}
	}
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
	if runtime.GOOS == "windows" && len(j.Path)+len(strings.Join(args, " "))+len(player.Access()) > 24000 {
		if j.Major < 9 {
			return nil, errors.New("data path too long for this Java version")
		}
		args, err = shortenClasspath(temp, args, game.Profile.MainClass)
		if err != nil {
			return nil, err
		}
	}
	c.access = auth.Sensitive(player.Access())
	c.args = args
	c.Info = Info{Online: !player.Demo, MC: game.Instance.MC, Loader: game.Instance.Loader, Version: game.Instance.Version,
		MainClass: game.Profile.MainClass, Java: j.Version, Arch: j.Arch, MemoryMiB: r.MemoryMiB, ClasspathEntries: entries, Natives: count}
	ready = true
	return c, nil
}

func shortenClasspath(dir string, args []string, main string) ([]string, error) {
	index := slices.Index(args, main)
	if index < 1 || slices.Contains(args[:index], "--accessToken") {
		return nil, auth.ErrResponse
	}
	file := filepath.Join(dir, "launch.args")
	if err := os.WriteFile(file, responseFile(args[:index]), 0600); err != nil {
		return nil, err
	}
	return append([]string{"@" + file}, args[index:]...), nil
}

func (c *Client) processArgs() ([]string, error) {
	args := slices.Clone(c.args)
	if !c.Info.Online {
		return args, nil
	}
	idx := slices.Index(args, "--accessToken")
	if idx < 0 || idx+1 >= len(args) || args[idx+1] != "" || !auth.ValidToken(c.access.Value()) {
		return nil, auth.ErrSession
	}
	args[idx+1] = c.access.Value()
	return args, nil
}

func responseFile(args []string) []byte {
	var b strings.Builder
	escape := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	for _, arg := range args {
		fmt.Fprintf(&b, "\"%s\"\n", escape.Replace(arg))
	}
	return []byte(b.String())
}
