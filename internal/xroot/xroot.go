// SPDX-License-Identifier: GPL-3.0-or-later

// Package xroot sets an image as the X root window background, the way
// hsetroot and feh do: a retained pixmap advertised through _XROOTPMAP_ID
// and ESETROOT_PMAP_ID, with the previous run's pixmap freed.
package xroot

import (
	"encoding/binary"
	"fmt"
	"image"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/randr"
	"github.com/jezek/xgb/xproto"
)

type Display struct {
	conn   *xgb.Conn
	setup  *xproto.SetupInfo
	screen *xproto.ScreenInfo
}

func Open() (*Display, error) {
	conn, err := xgb.NewConn()
	if err != nil {
		return nil, fmt.Errorf("connect to X: %w", err)
	}
	setup := xproto.Setup(conn)
	return &Display{conn: conn, setup: setup, screen: setup.DefaultScreen(conn)}, nil
}

func (d *Display) Close() { d.conn.Close() }

func (d *Display) Size() image.Rectangle {
	return image.Rect(0, 0, int(d.screen.WidthInPixels), int(d.screen.HeightInPixels))
}

// Monitors returns the active monitor rectangles, or the whole screen when
// RandR cannot report them.
func (d *Display) Monitors() []image.Rectangle {
	whole := []image.Rectangle{d.Size()}
	if randr.Init(d.conn) != nil {
		return whole
	}
	reply, err := randr.GetMonitors(d.conn, d.screen.Root, true).Reply()
	if err != nil || len(reply.Monitors) == 0 {
		return whole
	}
	rects := make([]image.Rectangle, 0, len(reply.Monitors))
	for _, m := range reply.Monitors {
		rects = append(rects, image.Rect(int(m.X), int(m.Y), int(m.X)+int(m.Width), int(m.Y)+int(m.Height)))
	}
	return rects
}

func (d *Display) SetBackground(img *image.RGBA) error {
	if err := d.checkFormat(); err != nil {
		return err
	}
	root := d.screen.Root
	w, h := uint16(img.Rect.Dx()), uint16(img.Rect.Dy())

	pix, err := xproto.NewPixmapId(d.conn)
	if err != nil {
		return err
	}
	if err := xproto.CreatePixmapChecked(d.conn, d.screen.RootDepth, pix, xproto.Drawable(root), w, h).Check(); err != nil {
		return fmt.Errorf("create pixmap: %w", err)
	}
	gc, err := xproto.NewGcontextId(d.conn)
	if err != nil {
		return err
	}
	if err := xproto.CreateGCChecked(d.conn, gc, xproto.Drawable(pix), 0, nil).Check(); err != nil {
		return fmt.Errorf("create gc: %w", err)
	}
	if err := d.upload(pix, gc, img); err != nil {
		return err
	}
	xproto.FreeGC(d.conn, gc)

	if err := xproto.ChangeWindowAttributesChecked(d.conn, root, xproto.CwBackPixmap, []uint32{uint32(pix)}).Check(); err != nil {
		return fmt.Errorf("set root background: %w", err)
	}
	xproto.ClearArea(d.conn, false, root, 0, 0, 0, 0)

	rootAtom, err := d.atom("_XROOTPMAP_ID")
	if err != nil {
		return err
	}
	esetAtom, err := d.atom("ESETROOT_PMAP_ID")
	if err != nil {
		return err
	}
	d.freePrevious(rootAtom, esetAtom)

	data := make([]byte, 4)
	binary.NativeEndian.PutUint32(data, uint32(pix))
	for _, a := range []xproto.Atom{rootAtom, esetAtom} {
		if err := xproto.ChangePropertyChecked(d.conn, xproto.PropModeReplace, root, a, xproto.AtomPixmap, 32, 1, data).Check(); err != nil {
			return fmt.Errorf("set root pixmap property: %w", err)
		}
	}
	return xproto.SetCloseDownModeChecked(d.conn, xproto.CloseDownRetainPermanent).Check()
}

// freePrevious kills the retained client that owns the previous root
// pixmap, when it was set by a well-behaved setter (both atoms agree).
func (d *Display) freePrevious(rootAtom, esetAtom xproto.Atom) {
	old := d.pixmapProperty(esetAtom)
	if old != 0 && old == d.pixmapProperty(rootAtom) {
		_ = xproto.KillClientChecked(d.conn, old).Check()
	}
}

func (d *Display) pixmapProperty(a xproto.Atom) uint32 {
	reply, err := xproto.GetProperty(d.conn, false, d.screen.Root, a, xproto.AtomPixmap, 0, 1).Reply()
	if err != nil || reply.Format != 32 || len(reply.Value) < 4 {
		return 0
	}
	return binary.NativeEndian.Uint32(reply.Value)
}

func (d *Display) atom(name string) (xproto.Atom, error) {
	reply, err := xproto.InternAtom(d.conn, false, uint16(len(name)), name).Reply()
	if err != nil {
		return 0, fmt.Errorf("intern %s: %w", name, err)
	}
	return reply.Atom, nil
}

func (d *Display) checkFormat() error {
	if d.screen.RootDepth != 24 && d.screen.RootDepth != 32 {
		return fmt.Errorf("unsupported root depth %d", d.screen.RootDepth)
	}
	for _, f := range d.setup.PixmapFormats {
		if f.Depth == d.screen.RootDepth {
			if f.BitsPerPixel != 32 {
				return fmt.Errorf("unsupported %d bits per pixel", f.BitsPerPixel)
			}
			return nil
		}
	}
	return fmt.Errorf("no pixmap format for depth %d", d.screen.RootDepth)
}

// upload sends the image in row bands that fit the server's request limit.
func (d *Display) upload(pix xproto.Pixmap, gc xproto.Gcontext, img *image.RGBA) error {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	rowBytes := w * 4
	const putImageHeader = 24
	rowsPerRequest := (int(d.setup.MaximumRequestLength)*4 - putImageHeader) / rowBytes
	if rowsPerRequest < 1 {
		return fmt.Errorf("image row of %d bytes exceeds the X request limit", rowBytes)
	}
	lsbFirst := d.setup.ImageByteOrder == xproto.ImageOrderLSBFirst

	buf := make([]byte, rowsPerRequest*rowBytes)
	for y0 := 0; y0 < h; y0 += rowsPerRequest {
		rows := min(rowsPerRequest, h-y0)
		band := buf[:rows*rowBytes]
		for y := range rows {
			src := img.Pix[(y0+y)*img.Stride:]
			dst := band[y*rowBytes:]
			for x := range w {
				r, g, b := src[x*4], src[x*4+1], src[x*4+2]
				if lsbFirst {
					dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = b, g, r, 0xff
				} else {
					dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = 0xff, r, g, b
				}
			}
		}
		err := xproto.PutImageChecked(d.conn, xproto.ImageFormatZPixmap, xproto.Drawable(pix), gc,
			uint16(w), uint16(rows), 0, int16(y0), 0, d.screen.RootDepth, band).Check()
		if err != nil {
			return fmt.Errorf("upload image: %w", err)
		}
	}
	return nil
}
