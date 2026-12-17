// Package microsoft implements interactive sign-in for a desktop public
// client. Only the system browser and Microsoft ever see a password.
package microsoft

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"craftmind.local/nova/internal/auth"
)

const (
	authorizeURL = "https://login.microsoftonline.com/consumers/oauth2/v2.0/authorize"
	tokenURL     = "https://login.microsoftonline.com/consumers/oauth2/v2.0/token"
	scopes       = "XboxLive.signin offline_access"
)

type Client struct {
	HTTP     auth.HTTP
	Open     func(string) error
	Returned func()
}

type Grant struct{ Access, Refresh auth.Secret }
type callback struct {
	code string
	err  error
}

func random() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func (c Client) Authorize(ctx context.Context) (Grant, error) {
	if err := ctx.Err(); err != nil {
		return Grant{}, err
	}
	if c.Open == nil {
		return Grant{}, auth.ErrBrowser
	}
	// Use the registered localhost URI with a different OS-selected port
	// for every attempt. Never listen on wildcard or public addresses.
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return Grant{}, auth.ErrCallback
	}
	host := "localhost:" + strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	redirect := "http://" + host
	verifier, state := random(), random()
	digest := sha256.Sum256([]byte(verifier))
	params := url.Values{
		"client_id": {auth.ClientID}, "response_type": {"code"}, "response_mode": {"query"},
		"redirect_uri": {redirect}, "scope": {scopes}, "prompt": {"select_account"}, "state": {state},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])}, "code_challenge_method": {"S256"},
	}
	result := c.wait(ctx, listener, host, state, authorizeURL+"?"+params.Encode())
	if result.err != nil {
		return Grant{}, result.err
	}
	return c.exchange(ctx, url.Values{
		"grant_type": {"authorization_code"}, "code": {result.code}, "code_verifier": {verifier}, "redirect_uri": {redirect},
	}, auth.Secret{})
}

func (c Client) wait(parent context.Context, ln net.Listener, host, state, uri string) callback {
	ctx, cancel := context.WithTimeout(parent, 3*time.Minute)
	defer cancel()
	defer ln.Close()
	answers := make(chan callback, 1)
	server := &http.Server{
		ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 6 * time.Second, WriteTimeout: 6 * time.Second,
		IdleTimeout: time.Second, MaxHeaderBytes: 16 << 10, ErrorLog: log.New(io.Discard, "", 0),
		Handler: callbackHandler(host, state, answers),
	}
	defer server.Close()
	stopped := make(chan struct{})
	go func() { _ = server.Serve(ln); close(stopped) }()
	// Some desktop openers wait for the browser to exit. The callback
	// deadline and cancellation must remain usable in the meantime.
	opened := make(chan error, 1)
	go func() { opened <- c.Open(uri) }()
	for {
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return callback{err: auth.ErrTimeout}
			}
			return callback{err: ctx.Err()}
		case <-stopped:
			return callback{err: auth.ErrCallback}
		case err := <-opened:
			if err != nil {
				return callback{err: auth.ErrBrowser}
			}
		case result := <-answers:
			// Finish writing the response, then shut down the loopback
			// listener before exchanging the short-lived code.
			shutdown, done := context.WithTimeout(context.Background(), time.Second)
			_ = server.Shutdown(shutdown)
			done()
			if c.Returned != nil && ctx.Err() == nil {
				c.Returned()
			}
			return result
		}
	}
}

func callbackHandler(host, state string, answers chan<- callback) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Connection", "close")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		addr, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || !net.ParseIP(addr).IsLoopback() || r.Method != "GET" || r.Host != host || r.URL.EscapedPath() != "/" || r.URL.IsAbs() {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		params, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(params["state"]) != 1 || subtle.ConstantTimeCompare([]byte(state), []byte(params.Get("state"))) != 1 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var result callback
		switch {
		case len(params["error"]) == 1 && len(params["code"]) == 0:
			result.err = oauthError(params.Get("error"), false)
		case len(params["code"]) == 1 && len(params["error"]) == 0 && params.Get("code") != "" && len(params.Get("code")) < 8192:
			result.code = params.Get("code")
		default:
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		select {
		case answers <- result:
			_, _ = io.WriteString(w, "Ответ получен. Вернитесь в CRAFTMIND nova. Эту вкладку можно закрыть.")
		default:
			w.WriteHeader(http.StatusConflict)
		}
	})
}

func (c Client) Refresh(ctx context.Context, old auth.Secret) (Grant, error) {
	if old.Empty() {
		return Grant{}, auth.ErrSession
	}
	return c.exchange(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {old.Value()}}, old)
}

func (c Client) exchange(ctx context.Context, form url.Values, old auth.Secret) (Grant, error) {
	form.Set("client_id", auth.ClientID)
	form.Set("scope", scopes)
	var data struct {
		Access    string `json:"access_token"`
		Refresh   string `json:"refresh_token"`
		TokenType string `json:"token_type"`
	}
	fail, err := c.HTTP.Request(ctx, tokenURL, []byte(form.Encode()), "application/x-www-form-urlencoded", auth.Secret{}, &data, auth.ErrMicrosoftDown)
	if err != nil {
		return Grant{}, err
	}
	if fail.Status != 0 {
		return Grant{}, oauthError(fail.OAuth, !old.Empty())
	}
	if data.Refresh == "" {
		data.Refresh = old.Value()
	}
	if !auth.ValidToken(data.Access) || !auth.ValidToken(data.Refresh) || (data.TokenType != "bearer" && data.TokenType != "Bearer") {
		return Grant{}, auth.ErrResponse
	}
	return Grant{auth.Sensitive(data.Access), auth.Sensitive(data.Refresh)}, nil
}

func oauthError(code string, renewal bool) error {
	switch code {
	case "access_denied":
		if !renewal {
			return auth.ErrCanceled
		}
		return auth.ErrSession
	case "invalid_grant", "interaction_required", "consent_required", "login_required":
		if renewal {
			return auth.ErrSession
		}
	case "invalid_client", "unauthorized_client", "invalid_scope", "invalid_request":
		return auth.ErrRegistration
	case "temporarily_unavailable", "server_error":
		return auth.ErrMicrosoftDown
	}
	return auth.ErrSignIn
}
