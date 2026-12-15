package install

import (
	"encoding/json"
	"testing"
)

func TestPlatformRules(t *testing.T) {
	win := Platform{"windows", "amd64", "10.0"}
	for _, tc := range []struct {
		raw  string
		want bool
	}{
		{`[]`, true},
		{`[{"action":"allow","os":{"arch":"x86_64","name":"windows","version":"^10\\."}}]`, true},
		{`[{"action":"allow","os":{"arch":"x86"}}]`, false},
		{`[{"action":"allow"},{"action":"disallow","os":{"name":"windows"}}]`, false},
		{`[{"action":"disallow"},{"action":"allow","os":{"name":"windows"}}]`, true},
		{`[{"action":"allow","features":{"is_demo_user":true,"has_custom_resolution":false}}]`, true},
		{`[{"action":"allow","features":{"is_demo_user":false}}]`, false},
		{`[{"action":"allow","os":{"version":"("}}]`, false},
	} {
		var rules []Rule
		if err := json.Unmarshal([]byte(tc.raw), &rules); err != nil {
			t.Fatal(err)
		}
		if got := win.Allows(rules, map[string]bool{"is_demo_user": true}); got != tc.want {
			t.Errorf("%s: %v", tc.raw, got)
		}
	}
}

func TestNativeClassifierAndLegacyLibrary(t *testing.T) {
	var libs []Library
	for _, classifier := range []string{"natives-windows", "natives-windows-arm64", "natives-windows-x86", "natives-linux"} {
		l := Library{Name: "org.lwjgl:lwjgl:3.3.3:" + classifier}
		l.Downloads.Artifact = File{Path: classifier + ".jar", URL: origin + classifier}
		libs = append(libs, l)
	}
	for _, tc := range []struct{ os, arch, expected string }{
		{"windows", "amd64", "natives-windows"}, {"windows", "386", "natives-windows-x86"},
		{"windows", "arm64", "natives-windows-arm64"}, {"linux", "amd64", "natives-linux"},
	} {
		p := plan{dest: map[string]transfer{}}
		files, err := p.libraries(libs, Platform{OS: tc.os, Arch: tc.arch})
		if err != nil || len(files) != 1 || files[0].Path != "libraries/"+tc.expected+".jar" || !files[0].Native || !files[0].Classpath {
			t.Fatal(tc, files, err)
		}
	}
	l := Library{Natives: map[string]string{"windows": "win-${arch}"}}
	l.Downloads.Classifiers = map[string]File{"win-64": {Path: "native.jar", URL: origin + "native"}}
	p := plan{dest: map[string]transfer{}}
	files, err := p.libraries([]Library{l}, Platform{OS: "windows", Arch: "amd64"})
	if err != nil || len(files) != 1 || !files[0].Native || files[0].Classpath {
		t.Fatal(files, err)
	}
}
