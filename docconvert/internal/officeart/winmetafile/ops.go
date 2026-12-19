// SPDX-License-Identifier: MIT

package winmetafile

import (
	"image"
	"image/color"
	"math"
)

// pt is a point in the picture, in points from its top left corner.
type pt struct{ X, Y float64 }

func (a pt) add(b pt) pt         { return pt{a.X + b.X, a.Y + b.Y} }
func (a pt) sub(b pt) pt         { return pt{a.X - b.X, a.Y - b.Y} }
func (a pt) mul(k float64) pt    { return pt{a.X * k, a.Y * k} }
func (a pt) finite() bool        { return finite(a.X) && finite(a.Y) }
func finite(v float64) bool      { return !math.IsNaN(v) && !math.IsInf(v, 0) && math.Abs(v) < 1e7 }
func (a pt) len() float64        { return math.Hypot(a.X, a.Y) }
func lerp(a, b pt, t float64) pt { return pt{a.X + (b.X-a.X)*t, a.Y + (b.Y-a.Y)*t} }
func (a pt) dist(b pt) float64   { return a.sub(b).len() }

// segment kinds of a path.
const (
	segMove = iota
	segLine
	segCubic
	segClose
)

// seg is a path's segment: a move or a line to P[0], a cubic Bézier
// through P[0], P[1] to P[2], or the close of the subpath.
type seg struct {
	K int
	P [3]pt
}

// path is an outline of subpaths.
type path []seg

func (p *path) moveTo(a pt) { *p = append(*p, seg{K: segMove, P: [3]pt{a}}) }
func (p *path) lineTo(a pt) { *p = append(*p, seg{K: segLine, P: [3]pt{a}}) }
func (p *path) cubicTo(a, b, c pt) {
	*p = append(*p, seg{K: segCubic, P: [3]pt{a, b, c}})
}
func (p *path) close() {
	if n := len(*p); n > 0 && (*p)[n-1].K != segClose {
		*p = append(*p, seg{K: segClose})
	}
}

// poly is a polyline or, closed, a polygon.
func poly(pts []pt, closed bool) path {
	if len(pts) == 0 {
		return nil
	}
	var p path
	p.moveTo(pts[0])
	for _, a := range pts[1:] {
		p.lineTo(a)
	}
	if closed {
		p.close()
	}
	return p
}

// rectPath is the rectangle with corners a and b.
func rectPath(a, b pt) path {
	return poly([]pt{a, {b.X, a.Y}, b, {a.X, b.Y}}, true)
}

// transform maps a point: a picture's records are in their own units,
// mapped to points by the state's transform.
type transform func(pt) pt

// ellipseArc is the arc of the ellipse centred at c with radii rx, ry
// (in the record's units, x right and y down) from angle a0 sweeping
// sweep radians (positive: clockwise on the page, as y is down), as
// cubics through tf; moveTo starts a new subpath, else it lines to the
// arc's start.
func ellipseArc(p *path, tf transform, c pt, rx, ry, a0, sweep float64, moveTo bool) {
	at := func(a float64) pt { return pt{c.X + rx*math.Cos(a), c.Y + ry*math.Sin(a)} }
	start := tf(at(a0))
	if moveTo {
		p.moveTo(start)
	} else {
		p.lineTo(start)
	}
	n := int(math.Ceil(math.Abs(sweep) / (math.Pi / 2)))
	if n < 1 {
		n = 1
	}
	if n > 64 {
		n = 64
	}
	step := sweep / float64(n)
	k := 4.0 / 3 * math.Tan(step/4)
	for i := range n {
		t0 := a0 + step*float64(i)
		t1 := t0 + step
		p0, p3 := at(t0), at(t1)
		d0 := pt{-rx * math.Sin(t0), ry * math.Cos(t0)}
		d1 := pt{-rx * math.Sin(t1), ry * math.Cos(t1)}
		p.cubicTo(tf(p0.add(d0.mul(k))), tf(p3.sub(d1.mul(k))), tf(p3))
	}
}

// ellipsePath is the ellipse in the box from a to b (in record units).
func ellipsePath(tf transform, a, b pt) path {
	var p path
	c := lerp(a, b, 0.5)
	ellipseArc(&p, tf, c, math.Abs(b.X-a.X)/2, math.Abs(b.Y-a.Y)/2, 0, 2*math.Pi, true)
	p.close()
	return p
}

