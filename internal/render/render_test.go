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

func TestPaintDrawsCenteredDividerTick(t *testing.T) {
	face, err := LoadFace("", 32)
	if err != nil {
		t.Fatal(err)
	}
	fg, bg := color.RGBA{0xff, 0xff, 0xff, 0xff}, color.RGBA{0, 0, 0, 0xff}
	p := Painter{Face: face, Foreground: fg, Background: bg}
	row := layout.Line{{Text: "aa"}, {Text: "      ", Divider: true}, {Text: "bb"}}
	block := layout.Block{row, row, row, row, row, row, row, row}
	area := image.Rect(0, 0, 400, 600)
	img := image.NewRGBA(area)
	p.Paint(img, []image.Rectangle{area}, []layout.Block{block})

	lineHeight := face.Metrics().Height.Ceil()
	var columns []int
	for x := area.Min.X; x < area.Max.X; x++ {
		lit, first, last := 0, -1, -1
		for y := area.Min.Y; y < area.Max.Y; y++ {
			if img.RGBAAt(x, y) == fg {
				lit++
				if first < 0 {
					first = y
				}
				last = y
			}
		}
		if lit == 3*lineHeight && last-first+1 == lit {
			columns = append(columns, x)
		}
	}
	if len(columns) != 1 {
		t.Fatalf("found %d solid %dpx-tall columns, want exactly one 1px divider", len(columns), 3*lineHeight)
	}
	advance, _ := face.GlyphAdvance('0')
	left := (400 - advance.Round()*10) / 2
	if want := left + advance.Round()*5; columns[0] < want-1 || columns[0] > want+1 {
		t.Errorf("divider at x=%d, want the middle of the gap near x=%d", columns[0], want)
	}
}
