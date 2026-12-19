// SPDX-License-Identifier: MIT

package winmetafile

import (
	"image"
	"image/color"
	"math"
)

// Enhanced metafiles (EMF, MS-EMF): a header (the picture's bounds in
// device units, its frame in hundredths of a millimetre, the reference
// device's size in pixels and millimetres), then records each with its
// type and size. An EMF+ file (MS-EMFPLUS) keeps its EMF+ records in
// comments; a dual one has EMF records beside them, which are drawn.

type emfPlayer struct {
	*gdi
	drawn int // drawing records played (none in an EMF+ only file)
	plus  bool
}

// emfHeader is what the header says of the picture's place: its
// bounds and frame, the reference device's size in pixels and in
// millimetres.
type emfHeader struct {
	bl, bt, br, bb float64
	fl, ft, fr, fb float64
	dw, dh, mw, mh float64
}

func readEMFHeader(r *reader) (*emfHeader, bool) {
	if r.u32() != 1 {
		return nil, false
	}
	hsize := int(r.u32())
	bl, bt, br, bb := float64(r.i32()), float64(r.i32()), float64(r.i32()), float64(r.i32())
	fl, ft, fr, fb := float64(r.i32()), float64(r.i32()), float64(r.i32()), float64(r.i32())
	r.skip(4 + 4 + 4 + 4 + 2 + 2) // signature, version, bytes, records, handles, reserved
	nDesc, offDesc := r.u32(), int(r.u32())
	r.u32() // palette entries
	dw, dh := float64(r.i32()), float64(r.i32())
	mw, mh := float64(r.i32()), float64(r.i32())
	if r.bad || hsize < 88 {
		return nil, false
	}
	// the header's extensions are there if the description (if any)
	// comes after them
	if hsize >= 108 && (nDesc == 0 || offDesc >= 108) {
		r.skip(12)
		uw, uh := float64(r.u32()), float64(r.u32())
		if uw > 0 && uh > 0 {
			mw, mh = uw/1000, uh/1000
		}
	}
	if dw <= 0 || dh <= 0 || mw <= 0 || mh <= 0 {
		dw, dh, mw, mh = 96, 96, 25.4, 25.4
	}
	return &emfHeader{bl, bt, br, bb, fl, ft, fr, fb, dw, dh, mw, mh}, true
}

func decodeEMF(data []byte) (*Picture, error) {
	r := &reader{b: data}
	hd, ok := readEMFHeader(r)
	if !ok {
		return nil, ErrFormat
	}
	fl, ft, fr, fb := hd.fl, hd.ft, hd.fr, hd.fb
	bl, bt, br, bb := hd.bl, hd.bt, hd.br, hd.bb
	pxX, pxY := hd.dw/hd.mw, hd.dh/hd.mh // device pixels a millimetre
	ptX, ptY := 72/25.4/pxX, 72/25.4/pxY
	pic := &Picture{}
	var ox, oy float64
	if fr > fl && fb > ft {
		pic.W, pic.H = (fr-fl)/100*72/25.4, (fb-ft)/100*72/25.4
		ox, oy = fl/100*pxX, ft/100*pxY
	} else {
		pic.W, pic.H = (br-bl+1)*ptX, (bb-bt+1)*ptY
		ox, oy = bl, bt
	}
	g := newGDI(pic, false)
	g.device = func(a pt) pt { return pt{(a.X - ox) * ptX, (a.Y - oy) * ptY} }
	g.pxPt = math.Sqrt(ptX * ptY)
	p := &emfPlayer{gdi: g}
	r.off = 0
	for r.left() >= 8 {
		start := r.off
		typ := r.u32()
		size := int(r.u32())
		if size < 8 || size%4 != 0 {
			break
		}
		r.off = start
		rec := r.take(size)
		if rec == nil {
			break
		}
		if typ == 14 { // EOF
			break
		}
		p.record(typ, rec)
	}
	if p.plus && p.drawn == 0 {
		pic.PlusOnly = true
	}
	return pic, nil
}

