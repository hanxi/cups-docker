// SPDX-License-Identifier: MIT

package winmetafile

import (
	"image"
	"image/color"
	"math"
	"strings"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

// The GDI device context WMF and EMF records play on: the objects
// selected (pen, brush, font), the colours and modes, the mapping from
// logical units to the picture's points (world transform, window and
// viewport, map mode), the clip and the current position, and the path
// being recorded (EMF's BeginPath … EndPath).

// gdiPen is a pen: its style (PS_*), width in logical units (0 or a
// cosmetic pen: the thinnest line), colour and user dashes.
type gdiPen struct {
	style    uint32
	width    float64
	color    color.RGBA
	cosmetic bool
	dashes   []float64 // logical units
}

// gdiBrush is a brush: its style (BS_*), colour, hatch (HS_*).
type gdiBrush struct {
	style uint32
	color color.RGBA
	hatch uint32
}

// gdiFont is a logical font.
type gdiFont struct {
	height, width float64
	escapement    float64 // tenths of a degree
	weight        int
	italic        bool
	underline     bool
	strike        bool
	charset       uint8
	face          string
}

// gdiRegion is a region, as a path in points.
type gdiRegion struct{ path path }

// dcState is a device context's state, kept by SaveDC.
type dcState struct {
	pen       *gdiPen
	brush     *gdiBrush
	font      *gdiFont
	text, bk  color.RGBA
	bkMode    int // 1 transparent, 2 opaque
	polyFill  int // 1 alternate, 2 winding
	rop2      int
	align     uint32
	mapMode   int
	winOrg    pt
	winExt    pt
	vpOrg     pt
	vpExt     pt
	winSet    bool
	world     [6]float64 // x' = a x + c y + e, y' = b x + d y + f
	clip      *clip
	cur       pt
	clockwise bool

	charExtra  float64
	spaceExtra float64
}

// gdi plays drawing records into a picture.
type gdi struct {
	pic     *Picture
	st      dcState
	stack   []dcState
	objects map[uint32]any
	// device maps device units to points; pxPt is a device unit's size
	// in points (a cosmetic pen's width, a dash's)
	device func(pt) pt
	pxPt   float64
	wmf    bool
	// the path recorded (inPath), in points
	inPath bool
	path   path
	// the transform, made again when the state changes
	m      [6]float64
	mDirty bool
}

func newGDI(pic *Picture, wmf bool) *gdi {
	g := &gdi{pic: pic, wmf: wmf, objects: map[uint32]any{}, mDirty: true}
	g.st = dcState{
		pen:      &gdiPen{style: 0, color: rgb(0, 0, 0), cosmetic: true},
		brush:    &gdiBrush{style: 0, color: rgb(255, 255, 255)},
		font:     &gdiFont{height: 12, weight: 400, face: "Arial"},
		text:     rgb(0, 0, 0),
		bk:       rgb(255, 255, 255),
		bkMode:   2,
		polyFill: 1,
		rop2:     13,
		mapMode:  1,
		winExt:   pt{1, 1},
		vpExt:    pt{1, 1},
		world:    [6]float64{1, 0, 0, 1, 0, 0},
	}
	return g
}

// matrix is the transform from logical units to points (an affine map
// as a, b, c, d, e, f).
func (g *gdi) matrix() [6]float64 {
	if !g.mDirty {
		return g.m
	}
	s := &g.st
	// page space to device space
	var sx, sy float64
	switch s.mapMode {
	case 2, 3, 4, 5, 6: // metric: lometric, himetric, loenglish, hienglish, twips (y up)
		mm := map[int]float64{2: 0.1, 3: 0.01, 4: 0.254, 5: 0.0254, 6: 25.4 / 1440}[s.mapMode]
		k := mm * 72 / 25.4 / g.pxPt // device units a logical unit
		sx, sy = k, -k
	case 7, 8: // isotropic, anisotropic
		sx, sy = s.vpExt.X/nz(s.winExt.X), s.vpExt.Y/nz(s.winExt.Y)
		if s.mapMode == 7 {
			k := math.Min(math.Abs(sx), math.Abs(sy))
			sx, sy = math.Copysign(k, sx), math.Copysign(k, sy)
		}
	default:
		sx, sy = 1, 1
	}
	if g.wmf && (s.mapMode < 2 || s.mapMode > 6) {
		// a WMF's window is mapped onto the picture's frame
		sx, sy = s.vpExt.X/nz(s.winExt.X), s.vpExt.Y/nz(s.winExt.Y)
	}
	// device = (page − winOrg)·s + vpOrg
	page := [6]float64{sx, 0, 0, sy, s.vpOrg.X - s.winOrg.X*sx, s.vpOrg.Y - s.winOrg.Y*sy}
	m := mulAffine(s.world, page)
	// device to points: affine (an offset and a scale)
	o := g.device(pt{0, 0})
	ux, uy := g.device(pt{1, 0}).sub(o), g.device(pt{0, 1}).sub(o)
	dev := [6]float64{ux.X, ux.Y, uy.X, uy.Y, o.X, o.Y}
	g.m = mulAffine(m, dev)
	g.mDirty = false
	return g.m
}

// nz is v, or 1 for 0 (an extent never set to 0).
func nz(v float64) float64 {
	if v == 0 {
		return 1
	}
	return v
}

// mulAffine is a then b (b ∘ a).
func mulAffine(a, b [6]float64) [6]float64 {
	return [6]float64{
		a[0]*b[0] + a[1]*b[2], a[0]*b[1] + a[1]*b[3],
		a[2]*b[0] + a[3]*b[2], a[2]*b[1] + a[3]*b[3],
		a[4]*b[0] + a[5]*b[2] + b[4], a[4]*b[1] + a[5]*b[3] + b[5],
	}
}

func apply(m [6]float64, a pt) pt {
	return pt{m[0]*a.X + m[2]*a.Y + m[4], m[1]*a.X + m[3]*a.Y + m[5]}
}

// tf maps logical points to points.
func (g *gdi) tf() transform {
	m := g.matrix()
	return func(a pt) pt { return apply(m, a) }
}

func (g *gdi) pt(x, y float64) pt { return apply(g.matrix(), pt{x, y}) }

// lenX, lenY are a logical length along x, y in points.
func (g *gdi) lenX(v float64) float64 {
	m := g.matrix()
	return math.Hypot(m[0]*v, m[1]*v)
}
func (g *gdi) lenY(v float64) float64 {
	m := g.matrix()
	return math.Hypot(m[2]*v, m[3]*v)
}

func (g *gdi) changed() { g.mDirty = true }

func (g *gdi) save() {
	if len(g.stack) < 4096 {
		g.stack = append(g.stack, g.st)
	}
}

// restore pops to state n (negative: relative; positive: the nth saved).
func (g *gdi) restore(n int) {
	idx := len(g.stack) + n
	if n > 0 {
		idx = n - 1
	}
	if idx < 0 || idx >= len(g.stack) {
		return
	}
	g.st = g.stack[idx]
	g.stack = g.stack[:idx]
	g.changed()
}

// ropColor is a colour as the mix mode paints it: black (R2_BLACK),
// white (R2_WHITE) or itself.
func (g *gdi) ropColor(c color.RGBA) color.RGBA {
	switch g.st.rop2 {
	case 1:
		return rgb(0, 0, 0)
	case 16:
		return rgb(255, 255, 255)
	}
	return c
}

// penOf is the pen's look in points; false for the null pen.
func (g *gdi) penOf() (pen, bool) {
	p := g.st.pen
	if p == nil || p.style&0xF == 5 || g.st.rop2 == 11 {
		return pen{}, false
	}
	style := p.style & 0xF
	pn := pen{Color: p.color, Cap: 1, Join: 1}
	if !p.cosmetic && p.width > 0 {
		pn.Width = g.lenX(p.width)
	}
	pn.Color = g.ropColor(pn.Color)
	if !p.cosmetic {
		pn.Cap, pn.Join = penEnds(p.style)
	}
	pn.Dashes = g.dashes(p, style, pn.Width)
	return pn, true
}

// penEnds are a geometric pen's cap and join.
func penEnds(style uint32) (capStyle, join int) {
	capStyle, join = 1, 1
	switch style & 0xF00 {
	case 0x100:
		capStyle = 2
	case 0x200:
		capStyle = 0
	}
	switch style & 0xF000 {
	case 0x1000:
		join = 2
	case 0x2000:
		join = 0
	}
	return capStyle, join
}

// dashes are a pen style's dashes in points (nil: solid), for a pen
// width points wide.
func (g *gdi) dashes(p *gdiPen, style uint32, width float64) []float64 {
	unit := math.Max(width, g.pxPt)
	var d []float64
	switch style {
	case 1:
		d = []float64{18, 6}
	case 2, 8:
		d = []float64{3, 3}
	case 3:
		d = []float64{9, 6, 3, 6}
	case 4:
		d = []float64{9, 3, 3, 3, 3, 3}
	case 7:
		for _, v := range p.dashes {
			d = append(d, g.lenX(v)/unit)
		}
	}
	if width > g.pxPt && style != 7 {
		for i := range d {
			d[i] /= 3
		}
	}
	var out []float64
	for _, v := range d {
		out = append(out, v*unit)
	}
	if !positive(out) {
		return nil
	}
	return out
}

// fillOf fills a path by the brush (a hatch: its lines; a pattern: its
// colour).
func (g *gdi) fillPath(p path) {
	b := g.st.brush
	if b == nil || b.style == 1 || g.st.rop2 == 11 {
		return
	}
	c := g.ropColor(b.color)
	evenOdd := g.st.polyFill != 2
	if b.style == 2 {
		if g.st.bkMode == 2 {
			g.pic.add(op{Kind: opFill, Path: p, EvenOdd: evenOdd, Fill: g.st.bk, Clip: g.st.clip})
		}
		g.hatch(p, evenOdd, c, b.hatch)
		return
	}
	g.pic.add(op{Kind: opFill, Path: p, EvenOdd: evenOdd, Fill: c, Clip: g.st.clip})
}

// hatch draws a brush's hatch lines, 8 device units apart.
func (g *gdi) hatch(p path, evenOdd bool, c color.RGBA, style uint32) {
	angles := map[uint32][]float64{0: {0}, 1: {90}, 2: {-45}, 3: {45}, 4: {0, 90}, 5: {45, -45}}[style]
	if angles == nil {
		angles = []float64{0}
	}
	clipIn := g.st.clip.with(p, evenOdd)
	lo, hi, ok := p.bounds()
	if !ok {
		return
	}
	diag := lo.dist(hi)
	dist := math.Max(8*g.pxPt, diag/300)
	cen := lerp(lo, hi, 0.5)
	for _, a := range angles {
		sn, cs := math.Sincos(a * math.Pi / 180)
		d, nrm := pt{cs, -sn}, pt{sn, cs}
		var lines path
		for t := -diag / 2; t <= diag/2; t += dist {
			o := cen.add(nrm.mul(t))
			lines.moveTo(o.sub(d.mul(diag / 2)))
			lines.lineTo(o.add(d.mul(diag / 2)))
		}
		g.pic.add(op{Kind: opStroke, Path: lines, Pen: pen{Color: c}, Clip: clipIn})
	}
}

// shape fills a closed path (in points) by the brush and outlines it by
// the pen; in a path bracket, adds it to the path.
func (g *gdi) shape(p path) {
	if g.inPath {
		g.path = append(g.path, p...)
		return
	}
	g.fillPath(p)
	g.stroke(p)
}

// stroke outlines a path by the pen (in a path bracket: adds it).
func (g *gdi) stroke(p path) {
	if g.inPath {
		g.path = append(g.path, p...)
		return
	}
	if pn, ok := g.penOf(); ok {
		g.pic.add(op{Kind: opStroke, Path: p, Pen: pn, Clip: g.st.clip})
	}
}

// lineTo draws from the current position (or, in a path, extends it).
func (g *gdi) lineTo(a pt) {
	if g.inPath {
		if len(g.path) == 0 {
			g.path.moveTo(g.pt(g.st.cur.X, g.st.cur.Y))
		}
		g.path.lineTo(g.pt(a.X, a.Y))
		g.st.cur = a
		return
	}
	p := transformed(poly([]pt{g.st.cur, a}, false), g.tf())
	g.st.cur = a
	g.stroke(p)
}

func (g *gdi) moveTo(a pt) {
	g.st.cur = a
	if g.inPath {
		g.path.moveTo(g.pt(a.X, a.Y))
	}
}

// polyline draws (or adds to the path) a polyline, closed a polygon;
// to: from the current position, which it moves.
func (g *gdi) polyline(pts []pt, closed, to bool) {
	if len(pts) == 0 {
		return
	}
	if to {
		if g.inPath {
			if len(g.path) == 0 {
				g.path.moveTo(g.pt(g.st.cur.X, g.st.cur.Y))
			}
			for _, a := range pts {
				g.path.lineTo(g.pt(a.X, a.Y))
			}
			g.st.cur = pts[len(pts)-1]
			return
		}
		pts = append([]pt{g.st.cur}, pts...)
		g.st.cur = pts[len(pts)-1]
	}
	p := transformed(poly(pts, closed), g.tf())
	if closed {
		g.shape(p)
	} else {
		g.stroke(p)
	}
}

// bezier draws cubic Béziers: from the first point (or, to, the current
// position) through each three points.
func (g *gdi) bezier(pts []pt, to bool) {
	tf := g.tf()
	start := g.st.cur
	if !to {
		if len(pts) == 0 {
			return
		}
		start, pts = pts[0], pts[1:]
	}
	var p path
	if !g.inPath || !to || len(g.path) == 0 {
		p.moveTo(tf(start))
	}
	for i := 0; i+2 < len(pts); i += 3 {
		p.cubicTo(tf(pts[i]), tf(pts[i+1]), tf(pts[i+2]))
		g.st.cur = pts[i+2]
	}
	if g.inPath {
		g.path = append(g.path, p...)
		return
	}
	g.stroke(p)
}

// polyPolygon fills and outlines polygons as one shape.
func (g *gdi) polyPolygon(polys [][]pt) {
	var p path
	tf := g.tf()
	for _, pl := range polys {
		p = append(p, transformed(poly(pl, true), tf)...)
	}
	g.shape(p)
}

func (g *gdi) rect(a, b pt) {
	g.shape(transformed(rectPath(a, b), g.tf()))
}

func (g *gdi) ellipse(a, b pt) { g.shape(ellipsePath(g.tf(), a, b)) }

func (g *gdi) roundRect(a, b pt, w, h float64) { g.shape(roundRectPath(g.tf(), a, b, w, h)) }

// arc draws an Arc, Chord or Pie; to: ArcTo, a line from the current
// position to its start.
func (g *gdi) arc(a, b, s, e pt, kind int, to bool) {
	// GDI draws arcs counter-clockwise in a y-up sense: clockwise on a
	// y-down page unless SetArcDirection says otherwise; a mapping that
	// turns y over turns the direction too
	m := g.matrix()
	flip := m[0]*m[3]-m[1]*m[2] < 0
	ccw := !g.st.clockwise
	if flip {
		ccw = !ccw
	}
	p := arcPath(g.tf(), a, b, s, e, kind, ccw)
	if len(p) == 0 {
		return
	}
	if to {
		if g.inPath && len(g.path) > 0 {
			p[0].K = segLine
		} else if !g.inPath {
			p = append(path{{K: segMove, P: [3]pt{g.pt(g.st.cur.X, g.st.cur.Y)}}}, p...)
			p[1].K = segLine
		}
		g.st.cur = p.lastLogical(e, a, b)
	}
	if kind == arcOpen {
		g.stroke(p)
		return
	}
	g.shape(p)
}

// lastLogical is the logical end of an arc ending on the radial through
// e of the ellipse in the box a, b.
func (p path) lastLogical(e, a, b pt) pt {
	c := lerp(a, b, 0.5)
	rx, ry := math.Abs(b.X-a.X)/2, math.Abs(b.Y-a.Y)/2
	ang := math.Atan2((e.Y-c.Y)/nz(ry), (e.X-c.X)/nz(rx))
	return pt{c.X + rx*math.Cos(ang), c.Y + ry*math.Sin(ang)}
}

// intersectClip narrows the clip to a logical rectangle, or (exclude)
// takes it out.
func (g *gdi) intersectClip(a, b pt, exclude bool) {
	r := transformed(rectPath(a, b), g.tf())
	if exclude {
		lo, hi, _ := r.bounds()
		big := 1e5
		outer := rectPath(pt{lo.X - big, lo.Y - big}, pt{hi.X + big, hi.Y + big})
		g.st.clip = g.st.clip.with(append(outer, r...), true)
		return
	}
	g.st.clip = g.st.clip.with(r, false)
}

// selectClip sets the clip by a region (points) in a mode: 1 and, 2 or,
// 3 xor, 4 diff, 5 copy; a nil region with copy: no clip.
func (g *gdi) selectClip(reg path, mode uint32, none bool) {
	switch {
	case mode == 5 && none:
		g.st.clip = nil
	case mode == 5:
		g.st.clip = (*clip)(nil).with(reg, false)
	case mode == 1:
		g.st.clip = g.st.clip.with(reg, false)
	case mode == 2:
		if g.st.clip == nil || len(g.st.clip.paths) != 1 || g.st.clip.evenOdd[0] {
			g.st.clip = nil // or with everything: no clip
			return
		}
		g.st.clip = (*clip)(nil).with(append(append(path{}, g.st.clip.paths[0]...), reg...), false)
	case mode == 4:
		lo, hi, ok := reg.bounds()
		if !ok {
			return
		}
		big := 1e5
		outer := rectPath(pt{lo.X - big, lo.Y - big}, pt{hi.X + big, hi.Y + big})
		g.st.clip = g.st.clip.with(append(outer, reg...), true)
	}
}

// text draws a string at a logical point by the text align: dx the
// characters' advances (logical units), opaque and clipRect the
// rectangle ExtTextOut fills and clips to (logical; nil none).
func (g *gdi) text(at pt, s string, dx []float64, opaqueRect, clipRect *[2]pt) {
	f := g.st.font
	if f == nil {
		return
	}
	if opaqueRect != nil {
		g.pic.add(op{Kind: opFill, Path: transformed(rectPath(opaqueRect[0], opaqueRect[1]), g.tf()),
			Fill: g.st.bk, Clip: g.st.clip})
	}
	var adv []float64
	if dx != nil {
		adv = make([]float64, len(dx))
		for i, d := range dx {
			adv[i] = g.lenX(d)
		}
	}
	s, adv = cleanText(s, adv, f.face)
	if strings.TrimSpace(s) == "" {
		return
	}
	h := math.Abs(f.height)
	if f.height > 0 {
		h /= 1.15 // a cell's height: the em is smaller
	}
	if h == 0 {
		h = 12 / math.Max(g.lenY(1), 1e-9)
	}
	size := g.lenY(h)
	if !(size > 0) {
		return
	}
	upd := g.st.align&1 != 0
	if upd {
		at = g.st.cur
	}
	m := g.matrix()
	base := math.Atan2(-m[1], m[0]) // the transform's turn
	angle := f.escapement/10*math.Pi/180 + base
	spec := fontSpec{Family: f.face, Weight: f.weight, Italic: f.italic}
	if spec.Weight == 0 {
		spec.Weight = 400
	}
	// stretch: the width the run is drawn to (a font with a width
	// given: narrowed or widened); width: the run's, for the align
	stretch := 0.0
	widthFactor := 1.0
	if f.width > 0 {
		widthFactor = f.width / (h * 0.5)
	}
	if adv == nil && (g.st.charExtra != 0 || g.st.spaceExtra != 0) {
		extra, space := g.lenX(g.st.charExtra), g.lenX(g.st.spaceExtra)
		for _, char := range s {
			width := textWidth(spec, string(char), size)*widthFactor + extra
			if char == ' ' {
				width += space
			}
			adv = append(adv, width)
		}
	} else if adv == nil && f.width > 0 {
		stretch = textWidth(spec, s, size) * widthFactor
	}
	width := stretch
	switch {
	case adv != nil:
		for _, a := range adv {
			width += a
		}
	case stretch == 0:
		width = textWidth(spec, s, size)
	}
	o := aligned(g.pt(at.X, at.Y), g.st.align, angle, width, size)
	if upd {
		if lx := g.lenX(1); lx > 0 {
			g.st.cur.X += width / lx
		}
	}
	cl := g.st.clip
	if clipRect != nil {
		cl = cl.with(transformed(rectPath(clipRect[0], clipRect[1]), g.tf()), false)
	}
	g.pic.add(op{Kind: opText, Clip: cl, Text: &textRun{Origin: o, Angle: angle, Size: size, Text: s, Font: spec,
		Color: g.st.text, Advances: adv, Width: stretch, Underline: f.underline, Strike: f.strike}})
}

// aligned is the start of a run's baseline placed at o by a text
// align (TA_*): its width (points) along the angle, its size.
func aligned(o pt, align uint32, angle, width, size float64) pt {
	sn, cs := math.Sincos(angle)
	dir, up := pt{cs, -sn}, pt{-sn, -cs}
	switch align & 6 {
	case 6: // centre
		o = o.sub(dir.mul(width / 2))
	case 2: // right
		o = o.sub(dir.mul(width))
	}
	switch align & 24 {
	case 0: // top
		o = o.sub(up.mul(size * 0.905))
	case 8: // bottom
		o = o.add(up.mul(size * 0.212))
	}
	return o
}

// image draws a bitmap into the logical rectangle at, size (a negative
// size mirrors it), its part src (nil: whole); rop is the raster
// operation (SRCAND: its white is let through, SRCPAINT its black).
func (g *gdi) image(img image.Image, at, size pt, src *image.Rectangle, rop uint32) {
	if img == nil {
		return
	}
	if src != nil {
		if s := subImage(img, *src); s != nil {
			img = s
		}
	}
	switch rop {
	case 0x008800C6: // SRCAND
		img = keyed(img, true)
	case 0x00EE0086, 0x00660046: // SRCPAINT, SRCINVERT
		img = keyed(img, false)
	case 0x00AA0029: // the destination left as it is
		return
	}
	o := g.pt(at.X, at.Y)
	x := g.pt(at.X+size.X, at.Y).sub(o)
	y := g.pt(at.X, at.Y+size.Y).sub(o)
	g.pic.add(op{Kind: opImage, Clip: g.st.clip, Image: &imageOp{Img: img, At: o, X: x, Y: y}})
}

// keyed is img with its white (or black) pixels transparent.
func keyed(img image.Image, white bool) image.Image {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			c := nrgbaAt(img, b.Min.X+x, b.Min.Y+y)
			l := int(c.R) + int(c.G) + int(c.B)
			if white && l >= 3*250 || !white && l <= 3*5 {
				c.A = 0
			}
			out.SetNRGBA(x, y, c)
		}
	}
	return out
}

