// SPDX-License-Identifier: GPL-3.0-or-later

package render

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/joncbenderkh/background-image/internal/layout"
)

func TestPaintClipsToArea(t *testing.T) {
	face, err := LoadFace("", 32)
	if err != nil {
		t.Fatal(err)
	}
	bg := color.RGBA{0, 0, 0, 0xff}
	p := Painter{Face: face, Foreground: color.RGBA{0xff, 0xff, 0xff, 0xff}, Background: bg}
	img := image.NewRGBA(image.Rect(0, 0, 400, 200))
	left := image.Rect(0, 0, 200, 200)
	wide := layout.Block{layout.Line{{Text: strings.Repeat("W", 40), Highlight: true}}}

	p.Paint(img, []image.Rectangle{left}, []layout.Block{wide})

	for y := 0; y < 200; y++ {
		for x := 200; x < 400; x++ {
			if img.RGBAAt(x, y) != bg {
				t.Fatalf("pixel (%d,%d) outside the area was drawn", x, y)
			}
		}
	}
}
