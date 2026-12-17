// Package minecraft verifies access with Minecraft Services. Microsoft sign-in,
// an Xbox identity and even an existing Java profile are insufficient alone.
package minecraft

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"craftmind.local/nova/internal/auth"
	"craftmind.local/nova/internal/auth/xbox"
	"github.com/google/uuid"
)

const origin = "https://api.minecraftservices.com"

type Client struct{ HTTP auth.HTTP }
type Session struct {
	Access  auth.Secret `json:"-"`
	XUID    string
	Expires time.Time
}

func (s Session) Usable(now time.Time) bool {
	return !s.Access.Empty() && s.Expires.After(now.Add(2*time.Minute))
}

func (c Client) Login(ctx context.Context, ticket xbox.Ticket) (Session, error) {
	if ticket.Token.Empty() || ticket.Hash == "" {
		return Session{}, auth.ErrSignIn
	}
	identity := "XBL3.0 x=" + ticket.Hash + ";" + ticket.Token.Value()
	var data struct {
		Access  string `json:"access_token"`
		Type    string `json:"token_type"`
		Expires int64  `json:"expires_in"`
		XUID    json.Number
	}
	issued := time.Now()
	failure, err := c.HTTP.Post(ctx, origin+"/authentication/login_with_xbox", map[string]any{"identityToken": identity}, &data, auth.ErrMinecraftDown)
	if err != nil {
		return Session{}, err
	}
	if failure.Status == http.StatusNotFound || failure.Status == http.StatusMethodNotAllowed {
		failure, err = c.HTTP.Post(ctx, origin+"/launcher/login", map[string]any{"xtoken": identity, "platform": "PC_LAUNCHER"}, &data, auth.ErrMinecraftDown)
		if err != nil {
			return Session{}, err
		}
	}
	if failure.Status == 403 {
		return Session{}, auth.ErrRegistration
	}
	if failure.Status != 0 {
		return Session{}, auth.ErrSignIn
	}
	if !auth.ValidToken(data.Access) || !strings.EqualFold(data.Type, "Bearer") || data.Expires <= 0 || data.Expires > 7*86400 {
		return Session{}, auth.ErrResponse
	}
	id := ticket.XUID
	for _, candidate := range []string{data.XUID.String(), tokenXUID(data.Access)} {
		if candidate == "" {
			continue
		}
		if id != "" && id != candidate {
			return Session{}, auth.ErrAccountMismatch
		}
		id = candidate
	}
	if !auth.ValidXUID(id) {
		return Session{}, auth.ErrResponse
	}
	session := Session{Access: auth.Sensitive(data.Access), XUID: id, Expires: issued.Add(time.Duration(data.Expires) * time.Second)}
	if !session.Usable(time.Now()) {
		return Session{}, auth.ErrResponse
	}
	return session, nil
}

// Some XSTS responses supply only the user hash. The access token received
// over TLS may supply the XUID required by the launch manifest. This is
// metadata only. Never infer ownership or profile identity from JWT claims.
func tokenXUID(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return ""
	}
	var claims struct{ XUID json.Number }
	if json.Unmarshal(raw, &claims) != nil {
		return ""
	}
	return claims.XUID.String()
}

func (c Client) get(ctx context.Context, resource string, s Session, out any) error {
	if s.Access.Empty() {
		return auth.ErrRejectedToken
	}
	failure, err := c.HTTP.Request(ctx, origin+resource, nil, "application/json", s.Access, out, auth.ErrMinecraftDown)
	if err != nil {
		return err
	}
	switch failure.Status {
	case 0:
		return nil
	case http.StatusUnauthorized:
		return auth.ErrRejectedToken
	case http.StatusForbidden:
		return auth.ErrRegistration
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		if resource == "/minecraft/profile" && failure.Status == http.StatusNotFound {
			return auth.ErrProfile
		}
		return errEndpoint
	default:
		return auth.ErrResponse
	}
}

const errEndpoint auth.Problem = "unsupported_endpoint"

// The current license endpoint includes play rights granted by a subscription.
// A profile from an expired subscription must never stand in for an entitlement.
func (c Client) License(ctx context.Context, s Session) (auth.License, error) {
	var reply struct{ Items []struct{ Name string } }
	requestID := uuid.NewString()
	err := c.get(ctx, "/entitlements/license?requestId="+requestID, s, &reply)
	if err == errEndpoint {
		err = c.get(ctx, "/entitlements/mcstore?requestId="+requestID, s, &reply)
	}
	if err != nil {
		return "", err
	}
	if reply.Items == nil {
		return "", auth.ErrResponse
	}
	game := false
	for _, item := range reply.Items {
		switch item.Name {
		case "product_minecraft":
			return auth.Owned, nil
		case "game_minecraft":
			game = true
		}
	}
	if game {
		return auth.Subscription, nil
	}
	return auth.Missing, auth.ErrLicense
}