// patBlt fills a logical rectangle by a raster operation: the brush
// (PATCOPY), black or white.
func (g *gdi) patBlt(at, size pt, rop uint32) {
	p := transformed(rectPath(at, at.add(size)), g.tf())
	switch rop {
	case 0x00F00021: // PATCOPY
		b := g.st.brush
		if b != nil && b.style != 1 {
			g.pic.add(op{Kind: opFill, Path: p, Fill: b.color, Clip: g.st.clip})
		}
	case 0x00000042:
		g.pic.add(op{Kind: opFill, Path: p, Fill: rgb(0, 0, 0), Clip: g.st.clip})
	case 0x00FF0062:
		g.pic.add(op{Kind: opFill, Path: p, Fill: rgb(255, 255, 255), Clip: g.st.clip})
	}
}

// colorRef reads a COLORREF (red, green, blue, reserved).
func colorRef(r *reader) color.RGBA {
	b := r.take(4)
	if b == nil {
		return rgb(0, 0, 0)
	}
	return rgb(b[0], b[1], b[2])
}

// charsetPages are the code pages of a font's charset.
var charsetPages = map[uint8]encoding.Encoding{
	0: charmap.Windows1252, 77: charmap.Macintosh, 128: japanese.ShiftJIS, 129: korean.EUCKR,
	134: simplifiedchinese.GBK, 136: traditionalchinese.Big5, 161: charmap.Windows1253, 162: charmap.Windows1254,
	163: charmap.Windows1258, 177: charmap.Windows1255, 178: charmap.Windows1256, 186: charmap.Windows1257,
	204: charmap.Windows1251, 222: charmap.Windows874, 238: charmap.Windows1250, 255: charmap.CodePage437,
}

