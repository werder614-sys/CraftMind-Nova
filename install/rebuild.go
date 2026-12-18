package install

import (
	"context"
	"crypto/rand"
	"crypto/sha512"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"craftmind.local/nova/internal/collection"
	"craftmind.local/nova/internal/content"
)

type installedMod struct {
	ID, Title, Hash, File string
	Auto, External        bool
}
type Inventory struct {
	ID        string
	Current   collection.Target
	Items     []content.Item
	Unknown   []string
	dir, name string
	index     map[string]installedMod
	hashes    map[string]string
}

func scan(ctx context.Context, root *os.Root, base string) (map[string]string, error) {
	dir := base + "/mods"
	if err := checkPath(root, dir); err != nil {
		return nil, err
	}
	list, err := fs.ReadDir(root.FS(), dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	sums := map[string]string{}
	for _, entry := range list {
		if !strings.HasSuffix(strings.ToLower(entry.Name()), ".jar") {
			continue
		}
		file := dir + "/" + entry.Name()
		if err := checkPath(root, file); err != nil {
			return nil, err
		}
		f, e := root.Open(file)
		if e != nil {
			return nil, e
		}
		hash := sha512.New()
		_, e = io.Copy(hash, contextReader{ctx, f})
		f.Close()
		if e != nil {
			return nil, e
		}
		sums[entry.Name()] = fmt.Sprintf("%x", hash.Sum(nil))
	}
	return sums, nil
}

func Inspect(ctx context.Context, dir, name string, progress collection.Progress) (*Inventory, error) {
	i, err := Installed(dir, name)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	base := "instances/" + name
	inv := &Inventory{ID: rand.Text(), Current: collection.Target{MC: i.MC, Loader: i.Loader, Version: i.Version}, dir: dir, name: name, index: map[string]installedMod{}}
	inv.hashes, err = scan(ctx, root, base)
	if err != nil {
		return nil, err
	}
	var old CollectionPlan
	b, err := readSmall(root, base+"/collection.json", 32<<20)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err == nil && json.Unmarshal(b, &old) != nil {
		return nil, errors.New("Повреждён манифест сборки.")
	}
	known := map[string]*collection.Node{}
	for _, n := range old.Report.Nodes {
		if n != nil && n.Selected.ID != "" {
			known[n.File.Filename] = n
		}
	}
	for k, file := range slices.Sorted(maps.Keys(inv.hashes)) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if progress != nil {
			progress("Состав сборки · "+file, k+1, len(inv.hashes))
		}
		sum := inv.hashes[file]
		n := known[file]
		item := content.Item{Kind: "mod", Source: "modrinth"}
		m := installedMod{File: file, Hash: sum}
		if n != nil && strings.EqualFold(sum, n.File.Hashes.SHA512) {
			item.ID, item.Title, item.Icon, item.Role = n.ID, n.Title, n.Icon, n.Role
			m.Auto = n.Auto
			for _, original := range old.Items {
				if original.ID == n.Original && original.Choice != nil {
					d := *original.Choice
					d.Replacement = ""
					item.Choice = &d
				}
			}
		} else {
			m.External = true
			v, e := content.Identify(ctx, sum)
			if errors.Is(e, content.ErrMissing) {
				inv.Unknown = append(inv.Unknown, file)
				continue
			}
			if e != nil {
				return nil, e
			}
			p, e := content.Metadata(ctx, v.Project)
			if e != nil {
				return nil, e
			}
			item.ID, item.Title, item.Icon = p.ID, p.Title, p.Icon
		}
		if !item.Valid() {
			return nil, content.ErrInvalid
		}
		if _, ok := inv.index[item.ID]; ok {
			return nil, errors.New("Две версии " + item.Title + " в mods. Уберите дубликат вручную.")
		}
		m.ID, m.Title = item.ID, item.Title
		inv.index[m.ID] = m
		inv.Items = append(inv.Items, item)
	}
	return inv, ctx.Err()
}
func (i *Inventory) Matches(dir, name, token string) bool {
	return i != nil && token == i.ID && i.dir == dir && i.name == name
}

type Changes struct {
	Before                                                               collection.Target
	TargetChanged                                                        bool
	Add, Remove, Update, Required, Unused, External, Preserve, Conflicts []string
	remove, write                                                        []string
}

