package main

import (
	"context"
	"craftmind.local/nova/core"
	"craftmind.local/nova/install"
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) > 1 {
		a := os.Args[1:]
		ctx := context.Background()
		var v any
		var e error
		switch {
		case a[0] == "demo" && len(a) == 2:
			e = install.Demo(ctx, a[1])
		case a[0] == "search" && len(a) == 2:
			e = install.Search(ctx, a[1], &v)
		case a[0] == "versions" && len(a) == 2:
			e = install.Versions(ctx, a[1], &v)
		case a[0] == "catalog" && len(a) == 1:
			v, e = install.Catalog(ctx)
		case a[0] == "install" && len(a) == 3:
			e = install.Vanilla(ctx, a[1], a[2])
		case a[0] == "loader" && len(a) == 5:
			e = install.Loader(ctx, a[1], a[2], a[3], a[4])
		default:
			e = fmt.Errorf("usage: demo ROOT | search QUERY | versions ID | catalog | install ROOT MC | loader ROOT MC fabric|quilt|forge|neoforge VERSION")
		}
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		if v != nil {
			json.NewEncoder(os.Stdout).Encode(v)
		} else {
			fmt.Println("Download completed")
		}
		return
	}

	var mods []core.Mod
	if e := json.NewDecoder(os.Stdin).Decode(&mods); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	r, e := core.Analyze(mods)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if e = enc.Encode(r); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
