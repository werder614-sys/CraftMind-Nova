package install

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"sync"

	"craftmind.local/nova/internal/content"
)

func CreateProject(dir, name string) error {
	if err := validateRoot(dir); err != nil {
		return err
	}
	if !validInstanceName(name) {
		return errors.New("invalid instance name")
	}
	root, err := openRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	folder := "instances/" + name
	if err = checkPath(root, folder); err != nil {
		return err
	}
	if err = root.MkdirAll("instances", 0755); err != nil {
		return err
	}
	if err = root.Mkdir(folder, 0755); err != nil {
		return errors.New("Папка с таким названием уже существует или недоступна.")
	}
	data, _ := json.Marshal(Instance{Name: name, Status: "project"})
	if err = writeBytes(root, folder+"/instance.json", data); err != nil {
		_ = root.Remove(folder)
	}
	return err
}

var wishMu sync.Mutex

const wishLimit = 4 << 20

// One sidecar per instance keeps old records and world directories untouched.
func Wishlist(dir, name string, change *content.Item, remove bool) ([]content.Item, error) {
	return wishlist(dir, name, change, remove, false)
}

// EditWish only changes local classification and choices on an existing item.
func EditWish(dir, name string, change content.Item) ([]content.Item, error) {
	return wishlist(dir, name, &change, false, true)
}

func wishlist(dir, name string, change *content.Item, remove, edit bool) ([]content.Item, error) {
	wishMu.Lock()
	defer wishMu.Unlock()
	if validateRoot(dir) != nil || !validInstanceName(name) {
		return nil, content.ErrInvalid
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	base := "instances/" + name + "/"
	var inst Instance
	raw, err := readSmall(root, base+"instance.json", 1<<20)
	if err != nil || json.Unmarshal(raw, &inst) != nil || inst.Name != name {
		return nil, errors.New("Сборка не найдена. Обновите библиотеку.")
	}
	file := base + "wishlist.json"
	raw, err = readSmall(root, file, wishLimit)
	items := []content.Item{}
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err == nil && (json.Unmarshal(raw, &items) != nil || items == nil) {
		return nil, errors.New("Список желаемого повреждён. Исходный файл сохранён.")
	}
	for _, i := range items {
		if !i.Valid() {
			return nil, content.ErrInvalid
		}
	}
	if change == nil {
		return items, nil
	}
	if !change.Valid() {
		return nil, content.ErrInvalid
	}
	match := func(i content.Item) bool { return i.Source == change.Source && i.ID == change.ID }
	if edit {
		idx := slices.IndexFunc(items, match)
		if idx < 0 || items[idx].Kind != "mod" {
			return nil, content.ErrInvalid
		}
		items[idx].Role, items[idx].Choice = change.Role, change.Choice
		if !items[idx].Valid() {
			return nil, content.ErrInvalid
		}
	} else if remove {
		items = slices.DeleteFunc(items, match)
	} else if !slices.ContainsFunc(items, match) {
		items = append(items, *change)
	} else {
		return items, nil
	}
	raw, err = json.MarshalIndent(items, "", "  ")
	if err != nil || len(raw) > wishLimit || len(items) > 1000 {
		return nil, errors.New("Список слишком большой.")
	}
	return items, writeBytes(root, file, raw)
}
