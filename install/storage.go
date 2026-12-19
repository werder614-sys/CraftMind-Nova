package install

import (
	"crypto/rand"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Check Windows names on every host, including cross-platform CLI installs.
func validName(s string) bool {
	if s == "" || s == "." || s == ".." || !utf8.ValidString(s) ||
		len(s) > 240 || s != strings.TrimSpace(s) || strings.HasSuffix(s, ".") ||
		strings.ContainsAny(s, `/\:<>":|?*`) || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return false
	}
	base, _, _ := strings.Cut(strings.ToUpper(s), ".")
	base = strings.TrimSpace(base)
	switch base {
	case "COM¹", "COM²", "COM³", "LPT¹", "LPT²", "LPT³":
		return false
	case "CON", "NUL", "AUX", "PRN", "CONIN$", "CONOUT$":
		return false
	}
	return len(base) != 4 || (base[:3] != "COM" && base[:3] != "LPT") || base[3] < '0' || base[3] > '9'
}

func safe(p string) error {
	if !fs.ValidPath(p) || !filepath.IsLocal(filepath.FromSlash(p)) {
		return fmt.Errorf("unsafe path %q", p)
	}
	for part := range strings.SplitSeq(p, "/") {
		if !validName(part) {
			return fmt.Errorf("unsafe path %q", p)
		}
	}
	return nil
}

func openRoot(dir string) (*os.Root, error) {
	if dir == "" {
		return nil, fmt.Errorf("choose a data folder")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	return os.OpenRoot(dir)
}

// An os.Root prevents escaping the data folder. Also reject links inside it so
// a pack cannot redirect a write to another pack's saves or configuration.
func checkPath(root *os.Root, name string) error {
	if err := safe(name); err != nil {
		return err
	}
	p := ""
	for part := range strings.SplitSeq(name, "/") {
		p = path.Join(p, part)
		info, err := root.Lstat(p)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || (!info.IsDir() && !info.Mode().IsRegular()) {
			return fmt.Errorf("unexpected link or device at %s", p)
		}
	}
	return nil
}

// Write beside the destination, keeping any existing file intact on errors.
func atomicWrite(root *os.Root, name string, write func(io.Writer) error) error {
	return atomicStage(root, name, func(w io.Writer) (string, error) { return name, write(w) })
}

// Publish to the final name or a separate, untrusted resume checkpoint.
// Never open an existing file for append (it might be a hard link).
func atomicStage(root *os.Root, name string, write func(io.Writer) (string, error)) error {
	if err := checkPath(root, name); err != nil {
		return err
	}
	dir := path.Dir(name)
	if err := root.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp := path.Join(dir, ".download-"+rand.Text())
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	dest, err := write(f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if dest != name {
		if err := checkPath(root, dest); err != nil {
			return err
		}
		if err := root.MkdirAll(path.Dir(dest), 0700); err != nil {
			return err
		}
	}
	return root.Rename(tmp, dest)
}

func writeBytes(root *os.Root, name string, b []byte) error {
	return atomicWrite(root, name, func(w io.Writer) error {
		_, err := w.Write(b)
		return err
	})
}

func readSmall(root *os.Root, name string, limit int64) ([]byte, error) {
	if err := checkPath(root, name); err != nil {
		return nil, err
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is too large", name)
	}
	return data, err
}
