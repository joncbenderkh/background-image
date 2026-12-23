// SPDX-License-Identifier: GPL-3.0-or-later

// Package render draws layout blocks onto an image.
package render

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/joncbenderkh/background-image/internal/layout"
)

// LoadFace opens a TrueType/OpenType font; an empty path selects the
// embedded Go Mono.
func LoadFace(path string, size float64) (font.Face, error) {
	data := gomono.TTF
	if path != "" {
		var err error
		if data, err = os.ReadFile(path); err != nil {
			return nil, err
		}
	}
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("font %s: %w", path, err)
	}
	return opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}

type Painter struct {
	Face       font.Face
	Foreground color.Color
	Background color.Color
}

// Paint fills dst and draws blocks top-down, centered horizontally in each
// of the areas (one per monitor), stacked with no gap: the separator lines
// layout.Separated inserts are the spacing between sections. Drawing is
// clipped to each area so one monitor's copy never spills onto another.
func (p Painter) Paint(dst *image.RGBA, areas []image.Rectangle, blocks []layout.Block) {
	draw.Draw(dst, dst.Bounds(), image.NewUniform(p.Background), image.Point{}, draw.Src)
	for _, area := range areas {
		p.paintArea(dst.SubImage(area).(*image.RGBA), area, blocks)
	}
}

func (p Painter) paintArea(dst draw.Image, area image.Rectangle, blocks []layout.Block) {
	m := p.Face.Metrics()
	lineHeight := m.Height.Ceil()
	advance, _ := p.Face.GlyphAdvance('0')

	baseline := area.Min.Y + lineHeight + m.Ascent.Ceil()
	for _, block := range blocks {
		cols := 0
		for _, line := range block {
			cols = max(cols, line.Width())
		}
		left := fixed.I(area.Min.X) + (fixed.I(area.Dx())-advance*fixed.Int26_6(cols))/2
		for _, line := range block {
			x := left
			for _, span := range line {
				x = p.drawSpan(dst, span, x, baseline, m)
			}
			baseline += lineHeight
		}
	}
}

func (p Painter) drawSpan(dst draw.Image, s layout.Span, x fixed.Int26_6, baseline int, m font.Metrics) fixed.Int26_6 {
	ink := p.Foreground
	if s.Highlight {
		width := font.MeasureString(p.Face, s.Text)
		box := image.Rect(x.Floor(), baseline-m.Ascent.Ceil(), (x + width).Ceil(), baseline+m.Descent.Ceil())
		draw.Draw(dst, box, image.NewUniform(p.Foreground), image.Point{}, draw.Src)
		ink = p.Background
	}
	d := font.Drawer{Dst: dst, Src: image.NewUniform(ink), Face: p.Face, Dot: fixed.Point26_6{X: x, Y: fixed.I(baseline)}}
	d.DrawString(s.Text)
	return d.Dot.X
}