// emfHandlers play the records by type; each gets the whole record
// (its offsets count from its start) and a reader past its type and
// size.
var emfHandlers map[uint32]func(p *emfPlayer, rec []byte, r *reader)

// emfDrawing are the records that draw (to tell an EMF+ only file).
var emfDrawing = map[uint32]bool{2: true, 3: true, 4: true, 5: true, 6: true, 7: true, 8: true, 42: true, 43: true,
	44: true, 45: true, 46: true, 47: true, 54: true, 62: true, 63: true, 64: true, 76: true, 77: true, 81: true,
	83: true, 84: true, 85: true, 86: true, 87: true, 88: true, 89: true, 90: true, 91: true, 114: true, 118: true}

func init() {
	emfHandlers = map[uint32]func(p *emfPlayer, rec []byte, r *reader){
		9:  func(p *emfPlayer, _ []byte, r *reader) { p.st.winExt, p.st.winSet = emfPointL(r), true; p.changed() },
		10: func(p *emfPlayer, _ []byte, r *reader) { p.st.winOrg = emfPointL(r); p.changed() },
		11: func(p *emfPlayer, _ []byte, r *reader) { p.st.vpExt = emfPointL(r); p.changed() },
		12: func(p *emfPlayer, _ []byte, r *reader) { p.st.vpOrg = emfPointL(r); p.changed() },
		31: func(p *emfPlayer, _ []byte, r *reader) { // SCALEVIEWPORTEXTEX
			xn, xd, yn, yd := float64(r.i32()), float64(r.i32()), float64(r.i32()), float64(r.i32())
			p.st.vpExt = pt{p.st.vpExt.X * xn / nz(xd), p.st.vpExt.Y * yn / nz(yd)}
			p.changed()
		},
		32: func(p *emfPlayer, _ []byte, r *reader) { // SCALEWINDOWEXTEX
			xn, xd, yn, yd := float64(r.i32()), float64(r.i32()), float64(r.i32()), float64(r.i32())
			p.st.winExt = pt{p.st.winExt.X * xn / nz(xd), p.st.winExt.Y * yn / nz(yd)}
			p.changed()
		},
		17: func(p *emfPlayer, _ []byte, r *reader) { p.st.mapMode = int(r.u32()); p.changed() },
		18: func(p *emfPlayer, _ []byte, r *reader) { p.st.bkMode = int(r.u32()) },
		19: func(p *emfPlayer, _ []byte, r *reader) { p.st.polyFill = int(r.u32()) },
		20: func(p *emfPlayer, _ []byte, r *reader) { p.st.rop2 = int(r.u32()) },
		22: func(p *emfPlayer, _ []byte, r *reader) { p.st.align = r.u32() },
		24: func(p *emfPlayer, _ []byte, r *reader) { p.st.text = colorRef(r) },
		25: func(p *emfPlayer, _ []byte, r *reader) { p.st.bk = colorRef(r) },
		27: func(p *emfPlayer, _ []byte, r *reader) { p.moveTo(emfPointL(r)) },
		54: func(p *emfPlayer, _ []byte, r *reader) { p.lineTo(emfPointL(r)) },
		29: func(p *emfPlayer, _ []byte, r *reader) { a, b := emfRectL(r); p.intersectClip(a, b, true) },
		30: func(p *emfPlayer, _ []byte, r *reader) { a, b := emfRectL(r); p.intersectClip(a, b, false) },
		33: func(p *emfPlayer, _ []byte, _ *reader) { p.save() },
		34: func(p *emfPlayer, _ []byte, r *reader) { p.restore(int(r.i32())); p.inPath = false },
		35: func(p *emfPlayer, _ []byte, r *reader) { p.st.world = emfXForm(r); p.changed() },
		36: (*emfPlayer).modifyWorld,
		37: (*emfPlayer).selectObj,
		38: func(p *emfPlayer, _ []byte, r *reader) {
			i := r.u32()
			style := r.u32()
			w := float64(r.i32())
			r.i32()
			c := colorRef(r)
			p.objects[i] = &gdiPen{style: style, width: math.Abs(w), color: c, cosmetic: w == 0}
		},
		95: (*emfPlayer).extCreatePen,
		39: func(p *emfPlayer, _ []byte, r *reader) {
			i := r.u32()
			style := r.u32()
			c := colorRef(r)
			p.objects[i] = &gdiBrush{style: style, color: c, hatch: r.u32()}
		},
		93: (*emfPlayer).patternBrush,
		94: (*emfPlayer).patternBrush,
		82: func(p *emfPlayer, _ []byte, r *reader) { i := r.u32(); p.objects[i] = logFont(r, true) },
		40: func(p *emfPlayer, _ []byte, r *reader) { delete(p.objects, r.u32()) },
		42: func(p *emfPlayer, _ []byte, r *reader) { a, b := emfRectL(r); p.ellipse(a, b) },
		43: func(p *emfPlayer, _ []byte, r *reader) { a, b := emfRectL(r); p.rect(a, b) },
		44: func(p *emfPlayer, _ []byte, r *reader) {
			a, b := emfRectL(r)
			c := emfPointL(r)
			p.roundRect(a, b, c.X, c.Y)
		},
		45: func(p *emfPlayer, _ []byte, r *reader) { p.arcRec(r, arcOpen, false) },
		46: func(p *emfPlayer, _ []byte, r *reader) { p.arcRec(r, arcChord, false) },
		47: func(p *emfPlayer, _ []byte, r *reader) { p.arcRec(r, arcPie, false) },
		55: func(p *emfPlayer, _ []byte, r *reader) { p.arcRec(r, arcOpen, true) },
		41: (*emfPlayer).angleArc,
		57: func(p *emfPlayer, _ []byte, r *reader) { p.st.clockwise = r.u32() == 2 },
		2:  func(p *emfPlayer, _ []byte, r *reader) { p.bezier(emfPoly(r, false), false) },
		3:  func(p *emfPlayer, _ []byte, r *reader) { p.polyline(emfPoly(r, false), true, false) },
		4:  func(p *emfPlayer, _ []byte, r *reader) { p.polyline(emfPoly(r, false), false, false) },
		5:  func(p *emfPlayer, _ []byte, r *reader) { p.bezier(emfPoly(r, false), true) },
		6:  func(p *emfPlayer, _ []byte, r *reader) { p.polyline(emfPoly(r, false), false, true) },
		7:  func(p *emfPlayer, _ []byte, r *reader) { p.polyPoly(r, false, false) },
		8:  func(p *emfPlayer, _ []byte, r *reader) { p.polyPoly(r, false, true) },
		85: func(p *emfPlayer, _ []byte, r *reader) { p.bezier(emfPoly(r, true), false) },
		86: func(p *emfPlayer, _ []byte, r *reader) { p.polyline(emfPoly(r, true), true, false) },
		87: func(p *emfPlayer, _ []byte, r *reader) { p.polyline(emfPoly(r, true), false, false) },
		88: func(p *emfPlayer, _ []byte, r *reader) { p.bezier(emfPoly(r, true), true) },
		89: func(p *emfPlayer, _ []byte, r *reader) { p.polyline(emfPoly(r, true), false, true) },
		90: func(p *emfPlayer, _ []byte, r *reader) { p.polyPoly(r, true, false) },
		91: func(p *emfPlayer, _ []byte, r *reader) { p.polyPoly(r, true, true) },
		56: func(p *emfPlayer, _ []byte, r *reader) { p.polyDraw(r, false) },
		92: func(p *emfPlayer, _ []byte, r *reader) { p.polyDraw(r, true) },
		59: func(p *emfPlayer, _ []byte, _ *reader) { p.inPath, p.path = true, nil },
		60: func(p *emfPlayer, _ []byte, _ *reader) { p.inPath = false },
		61: func(p *emfPlayer, _ []byte, _ *reader) { p.path.close() },
		68: func(p *emfPlayer, _ []byte, _ *reader) { p.inPath, p.path = false, nil },
		62: func(p *emfPlayer, _ []byte, _ *reader) { p.usePath(true, false) },
		63: func(p *emfPlayer, _ []byte, _ *reader) { p.usePath(true, true) },
		64: func(p *emfPlayer, _ []byte, _ *reader) { p.usePath(false, true) },
		67: func(p *emfPlayer, _ []byte, r *reader) {
			mode := r.u32()
			p.inPath = false
			p.selectClip(p.path, mode, false)
			p.path = nil
		},
		75: (*emfPlayer).extSelectClipRgn,
		71: func(p *emfPlayer, _ []byte, r *reader) { p.fillRgn(r, true) },
		74: func(p *emfPlayer, _ []byte, r *reader) { p.fillRgn(r, false) },
		15: func(p *emfPlayer, _ []byte, r *reader) { // SETPIXELV
			a := emfPointL(r)
			c := colorRef(r)
			o := p.pt(a.X, a.Y)
			d := math.Max(p.lenX(1), 0.25)
			p.pic.add(op{Kind: opFill, Path: rectPath(o, o.add(pt{d, d})), Fill: c, Clip: p.st.clip})
		},
		83:  func(p *emfPlayer, rec []byte, r *reader) { p.extTextOut(rec, r, false) },
		84:  func(p *emfPlayer, rec []byte, r *reader) { p.extTextOut(rec, r, true) },
		108: (*emfPlayer).smallTextOut,
		76:  func(p *emfPlayer, rec []byte, r *reader) { p.blt(rec, r, false, false) },
		77:  func(p *emfPlayer, rec []byte, r *reader) { p.blt(rec, r, true, false) },
		114: func(p *emfPlayer, rec []byte, r *reader) { p.blt(rec, r, true, true) },
		81:  (*emfPlayer).stretchDIBits,
		80:  (*emfPlayer).setDIBitsToDevice,
		118: (*emfPlayer).gradientFill,
		70:  (*emfPlayer).comment,
	}
	// records known and of no effect on the picture
	for _, t := range []uint32{1, 13, 14, 16, 21, 23, 26, 28, 48, 49, 50, 51, 52, 58, 65, 66, 98, 99, 100, 101,
		102, 103, 104, 105, 106, 107, 109, 110, 111, 112, 113, 115, 119, 120, 121, 122} {
		emfHandlers[t] = func(*emfPlayer, []byte, *reader) {}
	}
}

