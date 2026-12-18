package install

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"

	"craftmind.local/nova/internal/collection"
	"craftmind.local/nova/internal/content"
)

type CollectionPlan struct {
	Project string
	Items   []content.Item
	Report  collection.Report
}

func (p CollectionPlan) current(dir string) error {
	items, err := Wishlist(dir, p.Project, nil, false)
	if err != nil {
		return err
	}
	target, err := ProjectTarget(dir, p.Project, nil)
	if err != nil {
		return err
	}
	if target != p.Report.Target || !reflect.DeepEqual(items, p.Items) {
		return errors.New("Проект изменился. Выполните анализ ещё раз.")
	}
	return nil
}

// The WebView supplies only a snapshot ID and destination, never files or URLs.
func InstallCollection(ctx context.Context, r Request, p CollectionPlan, report func(Progress)) error {
	if err := r.Validate(); err != nil {
		return err
	}
	t := p.Report.Target
	if t.MC != r.MC || t.Loader != r.Loader || t.Version != r.Version || len(p.Report.Proposals) > 0 || p.Report.Blocks != 0 || p.Report.Files == 0 {
		return content.ErrInvalid
	}
	if err := p.current(r.Root); err != nil {
		return err
	}
	root, err := os.OpenRoot(r.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	dst := "instances/" + r.Name
	if err = checkPath(root, dst); err != nil {
		return err
	}
	if _, err = root.Lstat(dst); !os.IsNotExist(err) {
		return errors.New("Выберите новое имя. Исходный проект останется в библиотеке.")
	}
	stage := ".collection-" + rand.Text()
	files, err := collectionFiles(stage, p.Report)
	if err != nil {
		return err
	}
	record := Instance{Name: r.Name, MC: r.MC, Loader: r.Loader, Version: r.Version, Status: "installed"}
	cache := make([]transfer, len(files))
	for j, f := range files {
		cache[j] = f
		cache[j].path = packCache(f)
	}
	return publishClient(ctx, root, r, stage, cache, record, report, func() error {
		for _, f := range files {
			if e := copyChecked(ctx, root, packCache(f), f.path, f.digest); e != nil {
				return e
			}
		}
		if err := p.current(r.Root); err != nil {
			return err
		}
		data, err := json.MarshalIndent(p, "", "  ")
		if err != nil {
			return err
		}
		return writeBytes(root, stage+"/collection.json", data)
	})
}

func collectionFiles(stage string, r collection.Report) ([]transfer, error) {
	files := []transfer{}
	seen := map[string]bool{}
	var total int64
	for _, n := range r.Nodes {
		if n.Selected.ID == "" {
			continue
		}
		f := n.File
		key := strings.ToLower(f.Filename)
		if !validName(f.Filename) || seen[key] || !strings.HasSuffix(key, ".jar") || !providerURL(f.URL) || !strings.HasPrefix(f.URL, "https://cdn.modrinth.com/data/"+n.ID+"/") || len(f.Hashes.SHA512) != 128 || f.Size <= 0 {
			return nil, content.ErrInvalid
		}
		seen[key] = true
		total += f.Size
		if total > 8<<30 {
			return nil, errors.New("Превышен лимит 8 ГиБ файлов модов.")
		}
		file := transfer{stage + "/mods/" + f.Filename, f.URL, f.Hashes.SHA512, f.Size}
		if err := file.validate(); err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	if len(files) != r.Files {
		return nil, content.ErrInvalid
	}

	return files, nil
}
