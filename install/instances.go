package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Keep the field names used by the Windows installation preview.
type Request struct {
	Root, Name, MC, Loader, Version string
	Mods                            bool
	JavaPath                        string `json:",omitempty"`
}

type Instance struct {
	DisplayName               string `json:",omitempty"`
	Name, MC, Loader, Version string
	Mods                      bool
	Status                    string
	Pack                      *PackInfo `json:",omitempty"`
}

func validateRoot(dir string) error {
	if !filepath.IsAbs(dir) || strings.HasPrefix(dir, `\\`) || strings.HasPrefix(dir, "//") ||
		filepath.Dir(filepath.Clean(dir)) == filepath.Clean(dir) || len(dir) > 4096 {
		return fmt.Errorf("choose an absolute local data folder, not a drive root")
	}
	return nil
}

func (r Request) Validate() error {
	if err := validateRoot(r.Root); err != nil {
		return err
	}
	if !validInstanceName(r.Name) {
		return fmt.Errorf("invalid instance name")
	}
	if !valid(r.MC) {
		return fmt.Errorf("invalid Minecraft version")
	}
	switch r.Loader {
	case "fabric", "quilt", "forge", "neoforge":
		if !valid(r.Version) {
			return fmt.Errorf("choose a loader version")
		}
	case "vanilla":
		if r.Version != "" {
			return fmt.Errorf("vanilla has no loader version")
		}
	default:
		return fmt.Errorf("unsupported loader")
	}
	if r.Mods && r.Loader != "fabric" {
		return fmt.Errorf("the demo mods require Fabric")
	}
	return nil
}

func validInstanceName(name string) bool {
	return validName(name) && len([]rune(name)) <= 80
}

func ensureInstanceDirs(root *os.Root, dir string) error {
	for _, sub := range []string{"mods", "saves", "config", "resourcepacks", "logs", "crash-reports"} {
		name := dir + "/" + sub
		if err := checkPath(root, name); err != nil {
			return err
		}
		if err := root.MkdirAll(name, 0755); err != nil {
			return err
		}
	}
	return nil
}

// Installed reloads the record from disk. A request to play cannot select
// a different version, main class or loader than the installed instance.
func Installed(dir, name string) (Instance, error) {
	if validateRoot(dir) != nil || !validInstanceName(name) {
		return Instance{}, errors.New("invalid data folder or instance name")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Instance{}, err
	}
	defer root.Close()
	raw, err := readSmall(root, "instances/"+name+"/instance.json", 1<<20)
	if err != nil {
		return Instance{}, err
	}
	var i Instance
	if json.Unmarshal(raw, &i) != nil || i.Name != name || i.Status != "installed" {
		return Instance{}, errors.New("finish installing this instance before playing")
	}
	r := Request{Root: dir, Name: name, MC: i.MC, Loader: i.Loader, Version: i.Version, Mods: i.Mods}
	return i, r.Validate()
}

func Instances(dir string) ([]Instance, error) {
	out := []Instance{}
	if err := validateRoot(dir); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if err = checkPath(root, "instances"); err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(root.FS(), "instances")
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() || !validName(e.Name()) {
			continue
		}
		raw, err := readSmall(root, "instances/"+e.Name()+"/instance.json", 1<<20)
		if os.IsNotExist(err) {
			continue
		}
		var i Instance
		if err != nil || json.Unmarshal(raw, &i) != nil || i.Name != e.Name() {
			// A damaged record must not hide the rest of the library.
			i = Instance{Name: e.Name(), Status: "unreadable"}
		}
		out = append(out, i)
	}
	return out, nil
}

type record struct {
	data map[string]json.RawMessage
	file string
}

func openRecord(root *os.Root, dir string, r Request) (record, error) {
	rec := record{data: make(map[string]json.RawMessage), file: dir + "/instance.json"}
	raw, err := readSmall(root, rec.file, 1<<20)
	if os.IsNotExist(err) {
		list, err := fs.ReadDir(root.FS(), dir)
		if err != nil && !os.IsNotExist(err) {
			return rec, err
		}
		if len(list) > 0 {
			return rec, fmt.Errorf("instance folder already contains unrecognized files")
		}
	} else {
		if err != nil {
			return rec, err
		}
		var old Instance
		if json.Unmarshal(raw, &old) != nil || json.Unmarshal(raw, &rec.data) != nil || rec.data == nil {
			return rec, fmt.Errorf("cannot read existing instance.json, choose another name")
		}
		draft := old.Status == "project" && old.MC == "" && old.Loader == ""
		if old.Name != r.Name || !draft && (old.MC != r.MC || old.Loader != r.Loader || old.Version != r.Version ||
			(rec.data["Mods"] != nil && old.Mods != r.Mods)) {
			return rec, fmt.Errorf("instance exists with different settings, choose another name")
		}
	}
	// Retain unknown fields from earlier builds. The root path stays local
	// to the running app and is not required in a portable instance record.
	for k, v := range map[string]any{"Name": r.Name, "MC": r.MC, "Loader": r.Loader, "Version": r.Version, "Mods": r.Mods} {
		rec.data[k], _ = json.Marshal(v)
	}
	return rec, nil
}

func (r record) save(root *os.Root, status string) error {
	r.data["Status"], _ = json.Marshal(status)
	raw, err := json.MarshalIndent(r.data, "", "  ")
	if err != nil {
		return err
	}
	return writeBytes(root, r.file, append(raw, '\n'))
}

// Install shares versions, assets and libraries across instances. Only the
// chosen instance receives mods, and the installer never rewrites saves.
func Install(ctx context.Context, r Request, report func(Progress)) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := openRoot(r.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	dir := "instances/" + r.Name
	rec, err := openRecord(root, dir, r)
	if err != nil {
		return err
	}
	if err = rec.save(root, "installing"); err != nil {
		return err
	}
	err = func() error {
		if err := ensureInstanceDirs(root, dir); err != nil {
			return err
		}
		var mods string
		if r.Mods {
			mods = dir + "/mods"
		}
		return withPlan(ctx, root, report, func(p *plan) error {
			p.javaPath = r.JavaPath
			return p.prepare(ctx, r.MC, r.Loader, r.Version, mods)
		})
	}()
	status := "installed"
	if errors.Is(err, context.Canceled) {
		status = "canceled"
	} else if err != nil {
		status = "error"
	}
	return errors.Join(err, rec.save(root, status))
}