func (p *emfPlayer) record(typ uint32, rec []byte) {
	h := emfHandlers[typ]
	if h == nil {
		p.pic.skip(int(typ))
		return
	}
	if emfDrawing[typ] {
		p.drawn++
	}
	h(p, rec, &reader{b: rec, off: 8})
}

func emfPointL(r *reader) pt { return pt{float64(r.i32()), float64(r.i32())} }

// emfRectL reads a RectL: left, top, right, bottom.
func emfRectL(r *reader) (pt, pt) {
	a, b := emfPointL(r), emfPointL(r)
	return a, b
}

// emfXForm reads an XForm: x' = M11 x + M21 y + Dx, y' = M12 x + M22 y + Dy.
func emfXForm(r *reader) [6]float64 {
	m11, m12, m21, m22, dx, dy := r.f32(), r.f32(), r.f32(), r.f32(), r.f32(), r.f32()
	m := [6]float64{float64(m11), float64(m12), float64(m21), float64(m22), float64(dx), float64(dy)}
	for _, v := range m {
		if !finite(v) {
			return [6]float64{1, 0, 0, 1, 0, 0}
		}
	}
	return m
}

func (p *emfPlayer) modifyWorld(_ []byte, r *reader) {
	x := emfXForm(r)
	switch r.u32() {
	case 1:
		p.st.world = [6]float64{1, 0, 0, 1, 0, 0}
	case 2: // left: x first, then the world
		p.st.world = mulAffine(x, p.st.world)
	case 3:
		p.st.world = mulAffine(p.st.world, x)
	case 4:
		p.st.world = x
	}
	p.changed()
}

