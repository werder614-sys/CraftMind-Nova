package accounts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"craftmind.local/nova/internal/auth"
	"craftmind.local/nova/internal/auth/microsoft"
)

const (
	alice = "11111111111111111111111111111111"
	bob   = "22222222222222222222222222222222"
)

type memoryVault struct {
	secrets map[string]auth.Secret
	fail    bool
}

func (v *memoryVault) Load(_ context.Context, id string) (auth.Secret, error) {
	if v.fail {
		return auth.Secret{}, auth.ErrVault
	}
	if value, ok := v.secrets[id]; ok {
		return value, nil
	}
	return auth.Secret{}, auth.ErrSession
}
func (v *memoryVault) Save(_ context.Context, id string, s auth.Secret) error {
	if v.fail {
		return auth.ErrVault
	}
	v.secrets[id] = s
	return nil
}
func (v *memoryVault) Delete(_ context.Context, id string) error {
	if v.fail {
		return auth.ErrVault
	}
	delete(v.secrets, id)
	return nil
}

// Synthetic credentials, profiles and generated pixels are local to tests.
// Only the short-lived loopback callback uses a real socket.
type fixture struct {
	t                                                  *testing.T
	dir                                                string
	vault                                              *memoryVault
	id, name, license                                  string
	denied, revoked, missing, offline, locked, expired bool
	grants, renewals, profiles, skins, licenses        int
}

func mock(t *testing.T) *fixture {
	return &fixture{t: t, dir: t.TempDir(), vault: &memoryVault{secrets: map[string]auth.Secret{}}, id: alice, name: "Alice", license: "product_minecraft"}
}
func (f *fixture) open() *Manager {
	m, err := Open(f.dir, f.vault, microsoft.Client{Open: f.browser, HTTP: auth.HTTP{Transport: f}})
	if err != nil {
		f.t.Fatal(err)
	}
	return m
}
func (f *fixture) browser(address string) error {
	u, err := url.Parse(address)
	if err != nil {
		return err
	}
	q := u.Query()
	outcome := "code=test-code"
	if f.denied {
		outcome = "error=access_denied"
	}
	r, err := http.Get(q.Get("redirect_uri") + "/?" + outcome + "&state=" + q.Get("state"))
	if err != nil {
		return err
	}
	return r.Body.Close()
}
func reply(code int, s string) (*http.Response, error) {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(s))}, nil
}
func (f *fixture) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" {
		f.t.Fatal("insecure transport")
	}
	if r.URL.Path == "/minecraft/profile" || strings.HasPrefix(r.URL.Path, "/entitlements/") {
		if r.Header.Get("Authorization") != "Bearer test-game-bearer" {
			f.t.Fatal("wrong bearer")
		}
	} else if r.Header.Get("Authorization") != "" {
		f.t.Fatal("credential sent to another provider")
	}
	switch r.URL.Host + r.URL.Path {
	case "login.microsoftonline.com/consumers/oauth2/v2.0/token":
		if err := r.ParseForm(); err != nil {
			f.t.Fatal("form")
		}
		f.grants++
		if r.PostForm.Get("grant_type") == "refresh_token" {
			f.renewals++
			if f.revoked {
				return reply(400, `{"error":"invalid_grant","error_description":"private"}`)
			}
			if r.PostForm.Get("refresh_token") != f.vault.secrets[f.id].Value() {
				f.t.Fatal("wrong refresh token")
			}
		}
		return reply(200, fmt.Sprintf(`{"token_type":"Bearer","access_token":"test-msa","refresh_token":"test-rotation-%d"}`, f.grants))
	case "user.auth.xboxlive.com/user/authenticate":
		return reply(200, `{"Token":"test-user","DisplayClaims":{"xui":[{"uhs":"23"}]}}`)
	case "xsts.auth.xboxlive.com/xsts/authorize":
		if f.locked {
			return reply(401, `{"XErr":2148916238}`)
		}
		return reply(200, `{"Token":"test-xsts","DisplayClaims":{"xui":[{"uhs":"23","xid":"11111"}]}}`)
	case "api.minecraftservices.com/authentication/login_with_xbox":
		return reply(200, `{"access_token":"test-game-bearer","token_type":"Bearer","expires_in":86400}`)
	case "api.minecraftservices.com/entitlements/license":
		f.licenses++
		if f.offline {
			return reply(503, "service down")
		}
		if f.expired {
			f.expired = false
			return reply(401, "")
		}
		return reply(200, fmt.Sprintf(`{"items":[{"name":%q}]}`, f.license))
	case "api.minecraftservices.com/minecraft/profile":
		f.profiles++
		if f.missing {
			return reply(404, "")
		}
		return reply(200, fmt.Sprintf(`{"id":%q,"name":%q,"skins":[{"state":"ACTIVE","variant":"SLIM","url":"https://textures.minecraft.net/texture/%s"}]}`, f.id, f.name, f.id+f.id))
	case "textures.minecraft.net/texture/" + f.id + f.id:
		f.skins++
		var data bytes.Buffer
		_ = png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 64, 64)))
		return reply(200, data.String())
	default:
		f.t.Fatal("unexpected service")
	}
	return reply(404, "")
}

