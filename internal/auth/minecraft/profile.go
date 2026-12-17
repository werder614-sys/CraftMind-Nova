package minecraft

import (
	"context"
	"regexp"
	"strings"

	"craftmind.local/nova/internal/auth"
)

type texture struct{ State, URL, Variant string }

var textureURL = regexp.MustCompile(`^https?://textures\.minecraft\.net/texture/([a-fA-F0-9]{32,64})$`)

// Only canonical Minecraft texture URLs are ever stored or downloaded.
// Old profiles can contain http:// URLs. Upgrade those to HTTPS.
func TextureURL(raw string) string {
	m := textureURL.FindStringSubmatch(raw)
	if m == nil {
		return ""
	}
	return "https://textures.minecraft.net/texture/" + strings.ToLower(m[1])
}

func (c Client) Profile(ctx context.Context, s Session) (auth.Profile, error) {
	var record struct {
		ID, Name     string
		Skins, Capes []texture
	}
	if err := c.get(ctx, "/minecraft/profile", s, &record); err != nil {
		return auth.Profile{}, err
	}
	p := auth.Profile{Name: record.Name, UUID: strings.ToLower(record.ID)}
	if !p.Valid() {
		return auth.Profile{}, auth.ErrResponse
	}
	for _, skin := range record.Skins {
		if skin.State != "ACTIVE" {
			continue
		}
		p.Skin.URL = TextureURL(skin.URL)
		p.Skin.Variant = "CLASSIC"
		if strings.EqualFold(skin.Variant, "slim") {
			p.Skin.Variant = "SLIM"
		}
		break
	}
	for _, cape := range record.Capes {
		if cape.State == "ACTIVE" {
			p.Cape.URL = TextureURL(cape.URL)
			break
		}
	}
	return p, nil
}
