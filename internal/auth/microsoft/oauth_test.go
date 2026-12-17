package microsoft

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"craftmind.local/nova/internal/auth"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func TestBrowserCallbackAndPKCE(t *testing.T) {
	var challenge, redirect string
	var returned atomic.Bool
	done := make(chan error, 1)
	// No Microsoft requests leave this test. Only the ephemeral callback is real.
	client := Client{
		Open: func(raw string) error {
			u, err := url.Parse(raw)
			if err != nil {
				return err
			}
			q := u.Query()
			challenge = q.Get("code_challenge")
			redirect = q.Get("redirect_uri")
			if !strings.HasPrefix(raw, authorizeURL+"?") || q.Get("scope") != scopes || q.Get("client_id") != auth.ClientID || q.Get("code_challenge_method") != "S256" || len(q.Get("state")) < 40 || !strings.HasPrefix(redirect, "http://localhost:") || q.Get("code_verifier") != "" || q.Has("client_secret") {
				return errors.New("bad OAuth URL")
			}
			client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
			for _, state := range []string{"wrong", q.Get("state")} {
				res, err := client.Get(redirect + "/?state=" + state + "&code=only-a-test")
				if err != nil {
					done <- err
					return err
				}
				data, err := io.ReadAll(res.Body)
				res.Body.Close()
				if err != nil || res.Header.Get("Cache-Control") != "no-store" || strings.Contains(string(data), "only-a-test") || (state == "wrong") != (res.StatusCode == 400) {
					done <- errors.New("callback failed")
					return errors.New("callback failed")
				}
			}
			done <- nil
			return nil
		},
		Returned: func() { returned.Store(true) },
	}
	client.HTTP.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if r.URL.String() != tokenURL || r.Method != "POST" || r.ParseForm() != nil || !returned.Load() {
			t.Fatal("exchange before callback")
		}
		f := r.PostForm
		sum := sha256.Sum256([]byte(f.Get("code_verifier")))
		if f.Get("redirect_uri") != redirect || f.Get("client_id") != auth.ClientID || f.Get("code") != "only-a-test" || f.Has("client_secret") || base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
			t.Fatal("invalid exchange")
		}
		return response(200, `{"access_token":"sample","refresh_token":"renew","token_type":"Bearer"}`), nil
	})
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	grant, err := client.Authorize(ctx)
	if err != nil || grant.Access.Value() != "sample" || grant.Refresh.Value() != "renew" {
		t.Fatal(err)
	}
	if res, err := http.Get(redirect); err == nil {
		res.Body.Close()
		t.Fatal("callback left open")
	}
}

func TestRejectMalformedAndCancelledCallbacks(t *testing.T) {
	ch := make(chan callback, 1)
	h := callbackHandler("localhost:5000", "challenge", ch)
	test := func(host, path, method, remote string) int {
		req := httptest.NewRequest(method, path, nil)
		req.Host = host
		req.RemoteAddr = remote
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code
	}
	const addr = "127.0.0.1:53211"
	const path = "/?state=challenge&code=sample"
	for _, p := range []string{"/", "/other" + path, path + "&state=challenge", path + "&code=more", path + "&error=bad", "/?state=challenge&code=", "/?state=other&code=bad"} {
		if test("localhost:5000", p, "GET", addr) != 400 {
			t.Fatal(p)
		}
	}
	if test("localhost:5000", path, "GET", "198.51.100.2:90") != 400 || test("attacker", path, "GET", addr) != 400 || test("localhost:5000", path, "POST", addr) != 400 || len(ch) > 0 {
		t.Fatal("unexpected callback")
	}
	if test("localhost:5000", "/?state=challenge&error=access_denied", "GET", addr) != 200 || !errors.Is((<-ch).err, auth.ErrCanceled) {
		t.Fatal("denied")
	}
}

func TestCloseBrowserAndTimeout(t *testing.T) {
	client := Client{Open: func(string) error { return errors.New("do not expose the callback URL") }}
	if _, err := client.Authorize(t.Context()); err != auth.ErrBrowser {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	client.Open = func(string) error { cancel(); return nil }
	if _, err := client.Authorize(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	ctx, done := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer done()
	client.Open = func(string) error { return nil }
	if _, err := client.Authorize(ctx); !errors.Is(err, auth.ErrTimeout) && !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestRefreshAndErrors(t *testing.T) {
	for i, tc := range []struct {
		code          int
		body, refresh string
		err           error
	}{
		{200, `{"token_type":"Bearer","access_token":"short","refresh_token":"next"}`, "next", nil},
		{200, `{"token_type":"bearer","access_token":"short"}`, "old", nil},
		{400, `{"error":"invalid_grant","error_description":"do-not-return"}`, "", auth.ErrSession},
		{400, `{"error":"invalid_client"}`, "", auth.ErrRegistration},
		{429, "busy", "", auth.ErrMicrosoftDown},
		{500, "", "", auth.ErrMicrosoftDown},
		{200, "not-json", "", auth.ErrResponse},
		{307, "", "", auth.ErrSignIn},
	} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			calls := 0
			client := Client{}
			client.HTTP.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.ParseForm() != nil || r.PostForm.Get("refresh_token") != "old" || r.PostForm.Get("grant_type") != "refresh_token" || r.PostForm.Has("client_secret") || r.URL.String() != tokenURL {
					t.Fatal("invalid refresh request")
				}
				res := response(tc.code, tc.body)
				res.Header.Set("Location", "https://example.invalid/")
				return res, nil
			})
			got, err := client.Refresh(t.Context(), auth.Sensitive("old"))
			if calls != 1 || err != tc.err || got.Refresh.Value() != tc.refresh {
				t.Fatal("unexpected renewal", err)
			}
		})
	}
}