func TestRestoreRotateSwitchAndRemove(t *testing.T) {
	f := mock(t)
	m := f.open()
	ctx := t.Context()
	if err := m.SignIn(ctx, "", nil); err != nil {
		t.Fatal(err)
	}
	if !m.Snapshot().Verified || !m.Snapshot().Accounts[0].Avatar.Valid() {
		t.Fatal("profile")
	}
	old := f.vault.secrets[alice]
	if _, err := m.Identity(ctx, alice); err != nil || f.renewals != 0 || f.licenses != 2 || f.skins != 1 {
		t.Fatal("cached session", err)
	}
	m = f.open()
	if m.Snapshot().Verified || m.Snapshot().Active != alice || !m.Snapshot().Accounts[0].Avatar.Valid() {
		t.Fatal("untrusted cached session")
	}
	who, err := m.Identity(ctx, alice)
	if err != nil || who.Name != "Alice" || who.UUID != alice || who.Access() != "test-game-bearer" || who.Demo || f.renewals != 1 || f.vault.secrets[alice] == old {
		t.Fatal("restore", err)
	}
	m.session.Expires = time.Now().Add(time.Second)
	if _, err = m.Identity(ctx, alice); err != nil || f.renewals != 2 {
		t.Fatal("expiry", err)
	}
	f.expired = true
	if _, err = m.Identity(ctx, alice); err != nil || f.renewals != 3 {
		t.Fatal("server expiry", err)
	}
	f.name = "AliceNew"
	if err = m.Refresh(ctx, alice, nil); err != nil || m.Snapshot().Accounts[0].Profile.Name != "AliceNew" || f.skins != 2 {
		t.Fatal("manual refresh", err)
	}
	f.id, f.name, f.license = bob, "Bob", "game_minecraft"
	if err = m.SignIn(ctx, alice, nil); err != auth.ErrAccountMismatch || m.Snapshot().Active != alice {
		t.Fatal("wrong reauthorization")
	}
	if err = m.SignIn(ctx, "", nil); err != nil || len(m.Snapshot().Accounts) != 2 || m.Snapshot().Accounts[1].License != auth.Subscription {
		t.Fatal("switch", err)
	}
	if _, err = m.Identity(ctx, alice); err != auth.ErrAccountMismatch {
		t.Fatal("wrong identity", err)
	}
	if err = m.SignOut(ctx, bob, false); err != nil || !f.vault.secrets[bob].Empty() || m.Snapshot().Accounts[1].SignedIn {
		t.Fatal("sign out")
	}
	if _, err = m.Identity(ctx, bob); err != auth.ErrSession {
		t.Fatal("no session", err)
	}
	if err = m.SignIn(ctx, bob, nil); err != nil || len(m.Snapshot().Accounts) != 2 {
		t.Fatal("sign in again", err)
	}
	if err = m.SignOut(ctx, bob, true); err != nil || len(m.Snapshot().Accounts) != 1 || m.Snapshot().Active != "" {
		t.Fatal("remove")
	}
	f.id, f.name = alice, "Alice"
	if err = m.Select(ctx, alice, nil); err != nil || m.Snapshot().Active != alice {
		t.Fatal("switch back", err)
	}
	view, _ := json.Marshal(m.Snapshot())
	raw, err := os.ReadFile(filepath.Join(f.dir, filename))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"test-rotation", "test-game-bearer", "test-user", "test-xsts", "test-code", "test-msa", bob} {
		if bytes.Contains(raw, []byte(part)) || bytes.Contains(view, []byte(part)) {
			t.Fatal("leaked credential or deleted profile")
		}
	}
	if err = m.Select(ctx, "", nil); err != nil || f.open().Snapshot().Active != "" {
		t.Fatal("demo selection", err)
	}
}