func (inv *Inventory) Preview(r collection.Report) Changes {
	c := Changes{Before: inv.Current, TargetChanged: r.Target != inv.Current, Preserve: inv.Unknown}
	remaining := maps.Clone(inv.index)
	for _, n := range r.Nodes {
		if n.Selected.ID == "" {
			continue
		}
		before, ok := remaining[n.ID]
		delete(remaining, n.ID)
		f := n.File
		if ok && before.Hash == f.Hashes.SHA512 && before.File == f.Filename {
			continue
		}
		if ok {
			c.Update = append(c.Update, n.Title+" · "+before.File+" → "+f.Filename)
			c.remove = append(c.remove, before.File)
			if before.External {
				c.External = append(c.External, before.File)
			}
		} else if n.Auto || n.Role == "library" {
			c.Required = append(c.Required, n.Title+" · "+f.Filename)
		} else {
			c.Add = append(c.Add, n.Title+" · "+f.Filename)
		}
		c.write = append(c.write, f.Filename)
	}
	for _, id := range slices.Sorted(maps.Keys(remaining)) {
		m := remaining[id]
		c.remove = append(c.remove, m.File)
		if m.Auto || slices.ContainsFunc(r.Nodes, func(n *collection.Node) bool { return n.ID == id && n.Unused }) {
			c.Unused = append(c.Unused, m.File)
		} else {
			c.Remove = append(c.Remove, m.File)
		}
		if m.External {
			c.External = append(c.External, m.File)
		}
	}
	for _, name := range c.write {
		for current := range inv.hashes {
			if strings.EqualFold(name, current) && !slices.Contains(c.remove, current) {
				c.Conflicts = append(c.Conflicts, "Файл уже существует · "+current)
			}
		}
	}
	return c
}

