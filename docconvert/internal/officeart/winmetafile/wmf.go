// SPDX-License-Identifier: MIT

package winmetafile

import (
	"image"
	"math"
)

// Windows metafiles (WMF, MS-WMF): a placeable header (Aldus's: the
// picture's box in logical units and their units an inch), the
// metafile header, then records of 16-bit words. A WMF converted from
// an EMF may carry the EMF in its comments (META_ESCAPE's
// META_ESCAPE_ENHANCED_METAFILE): then the EMF is drawn, as Windows
// does.

type wmfPlayer struct {
	*gdi
	slots []any
	emf   []byte // the EMF carried in comments
	emfOK bool
}

func decodeWMF(data []byte) (*Picture, error) {
	r := &reader{b: data}
	pic := &Picture{}
	g := newGDI(pic, true)
	p := &wmfPlayer{gdi: g, emfOK: true}
	g.device = func(a pt) pt { return a }
	g.pxPt = 0.75
	placeable := r.u32() == 0x9AC6CDD7
	var lo, hi pt
	inch := 1440.0
	if placeable {
		r.u16()
		l, t, rr, b := float64(r.i16()), float64(r.i16()), float64(r.i16()), float64(r.i16())
		if in := r.u16(); in != 0 {
			inch = float64(in)
		}
		r.skip(6)
		lo, hi = pt{l, t}, pt{rr, b}
	} else {
		r.off = 0
	}
	start := r.off
	r.u16()
	hsize := int(r.u16()) * 2
	if hsize < 18 {
		return nil, ErrFormat
	}
	r.off = start + hsize
	if r.bad {
		return nil, ErrFormat
	}
	if !placeable {
		lo, hi, inch = wmfWindow(data[r.off:])
	}
	k := 72 / inch
	pic.W, pic.H = math.Abs(hi.X-lo.X)*k, math.Abs(hi.Y-lo.Y)*k
	g.st.winOrg, g.st.winExt = lo, hi.sub(lo)
	// the window (whichever way its axes run) is mapped onto the frame
	g.st.vpOrg, g.st.vpExt = pt{0, 0}, pt{pic.W, pic.H}
	for r.left() >= 6 {
		size := int(r.u32()) * 2
		fn := r.u16()
		if size < 6 {
			break
		}
		body := r.take(size - 6)
		if body == nil {
			body = r.b[min(r.off, len(r.b)):]
		}
		if fn == 0 {
			break
		}
		p.record(fn, &reader{b: body})
	}
	if p.emfOK && len(p.emf) > 0 {
		if e, err := decodeEMF(p.emf); err == nil && !e.Empty() {
			if pic.W > 0 && pic.H > 0 {
				// the EMF drawn into the WMF's box
				sx, sy := pic.W/nz(e.W), pic.H/nz(e.H)
				clips := map[*clip]*clip{}
				for i, o := range e.ops {
					e.ops[i] = mapOp(o, func(a pt) pt { return pt{a.X * sx, a.Y * sy} }, math.Sqrt(sx*sy), clips)
				}
				e.W, e.H = pic.W, pic.H
			}
			return e, nil
		}
	}
	return pic, nil
}

// wmfWindow is the window a WMF with no placeable header has set when
// it first draws (its origin and far corner) and its units an inch,
// guessed: 96, or 1440 for a window over 2000 units.
func wmfWindow(b []byte) (lo, hi pt, inch float64) {
	r := &reader{b: b}
	var org, ext pt
	haveExt := false
	for r.left() >= 6 {
		size := int(r.u32()) * 2
		fn := r.u16()
		if size < 6 || fn == 0 || wmfDraws[fn] {
			break
		}
		body := &reader{b: r.take(size - 6)}
		switch fn {
		case 0x020B:
			y, x := float64(body.i16()), float64(body.i16())
			org = pt{x, y}
		case 0x020C:
			y, x := float64(body.i16()), float64(body.i16())
			ext, haveExt = pt{x, y}, true
		}
	}
	if !haveExt {
		ext = pt{1000, 1000}
	}
	inch = 96
	if math.Max(math.Abs(ext.X), math.Abs(ext.Y)) > 2000 {
		inch = 1440
	}
	return org, org.add(ext), inch
}

