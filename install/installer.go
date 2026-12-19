package install

import (
	"archive/zip"
	"context"
	"craftmind.local/nova/internal/content"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Forge and NeoForge publish executable installers with a version profile
// and processor manifest. Never treat a server installer or a plain universal
// jar as a client. Only the official client installation task runs processors.
func isInstaller(kind string) bool { return kind == "forge" || kind == "neoforge" }

var releaseNumbers = regexp.MustCompile(`^[0-9]+(\.[0-9]+)+$`)

func neoPrefix(mc string) string {
	parts := strings.Split(mc, ".")
	if len(parts) < 2 || len(parts) > 3 || !releaseNumbers.MatchString(mc) {
		return ""
	}
	// NeoForge 26 uses year.minor.patch.build. A game without a patch
	// number (26.2) corresponds to the explicit zero patch (26.2.0.*).
	if major, e := strconv.Atoi(parts[0]); e == nil && major >= 26 {
		if len(parts) == 2 {
			return mc + ".0."
		}
		return mc + "."
	}
	if parts[0] != "1" {
		return ""
	}
	patch := "0"
	if len(parts) == 3 {
		patch = parts[2]
	}
	return parts[1] + "." + patch + "."
}

func releaseOrder(a, b string) int {
	return slices.CompareFunc(strings.Split(b, "."), strings.Split(a, "."), func(x, y string) int {
		i, _ := strconv.Atoi(x)
		j, _ := strconv.Atoi(y)
		return i - j
	})
}

var mavenIndex content.Memo[[]string]

func installerVersions(ctx context.Context, mc, kind string) ([]string, error) {
	prefix := mc + "-"
	if kind == "neoforge" {
		prefix = neoPrefix(mc)
		if prefix == "" {
			return nil, errors.New("unsupported NeoForge game version")
		}
	}
	all, err := mavenIndex.Get(ctx, kind, 2, func() ([]string, error) {
		var versions []string
		err := readMetadata(ctx, loaders[kind].Base+"/maven-metadata.xml", maxMetadata, func(data []byte) error {
			var list struct {
				Versions []string `xml:"versioning>versions>version"`
			}
			if xml.Unmarshal(data, &list) != nil || len(list.Versions) == 0 {
				return retryable{errors.New("incomplete Maven catalog"), 0}
			}
			versions = list.Versions
			return nil
		})
		return versions, err
	})
	if err != nil {
		return nil, err
	}
	var versions []string
	for _, v := range all {
		if !strings.HasPrefix(v, prefix) {
			continue
		}
		if kind == "forge" {
			v = strings.TrimPrefix(v, prefix)
		}
		if releaseNumbers.MatchString(v) && valid(v) {
			versions = append(versions, v)
		}
	}
	if len(versions) == 0 {
		return nil, fmt.Errorf("%w: no stable %s installer for Minecraft %s", content.ErrMissing, kind, mc)
	}
	slices.SortFunc(versions, releaseOrder)
	return slices.Compact(versions), nil
}

type clientInstaller struct {
	kind, mc, id, file, url, sha string
	libraries                    []LibraryFile
	outputs                      map[string]*File
}

func installerFor(mc, kind, ver string) (*clientInstaller, error) {
	if !isInstaller(kind) || !valid(mc) || !valid(ver) || !releaseNumbers.MatchString(mc) || !releaseNumbers.MatchString(ver) {
		return nil, errors.New("unsupported installer version")
	}
	version, id := mc+"-"+ver, mc+"-forge-"+ver
	if kind == "neoforge" {
		if prefix := neoPrefix(mc); prefix == "" || !strings.HasPrefix(ver, prefix) {
			return nil, errors.New("NeoForge version does not match Minecraft")
		}
		version, id = ver, "neoforge-"+ver
	}
	filename := kind + "-" + version + "-installer.jar"
	return &clientInstaller{kind: kind, mc: mc, id: id, file: "cache/installers/" + filename, url: loaders[kind].Base + "/" + version + "/" + filename, outputs: map[string]*File{}}, nil
}

func (in *clientInstaller) upstreamDigest(ctx context.Context) (string, error) {
	var digest string
	err := readMetadata(ctx, in.url+".sha1", 512, func(data []byte) error {
		fields := strings.Fields(string(data))
		if len(fields) == 0 || len(fields[0]) != 40 {
			return retryable{errors.New("missing installer SHA-1"), 0}
		}
		if _, err := hex.DecodeString(fields[0]); err != nil {
			return errors.New("invalid installer SHA-1")
		}
		digest = strings.ToLower(fields[0])
		return nil
	})
	return digest, err
}

func (in *clientInstaller) download(ctx context.Context, root *os.Root) error {
	cached, err := readSmall(root, in.file+".sha1", 40)
	if err == nil && len(cached) == 40 {
		if _, err := hex.DecodeString(string(cached)); err == nil {
			in.sha = string(cached)
		}
	}
	if in.sha == "" {
		in.sha, err = in.upstreamDigest(ctx)
		if err != nil {
			return err
		}
		if err = writeBytes(root, in.file+".sha1", []byte(in.sha)); err != nil {
			return err
		}
	}
	return (transfer{in.file, in.url, in.sha, 0}).ensure(ctx, root, 64<<20)
}

type installerManifest struct {
	Spec                     int
	Minecraft, Version, JSON string
	Data                     map[string]struct{ Client string }
	Libraries                []Library
}

func installerJSON(z *zip.Reader, name string, dest any) error {
	f, err := z.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit {
		return errors.New("invalid installer metadata")
	}
	return json.Unmarshal(data, dest)
}

func (in *clientInstaller) profile(root *os.Root) (installerManifest, Profile, json.RawMessage, error) {
	var manifest installerManifest
	var child Profile
	var raw json.RawMessage
	f, err := root.Open(in.file)
	if err != nil {
		return manifest, child, nil, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return manifest, child, nil, err
	}
	z, err := zip.NewReader(f, stat.Size())
	if err != nil {
		return manifest, child, nil, err
	}
	if err = installerJSON(z, "install_profile.json", &manifest); err != nil {
		return manifest, child, nil, err
	}
	if manifest.Spec != 1 || manifest.Minecraft != in.mc || manifest.Version != in.id || manifest.JSON != "/version.json" {
		return manifest, child, nil, errors.New("unsupported client installer profile")
	}
	if err = installerJSON(z, "version.json", &raw); err != nil {
		return manifest, child, nil, err
	}
	if err = json.Unmarshal(raw, &child); err != nil {
		return manifest, child, nil, err
	}
	if child.ID != in.id || child.InheritsFrom != in.mc || !allowedMain(in.kind, child.MainClass) {
		return manifest, child, nil, errors.New("installer does not match the requested loader")
	}
	return manifest, child, raw, nil
}

func allowedMain(kind, main string) bool {
	if kind == "forge" && main == "cpw.mods.bootstraplauncher.BootstrapLauncher" {
		return true
	}
	if kind == "neoforge" && main == "net.neoforged.fml.startup.Client" {
		return true
	}
	return main != "" && main == loaders[kind].Main
}

func (p *plan) readInstaller(ctx context.Context, mc, kind, ver string) (Profile, error) {
	in, err := installerFor(mc, kind, ver)
	if err != nil {
		return Profile{}, err
	}
	if err = in.download(ctx, p.root); err != nil {
		return Profile{}, err
	}
	manifest, child, raw, err := in.profile(p.root)
	if err != nil {
		return Profile{}, err
	}
	// Only import the client outputs declared by this installer. Do not copy
	// launcher accounts, options, profiles or arbitrary files from staging.
	// NeoForge's production client combines its patch with both the
	// remapped Minecraft classes (MC_SRG) and resources (MC_EXTRA).
	for _, key := range []string{"PATCHED", "MC_EXTRA", "MC_SRG"} {
		value := manifest.Data[key].Client
		if value == "" && key != "PATCHED" && kind == "forge" {
			continue
		}
		if !strings.HasPrefix(value, "[") || !strings.HasSuffix(value, "]") {
			return Profile{}, errors.New("unknown installer output")
		}
		coord := value[1 : len(value)-1]
		if key == "PATCHED" && !strings.HasPrefix(coord, loaders[kind].Artifact+":") ||
			key != "PATCHED" && !strings.HasPrefix(coord, "net.minecraft:client:") {
			return Profile{}, errors.New("unexpected patched library")
		}
		name, err := maven(coord)
		if err != nil {
			return Profile{}, err
		}
		in.outputs["libraries/"+name] = &File{Path: name}
	}
	for _, lib := range child.Libraries {
		f := lib.Downloads.Artifact
		if generated := in.outputs["libraries/"+f.Path]; generated != nil {
			*generated = f
		}
	}
	p.installer = in
	all := append(slices.Clone(manifest.Libraries), child.Libraries...)
	for _, l := range all {
		f := l.Downloads.Artifact
		if f.URL != "" && (len(f.SHA1) != 40 || f.Size <= 0) {
			return Profile{}, errors.New("unverified installer dependency")
		}
	}
	in.libraries, err = p.libraries(all, Host())
	if err != nil {
		return Profile{}, err
	}
	p.profile, p.profilePath = raw, profilePath(child.ID)
	return child, nil
}
