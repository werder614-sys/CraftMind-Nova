package launch

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/auth"
)

// Arguments extracted from Mojang 1.19.2 and Forge 43.5.2 version.json.
func TestForge1192Inheritance(t *testing.T) {
	var profiles [2]struct{ JVM, Game []json.RawMessage }
	data, err := os.ReadFile("testdata/forge-43.5.2-1.19.2.json")
	if err != nil || json.Unmarshal(data, &profiles) != nil {
		t.Fatal("invalid fixture", err)
	}
	g := testGame(t, "forge")
	p := &g.Profile
	p.ID, p.InheritsFrom = "1.19.2-forge-43.5.2", "1.19.2"
	p.BaseJVM = len(profiles[0].JVM)
	p.Arguments.JVM = slices.Concat(profiles[0].JVM, profiles[1].JVM)
	p.Arguments.Game = slices.Concat(profiles[0].Game, profiles[1].Game)
	for _, raw := range profiles[1].JVM {
		var value string
		if json.Unmarshal(raw, &value) == nil && strings.HasPrefix(value, "${library_directory}/") {
			for _, entry := range strings.Split(value, "${classpath_separator}") {
				g.Libraries = append(g.Libraries, install.LibraryFile{Path: "libraries/" + strings.TrimPrefix(entry, "${library_directory}/"), Classpath: true})
			}
		}
	}
	host := install.Platform{OS: "windows", Arch: "amd64", Version: "10.0.22631"}
	demo := auth.Identity{Demo: true}
	for _, platform := range []install.Platform{host, {OS: "linux", Arch: "amd64", Version: "10.0"}, {OS: "windows", Arch: "amd64", Version: "6.3"}} {
		args, _, err := commandArgs(g, "Data Folder", "Native Files", demo, 3072, platform)
		if err != nil || slices.Contains(args, "-Dos.name=Windows 10") != (platform == host) || slices.Contains(args, "-Dos.version=10.0") != (platform == host) || !slices.Contains(args, "-Djava.library.path=Native Files") {
			t.Fatal(platform, err)
		}
	}
	for _, bad := range []string{"-Dos.name=Windows 10", "-Djava.system.class.loader=bad", "-DlibraryDirectory=${auth_access_token}", "-DignoreList=${clientid}", "-DmergeModules=foo", "-cp", "-javaagent:attack"} {
		b, _ := json.Marshal(bad)
		trial := g
		trial.Profile.Arguments.JVM = append(p.Arguments.JVM, b)
		if _, _, err := commandArgs(trial, "Data Folder", "Native Files", demo, 3072, host); err == nil || !strings.Contains(err.Error(), "loader") {
			t.Fatal(bad, err)
		}
	}
}