func (p *emfPlayer) selectObj(_ []byte, r *reader) {
	i := r.u32()
	if i&0x80000000 != 0 {
		if o := stockObject(i &^ 0x80000000); o != nil {
			p.selectObject(o)
		}
		return
	}
	p.selectObject(p.objects[i])
}

func (p *emfPlayer) extCreatePen(rec []byte, r *reader) {
	i := r.u32()
	r.skip(16)
	style := r.u32()
	w := float64(r.u32())
	r.u32() // brush style
	c := colorRef(r)
	r.u32() // hatch
	n := r.count(r.u32(), 4)
	pn := &gdiPen{style: style, width: w, color: c, cosmetic: style&0x00010000 == 0 || w == 0}
	if style&0x00010000 == 0 { // PS_COSMETIC
		pn.width = 0
	}
	for range n {
		pn.dashes = append(pn.dashes, float64(r.u32()))
	}
	p.objects[i] = pn
}

func (p *emfPlayer) patternBrush(rec []byte, r *reader) {
	i := r.u32()
	r.u32()
	img := emfDIB(rec, r)
	p.objects[i] = &gdiBrush{color: meanColor(img)}
}

// emfDIB reads a DIB by its offsets (offBmi, cbBmi, offBits, cbBits).
func emfDIB(rec []byte, r *reader) image.Image { return emfDIBAlpha(rec, r, false) }

