package install

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// Profile-based loaders are direct children of an official game version.
// Only entries from this registry may replace the game's main class.
type loaderSpec struct {
	Base, Main, Artifact string
}

var loaders = map[string]loaderSpec{
	"vanilla":  {"", "net.minecraft.client.main.Main", ""},
	"fabric":   {"https://meta.fabricmc.net/v2", "net.fabricmc.loader.impl.launch.knot.KnotClient", "net.fabricmc:fabric-loader"},
	"quilt":    {"https://meta.quiltmc.org/v3", "org.quiltmc.loader.impl.launch.knot.KnotClient", "org.quiltmc:quilt-loader"},
	"forge":    {"https://maven.minecraftforge.net/net/minecraftforge/forge", "net.minecraftforge.bootstrap.ForgeBootstrap", "net.minecraftforge:forge"},
	"neoforge": {"https://maven.neoforged.net/releases/net/neoforged/neoforge", "cpw.mods.bootstraplauncher.BootstrapLauncher", "net.neoforged:neoforge"},
}

func loaderBase(kind string) (string, error) {
	s, ok := loaders[kind]
	if !ok || s.Base == "" {
		return "", fmt.Errorf("unknown loader %s", kind)
	}
	return s.Base, nil
}

func profilePath(id string) string { return "versions/" + id + "/" + id + ".json" }
func clientPath(id string) string  { return "versions/" + id + "/" + id + ".jar" }
func profileReceipt(file string) string {
	return fmt.Sprintf("cache/profiles/%x.sha256", sha256.Sum256([]byte(file)))
}
func checksum(data []byte) []byte { return fmt.Appendf(nil, "%x", sha256.Sum256(data)) }

func (p *plan) readBase(ctx context.Context, id string, cached bool) (Profile, error) {
	if !valid(id) {
		return Profile{}, errors.New("invalid Minecraft version")
	}
	ref := "cache/profiles/" + id + ".json"
	var file File
	if cached {
		if b, err := readSmall(p.root, ref, 4096); err == nil {
			if json.Unmarshal(b, &file) != nil || file.ID != id || !providerURL(file.URL) || len(file.SHA1) != 40 {
				file = File{}
			}
		}
	}
	if file.URL == "" {
		m, err := Catalog(ctx)
		if err != nil {
			return Profile{}, err
		}
		for _, v := range m.Versions {
			if v.ID == id {
				file = File{ID: id, URL: v.URL, SHA1: v.SHA1}
				break
			}
		}
		if file.URL == "" {
			return Profile{}, fmt.Errorf("unknown Minecraft version %s", id)
		}
		b, _ := json.Marshal(file)
		if err := writeBytes(p.root, ref, b); err != nil {
			return Profile{}, err
		}
	}
	var x Profile
	if err := p.metadata(ctx, transfer{profilePath(id), file.URL, file.SHA1, 0}, &x); err != nil {
		return Profile{}, err
	}
	if x.ID != id || x.InheritsFrom != "" {
		return Profile{}, errors.New("invalid base game profile")
	}
	p.requirement = x.JavaVersion
	return x, nil
}

func (p *plan) payload(ctx context.Context, x Profile) error {
	client := x.Downloads.Client
	if len(client.SHA1) != 40 || !valid(x.AssetIndex.ID) {
		return errors.New("invalid client or asset index")
	}
	if err := p.add(transfer{clientPath(x.ID), client.URL, client.SHA1, client.Size}); err != nil {
		return err
	}
	idx := x.AssetIndex
	var assets struct {
		Objects map[string]struct {
			Hash string
			Size int64
		}
	}
	if err := p.metadata(ctx, transfer{"assets/indexes/" + idx.ID + ".json", idx.URL, idx.SHA1, idx.Size}, &assets); err != nil {
		return err
	}
	if assets.Objects == nil {
		return errors.New("missing asset list")
	}
	for _, obj := range assets.Objects {
		if len(obj.Hash) != 40 {
			return errors.New("invalid asset hash")
		}
		if _, err := hex.DecodeString(obj.Hash); err != nil {
			return err
		}
		name := obj.Hash[:2] + "/" + obj.Hash
		if err := p.add(transfer{"assets/objects/" + name, "https://resources.download.minecraft.net/" + name, obj.Hash, obj.Size}); err != nil {
			return err
		}
	}
	return nil
}

