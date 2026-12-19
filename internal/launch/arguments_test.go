package launch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/auth"
)

func testGame(t *testing.T, kind string) install.Game {
	t.Helper()
	var profile install.Profile
	if err := json.Unmarshal([]byte(`{
	  "id":"1.21.1","type":"release","assetIndex":{"id":"17"},
	  "arguments":{
	    "jvm":[{"rules":[{"action":"allow","os":{"name":"windows"}}],"value":["-XX:+UnlockDiagnosticVMOptions","-XX:-UseBASE64Intrinsics"]},"-Djava.library.path=${natives_directory}","-cp","${classpath}"],
	    "game":["--username","${auth_player_name}","--uuid","${auth_uuid}","--version","${version_name}","--gameDir","${game_directory}","--assetsDir","${assets_root}","--assetIndex","${assets_index_name}","--accessToken","${auth_access_token}",{"rules":[{"action":"allow","features":{"is_demo_user":true}}],"value":"--demo"},{"rules":[{"action":"allow","features":{"is_quick_play_multiplayer":true}}],"value":["--quickPlayMultiplayer","${quickPlayMultiplayer}"]}]
	  }}`), &profile); err != nil {
		t.Fatal(err)
	}
	profile.MainClass = map[string]string{"vanilla": "net.minecraft.client.main.Main", "fabric": "net.fabricmc.loader.impl.launch.knot.KnotClient", "quilt": "org.quiltmc.loader.impl.launch.knot.KnotClient", "forge": "net.minecraftforge.bootstrap.ForgeBootstrap", "neoforge": "cpw.mods.bootstraplauncher.BootstrapLauncher"}[kind]
	if kind != "vanilla" {
		profile.InheritsFrom = "1.21.1"
		profile.BaseJVM = len(profile.Arguments.JVM)
	}
	if kind == "neoforge" {
		profile.ID = "neoforge-21.1.268"
		profile.Arguments.JVM = append(profile.Arguments.JVM, json.RawMessage(`"-DignoreList=client-extra,${version_name}.jar"`))
		for _, arg := range []string{"-DlibraryDirectory=${library_directory}", "-p", "${library_directory}/bootstrap.jar", "--add-modules", "ALL-MODULE-PATH", "--add-opens", "java.base/java.util.jar=cpw.mods.securejarhandler"} {
			b, _ := json.Marshal(arg)
			profile.Arguments.JVM = append(profile.Arguments.JVM, b)
		}
	}
	if kind == "forge" || kind == "neoforge" {
		profile.Arguments.Game = append(profile.Arguments.Game, json.RawMessage(`"--launchTarget"`), json.RawMessage(`"forgeclient"`))
	}
	return install.Game{Instance: install.Instance{MC: "1.21.1", Loader: kind}, Profile: profile, Directory: filepath.Join("My Data", "instances", "Nova Test"), Client: "versions/1.21.1/1.21.1.jar",
		Libraries: []install.LibraryFile{{Path: "libraries/bootstrap.jar", Classpath: true}, {Path: "libraries/bootstrap.jar", Classpath: true}, {Path: "libraries/only-native.jar", Native: true}}}
}

func TestCommandEachLoader(t *testing.T) {
	player, err := (auth.Demo{Nickname: "Nova_Test"}).Identity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"vanilla", "fabric", "quilt", "forge", "neoforge"} {
		t.Run(kind, func(t *testing.T) {
			game := testGame(t, kind)
			for _, system := range []string{"windows", "linux"} {
				args, count, err := commandArgs(game, "My Data", "native dir", player, 4096, install.Platform{OS: system, Arch: "amd64"})
				if err != nil || count != 2 {
					t.Fatal(count, err)
				}
				for _, want := range []string{"-Xmx4096M", game.Profile.MainClass, game.Directory, "--demo", "--disableChat", "--disableMultiplayer", "Nova_Test", "17", "-Djava.library.path=native dir", player.UUID} {
					if !slices.Contains(args, want) {
						t.Errorf("missing %s", want)
					}
				}
				index := slices.Index(args, "-cp")
				if index < 0 || args[index+1] != filepath.Join("My Data", "libraries", "bootstrap.jar")+string(os.PathListSeparator)+filepath.Join("My Data", game.Client) {
					t.Fatal(args)
				}
				if slices.Contains(args, "-XX:-UseBASE64Intrinsics") != (system == "windows") {
					t.Fatal("rule mismatch")
				}
				if args[slices.Index(args, "--accessToken")+1] != "" || slices.Contains(args, "--quickPlayMultiplayer") {
					t.Fatal("network identity in demo")
				}
				if slices.Contains(args, "--launchTarget") != (kind == "forge" || kind == "neoforge") {
					t.Fatal(args)
				}
				if kind == "neoforge" && !slices.Contains(args, "-DignoreList=client-extra,1.21.1.jar") {
					t.Fatal("unpatched jar visible to module layer")
				}
			}
		})
	}
}

func TestUntrustedArguments(t *testing.T) {
	g := testGame(t, "vanilla")
	for _, arg := range []string{"-javaagent:bad.jar", "@file", "-jar", "-Djava.library.path=/", "-XX:OnError=cmd", "-Xmx999G"} {
		b, _ := json.Marshal(arg)
		game := g
		game.Profile.Arguments.JVM = append(game.Profile.Arguments.JVM, b)
		if _, _, err := commandArgs(game, "root", "temp", auth.Identity{Demo: true}, 4096, install.Host()); err == nil {
			t.Fatal(arg)
		}
	}
	if _, err := substitute([]string{"${unknown}"}, nil); err == nil {
		t.Fatal("unknown variable")
	}
	if _, _, err := commandArgs(g, "root", "temp", auth.Identity{}, 4096, install.Host()); err == nil {
		t.Fatal("unapproved account")
	}
	if _, err := expand([]json.RawMessage{json.RawMessage(`{"value":12}`)}, install.Host(), nil); err == nil {
		t.Fatal("invalid option")
	}
	for _, bad := range [][]string{{"--demo", "--demo"}, {"--accessToken", "test"}, {"--server", "other"}, {"--gameDir", "../"}} {
		if validateGame(bad, true) == nil {
			t.Fatal(bad)
		}
	}
}

func TestMemoryAndResponseFile(t *testing.T) {
	if err := memoryBudget(768 << 20).Validate(1024); err == nil || strings.Contains(err.Error(), "1024–256") {
		t.Fatal("invalid heap range", err)
	}
	m := memoryBudget(8 << 30)
	if m.Default != 4096 || m.Validate(0) == nil || m.Validate(8192) == nil || m.Validate(4096) != nil {
		t.Fatal(m)
	}
	if m := memoryBudget(2 << 30); m.Default != 1536 || m.Validate(4096) == nil {
		t.Fatal(m)
	}
	s := string(responseFile([]string{`C:\My Data\Java`, "", `"a"`}))
	if !strings.Contains(s, `"C:\\My Data\\Java"`) || !strings.Contains(s, "\"\"\n") {
		t.Fatal(s)
	}
}