// emfDIBAlpha is emfDIB, its 32-bit pixels' alpha meant if asked.
func emfDIBAlpha(rec []byte, r *reader, alpha bool) image.Image {
	offBmi, cbBmi, offBits, cbBits := int(r.u32()), int(r.u32()), int(r.u32()), int(r.u32())
	if cbBmi == 0 || offBmi < 0 || offBits < 0 || offBmi+cbBmi > len(rec) || offBits+cbBits > len(rec) {
		return nil
	}
	return decodeDIB(rec[offBmi:offBmi+cbBmi], rec[offBits:offBits+cbBits], alpha)
}

func (p *emfPlayer) arcRec(r *reader, kind int, to bool) {
	a, b := emfRectL(r)
	s, e := emfPointL(r), emfPointL(r)
	p.arc(a, b, s, e, kind, to)
}

func (p *emfPlayer) angleArc(_ []byte, r *reader) {
	c := emfPointL(r)
	rad := float64(r.u32())
	a0, sw := float64(r.f32()), float64(r.f32())
	s := pt{c.X + rad*math.Cos(a0*math.Pi/180), c.Y - rad*math.Sin(a0*math.Pi/180)}
	p.lineTo(s)
	var pp path
	// counter-clockwise in a y-up sense: decreasing angle with y down
	ellipseArc(&pp, p.tf(), c, rad, rad, -a0*math.Pi/180, -sw*math.Pi/180, true)
	if p.inPath {
		pp[0].K = segLine
		p.path = append(p.path, pp...)
	} else {
		p.stroke(pp)
	}
	e := a0 + sw
	p.st.cur = pt{c.X + rad*math.Cos(e*math.Pi/180), c.Y - rad*math.Sin(e*math.Pi/180)}
}

// emfPoly reads a polygon's bounds, count and points (16-bit or 32-bit).
func emfPoly(r *reader, short bool) []pt {
	r.skip(16)
	return emfPoints(r, r.u32(), short)
}

func emfPoints(r *reader, n uint32, short bool) []pt {
	size := 8
	if short {
		size = 4
	}
	c := r.count(n, size)
	pts := make([]pt, c)
	for i := range pts {
		if short {
			x, y := r.i16(), r.i16()
			pts[i] = pt{float64(x), float64(y)}
		} else {
			pts[i] = emfPointL(r)
		}
	}
	return pts
}

func (p *emfPlayer) polyPoly(r *reader, short, closed bool) {
	r.skip(16)
	n := r.count(r.u32(), 4)
	total := r.u32()
	counts := make([]uint32, n)
	for i := range counts {
		counts[i] = r.u32()
	}
	_ = total
	var polys [][]pt
	for _, c := range counts {
		polys = append(polys, emfPoints(r, c, short))
	}
	if closed {
		p.polyPolygon(polys)
		return
	}
	var pp path
	tf := p.tf()
	for _, pl := range polys {
		pp = append(pp, transformed(poly(pl, false), tf)...)
	}
	p.stroke(pp)
}

