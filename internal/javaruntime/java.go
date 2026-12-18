// Package javaruntime finds and verifies local desktop Java runtimes. Network
// provisioning is supplied by the installer so all downloads use one cache.
package javaruntime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type Requirement struct {
	Component    string
	MajorVersion int
}

func (r Requirement) Validate() error {
	major := map[string]int{
		"jre-legacy": 8, "java-runtime-alpha": 16, "java-runtime-beta": 17,
		"java-runtime-gamma": 17, "java-runtime-gamma-snapshot": 17,
		"java-runtime-delta": 21, "java-runtime-epsilon": 25,
	}[r.Component]
	if major == 0 || major != r.MajorVersion {
		return fmt.Errorf("unsupported or missing Java runtime metadata (required major %d)", r.MajorVersion)
	}
	return nil
}

type Runtime struct {
	Path, Version, Arch string
	Major               int
}

func executable() string {
	if runtime.GOOS == "windows" {
		return "java.exe"
	}
	return "java"
}

// Manual overrides accept a JDK/JRE directory or its console executable.
// javaw has no standard streams, so select its java.exe sibling instead.
func Executable(path string) (string, error) {
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "\x00\r\n") {
		return "", errors.New("choose an absolute local Java path")
	}
	path = filepath.Clean(path)
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if st.IsDir() {
		path = filepath.Join(path, "bin", executable())
	} else if runtime.GOOS == "windows" && strings.EqualFold(filepath.Base(path), "javaw.exe") {
		path = filepath.Join(filepath.Dir(path), executable())
	}
	if !strings.EqualFold(filepath.Base(path), executable()) {
		return "", errors.New("select the Java executable or Java home directory")
	}
	st, err = os.Stat(path)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() || (runtime.GOOS != "windows" && st.Mode()&0111 == 0) {
		return "", errors.New("Java is not executable")
	}
	return path, nil
}

// Command never passes through a shell. Discard injected JVM arguments and
// avoid forwarding credentials in the launcher's environment to mods.
func Command(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = []string{}
	for _, entry := range os.Environ() {
		k, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(k) {
		case "HOME", "USER", "LOGNAME", "USERPROFILE", "USERNAME", "USERDOMAIN", "APPDATA", "LOCALAPPDATA", "PROGRAMDATA", "PROGRAMFILES", "PROGRAMFILES(X86)", "ALLUSERSPROFILE", "WINDIR", "SYSTEMROOT", "SYSTEMDRIVE", "COMSPEC", "HOMEDRIVE", "HOMEPATH", "PATHEXT", "PATH", "TEMP", "TMP", "TMPDIR", "LANG", "LC_ALL", "LC_CTYPE", "TZ", "DISPLAY", "XAUTHORITY", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR", "XDG_SESSION_TYPE", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_DATA_DIRS", "DBUS_SESSION_BUS_ADDRESS", "PULSE_SERVER", "LIBGL_ALWAYS_SOFTWARE", "ALSOFT_DRIVERS", "DRI_PRIME", "__NV_PRIME_RENDER_OFFLOAD", "__GLX_VENDOR_LIBRARY_NAME":
			cmd.Env = append(cmd.Env, entry)
		}
	}
	noConsole(cmd)
	return cmd
}

func parseVersion(s string) (Runtime, string, error) {
	props := map[string]string{}
	for line := range strings.SplitSeq(s, "\n") {
		key, v, ok := strings.Cut(line, " = ")
		if ok {
			props[strings.TrimSpace(key)] = strings.TrimSpace(v)
		}
	}
	v := props["java.version"]
	majorStr, _, _ := strings.Cut(strings.TrimPrefix(v, "1."), ".")
	majorStr, _, _ = strings.Cut(majorStr, "-")
	major, err := strconv.Atoi(majorStr)
	if err != nil || major < 8 || len(v) > 80 {
		return Runtime{}, "", errors.New("unrecognized Java version")
	}
	arch := strings.ToLower(props["os.arch"])
	switch arch {
	case "x86_64", "amd64":
		arch = "amd64"
	case "aarch64", "arm64":
		arch = "arm64"
	case "x86", "i386":
		arch = "386"
	default:
		return Runtime{}, "", errors.New("unrecognized Java architecture")
	}
	if props["sun.arch.data.model"] == "32" && arch != "386" {
		return Runtime{}, "", errors.New("inconsistent JVM data model")
	}
	return Runtime{Version: v, Major: major, Arch: arch}, props["java.home"], nil
}

