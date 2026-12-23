// SPDX-License-Identifier: GPL-3.0-or-later

package render

import (
	"bytes"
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

func TestPaintStacksBlocksWithoutGap(t *testing.T) {
	face, err := LoadFace("", 32)
	if err != nil {
		t.Fatal(err)
	}
	p := Painter{Face: face, Foreground: color.RGBA{0xff, 0xff, 0xff, 0xff}, Background: color.RGBA{0, 0, 0, 0xff}}
	a, b := layout.Plain("aaaa"), layout.Plain("bbbb")
	area := image.Rect(0, 0, 200, 200)

	split := image.NewRGBA(area)
	p.Paint(split, []image.Rectangle{area}, []layout.Block{{a}, {b}})
	joined := image.NewRGBA(area)
	p.Paint(joined, []image.Rectangle{area}, []layout.Block{{a, b}})

	if !bytes.Equal(split.Pix, joined.Pix) {
		t.Error("a block boundary added vertical space")
	}
}
