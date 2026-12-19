package install

import (
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func mockHTTP(t *testing.T, fn roundTrip) {
	t.Helper()
	prev := Client
	Client = &http.Client{Transport: fn}
	t.Cleanup(func() { Client = prev })
}
func response(s string) *http.Response {
	return &http.Response{StatusCode: 200, ContentLength: int64(len(s)), Body: io.NopCloser(strings.NewReader(s))}
}
func digest(s string) string { return fmt.Sprintf("%x", sha1.Sum([]byte(s))) }

const origin = "https://piston-data.mojang.com/"

func TestProgressCacheAndDeduplication(t *testing.T) {
	dir := t.TempDir()
	cache := transfer{"cached", origin + "cached", digest("abc"), 3}
	big := transfer{"payload", origin + "payload", digest("123456"), 6}
	small := transfer{"small", origin + "small", digest("xy"), 0}
	if err := os.WriteFile(filepath.Join(dir, "cached"), []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	calls := map[string]int{}
	mockHTTP(t, func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		calls[r.URL.Path]++
		switch r.URL.Path {
		case "/payload":
			return response("123456"), nil
		case "/small":
			res := response("xy")
			res.ContentLength = -1
			return res, nil
		}
		return nil, fmt.Errorf("unexpected request %s", r.URL)
	})
	for run := 0; run < 2; run++ {
		var final Progress
		var unknown bool
		err := runPlan(t.Context(), dir, func(p Progress) {
			if p.Phase == "downloading" && p.Unknown {
				unknown = true
			}
			if p.Received < final.Received || p.Done < final.Done || p.Done > p.Count || (!p.Unknown && p.Received > p.Total) {
				t.Errorf("invalid progress %+v -> %+v", final, p)
			}
			final = p
		}, func(p *plan) error {
			for _, f := range []transfer{cache, big, big, small} {
				if e := p.add(f); e != nil {
					return e
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if final.Count != 3 || final.Done != 3 || final.Unknown || final.Total != final.Received || final.Phase != "installing" {
			t.Fatalf("final %+v", final)
		}
		if run == 0 && (!unknown || final.Total != 8 || final.Cached != 1) {
			t.Fatalf("first run %+v", final)
		}
		if run == 1 && (unknown || final.Total != 0 || final.Cached != 3) {
			t.Fatalf("cache hit %+v", final)
		}
	}
	if calls["/payload"] != 1 || calls["/small"] != 1 || len(calls) != 2 {
		t.Fatal(calls)
	}
}

func TestInterruptedTransferPreservesPreviousFile(t *testing.T) {
	for _, reason := range []string{"cancel", "wrong hash", "short response"} {
		t.Run(reason, func(t *testing.T) {
			dir := t.TempDir()
			dst := filepath.Join(dir, "client.jar")
			if err := os.WriteFile(dst, []byte("old"), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			mockHTTP(t, func(*http.Request) (*http.Response, error) {
				res := response("new")
				if reason == "short response" {
					res.Body = io.NopCloser(strings.NewReader("n"))
				}
				return res, nil
			})
			want := digest("new")
			if reason == "wrong hash" {
				want = digest("bad")
			}
			err := runPlan(ctx, dir, func(p Progress) {
				if p.Received > 0 && reason == "cancel" {
					cancel()
				}
			}, func(p *plan) error { return p.add(transfer{"client.jar", origin + "client", want, 3}) })
			if err == nil || reason == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatalf("unexpected result %v", err)
			}
			old, err := os.ReadFile(dst)
			entries, e := os.ReadDir(dir)
			expected := 1
			if reason == "short response" {
				expected++
				f := transfer{"client.jar", origin + "client", want, 3}
				prefix, err := os.ReadFile(filepath.Join(dir, f.partial()))
				if err != nil || string(prefix) != "n" {
					t.Fatal("unexpected checkpoint", prefix, err)
				}
			}
			if err != nil || e != nil || string(old) != "old" || len(entries) != expected {
				t.Fatalf("previous file or cleanup: %q, %v, %v, %v", old, entries, err, e)
			}
		})
	}
}

func TestPlanRejectsConflictsAndUntrustedPaths(t *testing.T) {
	p := plan{dest: map[string]transfer{}}
	good := transfer{"lib/game.jar", origin + "game", digest("abc"), 3}
	if err := p.add(good); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../game", "assets/../../escape", "sub/../game", "C:/dir", "a\\b", "/absolute", "bad:stream", "CON.txt", "nul", "x./file", "a//b", "a/..", "a/./b", "a\x00b"} {
		f := good
		f.path = name
		if err := p.add(f); err == nil {
			t.Errorf("accepted path %q", name)
		}
	}
	for _, u := range []string{"http://127.0.0.1/x", "file:///tmp/x", "https://libraries.minecraft.net.evil.example/a", "https://name@cdn.modrinth.com/test", "https://cdn.modrinth.com:9000/test"} {
		f := good
		f.path = "test"
		f.url = u
		if err := p.add(f); err == nil {
			t.Errorf("accepted source %s", u)
		}
	}
	bad := good
	bad.path = "LIB/game.jar"
	bad.digest = digest("xyz")
	if err := p.add(bad); err == nil {
		t.Fatal("case-insensitive collision accepted")
	}
	if _, err := maven("bad.group:../../config:123"); err == nil {
		t.Fatal("accepted unsafe coordinate")
	}
}

func TestRootRejectsSymlink(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	if err := os.Symlink(other, filepath.Join(root, "assets")); err != nil {
		t.Skip(err)
	}
	if err := Download(t.Context(), root, "assets/evil", origin, "", 1); err == nil || !strings.Contains(err.Error(), "link") {
		t.Fatalf("unexpected error %v", err)
	}
	entries, _ := os.ReadDir(other)
	if len(entries) > 0 {
		t.Fatal(entries)
	}
}

func TestMavenMetadataAndLocalReceipt(t *testing.T) {
	for _, upstream := range []bool{false, true} {
		t.Run(fmt.Sprint(upstream), func(t *testing.T) {
			dir := t.TempDir()
			var gets int
			var offline bool
			mockHTTP(t, func(r *http.Request) (*http.Response, error) {
				if offline {
					t.Errorf("cache hit contacted %s", r.URL)
					return nil, errors.New("offline")
				}
				if r.Method == "HEAD" {
					return response("abc"), nil
				}
				if strings.HasSuffix(r.URL.Path, ".sha1") {
					if upstream {
						return response(digest("abc") + "  lib.jar\n"), nil
					}
					return nil, errors.New("no upstream checksum")
				}
				gets++
				return response("abc"), nil
			})
			for i := 0; i < 3; i++ {
				offline = i == 1
				if i == 2 {
					if err := os.WriteFile(filepath.Join(dir, "libraries", "x.jar"), []byte("bad"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				err := runPlan(t.Context(), dir, func(p Progress) {
					if p.Phase == "downloading" && p.Unknown {
						t.Error("missing length from HEAD")
					}
				}, func(p *plan) error {
					return p.add(transfer{"libraries/x.jar", "https://maven.fabricmc.net/x.jar", "", 0})
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			if gets != 2 {
				t.Fatalf("expected one install, one cache hit and one repair, got %d downloads", gets)
			}
		})
	}
}
