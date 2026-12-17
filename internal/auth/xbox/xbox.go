// Package xbox exchanges the Microsoft grant for a user ticket, then a
// Minecraft-specific XSTS ticket. Neither ticket is persisted.
package xbox

import (
	"context"
	"encoding/json"
	"strings"

	"craftmind.local/nova/internal/auth"
)

const (
	userEndpoint = "https://user.auth.xboxlive.com/user/authenticate"
	xstsEndpoint = "https://xsts.auth.xboxlive.com/xsts/authorize"
)

type Client struct{ HTTP auth.HTTP }
type Ticket struct {
	Token      auth.Secret
	Hash, XUID string
}
type response struct {
	Token         string
	DisplayClaims struct {
		XUI []struct {
			UHS  string
			XID  json.Number
			XUID json.Number
		}
	}
}

func (c Client) Authenticate(ctx context.Context, access auth.Secret) (Ticket, error) {
	if access.Empty() {
		return Ticket{}, auth.ErrSignIn
	}
	user, err := c.ticket(ctx, userEndpoint, "http://auth.xboxlive.com", map[string]any{
		"AuthMethod": "RPS", "SiteName": "user.auth.xboxlive.com", "RpsTicket": "d=" + access.Value(),
	})
	if err != nil {
		return Ticket{}, err
	}
	xsts, err := c.ticket(ctx, xstsEndpoint, "rp://api.minecraftservices.com/", map[string]any{
		"SandboxId": "RETAIL", "UserTokens": []string{user.Token.Value()},
	})
	if err != nil {
		return Ticket{}, err
	}
	if xsts.Hash != user.Hash || (user.XUID != "" && xsts.XUID != "" && user.XUID != xsts.XUID) {
		return Ticket{}, auth.ErrAccountMismatch
	}
	if xsts.XUID == "" {
		xsts.XUID = user.XUID
	}
	return xsts, nil
}

func (c Client) ticket(ctx context.Context, endpoint, party string, properties map[string]any) (Ticket, error) {
	var data response
	failure, err := c.HTTP.Post(ctx, endpoint, map[string]any{
		"Properties": properties, "RelyingParty": party, "TokenType": "JWT",
	}, &data, auth.ErrXboxDown)
	if err != nil {
		return Ticket{}, err
	}
	if failure.Status != 0 {
		switch failure.XErr {
		case 2148916233:
			return Ticket{}, auth.ErrXboxProfile
		case 2148916235:
			return Ticket{}, auth.ErrXboxRegion
		case 2148916236, 2148916237:
			return Ticket{}, auth.ErrXboxAge
		case 2148916238, 2148916229:
			return Ticket{}, auth.ErrXboxChild
		case 0:
			if failure.Status != 403 {
				return Ticket{}, auth.ErrSignIn
			}
		}
		return Ticket{}, auth.ErrXboxRestriction
	}
	if !auth.ValidToken(data.Token) || len(data.DisplayClaims.XUI) != 1 {
		return Ticket{}, auth.ErrResponse
	}
	claim := data.DisplayClaims.XUI[0]
	if !auth.ValidToken(claim.UHS) || len(claim.UHS) > 128 || strings.ContainsAny(claim.UHS, ";=") {
		return Ticket{}, auth.ErrResponse
	}
	id := claim.XID.String()
	if id == "" {
		id = claim.XUID.String()
	}
	if id != "" && !auth.ValidXUID(id) {
		return Ticket{}, auth.ErrResponse
	}
	return Ticket{Token: auth.Sensitive(data.Token), Hash: claim.UHS, XUID: id}, nil
}
