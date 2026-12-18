package install

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var libraryMu sync.Mutex

func InstanceFolder(dir, name string) (string, error) {
	if validateRoot(dir) != nil || !validInstanceName(name) {
		return "", errors.New("Проверьте имя сборки.")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	var inst Instance
	raw, err := readSmall(root, "instances/"+name+"/instance.json", 1<<20)
	if err != nil || json.Unmarshal(raw, &inst) != nil || inst.Name != name {
		return "", errors.New("Сборка не найдена.")
	}
	return filepath.Join(dir, "instances", name), nil
}

func Rename(dir, name, label string) error {
	libraryMu.Lock()
	defer libraryMu.Unlock()
	if !validInstanceName(label) {
		return errors.New("Введите корректное название до 80 символов.")
	}
	if _, err := InstanceFolder(dir, name); err != nil {
		return err
	}
	list, err := Instances(dir)
	if err != nil {
		return err
	}
	for _, i := range list {
		if i.Name != name && (strings.EqualFold(i.DisplayName, label) || strings.EqualFold(i.Name, label)) {
			return errors.New("Название уже занято.")
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	file := "instances/" + name + "/instance.json"
	data, err := readSmall(root, file, 1<<20)
	if err != nil {
		return err
	}
	var record map[string]json.RawMessage
	if json.Unmarshal(data, &record) != nil || record == nil {
		return errors.New("Ошибка чтения сборки.")
	}
	record["DisplayName"], _ = json.Marshal(label)
	data, err = json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	return writeBytes(root, file, data)
}