// polyDraw draws points by their types: move, line, Bézier, close.
func (p *emfPlayer) polyDraw(r *reader, short bool) {
	r.skip(16)
	n := r.u32()
	pts := emfPoints(r, n, short)
	types := r.take(len(pts))
	if types == nil {
		return
	}
	tf := p.tf()
	var pp path
	if !p.inPath || len(p.path) == 0 {
		pp.moveTo(tf(p.st.cur))
	}
	for i := 0; i < len(pts); i++ {
		t := types[i]
		switch t &^ 1 {
		case 6:
			pp.moveTo(tf(pts[i]))
		case 2:
			pp.lineTo(tf(pts[i]))
		case 4:
			if i+2 < len(pts) {
				pp.cubicTo(tf(pts[i]), tf(pts[i+1]), tf(pts[i+2]))
				i += 2
				t = types[i]
			}
		}
		if t&1 != 0 {
			pp.close()
		}
		p.st.cur = pts[i]
	}
	if p.inPath {
		p.path = append(p.path, pp...)
		return
	}
	p.stroke(pp)
}

// usePath fills and/or strokes the path recorded.
func (p *emfPlayer) usePath(fill, stroke bool) {
	pp := p.path
	p.inPath, p.path = false, nil
	if len(pp) == 0 {
		return
	}
	if fill {
		closed := make(path, 0, len(pp)+4)
		for i, s := range pp {
			if s.K == segMove && i > 0 && pp[i-1].K != segClose {
				closed = append(closed, seg{K: segClose})
			}
			closed = append(closed, s)
		}
		closed.close()
		p.fillPath(closed)
		pp = closed
	}
	if stroke {
		p.stroke(pp)
	}
}

// regionPath reads RegionData (its rectangles in device units) as a
// path in points.
func (p *emfPlayer) regionPath(r *reader, size int) path {
	end := r.off + size
	r.u32()
	r.u32()
	n := r.count(r.u32(), 16)
	r.u32()
	r.skip(16)
	var out path
	for range n {
		if r.off+16 > end {
			break
		}
		a, b := emfRectL(r)
		out = append(out, transformed(rectPath(a, b), p.device)...)
	}
	return out
}

func (p *emfPlayer) extSelectClipRgn(_ []byte, r *reader) {
	size := int(r.u32())
	mode := r.u32()
	if size < 32 {
		p.selectClip(nil, mode, true)
		return
	}
	p.selectClip(p.regionPath(r, size), mode, false)
}

// fillRgn fills a region by a brush (FillRgn) or the brush selected
// (PaintRgn).
func (p *emfPlayer) fillRgn(r *reader, withBrush bool) {
	r.skip(16)
	size := int(r.u32())
	b := p.st.brush
	if withBrush {
		if o, ok := p.objects[r.u32()].(*gdiBrush); ok {
			b = o
		}
	}
	reg := p.regionPath(r, size)
	saved := p.st.brush
	p.st.brush = b
	p.fillPath(reg)
	p.st.brush = saved
}

// extTextOut reads EMR_EXTTEXTOUTA/W: bounds, graphics mode, scales,
// then EmrText.
func (p *emfPlayer) extTextOut(rec []byte, r *reader, wide bool) {
	r.skip(16)
	r.u32() // graphics mode
	r.skip(8)
	at := emfPointL(r)
	n := int(r.u32())
	offString := int(r.u32())
	opts := r.u32()
	a, b := emfRectL(r)
	offDx := int(r.u32())
	if n <= 0 || n > 1<<20 || offString < 0 || offString > len(rec) {
		return
	}
	var s string
	sr := &reader{b: rec, off: offString}
	if wide {
		s = sr.utf16s(n)
	} else {
		s = decodeANSI(sr.take(n), p.fontCharset())
	}
	if opts&0x10 != 0 { // glyph indices: the characters are not known
		return
	}
	dx := emfDx(rec, offDx, n, opts&0x2000 != 0)
	if !wide && dx != nil && len([]rune(s)) != len(dx) {
		dx = mergeDBCS(s, nil, dx)
	}
	var opaque, clipR *[2]pt
	rect := &[2]pt{a, b}
	if opts&2 != 0 && b.X > a.X && b.Y > a.Y {
		opaque = rect
	}
	if opts&4 != 0 && b.X > a.X && b.Y > a.Y {
		clipR = rect
	}
	p.text(at, s, dx, opaque, clipR)
}