// wmfDraws are the records that draw.
var wmfDraws = map[uint16]bool{0x0213: true, 0x0324: true, 0x0325: true, 0x0538: true, 0x041B: true, 0x0418: true,
	0x061C: true, 0x0817: true, 0x081A: true, 0x0830: true, 0x041F: true, 0x0521: true, 0x0A32: true, 0x061D: true,
	0x0940: true, 0x0B41: true, 0x0F43: true, 0x0D33: true, 0x0922: true, 0x0B23: true}

// wmfHandlers play the records by function.
var wmfHandlers map[uint16]func(p *wmfPlayer, r *reader)

func init() {
	wmfHandlers = map[uint16]func(p *wmfPlayer, r *reader){
		0x0102: func(p *wmfPlayer, r *reader) { p.st.bkMode = int(r.u16()) },
		0x0103: func(p *wmfPlayer, r *reader) { p.st.mapMode = int(r.u16()); p.changed() },
		0x0104: func(p *wmfPlayer, r *reader) { p.st.rop2 = int(r.u16()) },
		0x0106: func(p *wmfPlayer, r *reader) { p.st.polyFill = int(r.u16()) },
		0x0108: func(p *wmfPlayer, r *reader) { p.st.charExtra = float64(r.u16()) },
		0x012E: func(p *wmfPlayer, r *reader) { p.st.align = uint32(r.u16()) },
		0x0201: func(p *wmfPlayer, r *reader) { p.st.bk = colorRef(r) },
		0x0209: func(p *wmfPlayer, r *reader) { p.st.text = colorRef(r) },
		0x020A: func(p *wmfPlayer, r *reader) { // SETTEXTJUSTIFICATION
			count, extra := float64(r.u16()), float64(r.u16())
			p.st.spaceExtra = 0
			if count > 0 {
				p.st.spaceExtra = extra / count
			}
		},
		0x020B: func(p *wmfPlayer, r *reader) {
			y, x := r.i16(), r.i16()
			p.st.winOrg = pt{float64(x), float64(y)}
			p.changed()
		},
		0x020C: func(p *wmfPlayer, r *reader) {
			y, x := r.i16(), r.i16()
			p.st.winExt, p.st.winSet = pt{float64(x), float64(y)}, true
			p.changed()
		},
		0x020F: func(p *wmfPlayer, r *reader) { // OFFSETWINDOWORG
			y, x := r.i16(), r.i16()
			p.st.winOrg = p.st.winOrg.add(pt{float64(x), float64(y)})
			p.changed()
		},
		0x0410: func(p *wmfPlayer, r *reader) { // SCALEWINDOWEXT
			yd, yn, xd, xn := float64(r.i16()), float64(r.i16()), float64(r.i16()), float64(r.i16())
			p.st.winExt = pt{p.st.winExt.X * xn / nz(xd), p.st.winExt.Y * yn / nz(yd)}
			p.changed()
		},
		0x0412: func(p *wmfPlayer, r *reader) { // SCALEVIEWPORTEXT
			yd, yn, xd, xn := float64(r.i16()), float64(r.i16()), float64(r.i16()), float64(r.i16())
			if !r.bad && xd != 0 && yd != 0 && xn != 0 && yn != 0 {
				p.st.vpExt = pt{p.st.vpExt.X * xn / xd, p.st.vpExt.Y * yn / yd}
				p.changed()
			}
		},
		0x001E: func(p *wmfPlayer, _ *reader) { p.save() },
		0x0127: func(p *wmfPlayer, r *reader) { p.restore(int(r.i16())) },
		0x0214: func(p *wmfPlayer, r *reader) { y, x := r.i16(), r.i16(); p.moveTo(pt{float64(x), float64(y)}) },
		0x0213: func(p *wmfPlayer, r *reader) { y, x := r.i16(), r.i16(); p.lineTo(pt{float64(x), float64(y)}) },
		0x0324: func(p *wmfPlayer, r *reader) { p.polyline(wmfPoints(r, int(r.i16())), true, false) },
		0x0325: func(p *wmfPlayer, r *reader) { p.polyline(wmfPoints(r, int(r.i16())), false, false) },
		0x0538: (*wmfPlayer).polyPolygonRec,
		0x041B: func(p *wmfPlayer, r *reader) { a, b := wmfRect(r); p.rect(a, b) },
		0x0418: func(p *wmfPlayer, r *reader) { a, b := wmfRect(r); p.ellipse(a, b) },
		0x061C: func(p *wmfPlayer, r *reader) {
			h, w := float64(r.i16()), float64(r.i16())
			a, b := wmfRect(r)
			p.roundRect(a, b, w, h)
		},
		0x0817: func(p *wmfPlayer, r *reader) { p.arcRec(r, arcOpen) },
		0x081A: func(p *wmfPlayer, r *reader) { p.arcRec(r, arcPie) },
		0x0830: func(p *wmfPlayer, r *reader) { p.arcRec(r, arcChord) },
		0x041F: func(p *wmfPlayer, r *reader) { // SETPIXEL
			c := colorRef(r)
			y, x := float64(r.i16()), float64(r.i16())
			o := p.pt(x, y)
			d := math.Max(p.lenX(1), 0.25)
			p.pic.add(op{Kind: opFill, Path: rectPath(o, o.add(pt{d, d})), Fill: c, Clip: p.st.clip})
		},
		0x0416: func(p *wmfPlayer, r *reader) { a, b := wmfRect(r); p.intersectClip(a, b, false) },
		0x0415: func(p *wmfPlayer, r *reader) { a, b := wmfRect(r); p.intersectClip(a, b, true) },
		0x012D: func(p *wmfPlayer, r *reader) {
			if i := int(r.u16()); i < len(p.slots) {
				p.selectObject(p.slots[i])
			}
		},
		0x01F0: func(p *wmfPlayer, r *reader) {
			if i := int(r.u16()); i < len(p.slots) {
				p.slots[i] = nil
			}
		},
		0x02FA: func(p *wmfPlayer, r *reader) {
			style := uint32(r.u16())
			w := float64(r.i16())
			r.i16()
			c := colorRef(r)
			p.create(&gdiPen{style: style, width: math.Abs(w), color: c, cosmetic: w == 0})
		},
		0x02FC: func(p *wmfPlayer, r *reader) {
			style := uint32(r.u16())
			c := colorRef(r)
			p.create(&gdiBrush{style: style, color: c, hatch: uint32(r.u16())})
		},
		0x02FB: func(p *wmfPlayer, r *reader) { p.create(logFont(r, false)) },
		0x00F7: func(p *wmfPlayer, _ *reader) { p.create(nil) }, // CREATEPALETTE
		0x01F9: func(p *wmfPlayer, _ *reader) { p.create(&gdiBrush{color: rgb(128, 128, 128)}) },
		0x0142: func(p *wmfPlayer, r *reader) { // DIBCREATEPATTERNBRUSH
			style := r.u16()
			r.u16()
			c := rgb(128, 128, 128)
			if style == 5 || style == 6 {
				c = meanColor(decodePackedDIB(r.b[r.off:]))
			}
			p.create(&gdiBrush{color: c})
		},
		0x06FF: (*wmfPlayer).createRegion,
		0x012C: func(p *wmfPlayer, r *reader) { // SELECTCLIPREGION
			if i := int(r.u16()); i < len(p.slots) {
				if reg, ok := p.slots[i].(*gdiRegion); ok {
					p.st.clip = (*clip)(nil).with(reg.path, false)
					return
				}
			}
			p.st.clip = nil
		},
		0x0521: (*wmfPlayer).textOut,
		0x0A32: (*wmfPlayer).extTextOut,
		0x061D: func(p *wmfPlayer, r *reader) { // PATBLT
			rop := r.u32()
			h, w, y, x := float64(r.i16()), float64(r.i16()), float64(r.i16()), float64(r.i16())
			p.patBlt(pt{x, y}, pt{w, h}, rop)
		},
		0x0940: func(p *wmfPlayer, r *reader) { p.dibBlt(r, false) },
		0x0B41: func(p *wmfPlayer, r *reader) { p.dibBlt(r, true) },
		0x0F43: (*wmfPlayer).stretchDIB,
		0x0D33: (*wmfPlayer).setDIBToDev,
		0x0626: (*wmfPlayer).escape,
	}
}