func TestFailuresNeverGrantPlay(t *testing.T) {
	for label, tc := range map[string]struct {
		change func(*fixture)
		err    error
	}{
		"decline": {func(f *fixture) { f.denied = true }, auth.ErrCanceled},
		"license": {func(f *fixture) { f.license = "product_other" }, auth.ErrLicense},
		"profile": {func(f *fixture) { f.missing = true }, auth.ErrProfile},
		"service": {func(f *fixture) { f.offline = true }, auth.ErrMinecraftDown},
		"family":  {func(f *fixture) { f.locked = true }, auth.ErrXboxChild},
		"vault":   {func(f *fixture) { f.vault.fail = true }, auth.ErrVault},
	} {
		t.Run(label, func(t *testing.T) {
			f := mock(t)
			tc.change(f)
			m := f.open()
			if err := m.SignIn(t.Context(), "", nil); err != tc.err {
				t.Fatal("failure", err)
			}
			if f.license != "product_minecraft" && f.profiles != 0 {
				t.Fatal("queried profile without entitlement")
			}
			if len(m.Snapshot().Accounts) != 0 || len(f.vault.secrets) != 0 || m.Snapshot().Verified {
				t.Fatal("unexpected grant")
			}
		})
	}
}
func TestRevocationAndLossOfEntitlement(t *testing.T) {
	f := mock(t)
	m := f.open()
	ctx := t.Context()
	if err := m.SignIn(ctx, "", nil); err != nil {
		t.Fatal(err)
	}
	f.license = ""
	if _, err := m.Identity(ctx, alice); err != auth.ErrLicense || m.Snapshot().Verified || m.Snapshot().Accounts[0].License != auth.Missing {
		t.Fatal("license loss", err)
	}
	f.license = "game_minecraft"
	if _, err := m.Identity(ctx, alice); err != nil || !m.Snapshot().Verified {
		t.Fatal("recovered entitlement", err)
	}
	f.revoked = true
	if err := m.Refresh(ctx, alice, nil); err != auth.ErrSession || m.Snapshot().Verified || len(f.vault.secrets) != 0 || f.open().Snapshot().Accounts[0].SignedIn {
		t.Fatal("revocation", err)
	}
}

func TestStaleWindowsAndCorruptStorage(t *testing.T) {
	f := mock(t)
	first, second := f.open(), f.open()
	if err := first.SignIn(t.Context(), "", nil); err != nil {
		t.Fatal(err)
	}
	if err := second.SignIn(t.Context(), "", nil); err != auth.ErrConflict {
		t.Fatal(err)
	}
	file := filepath.Join(f.dir, filename)
	if err := os.WriteFile(file, []byte(`{"Active":"other","Accounts":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(f.dir, f.vault, microsoft.Client{}); err != auth.ErrStorage {
		t.Fatal("corrupt index", err)
	}
}

func TestConcurrentWindowCannotRotateOrResurrectSignedOutAccount(t *testing.T) {
	ctx := t.Context()
	f := mock(t)
	first := f.open()
	if err := first.SignIn(ctx, "", nil); err != nil {
		t.Fatal(err)
	}
	second := f.open()
	// Force the competing window into each critical phase while the
	// refresh is in progress. The profile metadata is still identical.
	old := f.vault.secrets[alice]
	seen := false
	err := first.Refresh(ctx, alice, func(stage string) {
		if stage != "renew" {
			return
		}
		seen = true
		if err := second.Refresh(ctx, alice, nil); err != auth.ErrAccountBusy {
			t.Fatal("overlapping token rotation", err)
		}
		if err := second.SignOut(ctx, alice, false); err != auth.ErrAccountBusy {
			t.Fatal("concurrent deletion", err)
		}
		if err := second.Select(ctx, "", nil); err != auth.ErrAccountBusy {
			t.Fatal("concurrent selection", err)
		}
	})
	if err != nil || !seen || f.renewals != 1 || old == f.vault.secrets[alice] {
		t.Fatal("rotation", err)
	}
	if err := second.SignOut(ctx, alice, false); err != nil {
		t.Fatal("lock not released", err)
	}
	if _, err := first.Identity(ctx, alice); err != auth.ErrConflict || first.Snapshot().Verified {
		t.Fatal("stale window after sign-out", err)
	}
	if len(f.vault.secrets) != 0 || f.open().Snapshot().Accounts[0].SignedIn {
		t.Fatal("credential restored after sign-out")
	}
}
