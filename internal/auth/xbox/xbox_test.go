package xbox

import (
	"craftmind.local/nova/internal/auth"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func testResponse(code int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestUserAndXSTS(t *testing.T) {
	for _, wrong := range []bool{false, true} {
		calls := 0
		var c Client
		c.HTTP.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != "POST" || r.Header.Get("Authorization") != "" {
				t.Fatal("request")
			}
			var body struct {
				RelyingParty, TokenType string
				Properties              struct {
					AuthMethod, RpsTicket, SiteName, SandboxId string
					UserTokens                                 []string
				}
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.TokenType != "JWT" {
				t.Fatal("body")
			}
			if calls == 1 {
				if r.URL.String() != userEndpoint || body.RelyingParty != "http://auth.xboxlive.com" || body.Properties.AuthMethod != "RPS" || body.Properties.RpsTicket != "d=msa" || body.Properties.SiteName != "user.auth.xboxlive.com" {
					t.Fatal("user grant")
				}
				return testResponse(200, `{"Token":"user","DisplayClaims":{"xui":[{"uhs":"21","xid":"111"}]}}`)
			}
			if r.URL.String() != xstsEndpoint || body.RelyingParty != "rp://api.minecraftservices.com/" || body.Properties.SandboxId != "RETAIL" || strings.Join(body.Properties.UserTokens, "") != "user" {
				t.Fatal("xsts")
			}
			if wrong {
				return testResponse(200, `{"Token":"other","DisplayClaims":{"xui":[{"uhs":"19"}]}}`)
			}
			return testResponse(200, `{"Token":"ticket","DisplayClaims":{"xui":[{"uhs":"21"}]}}`)
		})
		ticket, err := c.Authenticate(t.Context(), auth.Sensitive("msa"))
		if calls != 2 {
			t.Fatal("missing exchange")
		}
		if wrong {
			if err != auth.ErrAccountMismatch {
				t.Fatal(err)
			}
			continue
		}
		if err != nil || ticket.XUID != "111" || ticket.Token.Value() != "ticket" {
			t.Fatal("missing ticket", err)
		}
	}
}

func TestXboxErrorCodes(t *testing.T) {
	for n, want := range map[int64]error{2148916238: auth.ErrXboxChild, 2148916229: auth.ErrXboxChild, 2148916237: auth.ErrXboxAge, 2148916233: auth.ErrXboxProfile, 2148916235: auth.ErrXboxRegion, 2148916227: auth.ErrXboxRestriction, 2148916234: auth.ErrXboxRestriction, 0: auth.ErrSignIn} {
		var c Client
		c.HTTP.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
			return testResponse(401, fmt.Sprintf(`{"XErr":%d,"Message":"private"}`, n))
		})
		if _, err := c.Authenticate(t.Context(), auth.Sensitive("msa")); err != want {
			t.Errorf("%d: %v", n, err)
		}
	}
}
