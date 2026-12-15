package launch

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"craftmind.local/nova/install"
)

var nativeFilename = regexp.MustCompile(`^[A-Za-z0-9_+.-]+\.(dll|so|dylib|jnilib)$`)

type nativeSet struct {
	dir       *os.Root
	seen      map[string]bool
	remaining int64
}

func (n *nativeSet) extract(ctx context.Context, archive *zip.Reader, exclude []string) error {
	if len(archive.File) > 4096 {
		return errors.New("too many native archive entries")
	}
entries:
	for _, entry := range archive.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := strings.TrimSuffix(entry.Name, "/")
		if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00") || entry.Mode()&os.ModeSymlink != 0 {
			return errors.New("unsafe native archive entry")
		}
		if entry.FileInfo().IsDir() || strings.HasPrefix(strings.ToUpper(name), "META-INF/") {
			continue
		}
		for _, prefix := range exclude {
			if strings.HasPrefix(name, prefix) {
				continue entries
			}
		}
		// Nested LWJGL 3 jars contain platform/arch/package paths. Unpack
		// native binaries only, flattened into a fresh private directory.
		file := path.Base(name)
		key := strings.ToLower(file)
		if !nativeFilename.MatchString(key) {
			continue
		}
		if !filepath.IsLocal(file) || !entry.Mode().IsRegular() || n.seen[key] || entry.UncompressedSize64 > 64<<20 || int64(entry.UncompressedSize64) > n.remaining {
			return errors.New("unsafe, duplicate or oversized native library")
		}
		if err := n.copy(entry, file); err != nil {
			return fmt.Errorf("native library %s: %w", file, err)
		}
		n.seen[key] = true
		n.remaining -= int64(entry.UncompressedSize64)
	}
	return nil
}

func (n *nativeSet) copy(entry *zip.File, file string) error {
	src, err := entry.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := n.dir.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	count, err := io.Copy(dst, io.LimitReader(src, int64(entry.UncompressedSize64)+1))
	if closeErr := dst.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if count == 0 || uint64(count) != entry.UncompressedSize64 {
		return errors.New("invalid native library length")
	}
	return nil
}

func extractNatives(ctx context.Context, root, dir string, libs []install.LibraryFile) (int, error) {
	output, err := os.OpenRoot(dir)
	if err != nil {
		return 0, err
	}
	defer output.Close()
	files := nativeSet{dir: output, seen: map[string]bool{}, remaining: 256 << 20}
	for _, lib := range libs {
		if !lib.Native {
			continue
		}
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		reader, err := zip.OpenReader(filepath.Join(root, lib.Path))
		if err != nil {
			return 0, err
		}
		err = files.extract(ctx, &reader.Reader, lib.Exclude)
		reader.Close()
		if err != nil {
			return 0, err
		}
	}
	return len(files.seen), nil
}