func (p *wmfPlayer) record(fn uint16, r *reader) {
	h := wmfHandlers[fn]
	if h == nil {
		p.pic.skip(int(fn))
		return
	}
	h(p, r)
}

// create puts an object in the first free slot.
func (p *wmfPlayer) create(o any) {
	for i, s := range p.slots {
		if s == nil {
			if o == nil {
				o = struct{}{}
			}
			p.slots[i] = o
			return
		}
	}
	if o == nil {
		o = struct{}{}
	}
	if len(p.slots) < 65536 {
		p.slots = append(p.slots, o)
	}
}

func wmfPoints(r *reader, n int) []pt {
	n = r.count(uint32(max(n, 0)), 4)
	pts := make([]pt, n)
	for i := range pts {
		x, y := r.i16(), r.i16()
		pts[i] = pt{float64(x), float64(y)}
	}
	return pts
}

// wmfRect reads bottom, right, top, left.
func wmfRect(r *reader) (pt, pt) {
	b, rr, t, l := float64(r.i16()), float64(r.i16()), float64(r.i16()), float64(r.i16())
	return pt{l, t}, pt{rr, b}
}

func (p *wmfPlayer) polyPolygonRec(r *reader) {
	n := r.count(uint32(r.u16()), 2)
	counts := make([]int, n)
	for i := range counts {
		counts[i] = int(r.u16())
	}
	var polys [][]pt
	for _, c := range counts {
		polys = append(polys, wmfPoints(r, c))
	}
	p.polyPolygon(polys)
}

