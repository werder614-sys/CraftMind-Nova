package launch

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"craftmind.local/nova/install"
	"craftmind.local/nova/internal/auth"
)

func expand(raw []json.RawMessage, host install.Platform, features map[string]bool) ([]string, error) {
	var out []string
	for _, entry := range raw {
		var text string
		if len(entry) > 0 && entry[0] == '"' && json.Unmarshal(entry, &text) == nil {
			out = append(out, text)
			continue
		}
		var conditional struct {
			Rules []install.Rule
			Value json.RawMessage
		}
		if err := json.Unmarshal(entry, &conditional); err != nil || len(conditional.Value) == 0 {
			return nil, errors.New("invalid conditional argument")
		}
		if !host.Allows(conditional.Rules, features) {
			continue
		}
		if conditional.Value[0] == '"' && json.Unmarshal(conditional.Value, &text) == nil {
			out = append(out, text)
		} else {
			var args []string
			if err := json.Unmarshal(conditional.Value, &args); err != nil || args == nil {
				return nil, errors.New("invalid argument list")
			}
			out = append(out, args...)
		}
	}
	return out, nil
}

var (
	safeOption   = regexp.MustCompile(`^--?[A-Za-z][A-Za-z0-9._+-]{0,62}$`)
	placeholder  = regexp.MustCompile(`\$\{[^{}]*\}`)
	moduleOption = regexp.MustCompile(`^[A-Za-z0-9_.]+/[A-Za-z0-9_.]+=[A-Za-z0-9_.,-]+$`)
	moduleList   = regexp.MustCompile(`^-D(ignoreList|mergeModules)=[A-Za-z0-9_.,;$\{\}-]+$`)
	loaderValue  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]*$`)
)

func substitute(args []string, values map[string]string) ([]string, error) {
	out := make([]string, 0, len(args))
	for _, arg := range args {
		unknown := false
		value := placeholder.ReplaceAllStringFunc(arg, func(match string) string {
			v, ok := values[match[2:len(match)-1]]
			if !ok {
				unknown = true
			}
			return v
		})
		if unknown || strings.ContainsAny(value, "\x00\r\n") || strings.HasPrefix(value, "@") {
			return nil, errors.New("unresolved or unsafe launch argument")
		}
		out = append(out, value)
	}
	return out, nil
}

// Profiles are data, not a way to inject a javaagent, alternate classpath,
// response file or a different main class. Check templates before expansion.
func property(arg string, loader bool, host install.Platform, seen map[string]bool) bool {
	key, value, ok := strings.Cut(arg, "=")
	if !ok || seen[key] {
		return false
	}
	seen[key] = true
	if loader {
		switch key {
		case "-DignoreList", "-DmergeModules":
			return moduleList.MatchString(arg) && !strings.ContainsAny(strings.ReplaceAll(value, "${version_name}", ""), "${}")
		case "-DlibraryDirectory":
			return value == "${library_directory}"
		case "-Djava.net.preferIPv6Addresses":
			return value == "system"
		case "-DFabricMcEmu":
			return value == " net.minecraft.client.main.Main "
		}
		return false
	}
	switch key {
	case "-Dos.name", "-Dos.version":
		return host.OS == "windows" && strings.HasPrefix(host.Version, "10.") && ((key == "-Dos.name" && value == "Windows 10") || (key == "-Dos.version" && value == "10.0"))
	case "-Dminecraft.launcher.brand":
		return value == "${launcher_name}"
	case "-Dminecraft.launcher.version":
		return value == "${launcher_version}"
	}
	suffix, known := map[string]string{"-Djava.library.path": "/java", "-Djna.tmpdir": "/jna", "-Dorg.lwjgl.system.SharedLibraryExtractPath": "/lwjgl", "-Dio.netty.native.workdir": "/netty"}[key]
	return known && (value == "${natives_directory}" || value == "${natives_directory}"+suffix)
}

// A flag may not consume an operand or override a property across profiles.
func validateJVM(args []string, libs map[string]bool, loader bool, host install.Platform) error {
	seen := map[string]bool{}
	cp := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "-cp", "-classpath":
			i++
			if loader || cp || i >= len(args) || args[i] != "${classpath}" {
				return errors.New("invalid classpath argument")
			}
			cp = true
		case "-p", "--module-path":
			if !loader {
				return errors.New("module path outside loader profile")
			}
			i++
			if i >= len(args) {
				return errors.New("missing module path")
			}
			for _, entry := range strings.Split(args[i], "${classpath_separator}") {
				s, ok := strings.CutPrefix(entry, "${library_directory}/")
				if !ok || !libs["libraries/"+s] {
					return errors.New("unknown module path entry")
				}
			}
		case "--add-exports", "--add-opens":
			i++
			if i >= len(args) || !moduleOption.MatchString(args[i]) {
				return errors.New("invalid module access rule")
			}
		case "--add-modules":
			i++
			if i >= len(args) || args[i] != "ALL-MODULE-PATH" {
				return errors.New("invalid module selection")
			}
		case "--sun-misc-unsafe-memory-access=allow", "--enable-native-access=ALL-UNNAMED",
			"-XstartOnFirstThread", "-Xss1M", "-XX:+UnlockDiagnosticVMOptions", "-XX:-UseBASE64Intrinsics",
			"-XX:HeapDumpPath=MojangTricksIntelDriversForPerformance_javaw.exe_minecraft.exe.heapdump":
		default:
			if !property(a, loader, host, seen) {
				key, _, _ := strings.Cut(a, "=")
				if !safeOption.MatchString(key) {
					key = "[redacted]"
				}
				return fmt.Errorf("unsupported JVM option %s at arguments.jvm[%d]", key, i)
			}
		}
	}
	if seen["-Dos.name"] != seen["-Dos.version"] {
		return errors.New("incomplete OS properties")
	}
	if !loader && !cp {
		return errors.New("missing classpath")
	}
	return nil
}

func validateGame(args []string, demo bool) error {
	fields := map[string]string{
		"--username": "auth_player_name", "--version": "version_name", "--gameDir": "game_directory",
		"--assetsDir": "assets_root", "--assetIndex": "assets_index_name", "--uuid": "auth_uuid",
		"--accessToken": "auth_access_token", "--userType": "user_type", "--versionType": "version_type",
		"--xuid": "auth_xuid", "--clientId": "clientid", "--userProperties": "user_properties",
	}
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		key := args[i]
		if seen[key] {
			return errors.New("duplicate game option")
		}
		seen[key] = true
		if key == "--demo" {
			continue
		}
		i++
		if i >= len(args) {
			return errors.New("missing game option value")
		}
		value := args[i]
		if field, ok := fields[key]; ok && value == "${"+field+"}" {
			continue
		}
		if (key == "--launchTarget" || strings.HasPrefix(key, "--fml.")) && loaderValue.MatchString(value) {
			continue
		}
		return errors.New("unsupported game option in version metadata")
	}
	for _, key := range []string{"--username", "--gameDir", "--assetsDir", "--version", "--accessToken"} {
		if !seen[key] {
			return errors.New("missing required game argument")
		}
	}
	if seen["--demo"] != demo || (!demo && !seen["--uuid"]) {
		return errors.New("game arguments do not match the selected account mode")
	}
	return nil
}

func commandArgs(game install.Game, root, natives string, player auth.Identity, memoryMiB int, host install.Platform) ([]string, int, error) {
	if !player.Demo && (!auth.ValidToken(player.Access()) || !auth.ValidUUID(player.UUID) || !auth.ValidXUID(player.XUID)) {
		return nil, 0, auth.ErrSession
	}
	libs := map[string]bool{}
	var cp []string
	for _, l := range game.Libraries {
		if l.Classpath && !libs[l.Path] {
			libs[l.Path] = true
			cp = append(cp, filepath.Join(root, l.Path))
		}
	}
	cp = append(cp, filepath.Join(root, game.Client))
	for _, file := range cp {
		if strings.ContainsRune(file, os.PathListSeparator) {
			return nil, 0, errors.New("classpath separator in file name")
		}
	}
	p := game.Profile
	values := map[string]string{
		"natives_directory": natives, "launcher_name": "CRAFTMIND-nova", "launcher_version": install.Version,
		"classpath": strings.Join(cp, string(os.PathListSeparator)), "classpath_separator": string(os.PathListSeparator),
		"library_directory": filepath.Join(root, "libraries"), "version_name": p.ID, "version_type": p.Type,
		"game_directory": game.Directory, "assets_root": filepath.Join(root, "assets"), "assets_index_name": p.AssetIndex.ID,
		"auth_player_name": player.Name, "auth_uuid": player.UUID, "user_properties": "{}", "user_type": "legacy",
		// Fill the access token only in the transient argv used to start
		// Java. The prepared command and any response file remain public.
		"auth_access_token": "", "clientid": "", "auth_xuid": "",
	}
	if !player.Demo {
		values["user_type"], values["clientid"], values["auth_xuid"] = "msa", auth.ClientID, player.XUID
	}
	features := map[string]bool{"is_demo_user": player.Demo}
	split := len(p.Arguments.JVM)
	if p.InheritsFrom != "" {
		split = p.BaseJVM
		if split < 1 || split > len(p.Arguments.JVM) {
			return nil, 0, errors.New("invalid JVM inheritance boundary")
		}
	}
	var jvm []string
	for i, raw := range [][]json.RawMessage{p.Arguments.JVM[:split], p.Arguments.JVM[split:]} {
		args, err := expand(raw, host, features)
		if err == nil {
			err = validateJVM(args, libs, i == 1, host)
		}
		if err != nil {
			return nil, 0, fmt.Errorf("profile %s (base %s), %s: %w", p.ID, p.InheritsFrom, []string{"Minecraft", "loader"}[i], err)
		}
		jvm = append(jvm, args...)
	}
	// BootstrapLauncher must ignore the unpatched client by its actual
	// filename. Nova shares <mc>.jar between child profiles instead of
	// renaming it to <loader-id>.jar like the official launcher.
	for i, arg := range jvm {
		if strings.HasPrefix(arg, "-DignoreList=") {
			jvm[i] = strings.ReplaceAll(arg, "${version_name}.jar", filepath.Base(game.Client))
		}
	}
	client, err := expand(p.Arguments.Game, host, features)
	if err != nil {
		return nil, 0, err
	}
	if err := validateGame(client, player.Demo); err != nil {
		return nil, 0, err
	}
	if p.MainClass == "" || strings.HasPrefix(p.MainClass, "-") {
		return nil, 0, errors.New("missing client main class")
	}
	if player.Demo {
		client = append(client, "--disableMultiplayer", "--disableChat")
	} else {
		// HotSpot's native fatal-error dump includes the full command line.
		// Keep Java crash reports and Nova logs, suppress that raw dump.
		jvm = append(jvm, "-XX:ErrorFile="+os.DevNull)
	}
	args := slices.Concat([]string{fmt.Sprintf("-Xmx%dM", memoryMiB)}, jvm, []string{p.MainClass}, client)
	args, err = substitute(args, values)
	return args, len(cp), err
}