// emfDx reads a text's n advances at off (pdy: x and y advances, of
// which the x ones are kept); nil if none.
func emfDx(rec []byte, off, n int, pdy bool) []float64 {
	if off <= 0 || off >= len(rec) {
		return nil
	}
	step := 1
	if pdy {
		step = 2
	}
	dr := &reader{b: rec, off: off}
	if dr.left() < 4*n*step {
		return nil
	}
	dx := make([]float64, n)
	for i := range dx {
		dx[i] = float64(dr.i32())
		if step == 2 {
			dr.i32()
		}
	}
	return dx
}

func (p *emfPlayer) fontCharset() uint8 {
	if p.st.font == nil {
		return 0
	}
	return p.st.font.charset
}

func (p *emfPlayer) smallTextOut(_ []byte, r *reader) {
	at := emfPointL(r)
	n := int(r.u32())
	opts := r.u32()
	r.u32()
	r.skip(8)
	var clipR *[2]pt
	if opts&0x100 == 0 {
		a, b := emfRectL(r)
		if opts&4 != 0 {
			clipR = &[2]pt{a, b}
		}
	}
	var s string
	if opts&0x200 != 0 {
		s = decodeANSI(r.take(n), p.fontCharset())
	} else {
		s = r.utf16s(n)
	}
	p.text(at, s, nil, nil, clipR)
}

// blt plays BitBlt, StretchBlt and AlphaBlend: a bitmap into a
// rectangle, or (none) a raster operation.
func (p *emfPlayer) blt(rec []byte, r *reader, stretch, alpha bool) {
	r.skip(16)
	x, y, w, h := float64(r.i32()), float64(r.i32()), float64(r.i32()), float64(r.i32())
	rop := r.u32()
	sx, sy := float64(r.i32()), float64(r.i32())
	r.skip(24)  // the source's transform
	r.u32()     // its background
	r.u32()     // usage
	at := r.off // offBmi …
	r.skip(16)
	sw, sh := w, h
	if stretch {
		sw, sh = float64(r.i32()), float64(r.i32())
	}
	r.off = at
	img := emfDIBAlpha(rec, r, alpha && rop>>24&1 != 0)
	if img == nil {
		if !alpha {
			p.patBlt(pt{x, y}, pt{w, h}, rop)
		}
		return
	}
	if alpha {
		img = alphaBlended(img, uint8(rop>>16), rop>>24&1 != 0)
		rop = 0x00CC0020
	}
	p.image(img, pt{x, y}, pt{w, h}, dibSrc(img, sx, sy, sw, sh), rop)
}

// alphaBlended is a bitmap AlphaBlend draws: at a constant opacity, its
// alpha (premultiplied) its own when perPixel.
func alphaBlended(img image.Image, constant uint8, perPixel bool) image.Image {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			c := nrgbaAt(img, b.Min.X+x, b.Min.Y+y)
			a := uint16(255)
			if perPixel {
				a = uint16(c.A)
				if a > 0 { // the DIB's colours are premultiplied
					c.R, c.G, c.B = unpremul(c.R, a), unpremul(c.G, a), unpremul(c.B, a)
				}
			}
			c.A = uint8(a * uint16(constant) / 255)
			out.SetNRGBA(x, y, c)
		}
	}
	return out
}

func unpremul(v uint8, a uint16) uint8 { return uint8(min(uint16(v)*255/a, 255)) }