// roundRectPath is the rectangle from a to b with corners rounded by
// ellipses rw by rh wide (in record units).
func roundRectPath(tf transform, a, b pt, rw, rh float64) path {
	x0, x1 := math.Min(a.X, b.X), math.Max(a.X, b.X)
	y0, y1 := math.Min(a.Y, b.Y), math.Max(a.Y, b.Y)
	rx, ry := math.Min(math.Abs(rw)/2, (x1-x0)/2), math.Min(math.Abs(rh)/2, (y1-y0)/2)
	if rx <= 0 || ry <= 0 {
		return transformed(rectPath(pt{x0, y0}, pt{x1, y1}), tf)
	}
	var p path
	ellipseArc(&p, tf, pt{x1 - rx, y0 + ry}, rx, ry, -math.Pi/2, math.Pi/2, true)
	ellipseArc(&p, tf, pt{x1 - rx, y1 - ry}, rx, ry, 0, math.Pi/2, false)
	ellipseArc(&p, tf, pt{x0 + rx, y1 - ry}, rx, ry, math.Pi/2, math.Pi/2, false)
	ellipseArc(&p, tf, pt{x0 + rx, y0 + ry}, rx, ry, math.Pi, math.Pi/2, false)
	p.close()
	return p
}

// arc kinds: an open arc, a chord (closed by its chord), a pie (closed
// through the centre).
const (
	arcOpen = iota
	arcChord
	arcPie
)

// arcPath is GDI's Arc, Chord or Pie in the box from a to b, from the
// radial through s to that through e, counter-clockwise as GDI draws
// them in a y-up space (clockwise when the record's y runs down: ccw
// false).
func arcPath(tf transform, a, b, s, e pt, kind int, ccw bool) path {
	c := lerp(a, b, 0.5)
	rx, ry := math.Abs(b.X-a.X)/2, math.Abs(b.Y-a.Y)/2
	if rx == 0 || ry == 0 {
		return nil
	}
	ang := func(q pt) float64 { return math.Atan2((q.Y-c.Y)/ry, (q.X-c.X)/rx) }
	a0, a1 := ang(s), ang(e)
	sweep := a1 - a0
	if ccw {
		// counter-clockwise on screen with y down is decreasing angle
		for sweep >= 0 {
			sweep -= 2 * math.Pi
		}
	} else {
		for sweep <= 0 {
			sweep += 2 * math.Pi
		}
	}
	var p path
	if kind == arcPie {
		p.moveTo(tf(c))
		ellipseArc(&p, tf, c, rx, ry, a0, sweep, false)
	} else {
		ellipseArc(&p, tf, c, rx, ry, a0, sweep, true)
	}
	if kind != arcOpen {
		p.close()
	}
	return p
}

// transformed is p with its points mapped by tf.
func transformed(p path, tf transform) path {
	out := make(path, len(p))
	for i, s := range p {
		out[i] = s
		for j := range s.P {
			if j == 0 || s.K == segCubic {
				out[i].P[j] = tf(s.P[j])
			}
		}
	}
	return out
}

// bounds is the box the path's points span.
func (p path) bounds() (lo, hi pt, ok bool) {
	lo, hi = pt{math.Inf(1), math.Inf(1)}, pt{math.Inf(-1), math.Inf(-1)}
	for _, s := range p {
		n := 0
		switch s.K {
		case segMove, segLine:
			n = 1
		case segCubic:
			n = 3
		}
		for _, a := range s.P[:n] {
			lo.X, lo.Y = math.Min(lo.X, a.X), math.Min(lo.Y, a.Y)
			hi.X, hi.Y = math.Max(hi.X, a.X), math.Max(hi.Y, a.Y)
			ok = true
		}
	}
	return lo, hi, ok
}

func (p path) finite() bool {
	for _, s := range p {
		for _, a := range s.P {
			if !a.finite() {
				return false
			}
		}
	}
	return true
}

// op kinds.
const (
	opFill = iota
	opStroke
	opText
	opImage
	opGradient
)

// pen is a stroke's look: its width in points (0 the thinnest line
// shown), dashes (lengths in points), cap and join.
type pen struct {
	Color  color.RGBA
	Width  float64
	Dashes []float64
	Cap    int // 0 butt, 1 round, 2 square
	Join   int // 0 miter, 1 round, 2 bevel
}

// clip is the clip: the area inside all of its paths (each by its own
// fill rule). Clips are shared, never changed once made.
type clip struct {
	paths   []path
	evenOdd []bool
}

// with is the clip narrowed to the inside of p too.
func (c *clip) with(p path, evenOdd bool) *clip {
	n := &clip{}
	if c != nil {
		n.paths = append(n.paths, c.paths...)
		n.evenOdd = append(n.evenOdd, c.evenOdd...)
	}
	n.paths = append(n.paths, p)
	n.evenOdd = append(n.evenOdd, evenOdd)
	return n
}

