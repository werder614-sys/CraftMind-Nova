package core

import (
	"fmt"
	"sort"
	"strings"
)

type Target struct {
	Minecraft string `json:"minecraft"`
	Loader    string `json:"loader"`
}
type Mod struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Targets []Target `json:"targets"`
}
type Result struct {
	Target    Target   `json:"target"`
	Available []string `json:"available"`
	Missing   []string `json:"missing"`
}

// Analyze ranks declared version availability, not runtime compatibility.
func Analyze(mods []Mod) ([]Result, error) {
	targets := map[Target]bool{}
	ids := map[string]bool{}
	for _, m := range mods {
		if strings.TrimSpace(m.ID) == "" || ids[m.ID] {
			return nil, fmt.Errorf("empty or duplicate mod ID: %q", m.ID)
		}
		ids[m.ID] = true
		for _, t := range m.Targets {
			if strings.TrimSpace(t.Minecraft) == "" || strings.TrimSpace(t.Loader) == "" {
				return nil, fmt.Errorf("invalid target for %s", m.ID)
			}
			targets[t] = true
		}
	}
	results := make([]Result, 0, len(targets))
	for t := range targets {
		r := Result{Target: t, Available: []string{}, Missing: []string{}}
		for _, m := range mods {
			found := false
			for _, mt := range m.Targets {
				if mt == t {
					found = true
					break
				}
			}
			if found {
				r.Available = append(r.Available, m.ID)
			} else {
				r.Missing = append(r.Missing, m.ID)
			}
		}
		results = append(results, r)
	}
	sort.Slice(results, func(i, j int) bool {
		a, b := results[i], results[j]
		if len(a.Available) != len(b.Available) {
			return len(a.Available) > len(b.Available)
		}
		if a.Target.Minecraft != b.Target.Minecraft {
			return a.Target.Minecraft < b.Target.Minecraft
		}
		return a.Target.Loader < b.Target.Loader
	})
	return results, nil
}