func (p *emfPlayer) stretchDIBits(rec []byte, r *reader) {
	r.skip(16)
	x, y := float64(r.i32()), float64(r.i32())
	sx, sy, sw, sh := float64(r.i32()), float64(r.i32()), float64(r.i32()), float64(r.i32())
	img := emfDIB(rec, r)
	r.u32() // usage
	rop := r.u32()
	w, h := float64(r.i32()), float64(r.i32())
	if img == nil {
		p.patBlt(pt{x, y}, pt{w, h}, rop)
		return
	}
	// the source's y counts from the bitmap's bottom
	sy = float64(img.Bounds().Dy()) - sy - sh
	p.image(img, pt{x, y}, pt{w, h}, dibSrc(img, sx, sy, sw, sh), rop)
}

func (p *emfPlayer) setDIBitsToDevice(rec []byte, r *reader) {
	r.skip(16)
	x, y := float64(r.i32()), float64(r.i32())
	sx, sy, sw, sh := float64(r.i32()), float64(r.i32()), float64(r.i32()), float64(r.i32())
	img := emfDIB(rec, r)
	if img == nil {
		return
	}
	sy = float64(img.Bounds().Dy()) - sy - sh
	// one bitmap pixel a device unit: the device's units are not the
	// logical ones under a mapping, so its size is taken in device units
	o := p.pt(x, y)
	w, h := sw*p.pxPt, sh*p.pxPt
	if src := dibSrc(img, sx, sy, sw, sh); src != nil {
		if s := subImage(img, *src); s != nil {
			img = s
		}
	}
	p.pic.add(op{Kind: opImage, Clip: p.st.clip, Image: &imageOp{Img: img, At: o, X: pt{w, 0}, Y: pt{0, h}}})
}

// gradientFill draws GradientFill's rectangles (linear) and triangles
// (their mean colour).
func (p *emfPlayer) gradientFill(_ []byte, r *reader) {
	r.skip(16)
	nv := r.count(r.u32(), 16)
	nt := r.u32()
	mode := r.u32()
	type vertex struct {
		at pt
		c  color.RGBA
	}
	vs := make([]vertex, nv)
	for i := range vs {
		vs[i].at = emfPointL(r)
		vs[i].c = rgb(uint8(r.u16()>>8), uint8(r.u16()>>8), uint8(r.u16()>>8))
		vs[i].c.A = 255
		r.u16()
	}
	tf := p.tf()
	for range min(nt, 1<<16) {
		if mode == 2 {
			a, b, c := int(r.u32()), int(r.u32()), int(r.u32())
			if a >= nv || b >= nv || c >= nv {
				continue
			}
			mean := func(x, y, z uint8) uint8 { return uint8((int(x) + int(y) + int(z)) / 3) }
			col := rgb(mean(vs[a].c.R, vs[b].c.R, vs[c].c.R), mean(vs[a].c.G, vs[b].c.G, vs[c].c.G),
				mean(vs[a].c.B, vs[b].c.B, vs[c].c.B))
			pp := transformed(poly([]pt{vs[a].at, vs[b].at, vs[c].at}, true), tf)
			p.pic.add(op{Kind: opFill, Path: pp, Fill: col, Clip: p.st.clip})
			continue
		}
		a, b := int(r.u32()), int(r.u32())
		if a >= nv || b >= nv {
			continue
		}
		lo, hi := vs[a].at, vs[b].at
		pp := transformed(rectPath(lo, hi), tf)
		g := &gradientOp{Kind: gradLinear, From: vs[a].c, To: vs[b].c, P0: tf(lo)}
		if mode == 0 {
			g.P1 = tf(pt{hi.X, lo.Y})
		} else {
			g.P1 = tf(pt{lo.X, hi.Y})
		}
		p.pic.add(op{Kind: opGradient, Path: pp, Grad: g, Clip: p.st.clip})
	}
}

// comment notes an EMF+ file's records (which are not played).
func (p *emfPlayer) comment(_ []byte, r *reader) {
	r.u32()
	if r.u32() == 0x2B464D45 { // "EMF+"
		p.plus = true
	}
}
