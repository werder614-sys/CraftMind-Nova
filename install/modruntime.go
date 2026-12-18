package install

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"

	"craftmind.local/nova/internal/constraints"
)

// Read only installed top-level descriptors. Defer nested, platform-specific
// and non-numeric predicates to Fabric instead of guessing their semantics.
var fabricPredicate = regexp.MustCompile(`^([<>]=?|=)?[0-9]+(\.[0-9]+)*( ([<>]=?|=)?[0-9]+(\.[0-9]+)*)*$`)

func checkFabricRuntime(ctx context.Context, g Game) error {
	root, e := os.OpenRoot(g.Directory)
	if e != nil {
		return e
	}
	defer root.Close()
	list, e := fs.ReadDir(root.FS(), "mods")
	if e != nil {
		return e
	}
	for _, d := range list {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(strings.ToLower(d.Name()), ".jar") {
			continue
		}
		file := "mods/" + d.Name()
		if e = checkPath(root, file); e != nil {
			return e
		}
		f, e := root.Open(file)
		if e != nil {
			return e
		}
		deps := descriptor(f)
		f.Close()
		for key, value := range map[string]string{"java": strconv.Itoa(g.Profile.JavaVersion.MajorVersion), "fabricloader": g.Instance.Version} {
			if !fabricPredicate.MatchString(value) {
				continue
			}
			var req string
			if json.Unmarshal(deps[key], &req) == nil && fabricPredicate.MatchString(req) && !constraints.Matches(value, req) {
				return fmt.Errorf("%s требует %s %s, профиль использует %s. Выберите совместимую версию мода или измените конфигурацию", d.Name(), key, req, value)
			}
		}
	}
	return nil
}
func descriptor(f *os.File) map[string]json.RawMessage {
	info, err := f.Stat()
	if err != nil || info.Size() > 1<<30 {
		return nil
	}
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return nil
	}
	for _, entry := range z.File {
		if entry.Name != "fabric.mod.json" || entry.UncompressedSize64 > 1<<20 {
			continue
		}
		r, e := entry.Open()
		if e != nil {
			return nil
		}
		defer r.Close()
		raw, e := io.ReadAll(io.LimitReader(r, 1<<20+1))
		if e != nil || len(raw) > 1<<20 {
			return nil
		}
		var meta struct {
			Environment string
			Depends     map[string]json.RawMessage
		}
		if json.Unmarshal(raw, &meta) == nil && meta.Environment != "server" {
			return meta.Depends
		}
	}
	return nil
}