func (p *wmfPlayer) arcRec(r *reader, kind int) {
	ey, ex, sy, sx := float64(r.i16()), float64(r.i16()), float64(r.i16()), float64(r.i16())
	a, b := wmfRect(r)
	p.arc(a, b, pt{sx, sy}, pt{ex, ey}, kind, false)
}

// createRegion reads a region's scans into a path.
func (p *wmfPlayer) createRegion(r *reader) {
	r.skip(10)
	scans := int(r.u16())
	r.u16()
	r.skip(8) // the bounding box
	var out path
	tf := p.tf()
	for range min(scans, 65536) {
		if r.left() < 6 {
			break
		}
		cnt := int(r.u16())
		top, bottom := float64(r.i16()), float64(r.i16())
		for range cnt / 2 {
			l, rr := float64(r.i16()), float64(r.i16())
			out = append(out, transformed(rectPath(pt{l, top}, pt{rr, bottom}), tf)...)
		}
		r.u16()
	}
	p.create(&gdiRegion{path: out})
}

func (p *wmfPlayer) textOut(r *reader) {
	n := int(r.u16())
	b := r.take(n)
	if n%2 == 1 {
		r.u8()
	}
	y, x := float64(r.i16()), float64(r.i16())
	p.text(pt{x, y}, decodeANSI(b, p.fontCharset()), nil, nil, nil)
}

func (p *wmfPlayer) fontCharset() uint8 {
	if p.st.font == nil {
		return 0
	}
	return p.st.font.charset
}

func (p *wmfPlayer) extTextOut(r *reader) {
	y, x := float64(r.i16()), float64(r.i16())
	n := int(r.i16())
	opts := r.u16()
	var rect *[2]pt
	if opts&6 != 0 {
		a, b := pt{float64(r.i16()), float64(r.i16())}, pt{float64(r.i16()), float64(r.i16())}
		rect = &[2]pt{a, b}
	}
	b := r.take(max(n, 0))
	if n%2 == 1 {
		r.u8()
	}
	var dx []float64
	if r.left() >= 2*n && n > 0 {
		dx = make([]float64, n)
		for i := range dx {
			dx[i] = float64(r.i16())
		}
	}
	s := decodeANSI(b, p.fontCharset())
	if len([]rune(s)) != len(dx) {
		dx = mergeDBCS(s, b, dx)
	}
	var opaque, clipR *[2]pt
	if opts&2 != 0 {
		opaque = rect
	}
	if opts&4 != 0 {
		clipR = rect
	}
	p.text(pt{x, y}, s, dx, opaque, clipR)
}