type limitedOutput struct{ buf bytes.Buffer }

func (w *limitedOutput) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > 128<<10 {
		return 0, errors.New("excessive Java diagnostic output")
	}
	return w.buf.Write(p)
}

func Probe(ctx context.Context, path string) (Runtime, error) {
	path, err := Executable(path)
	if err != nil {
		return Runtime{}, err
	}
	check, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := Command(check, path, "-XshowSettings:properties", "-version")
	cmd.WaitDelay = time.Second
	var out limitedOutput
	cmd.Stdout, cmd.Stderr = &out, &out
	if err = cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Runtime{}, ctx.Err()
		}
		return Runtime{}, errors.New("Java failed its startup check")
	}
	j, home, err := parseVersion(out.buf.String())
	if err != nil {
		return Runtime{}, err
	}
	if runtime.GOOS == "linux" && !hasDesktop(home) {
		return Runtime{}, errors.New("headless Java cannot open Minecraft")
	}
	j.Path = path
	return j, nil
}

func hasDesktop(home string) bool {
	if !filepath.IsAbs(home) {
		return false
	}
	for _, suffix := range []string{"lib/libawt_xawt.so", "lib/amd64/libawt_xawt.so", "lib/aarch64/libawt_xawt.so"} {
		if st, err := os.Stat(filepath.Join(home, suffix)); err == nil && st.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func candidates() []string {
	var paths []string
	for _, key := range []string{"JAVA_HOME", "JDK_HOME"} {
		if home := os.Getenv(key); filepath.IsAbs(home) {
			paths = append(paths, home)
		}
	}
	if exe, err := exec.LookPath(executable()); err == nil && filepath.IsAbs(exe) {
		paths = append(paths, exe)
	}
	parents := []string{"/usr/lib/jvm", "/usr/java", "/opt/java"}
	if runtime.GOOS == "windows" {
		parents = nil
		for _, dir := range []string{"Java", "Microsoft", "Eclipse Adoptium", "Amazon Corretto", "Zulu", "BellSoft"} {
			parents = append(parents, filepath.Join(os.Getenv("ProgramFiles"), dir))
		}
	}
	for _, dir := range parents {
		if !filepath.IsAbs(dir) {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				paths = append(paths, filepath.Join(dir, e.Name()))
			}
		}
	}
	return paths
}

func discover(ctx context.Context, match int) []Runtime {
	var result []Runtime
	seen := map[string]bool{}
	for _, p := range candidates() {
		if ctx.Err() != nil || len(seen) >= 24 {
			break
		}
		exe, err := Executable(p)
		if err != nil {
			continue
		}
		actual, err := filepath.EvalSymlinks(exe)
		if err != nil || seen[actual] {
			continue
		}
		seen[actual] = true
		j, err := Probe(ctx, exe)
		if err != nil {
			continue
		}
		if match == 0 || (match == j.Major && j.Arch == runtime.GOARCH) {
			result = append(result, j)
			if match != 0 {
				break
			}
		}
	}
	return result
}

func Discover(ctx context.Context) []Runtime { return discover(ctx, 0) }

func Resolve(ctx context.Context, req Requirement, manual string, download func() (string, error)) (Runtime, error) {
	return resolve(ctx, req, manual, download, discover, Probe)
}

func resolve(ctx context.Context, req Requirement, manual string, download func() (string, error), find func(context.Context, int) []Runtime, probe func(context.Context, string) (Runtime, error)) (Runtime, error) {
	if err := req.Validate(); err != nil {
		return Runtime{}, err
	}
	if err := ctx.Err(); err != nil {
		return Runtime{}, err
	}
	path := manual
	if path == "" {
		search, cancel := context.WithTimeout(ctx, 12*time.Second)
		found := find(search, req.MajorVersion)
		cancel()
		if err := ctx.Err(); err != nil {
			return Runtime{}, err
		}
		if len(found) > 0 {
			return found[0], nil
		}
		var err error
		path, err = download()
		if err != nil {
			return Runtime{}, err
		}
	}
	j, err := probe(ctx, path)
	if err != nil {
		return Runtime{}, fmt.Errorf("cannot use Java %d: %w", req.MajorVersion, err)
	}
	if j.Major != req.MajorVersion || j.Arch != runtime.GOARCH {
		return Runtime{}, fmt.Errorf("required Java %d (%s), found Java %d (%s)", req.MajorVersion, runtime.GOARCH, j.Major, j.Arch)
	}
	return j, nil
}
