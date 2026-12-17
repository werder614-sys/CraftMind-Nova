package minecraft

import (
	"craftmind.local/nova/internal/auth"
	"craftmind.local/nova/internal/auth/xbox"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(code int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}
func fixture(fn roundTrip) Client { return Client{HTTP: auth.HTTP{Transport: fn}} }
func session() Session            { return Session{Access: auth.Sensitive("game-only")} }
func TestExchange(t *testing.T) {
	token := "sample." + base64.RawURLEncoding.EncodeToString([]byte(`{"xuid":"1234"}`)) + ".test"
	c := fixture(func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.String() != origin+"/authentication/login_with_xbox" || r.Header.Get("Authorization") != "" {
			t.Fatal("endpoint")
		}
		var fields map[string]string
		if json.NewDecoder(r.Body).Decode(&fields) != nil || fields["identityToken"] != "XBL3.0 x=12;ticket" {
			t.Fatal("ticket format")
		}
		return response(200, `{"token_type":"Bearer","access_token":"`+token+`","expires_in":3600}`)
	})
	ticket := xbox.Ticket{Hash: "12", Token: auth.Sensitive("ticket")}
	s, err := c.Login(t.Context(), ticket)
	if err != nil || s.XUID != "1234" || !s.Usable(time.Now()) || s.Usable(time.Now().Add(59*time.Minute)) {
		t.Fatal("session", err)
	}
	ticket.XUID = "1111"
	if _, err = c.Login(t.Context(), ticket); err != auth.ErrAccountMismatch {
		t.Fatal(err)
	}
}
func TestLicenseIsNotProfilePresence(t *testing.T) {
	for _, tt := range []struct {
		code     int
		items    string
		expected auth.License
		err      error
	}{
		{200, `{"items":[{"name":"game_minecraft"},{"name":"product_minecraft"}]}`, auth.Owned, nil},
		{200, `{"items":[{"name":"game_minecraft"}]}`, auth.Subscription, nil},
		{200, `{"items":[{"name":"game_minecraft_bedrock"}]}`, auth.Missing, auth.ErrLicense},
		{200, `{"items":[]}`, auth.Missing, auth.ErrLicense},
		{200, `{}`, "", auth.ErrResponse},
		{500, "", "", auth.ErrMinecraftDown},
		{401, "", "", auth.ErrRejectedToken},
		{403, "", "", auth.ErrRegistration},
	} {
		c := fixture(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/entitlements/license" || r.Method != "GET" || r.Header.Get("Authorization") != "Bearer game-only" || r.URL.Query().Get("requestId") == "" {
				t.Fatal("authorization")
			}
			return response(tt.code, tt.items)
		})
		got, err := c.License(t.Context(), session())
		if got != tt.expected || err != tt.err {
			t.Error(got, err)
		}
	}
}

func TestProfileAndTextures(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	const skin = "textures.minecraft.net/texture/" + id + id
	c := fixture(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != origin+"/minecraft/profile" || r.Header.Get("Authorization") != "Bearer game-only" {
			t.Fatal("profile")
		}
		return response(200, `{"id":"`+id+`","name":"Sample","skins":[{"state":"INACTIVE","variant":"CLASSIC"},{"state":"ACTIVE","variant":"SLIM","url":"http://`+skin+`"}],"capes":[{"state":"ACTIVE","url":"https://`+skin+`"}]}`)
	})
	p, err := c.Profile(t.Context(), session())
	if err != nil || p.Skin.Variant != "SLIM" || p.Name != "Sample" || p.UUID != id || p.Skin.URL != "https://"+skin || p.Cape.URL != p.Skin.URL {
		t.Fatal(err)
	}
	for _, u := range []string{"https://example.net/" + skin, "https://" + skin + "?token=test", "http://127.0.0.1/", "https://textures.minecraft.net@localhost/texture/" + id, "file:///skin"} {
		if TextureURL(u) != "" {
			t.Fatal("untrusted texture")
		}
	}
	c = fixture(func(*http.Request) (*http.Response, error) { return response(404, `{"error":"untrusted"}`) })
	if _, err := c.Profile(t.Context(), session()); err != auth.ErrProfile {
		t.Fatal(err)
	}
}
