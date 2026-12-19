package install

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

const abcSHA = "a9993e364706816aba3e25717850c26c9cd0d89d"

func TestResumeAfterInterruption(t *testing.T) {
	for _, mode := range []string{"resume", "unknown-size", "ignored", "wrong-range", "stale-prefix", "rejected"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch calls.Add(1) {
				case 1:
					w.Header().Set("Content-Length", "3")
					if mode == "stale-prefix" {
						fmt.Fprint(w, "x")
					} else {
						fmt.Fprint(w, "a")
					}
					return
				case 2:
					if r.Header.Get("Range") != "bytes=1-" {
						t.Error("missing range")
					}
					if mode == "rejected" {
						w.WriteHeader(416)
						return
					}
					if mode != "ignored" {
						w.Header().Set("Content-Range", "bytes 1-2/3")
						if mode == "wrong-range" {
							w.Header().Set("Content-Range", "bytes 0-1/3")
						}
						w.WriteHeader(206)
						fmt.Fprint(w, "bc")
						return
					}
				default:
					if r.Header.Get("Range") != "" {
						t.Error("range not reset")
					}
				}
				fmt.Fprint(w, "abc")
			}))
			defer server.Close()
			dir := t.TempDir()
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			f := transfer{"mods/test.jar", server.URL, abcSHA, 3}
			if mode == "unknown-size" {
				f.size = 0
			}
			if err = writeBytes(root, f.path, []byte("old")); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			ctx = context.WithValue(ctx, retryKey{}, notice(func(_ string, attempt int, _ time.Duration, _ int64) {
				if attempt == 2 {
					cancel()
				}
			}))
			if e := Download(ctx, dir, f.path, f.url, f.digest, f.size); !errors.Is(e, context.Canceled) {
				t.Fatal(e)
			}
			if b, _ := root.ReadFile(f.path); string(b) != "old" {
				t.Fatal("overwritten on cancel")
			}
			if b, _ := root.ReadFile(f.partial()); len(b) != 1 {
				t.Fatal("missing checkpoint")
			}
			var got int64
			if e := f.fetch(t.Context(), root, 3, nil, func(n int64) { got += n }); e != nil || got != 3 {
				t.Fatal(got, e)
			}
			if _, e := root.Stat(f.partial()); !os.IsNotExist(e) {
				t.Fatal(e)
			}
			before := calls.Load()
			if e := Download(t.Context(), dir, f.path, f.url, f.digest, f.size); e != nil || calls.Load() != before {
				t.Fatal("cache miss", e)
			}
		})
	}
}

func TestRetryPolicy(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	if retryAfter("3", now) != 3*time.Second || retryAfter(now.Add(4*time.Second).Format(http.TimeFormat), now) != 4*time.Second {
		t.Fatal("retry-after")
	}
	count := 0
	if err := retry(t.Context(), "", func() error {
		count++
		if count == 1 {
			return context.DeadlineExceeded
		}
		return nil
	}); err != nil || count != 2 {
		t.Fatal(count, err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if r.URL.Path == "/missing" {
			w.WriteHeader(404)
			return
		}
		if n == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
			return
		}
		if n == 2 {
			w.WriteHeader(503)
			return
		}
		fmt.Fprint(w, "abc")
	}))
	defer server.Close()
	start := time.Now()
	if e := Download(t.Context(), t.TempDir(), "file", server.URL, abcSHA, 3); e != nil || calls.Load() != 3 || time.Since(start) < time.Second {
		t.Fatal(calls.Load(), e)
	}
	if e := Download(t.Context(), t.TempDir(), "file", server.URL+"/missing", abcSHA, 3); e == nil || calls.Load() != 4 {
		t.Fatal(calls.Load(), e)
	}
}
