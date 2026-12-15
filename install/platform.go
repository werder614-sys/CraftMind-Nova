package install

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
)

// Platform uses the names found in the Minecraft version manifests.
type Platform struct {
	OS, Arch, Version string
}

func Host() Platform {
	name := runtime.GOOS
	if name == "darwin" {
		name = "osx"
	}
	return Platform{name, runtime.GOARCH, osVersion()}
}

func normalizeArch(arch string) string {
	switch arch {
	case "x86_64", "x64", "amd64":
		return "amd64"
	case "x86", "i386", "386":
		return "386"
	case "aarch64", "arm64":
		return "arm64"
	}
	return arch
}

// Allows implements Mojang's last matching rule wins semantics. An absent
// feature is false, including when a rule explicitly asks for false.
func (p Platform) Allows(rules []Rule, features map[string]bool) bool {
	allowed := len(rules) == 0
rulesLoop:
	for _, r := range rules {
		if r.OS.Name != "" && r.OS.Name != p.OS ||
			r.OS.Arch != "" && normalizeArch(r.OS.Arch) != normalizeArch(p.Arch) {
			continue
		}
		if r.OS.Version != "" {
			if ok, err := regexp.MatchString(r.OS.Version, p.Version); err != nil || !ok {
				continue
			}
		}
		for key, want := range r.Features {
			if features[key] != want {
				continue rulesLoop
			}
		}
		allowed = r.Action == "allow"
	}
	return allowed
}

// Modern LWJGL profiles list multiple architectures with the same OS rule.
// Older versions put a separate, extraction-only jar under classifiers.
func (p Platform) nativeClassifier() string {
	os := p.OS
	if os == "osx" {
		os = "macos"
	}
	suffix := map[string]string{"amd64": "", "386": "-x86", "arm64": "-arm64"}
	return "natives-" + os + suffix[normalizeArch(p.Arch)]
}

type LibraryFile struct {
	Path              string
	Native, Classpath bool
	Exclude           []string
}

func (p *plan) libraries(libs []Library, host Platform) ([]LibraryFile, error) {
	var files []LibraryFile
	for _, lib := range libs {
		if !host.Allows(lib.Rules, nil) {
			continue
		}
		parts := strings.Split(lib.Name, ":")
		native := len(parts) == 4 && strings.HasPrefix(parts[3], "natives-")
		if native && parts[3] != host.nativeClassifier() {
			continue
		}
		add := func(f File, extract, classpath bool) error {
			file := "libraries/" + f.Path
			if err := p.add(transfer{file, f.URL, f.SHA1, f.Size}); err != nil {
				return err
			}
			files = append(files, LibraryFile{file, extract, classpath, lib.Extract.Exclude})
			return nil
		}
		f := lib.Downloads.Artifact
		if f.URL == "" && lib.URL != "" {
			path, err := maven(lib.Name)
			if err != nil {
				return nil, err
			}
			f = File{Path: path, URL: strings.TrimRight(lib.URL, "/") + "/" + path, SHA1: lib.SHA1, Size: lib.Size}
		}
		if f.URL != "" {
			if err := add(f, native, true); err != nil {
				return nil, err
			}
		} else if f.Path != "" {
			// A patched Forge client is produced by the official installer.
			if p.installer == nil || p.installer.outputs["libraries/"+f.Path] == nil {
				return nil, fmt.Errorf("unknown generated library %s", lib.Name)
			}
			files = append(files, LibraryFile{Path: "libraries/" + f.Path, Classpath: true})
		}
		if n := lib.Natives[host.OS]; n != "" {
			bits := "64"
			if normalizeArch(host.Arch) == "386" {
				bits = "32"
			}
			f, ok := lib.Downloads.Classifiers[strings.ReplaceAll(n, "${arch}", bits)]
			if !ok {
				return nil, fmt.Errorf("missing native library for %s", lib.Name)
			}
			if err := add(f, true, false); err != nil {
				return nil, err
			}
		}
	}
	return files, nil
}
