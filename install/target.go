package install

import (
	"craftmind.local/nova/internal/collection"
	"craftmind.local/nova/internal/content"
	"encoding/json"
	"os"
)

// ProjectTarget belongs to the source project, separately from any installed game.
func ProjectTarget(dir, name string, t *collection.Target) (collection.Target, error) {
	var out collection.Target
	if _, e := Wishlist(dir, name, nil, false); e != nil {
		return out, e
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return out, e
	}
	defer root.Close()
	file := "instances/" + name + "/builder.json"
	if t == nil {
		b, e := readSmall(root, file, 4096)
		if os.IsNotExist(e) {
			return out, nil
		}
		if e != nil {
			return out, e
		}
		if json.Unmarshal(b, &out) != nil {
			return out, content.ErrInvalid
		}
		return out, nil
	}
	r := Request{Root: dir, Name: name, MC: t.MC, Loader: t.Loader, Version: t.Version}
	if err := r.Validate(); err != nil {
		return out, err
	}
	if t.Loader == "vanilla" {
		return out, content.ErrInvalid
	}
	b, _ := json.Marshal(t)
	return *t, writeBytes(root, file, b)
}
