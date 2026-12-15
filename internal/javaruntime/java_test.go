package javaruntime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRequirementsAndProperties(t *testing.T) {
	for _, r := range []Requirement{{"jre-legacy", 8}, {"java-runtime-alpha", 16}, {"java-runtime-gamma", 17}, {"java-runtime-delta", 21}, {"java-runtime-epsilon", 25}} {
		if err := r.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range []Requirement{{}, {"../java", 21}, {"java-runtime-delta", 17}} {
		if r.Validate() == nil {
			t.Fatal(r)
		}
	}
	for _, tc := range []struct {
		v, arch string
		major   int
	}{{"1.8.0_202", "amd64", 8}, {"17.0.2", "x86_64", 17}, {"21-ea", "amd64", 21}} {
		j, _, err := parseVersion("    java.version = " + tc.v + "\r\n    os.arch = " + tc.arch + "\n")
		if err != nil || j.Major != tc.major || j.Arch != "amd64" {
			t.Fatal(j, err)
		}
	}
	if _, _, err := parseVersion("java.version = 21\nos.arch = not_real"); err == nil {
		t.Fatal("invalid JVM")
	}
}

func TestResolveJava(t *testing.T) {
	req := Requirement{"java-runtime-delta", 21}
	good := Runtime{Path: "managed", Major: 21, Arch: runtime.GOARCH}
	missing := func(context.Context, int) []Runtime { return nil }
	probe := func(ctx context.Context, p string) (Runtime, error) {
		switch p {
		case "java17":
			return Runtime{Major: 17, Arch: runtime.GOARCH}, nil
		case "other-arch":
			return Runtime{Major: 21, Arch: "other"}, nil
		default:
			return good, nil
		}
	}
	var calls int
	fetch := func() (string, error) { calls++; return "managed", nil }
	got, err := resolve(t.Context(), req, "", fetch, missing, probe)
	if err != nil || got != good || calls != 1 {
		t.Fatal(got, err, calls)
	}
	got, err = resolve(t.Context(), req, "", fetch, func(context.Context, int) []Runtime { return []Runtime{good} }, nil)
	if err != nil || got != good || calls != 1 {
		t.Fatal(got, err, calls)
	}
	for _, p := range []string{"java17", "other-arch"} {
		if _, err := resolve(t.Context(), req, p, fetch, nil, probe); err == nil || calls != 1 {
			t.Fatal(p, err, calls)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Resolve(ctx, req, "", fetch); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal(err)
	}
}

func TestManualJavaAndEnvironment(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "bin", executable())
	if err := os.MkdirAll(filepath.Dir(exe), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("invalid executable"), 0700); err != nil {
		t.Fatal(err)
	}
	if got, err := Executable(root); err != nil || got != exe {
		t.Fatal(got, err)
	}
	if _, err := Executable("java"); err == nil {
		t.Fatal("relative executable accepted")
	}
	if _, err := Probe(t.Context(), exe); err == nil {
		t.Fatal("broken Java accepted")
	}
	t.Setenv("JAVA_TOOL_OPTIONS", "unwanted")
	t.Setenv("EXAMPLE_SECRET", "unwanted")
	cmd := Command(t.Context(), exe, "--version")
	if strings.Contains(strings.Join(cmd.Env, "\n"), "unwanted") {
		t.Fatal("environment leak")
	}
}
