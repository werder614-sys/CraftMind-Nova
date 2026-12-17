package launch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Use the test binary as a child. It needs no Java, network or game files.
func TestHelperProcess(t *testing.T) {
	if len(os.Args) < 2 || os.Args[len(os.Args)-2] != "--nova-helper" {
		return
	}
	fmt.Println("Loading Minecraft 1.21.1 with Fabric Loader 0.16.10")
	fmt.Fprintln(os.Stderr, "diagnostic from stderr")
	fmt.Print("Authorization: Bearer never-show\n")
	switch os.Args[len(os.Args)-1] {
	case "credential":
		if os.Args[len(os.Args)-4] != "--accessToken" || os.Args[len(os.Args)-3] != "opaque-unit-value" {
			os.Exit(9)
		}
		fmt.Println("child received credential")
		fmt.Println(os.Args[len(os.Args)-3])
		fmt.Fprintln(os.Stderr, "unlabelled value "+os.Args[len(os.Args)-3])
	case "crash":
		if err := os.WriteFile("crash-reports/crash-new.txt", []byte("detail"), 0600); err != nil {
			os.Exit(5)
		}
		os.Exit(7)
	case "wait":
		time.Sleep(30 * time.Second)
	}
	fmt.Print("last partial line")
	os.Exit(0)
}

func testClient(t *testing.T, mode string) *Client {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"logs", "crash-reports"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "crash-reports", "crash-old.txt"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c := &Client{Info: Info{MC: "1.21.1", Loader: "fabric", Version: "0.16.10"}, dir: dir, root: root, java: exe, args: []string{"-test.run=^TestHelperProcess$", "--", "--nova-helper", mode}}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestProcessStreamsExitCrash(t *testing.T) {
	for _, mode := range []string{"exit", "crash"} {
		t.Run(mode, func(t *testing.T) {
			c := testClient(t, mode)
			var lines []string
			var pid int
			result, err := c.Run(t.Context(), func(e Event) {
				if e.PID != 0 {
					pid = e.PID
					return
				}
				lines = append(lines, e.Line)
			})
			if pid == 0 || !result.Started || !result.LoaderConfirmed {
				t.Fatal(result, err)
			}
			if mode == "exit" && (err != nil || result.ExitCode != 0 || result.CrashReport != "") {
				t.Fatal(result, err)
			}
			if mode == "crash" && (err == nil || result.ExitCode != 7 || result.CrashReport != "crash-reports/crash-new.txt") {
				t.Fatal(result, err)
			}
			data, err := c.root.ReadFile(result.Log)
			if err != nil {
				t.Fatal(err)
			}
			for _, text := range []string{string(data), strings.Join(lines, "\n")} {
				if !strings.Contains(text, "[stderr] diagnostic") || !strings.Contains(text, "[stdout] Loading") || strings.Contains(text, "never-show") {
					t.Fatal(text)
				}
				if mode == "exit" && !strings.Contains(text, "last partial line") {
					t.Fatal(text)
				}
			}
		})
	}
}

func TestProcessLaunchFailureAndCancellation(t *testing.T) {
	c := testClient(t, "exit")
	c.java = filepath.Join(c.dir, "missing")
	if result, err := c.Run(t.Context(), nil); err == nil || result.Started {
		t.Fatal(result, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Run(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	// A console-only helper has no WM_CLOSE target on Windows.
	if runtime.GOOS != "windows" {
		wait := testClient(t, "wait")
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		defer cancel()
		r, err := wait.Run(ctx, func(e Event) {
			if e.PID != 0 {
				cancel()
			}
		})
		if !r.Started || !errors.Is(err, context.Canceled) {
			t.Fatal(r, err)
		}
	}
}

func TestConsoleBoundsAndSplitSecrets(t *testing.T) {
	var got []string
	sink := &console{send: func(e Event) { got = append(got, e.Line) }}
	w := &lines{sink: sink, stream: "stdout"}
	for _, part := range []string{"--access", "Token abc", "123\r\n", strings.Repeat("x", 9000), "secret\nok\n"} {
		w.Write([]byte(part))
	}
	if len(got) != 3 || strings.Contains(got[0], "abc") || strings.Contains(got[1], "secret") || got[2] != "[stdout] ok" {
		t.Fatal(got)
	}
}