// decodeANSI is bytes of text in a font's charset (a symbol font's as
// they are, for symbolRune).
func decodeANSI(b []byte, charset uint8) string {
	if charset == 2 {
		var sb strings.Builder
		for _, c := range b {
			sb.WriteRune(rune(c))
		}
		return sb.String()
	}
	enc := charsetPages[charset]
	if enc == nil {
		enc = charmap.Windows1252
	}
	out, err := enc.NewDecoder().Bytes(b)
	if err != nil {
		out, _ = charmap.Windows1252.NewDecoder().Bytes(b)
	}
	return string(out)
}

// stockObject is a stock object (EMF's 0x80000000 | n).
func stockObject(n uint32) any {
	switch n {
	case 0:
		return &gdiBrush{color: rgb(255, 255, 255)}
	case 1:
		return &gdiBrush{color: rgb(192, 192, 192)}
	case 2:
		return &gdiBrush{color: rgb(128, 128, 128)}
	case 3:
		return &gdiBrush{color: rgb(64, 64, 64)}
	case 4:
		return &gdiBrush{color: rgb(0, 0, 0)}
	case 5:
		return &gdiBrush{style: 1}
	case 6:
		return &gdiPen{color: rgb(255, 255, 255), cosmetic: true}
	case 7:
		return &gdiPen{color: rgb(0, 0, 0), cosmetic: true}
	case 8:
		return &gdiPen{style: 5}
	case 10, 11, 16:
		return &gdiFont{height: 12, weight: 400, face: "Courier New"}
	case 12, 13, 14, 17:
		return &gdiFont{height: 12, weight: 400, face: "Arial"}
	case 18:
		return &gdiBrush{color: rgb(255, 255, 255)}
	case 19:
		return &gdiPen{color: rgb(0, 0, 0), cosmetic: true}
	}
	return nil
}