func (p *plan) readLoader(ctx context.Context, mc, kind, ver string, cached bool) (Profile, error) {
	if !valid(mc) || !valid(ver) {
		return Profile{}, errors.New("invalid loader version")
	}
	if isInstaller(kind) {
		return p.readInstaller(ctx, mc, kind, ver)
	}
	base, err := loaderBase(kind)
	if err != nil {
		return Profile{}, err
	}
	id := kind + "-loader-" + ver + "-" + mc
	file := profilePath(id)
	var raw json.RawMessage
	if cached {
		if b, err := readSmall(p.root, file, maxMetadata); err == nil {
			hash, err := readSmall(p.root, profileReceipt(file), 64)
			if err == nil && bytes.Equal(hash, checksum(b)) {
				raw = b
			}
		}
	}
	if raw == nil {
		endpoint := base + "/versions/loader/" + url.PathEscape(mc) + "/" + url.PathEscape(ver) + "/profile/json"
		if err := JSON(ctx, endpoint, &raw); err != nil {
			return Profile{}, err
		}
		p.profile, p.profilePath = raw, file
	}
	var child Profile
	if err := json.Unmarshal(raw, &child); err != nil {
		return Profile{}, err
	}
	if child.ID != id || child.InheritsFrom != mc || child.MainClass != loaders[kind].Main {
		return Profile{}, errors.New("loader profile does not match the requested game and loader")
	}
	for _, l := range child.Libraries {
		if l.Name == loaders[kind].Artifact+":"+ver {
			return child, nil
		}
	}
	return Profile{}, errors.New("loader artifact missing from profile")
}

// Libraries from the child replace the same group, artifact and classifier
// in the parent. Other classifiers (especially natives) stay independent.
func mergeLibraries(child, base []Library) []Library {
	seen := map[string]bool{}
	out := make([]Library, 0, len(child)+len(base))
	for _, list := range [][]Library{child, base} {
		for _, lib := range list {
			parts := strings.Split(lib.Name, ":")
			if len(parts) >= 3 {
				parts[2] = ""
				key := strings.Join(parts, ":")
				if seen[key] {
					continue
				}
				seen[key] = true
			}
			out = append(out, lib)
		}
	}
	return out
}

func inherit(base, child Profile) (Profile, error) {
	if child.InheritsFrom != base.ID || child.ID == base.ID || child.MainClass == "" || base.InheritsFrom != "" {
		return Profile{}, errors.New("invalid game profile inheritance")
	}
	base.ID, base.InheritsFrom, base.MainClass = child.ID, base.ID, child.MainClass
	base.Arguments.Game = append(base.Arguments.Game, child.Arguments.Game...)
	base.BaseJVM = len(base.Arguments.JVM)
	base.Arguments.JVM = append(base.Arguments.JVM, child.Arguments.JVM...)
	base.Libraries = mergeLibraries(child.Libraries, base.Libraries)
	if child.JavaVersion != (JavaVersion{}) && child.JavaVersion.MajorVersion >= base.JavaVersion.MajorVersion {
		if child.JavaVersion.Component == "" && child.JavaVersion.MajorVersion == base.JavaVersion.MajorVersion {
			child.JavaVersion = base.JavaVersion
		}
		if err := child.JavaVersion.Validate(); err != nil {
			return Profile{}, err
		}
		base.JavaVersion = child.JavaVersion
	}
	return base, nil
}

type Game struct {
	Instance          Instance
	Profile           Profile
	Libraries         []LibraryFile
	Client, Directory string
}

// Prepare checks the cached profiles, client, shared assets and libraries.
// It does not re-select mod versions, edit worlds or require live catalogs
// once metadata has been pinned by a successful installation.
func Prepare(ctx context.Context, dir, name, javaPath string, report func(Progress)) (Game, error) {
	i, err := Installed(dir, name)
	if err != nil {
		return Game{}, err
	}
	if strings.ContainsRune(dir, filepath.ListSeparator) {
		return Game{}, errors.New("data folder contains a classpath separator")
	}
	game := Game{Instance: i, Directory: filepath.Join(dir, "instances", name), Client: clientPath(i.MC)}
	err = runPlan(ctx, dir, report, func(p *plan) error {
		p.javaPath = javaPath
		if err := ensureInstanceDirs(p.root, "instances/"+name); err != nil {
			return err
		}
		base, err := p.readBase(ctx, i.MC, true)
		if err != nil {
			return err
		}
		if base.MainClass != loaders["vanilla"].Main || len(base.Arguments.Game) == 0 || len(base.Arguments.JVM) == 0 {
			return errors.New("this game needs a modern Java Edition version profile")
		}
		if err = p.payload(ctx, base); err != nil {
			return err
		}
		game.Profile = base
		if i.Loader != "vanilla" {
			child, err := p.readLoader(ctx, i.MC, i.Loader, i.Version, true)
			if err != nil {
				return err
			}
			game.Profile, err = inherit(base, child)
			if err != nil {
				return err
			}
		}
		game.Libraries, err = p.libraries(game.Profile.Libraries, Host())
		if err != nil {
			return err
		}
		if i.Mods {
			return p.preset(ctx, "instances/"+name+"/mods", i.MC, true)
		}
		return nil
	})
	if err == nil && i.Loader == "fabric" {
		err = checkFabricRuntime(ctx, game)
	}
	return game, err
}
