// SPDX-License-Identifier: Elastic-2.0

package bankstub

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
)

// logoRoot is the path of the logos, as at the provider.
const logoRoot = "/brands/"

// The size of the invented logo, which is wide like most logos of banks.
const (
	logoWidth  = 240
	logoHeight = 96
)

// logo draws an invented logo for the stub bank. The broken bank answers with bytes that are no
// picture.
func logo(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("country") != BankCountry {
		http.NotFound(w, r)

		return
	}

	switch r.PathValue("name") {
	case BankName:
		w.Header().Set("Content-Type", "image/png")
		_ = png.Encode(w, drawLogo())
	case BrokenBankName:
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("no picture"))
	default:
		http.NotFound(w, r)
	}
}

// drawLogo is a dark square with a light bar in it, and three bars of falling length beside it.
func drawLogo() image.Image {
	dark, light := color.NRGBA{R: 0x1f, G: 0x4e, B: 0x79, A: 0xff}, color.NRGBA{R: 0xf2, G: 0xa5, B: 0x41, A: 0xff}
	picture := image.NewNRGBA(image.Rect(0, 0, logoWidth, logoHeight))
	fill := func(x0, y0, x1, y1 int, c color.Color) {
		draw.Draw(picture, image.Rect(x0, y0, x1, y1), image.NewUniform(c), image.Point{}, draw.Src)
	}
	fill(0, 8, 80, 88, dark)
	fill(16, 40, 64, 56, light)
	fill(100, 16, 240, 32, dark)
	fill(100, 40, 210, 56, dark)
	fill(100, 64, 180, 80, light)

	return picture
}