// selectObject selects a pen, brush, font or region.
func (g *gdi) selectObject(o any) {
	switch o := o.(type) {
	case *gdiPen:
		g.st.pen = o
	case *gdiBrush:
		g.st.brush = o
	case *gdiFont:
		g.st.font = o
	case *gdiRegion:
		g.st.clip = (*clip)(nil).with(o.path, false)
	}
}

// meanColor is a picture's mean colour (a pattern brush's stand-in).
func meanColor(img image.Image) color.RGBA {
	if img == nil {
		return rgb(128, 128, 128)
	}
	b := img.Bounds()
	var r, gr, bl, n uint64
	step := max(1, b.Dx()*b.Dy()/4096)
	i := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			i++
			if i%step != 0 {
				continue
			}
			c := nrgbaAt(img, x, y)
			r, gr, bl, n = r+uint64(c.R), gr+uint64(c.G), bl+uint64(c.B), n+1
		}
	}
	if n == 0 {
		return rgb(128, 128, 128)
	}
	return rgb(uint8(r/n), uint8(gr/n), uint8(bl/n))
}

// logFont reads a LOGFONT (16-bit fields for WMF, 32-bit for EMF; the
// face in bytes or UTF-16).
func logFont(r *reader, wide bool) *gdiFont {
	f := &gdiFont{}
	if wide {
		f.height, f.width = float64(r.i32()), float64(r.i32())
		f.escapement = float64(r.i32())
		r.i32()
		f.weight = int(r.i32())
	} else {
		f.height, f.width = float64(r.i16()), float64(r.i16())
		f.escapement = float64(r.i16())
		r.i16()
		f.weight = int(r.i16())
	}
	f.italic, f.underline, f.strike = r.u8() != 0, r.u8() != 0, r.u8() != 0
	f.charset = r.u8()
	r.skip(4)
	if wide {
		n := min(32, r.left()/2)
		f.face = r.utf16s(n)
	} else {
		b := r.take(min(32, r.left()))
		f.face = decodeANSI(b, 0)
	}
	if i := strings.IndexByte(f.face, 0); i >= 0 {
		f.face = f.face[:i]
	}
	f.width = math.Abs(f.width)
	if f.charset == 2 && f.face == "" {
		f.face = "Symbol"
	}
	return f
}

func positive(d []float64) bool {
	s := 0.0
	for _, v := range d {
		if v < 0 {
			return false
		}
		s += v
	}
	return s > 0
}