// textRun is text placed: Origin the start of its baseline, Angle its
// direction (radians, counter-clockwise on the page), Size its em in
// points; Advances, when given, place each character (its advance in
// points); Width, when not 0, is the run's width it is stretched to.
type textRun struct {
	Origin    pt
	Angle     float64
	Size      float64
	Text      string
	Font      fontSpec
	Color     color.RGBA
	Advances  []float64
	Width     float64
	Spacing   float64 // letter spacing, in points after each character (Advances unset)
	Underline bool
	Strike    bool
}

// imageOp is a picture drawn into the parallelogram from its top left
// corner At, its top edge along X and its left edge along Y.
type imageOp struct {
	Img  image.Image
	At   pt
	X, Y pt
}

// gradient kinds.
const (
	gradLinear = iota
	gradAxial
	gradRadial
)

// gradientOp fills a path by a gradient: linear from P0 (colour From)
// to P1 (To); axial the same from the middle line P0 out both ways to
// P1 and beyond; radial from the centre P0 (To) to the radius R (From)
// with the ratio Ry of the vertical radius to R (an ellipse), Angle of
// its axes.
type gradientOp struct {
	Kind     int
	From, To color.RGBA
	P0, P1   pt
	R, Ry    float64
	Steps    int
}

// op is a thing drawn.
type op struct {
	Kind    int
	Path    path
	EvenOdd bool
	Fill    color.RGBA
	Pen     pen
	Clip    *clip
	Text    *textRun
	Image   *imageOp
	Grad    *gradientOp
}

func (o op) finite() bool {
	switch o.Kind {
	case opFill, opStroke, opGradient:
		_, _, ok := o.Path.bounds()
		return ok && o.Path.finite()
	case opText:
		return o.Text.Origin.finite() && finite(o.Text.Size) && o.Text.Size > 0 && o.Text.Text != ""
	case opImage:
		return o.Image.At.finite() && o.Image.X.finite() && o.Image.Y.finite() && o.Image.Img != nil
	}
	return false
}

// mapOp is an op with its geometry mapped by an affine f, lengths
// scaled by k (pens, text); clips keeps the clips mapped (so that ops
// sharing a clip still share it).
func mapOp(o op, f func(pt) pt, k float64, clips map[*clip]*clip) op {
	vec := func(at, v pt) pt { return f(at.add(v)).sub(f(at)) }
	switch o.Kind {
	case opFill, opStroke, opGradient:
		o.Path = transformed(o.Path, f)
		if o.Kind == opStroke {
			o.Pen.Width *= k
			ds := make([]float64, len(o.Pen.Dashes))
			for i, d := range o.Pen.Dashes {
				ds[i] = d * k
			}
			o.Pen.Dashes = ds
		}
		if o.Grad != nil {
			g := *o.Grad
			g.P0, g.P1, g.R = f(g.P0), f(g.P1), g.R*k
			o.Grad = &g
		}
	case opText:
		t := *o.Text
		sn, cs := math.Sincos(t.Angle)
		d := vec(t.Origin, pt{cs, -sn})
		t.Angle = math.Atan2(-d.Y, d.X)
		t.Origin = f(t.Origin)
		t.Size *= k
		t.Width *= k
		adv := make([]float64, len(t.Advances))
		for i, a := range t.Advances {
			adv[i] = a * k
		}
		if t.Advances == nil {
			adv = nil
		}
		t.Advances = adv
		o.Text = &t
	case opImage:
		im := *o.Image
		im.X, im.Y = vec(im.At, im.X), vec(im.At, im.Y)
		im.At = f(im.At)
		o.Image = &im
	}
	if o.Clip != nil {
		c := clips[o.Clip]
		if c == nil {
			c = &clip{evenOdd: o.Clip.evenOdd}
			for _, p := range o.Clip.paths {
				c.paths = append(c.paths, transformed(p, f))
			}
			clips[o.Clip] = c
		}
		o.Clip = c
	}
	return o
}

// fade is an op at alpha times its opacity.
func fade(o op, alpha float64) op {
	f := func(c color.RGBA) color.RGBA { c.A = uint8(float64(c.A) * alpha); return c }
	o.Fill = f(o.Fill)
	o.Pen.Color = f(o.Pen.Color)
	if o.Text != nil {
		t := *o.Text
		t.Color = f(t.Color)
		o.Text = &t
	}
	if o.Grad != nil {
		g := *o.Grad
		g.From, g.To = f(g.From), f(g.To)
		o.Grad = &g
	}
	return o
}

// joinClips is the inside of both clips.
func joinClips(a, b *clip) *clip {
	if b == nil {
		return a
	}
	c := a
	for i, p := range b.paths {
		c = c.with(p, b.evenOdd[i])
	}
	return c
}