// mergeDBCS sums the advances of a double-byte character's two bytes
// (dx has one a byte; the text one a character); nil if they cannot be
// matched.
func mergeDBCS(s string, b []byte, dx []float64) []float64 {
	if dx == nil {
		return nil
	}
	rs := []rune(s)
	if len(rs) == 0 || len(dx) < len(rs) {
		return nil
	}
	// spread the advances evenly over the characters, keeping the total
	total := 0.0
	for _, d := range dx {
		total += d
	}
	_ = b
	out := make([]float64, len(rs))
	for i := range out {
		out[i] = total / float64(len(rs))
	}
	return out
}

// dibBlt plays DIBBITBLT and DIBSTRETCHBLT: a DIB into a rectangle, or
// (no DIB) a raster operation on it.
func (p *wmfPlayer) dibBlt(r *reader, stretch bool) {
	rop := r.u32()
	var sw, sh float64
	if stretch {
		sh, sw = float64(r.i16()), float64(r.i16())
	}
	sy, sx := float64(r.i16()), float64(r.i16())
	// with no bitmap the record is 2·(function's high byte) bytes and has
	// a reserved word here
	noBitmap := len(r.b) == 18 && !stretch || len(r.b) == 22 && stretch
	if noBitmap {
		r.u16()
	}
	h, w := float64(r.i16()), float64(r.i16())
	y, x := float64(r.i16()), float64(r.i16())
	if noBitmap {
		p.patBlt(pt{x, y}, pt{w, h}, rop)
		return
	}
	img := decodePackedDIB(r.b[r.off:])
	if img == nil {
		return
	}
	if !stretch {
		sw, sh = w, h
	}
	p.image(img, pt{x, y}, pt{w, h}, dibSrc(img, sx, sy, sw, sh), rop)
}

// dibSrc is the source rectangle of a bitmap (y from its top), nil for
// the whole of it.
func dibSrc(img image.Image, x, y, w, h float64) *image.Rectangle {
	b := img.Bounds()
	if x == 0 && y == 0 && (w == 0 || int(w) == b.Dx()) && (h == 0 || int(h) == b.Dy()) {
		return nil
	}
	if w <= 0 || h <= 0 {
		return nil
	}
	rc := image.Rect(int(x), int(y), int(x+w), int(y+h))
	return &rc
}

func (p *wmfPlayer) stretchDIB(r *reader) {
	rop := r.u32()
	r.u16()
	sh, sw, sy, sx := float64(r.i16()), float64(r.i16()), float64(r.i16()), float64(r.i16())
	h, w, y, x := float64(r.i16()), float64(r.i16()), float64(r.i16()), float64(r.i16())
	img := decodePackedDIB(r.b[r.off:])
	if img == nil {
		return
	}
	p.image(img, pt{x, y}, pt{w, h}, dibSrc(img, sx, sy, sw, sh), rop)
}

func (p *wmfPlayer) setDIBToDev(r *reader) {
	r.u16()
	r.u16()
	r.u16()
	sy, sx := float64(r.i16()), float64(r.i16())
	h, w, y, x := float64(r.i16()), float64(r.i16()), float64(r.i16()), float64(r.i16())
	img := decodePackedDIB(r.b[r.off:])
	if img == nil {
		return
	}
	p.image(img, pt{x, y}, pt{w, h}, dibSrc(img, sx, sy, w, h), 0x00CC0020)
}

// escape keeps the pieces of an EMF a WMF's comments carry.
func (p *wmfPlayer) escape(r *reader) {
	if r.u16() != 0x000F { // MFCOMMENT
		return
	}
	r.u16()
	if r.u32() != 0x43464D57 || r.u32() != 1 { // "WMFC", an enhanced metafile
		return
	}
	r.u32() // version
	r.u16() // checksum
	r.u32() // flags
	r.u32() // the comments carrying it
	cur := int(r.u32())
	r.u32() // the bytes still to come
	total := int(r.u32())
	chunk := r.take(cur)
	if chunk == nil || total > 64<<20 || len(p.emf)+len(chunk) > total {
		p.emfOK = false
		return
	}
	p.emf = append(p.emf, chunk...)
}
