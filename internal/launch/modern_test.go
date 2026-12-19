package launch

import (
	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/auth"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestFabric262Profile(t *testing.T) {
	raw, e := os.ReadFile("testdata/fabric-0.19.5-26.2.json")
	g := testGame(t, "fabric")
	g.Profile.ID = "fabric-loader-0.19.5-26.2"
	g.Profile.InheritsFrom = "26.2"
	if e != nil || json.Unmarshal(raw, &g.Profile.Arguments) != nil {
		t.Fatal("missing profile", e)
	}
	g.Profile.BaseJVM = len(g.Profile.Arguments.JVM) - 3
	player, _ := (auth.Demo{Nickname: "Nova_Test"}).Identity(t.Context())
	for _, osName := range []string{"windows", "linux"} {
		args, _, e := commandArgs(g, "My Data", "native dir", player, 3072, install.Platform{OS: osName, Arch: "amd64"})
		if e != nil || !slices.Contains(args, "--sun-misc-unsafe-memory-access=allow") || !slices.Contains(args, "-Djava.library.path=native dir/java") || !slices.Contains(args, "--demo") {
			t.Fatal(e)
		}
	}
	g.Profile.Arguments.JVM = append(g.Profile.Arguments.JVM, json.RawMessage(`"-Dattack=secret-test-value"`))
	_, _, e = commandArgs(g, "My Data", "native", player, 3072, install.Host())
	if e == nil || !strings.Contains(e.Error(), "-Dattack") || !strings.Contains(e.Error(), "26.2") || strings.Contains(e.Error(), "secret-test-value") {
		t.Fatal(e)
	}
}