func (inv *Inventory) Apply(ctx context.Context, r Request, p CollectionPlan, allowTarget, allowExternal bool, progress func(Progress)) error {
	libraryMu.Lock()
	defer libraryMu.Unlock()
	c := inv.Preview(p.Report)
	t := p.Report.Target
	if r.Validate() != nil || r.Root != inv.dir || len(p.Report.Proposals) > 0 || p.Report.Blocks != 0 || t.MC != r.MC || t.Loader != r.Loader || t.Version != r.Version || len(c.Conflicts) > 0 || c.TargetChanged && !allowTarget || len(c.External) > 0 && !allowExternal {
		return content.ErrInvalid
	}
	root, err := os.OpenRoot(r.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	base := "instances/" + inv.name
	clone := inv.name != r.Name
	destination := "instances/" + r.Name
	if clone {
		if e := checkPath(root, destination); e != nil {
			return e
		}
		if _, e := root.Lstat(destination); !os.IsNotExist(e) {
			return errors.New("Имя копии уже занято.")
		}
	}
	stage := ".rebuild-" + rand.Text()
	files, err := collectionFiles(stage, p.Report)
	if err != nil {
		return err
	}
	if err = root.Mkdir(stage, 0700); err != nil {
		return err
	}
	defer root.RemoveAll(stage)
	// Only prepare a new game profile when the user explicitly changes target.
	err = withPlan(ctx, root, progress, func(pl *plan) error {
		if c.TargetChanged {
			pl.javaPath = r.JavaPath
			if e := pl.prepare(ctx, t.MC, t.Loader, t.Version, ""); e != nil {
				return e
			}
		}
		for _, f := range files {
			if !slices.Contains(c.write, path.Base(f.path)) {
				continue
			}
			f.path = "cache/collection/" + f.digest + ".jar"
			if e := pl.add(f); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, f := range files {
		if !slices.Contains(c.write, path.Base(f.path)) {
			continue
		}
		if err = copyChecked(ctx, root, "cache/collection/"+f.digest+".jar", f.path, f.digest); err != nil {
			return err
		}
	}
	inst, err := Installed(r.Root, inv.name)
	if err != nil || inst.MC != inv.Current.MC || inst.Loader != inv.Current.Loader || inst.Version != inv.Current.Version {
		return errors.New("Конфигурация изменилась. Откройте пересборку заново.")
	}
	sums, err := scan(ctx, root, base)
	if err != nil {
		return err
	}
	if !maps.Equal(sums, inv.hashes) {
		return errors.New("Состав mods изменился. Откройте пересборку заново.")
	}
	raw, err := readSmall(root, base+"/instance.json", 1<<20)
	if err != nil {
		return err
	}
	var rec map[string]json.RawMessage
	if json.Unmarshal(raw, &rec) != nil || rec == nil {
		return content.ErrInvalid
	}
	if clone {
		rec["Name"], _ = json.Marshal(r.Name)
		delete(rec, "DisplayName")
	}
	for k, v := range map[string]any{"MC": t.MC, "Loader": t.Loader, "Version": t.Version, "Mods": false} {
		rec[k], _ = json.Marshal(v)
	}
	for file, value := range map[string]any{"instance.json": rec, "collection.json": p} {
		b, e := json.MarshalIndent(value, "", "  ")
		if e != nil {
			return e
		}
		if len(b) > 32<<20 {
			return content.ErrInvalid
		}
		if e = writeBytes(root, stage+"/"+file, b); e != nil {
			return e
		}
	}
	var old, newFiles []string
	for _, name := range c.remove {
		old = append(old, "mods/"+name)
	}
	for _, name := range c.write {
		newFiles = append(newFiles, "mods/"+name)
	}
	for _, name := range []string{"collection.json", "instance.json"} {
		if _, e := root.Lstat(base + "/" + name); e == nil {
			old = append(old, name)
		} else if !os.IsNotExist(e) {
			return e
		}
		newFiles = append(newFiles, name)
	}
	if clone {
		return publishCopy(ctx, root, base, stage, destination, old)
	}
	return commitChanges(ctx, root, base, stage, "backups/"+r.Name+"/"+rand.Text(), old, newFiles)
}

// Build the replacement tree beside the original. Never link writable data
// between copies or follow user-created symlinks inside an instance.
func publishCopy(ctx context.Context, root *os.Root, base, stage, dst string, skip []string) error {
	err := fs.WalkDir(root.FS(), base, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err = checkPath(root, file); err != nil {
			return err
		}
		if file == base {
			return nil
		}
		rel := strings.TrimPrefix(file, base+"/")
		if slices.Contains(skip, rel) {
			return nil
		}
		target := stage + "/" + rel
		if d.IsDir() {
			return root.MkdirAll(target, 0700)
		}
		if _, e := root.Lstat(target); !os.IsNotExist(e) {
			return content.ErrInvalid
		}
		f, e := root.Open(file)
		if e != nil {
			return e
		}
		defer f.Close()
		return atomicWrite(root, target, func(w io.Writer) error { _, e := io.Copy(w, contextReader{ctx, f}); return e })
	})
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err = checkPath(root, dst); err != nil {
		return err
	}
	if _, e := root.Lstat(dst); !os.IsNotExist(e) {
		return content.ErrInvalid
	}
	return root.Rename(stage, dst)
}

func copyChecked(ctx context.Context, root *os.Root, src, dst, sum string) error {
	if e := checkPath(root, src); e != nil {
		return e
	}
	f, e := root.Open(src)
	if e != nil {
		return e
	}
	defer f.Close()
	return atomicWrite(root, dst, func(w io.Writer) error {
		h := sha512.New()
		if _, e := io.Copy(io.MultiWriter(w, h), contextReader{ctx, f}); e != nil {
			return e
		}
		if !strings.EqualFold(fmt.Sprintf("%x", h.Sum(nil)), sum) {
			return errors.New("Ошибка SHA-512 при копировании.")
		}
		return nil
	})
}

// Old files move into a permanent backup before the first replacement.
// Persist the manifest so an interrupted process can also be recovered manually.
func commitChanges(ctx context.Context, root *os.Root, base, stage, backup string, old, next []string) (err error) {
	journal, _ := json.MarshalIndent(map[string][]string{"previous": old, "next": next}, "", "  ")
	if err = writeBytes(root, backup+"/changes.json", journal); err != nil {
		return err
	}
	var moved, added []string
	defer func() {
		if err == nil {
			return
		}
		var failed bool
		for _, p := range slices.Backward(added) {
			if e := root.Rename(base+"/"+p, stage+"/"+p); e != nil {
				failed = true
			}
		}
		for _, p := range slices.Backward(moved) {
			if e := root.Rename(backup+"/"+p, base+"/"+p); e != nil {
				failed = true
			}
		}
		if failed {
			err = fmt.Errorf("Не удалось полностью отменить изменения. Проверьте копию %s.", backup)
		}
	}()
	move := func(src, dst string) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if e := checkPath(root, src); e != nil {
			return e
		}
		if e := checkPath(root, dst); e != nil {
			return e
		}
		if _, e := root.Lstat(dst); !os.IsNotExist(e) {
			return errors.New("Путь уже занят. Изменения отменены.")
		}
		if e := root.MkdirAll(path.Dir(dst), 0755); e != nil {
			return e
		}
		return root.Rename(src, dst)
	}
	for _, p := range old {
		if err = move(base+"/"+p, backup+"/"+p); err != nil {
			return err
		}
		moved = append(moved, p)
	}
	for _, p := range next {
		if err = move(stage+"/"+p, base+"/"+p); err != nil {
			return err
		}
		added = append(added, p)
	}
	return nil
}
