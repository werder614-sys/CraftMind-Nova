// Package skin renders an account icon from the original Minecraft skin.
// Downloaded textures are never handed to the WebView.
package skin

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"time"

	"craftmind.local/nova/internal/auth"
	"craftmind.local/nova/internal/auth/minecraft"
)

const (
	iconSize  = 64
	maxBytes  = 1 << 20
	templates = "https://assets.mojang.com/SkinTemplates/"
)

var errTexture = errors.New("invalid or unavailable Minecraft skin")

type Icon struct {
	PNG     string // base64 of the composited 64x64 image only
	Default bool
}

func (icon Icon) Valid() bool {
	if len(icon.PNG) > 32*1024 || len(icon.PNG) == 0 {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(icon.PNG)
	if err != nil {
		return false
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != iconSize || cfg.Height != iconSize {
		return false
	}
	_, err = png.Decode(bytes.NewReader(raw))
	return err == nil
}

type Renderer struct{ Transport http.RoundTripper }

// Resolve may return an empty icon during a provider outage. The UI can
// still display the account and its license without delaying sign-in.
func (r Renderer) Resolve(ctx context.Context, skin auth.Texture, cached Icon, force bool) Icon {
	if !force && cached.PNG != "" && (!cached.Default || skin.URL == "") {
		return cached
	}
	if url := minecraft.TextureURL(skin.URL); url != "" {
		if icon, err := r.from(ctx, url); err == nil {
			return Icon{PNG: icon}
		}
	}
	if cached.PNG != "" {
		return cached
	}
	name := "steve.png"
	if skin.Variant == "SLIM" {
		name = "alex.png"
	}
	icon, _ := r.from(ctx, templates+name)
	return Icon{PNG: icon, Default: true}
}
func (r Renderer) from(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", errTexture
	}
	client := http.Client{Transport: r.Transport, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return "", errTexture
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.ContentLength > maxBytes {
		return "", errTexture
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil {
		return "", errTexture
	}
	raw, err := Render(data)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}

// Render supports both current skins and the old 64x32 layout, including
// integer-resolution variants. Limit dimensions before allocating pixels.
func Render(raw []byte) ([]byte, error) {
	if len(raw) > maxBytes {
		return nil, errTexture
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width < 64 || cfg.Width > 512 || cfg.Width%64 != 0 || (cfg.Height != cfg.Width && cfg.Height*2 != cfg.Width) {
		return nil, errTexture
	}
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errTexture
	}
	scale := cfg.Width / 64
	side := 8 * scale
	face := image.NewNRGBA(image.Rect(0, 0, side, side))
	draw.Draw(face, face.Bounds(), src, image.Pt(8*scale, 8*scale), draw.Src)
	draw.Draw(face, face.Bounds(), src, image.Pt(40*scale, 8*scale), draw.Over)
	dst := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
	for y := range iconSize {
		for x := range iconSize {
			dst.SetNRGBA(x, y, face.NRGBAAt(x*side/iconSize, y*side/iconSize))
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, dst); err != nil {
		return nil, errTexture
	}
	return b.Bytes(), nil
}
