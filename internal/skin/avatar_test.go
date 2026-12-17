package skin

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"

	"craftmind.local/nova/internal/auth"
)

func encoded(img image.Image) []byte { var b bytes.Buffer; _ = png.Encode(&b, img); return b.Bytes() }
func TestOverlayTransparencyAndNearestNeighbour(t *testing.T) {
	for _, h := range []int{32, 64} {
		src := image.NewNRGBA(image.Rect(0, 0, 64, h))
		src.SetNRGBA(8, 8, color.NRGBA{255, 0, 0, 255})
		src.SetNRGBA(40, 8, color.NRGBA{0, 0, 255, 128})
		src.SetNRGBA(41, 8, color.NRGBA{0, 240, 0, 100})
		src.SetNRGBA(15, 15, color.NRGBA{23, 42, 11, 255})
		raw, err := Render(encoded(src))
		if err != nil {
			t.Fatal(err)
		}
		got, err := png.Decode(bytes.NewReader(raw))
		if err != nil || got.Bounds() != image.Rect(0, 0, 64, 64) {
			t.Fatal(err)
		}
		pixel := func(x, y int) color.NRGBA { return color.NRGBAModel.Convert(got.At(x, y)).(color.NRGBA) }
		if p := pixel(0, 0); p.A != 255 || p.R < 126 || p.R > 127 || p.B != 128 || p != pixel(7, 7) {
			t.Fatal("blend or interpolation", p)
		}
		if p := pixel(8, 2); p.A != 100 || p.G < 238 || p.G > 241 || p != pixel(15, 2) {
			t.Fatal("hat alpha", p)
		}
		if p := pixel(63, 63); p != (color.NRGBA{23, 42, 11, 255}) || pixel(16, 0).A != 0 {
			t.Fatal("crop", p)
		}
	}
	for _, raw := range [][]byte{{1}, encoded(image.NewRGBA(image.Rect(0, 0, 8, 8))), encoded(image.NewRGBA(image.Rect(0, 0, 1024, 512))), make([]byte, maxBytes+1)} {
		if _, err := Render(raw); err == nil {
			t.Error("accepted invalid texture")
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestRendererDoesNotFollowRedirectsOrLeakCredentials(t *testing.T) {
	skin := auth.Texture{URL: "https://textures.minecraft.net/texture/" + strings.Repeat("a", 64), Variant: "SLIM"}
	count := 0
	ok := false
	r := Renderer{Transport: transport(func(req *http.Request) (*http.Response, error) {
		count++
		if req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.Method != "GET" {
			t.Fatal("unexpected credential")
		}
		if req.URL.String() != skin.URL && req.URL.String() != templates+"alex.png" {
			t.Fatal("unexpected origin")
		}
		if !ok && req.URL.String() == skin.URL {
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://example.invalid/"}}, Body: http.NoBody}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(encoded(image.NewRGBA(image.Rect(0, 0, 64, 64)))))}, nil
	})}
	a := r.Resolve(t.Context(), skin, Icon{}, false)
	if !a.Default || !a.Valid() || count != 2 {
		t.Fatal("no official fallback")
	}
	ok = true
	a = r.Resolve(t.Context(), skin, a, false)
	if a.Default || !a.Valid() || count != 3 {
		t.Fatal("custom skin not retried")
	}
	if r.Resolve(t.Context(), skin, a, false) != a || count != 3 {
		t.Fatal("unused cache")
	}
	if r.Resolve(t.Context(), skin, a, true) != a || count != 4 {
		t.Fatal("manual refresh")
	}
}
