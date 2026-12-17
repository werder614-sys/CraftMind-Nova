//go:build desktop && production && nativecheck

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// This transport and the simulated browser are only linked into the native
// test program. No real account or game process participates in the test.
type accountTransport struct {
	attempts atomic.Int32
	checks   atomic.Int32
	profiles atomic.Int32
	second   atomic.Bool
	denied   atomic.Bool
}

func (p *NativeProbe) BrowserWaiting() bool { return p.accounts.attempts.Load() == 1 }

func (f *accountTransport) open(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Host != "login.microsoftonline.com" {
		return fmt.Errorf("unexpected authorization URL")
	}
	if f.attempts.Add(1) == 1 {
		return nil // First attempt must be canceled through the window.
	}
	q := u.Query()
	callback, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || callback.Scheme != "http" || callback.Hostname() != "localhost" || callback.Port() == "" {
		return fmt.Errorf("unexpected callback")
	}
	callback.RawQuery = url.Values{"code": {"native-fixture-code"}, "state": {q.Get("state")}}.Encode()
	client := http.Client{Timeout: 5 * time.Second}
	res, err := client.Get(callback.String())
	if err != nil {
		return fmt.Errorf("loopback unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("loopback rejected the simulated response")
	}
	return nil
}

func (f *accountTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	const id = "11111111111111111111111111111111"
	const skin = "textures.minecraft.net/texture/" + id + id
	var body string
	switch r.URL.Host + r.URL.Path {
	case "login.microsoftonline.com/consumers/oauth2/v2.0/token":
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		interactive := r.PostForm.Get("grant_type") == "authorization_code"
		f.denied.Store(interactive && f.attempts.Load() == 5)
		f.second.Store((interactive && f.attempts.Load() == 4) || r.PostForm.Get("refresh_token") == "native-fixture-b")
		refresh := "native-fixture-a"
		if f.second.Load() {
			refresh = "native-fixture-b"
		}
		body = fmt.Sprintf(`{"token_type":"Bearer","access_token":"native-fixture-msa","refresh_token":%q}`, refresh)
	case "user.auth.xboxlive.com/user/authenticate", "xsts.auth.xboxlive.com/xsts/authorize":
		xid := "11111"
		if f.second.Load() {
			xid = "22222"
		}
		body = fmt.Sprintf(`{"Token":"native-fixture-xbox","DisplayClaims":{"xui":[{"uhs":"23","xid":%q}]}}`, xid)
	case "api.minecraftservices.com/authentication/login_with_xbox":
		body = `{"access_token":"native-fixture-game","token_type":"Bearer","expires_in":86400}`
	case "api.minecraftservices.com/entitlements/license":
		if f.checks.Add(1) == 1 {
			body = `{"items":[{"name":"game_minecraft"}]}`
		} else if f.denied.Load() {
			body = `{"items":[]}`
		} else {
			body = `{"items":[{"name":"product_minecraft"}]}`
		}
	case "api.minecraftservices.com/minecraft/profile":
		name := "NovaTest"
		if f.profiles.Add(1) > 1 {
			name = "NovaUpdated"
		}
		if f.second.Load() {
			body = `{"id":"22222222222222222222222222222222","name":"SecondUser","skins":[{"state":"ACTIVE","variant":"CLASSIC","url":"https://` + skin + `"}]}`
		} else {
			body = fmt.Sprintf(`{"id":%q,"name":%q,"skins":[{"state":"ACTIVE","variant":"SLIM","url":"https://%s"}],"capes":[{"state":"ACTIVE","url":"https://%s"}]}`, id, name, skin, skin)
		}
	case skin:
		src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
		src.SetNRGBA(8, 8, color.NRGBA{R: 255, A: 255})
		src.SetNRGBA(40, 8, color.NRGBA{B: 255, A: 128})
		var b bytes.Buffer
		if err := png.Encode(&b, src); err != nil {
			return nil, err
		}
		body = b.String()
	default:
		return nil, fmt.Errorf("unexpected account service")
	}
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}
