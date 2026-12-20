// SPDX-License-Identifier: MIT

package winmetafile

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/pdfw"
)

// RenderPDF writes a Windows metafile as a single vector page using bundled fonts.
func RenderPDF(data []byte, out io.Writer) error {
	p, err := decode(data)
	if err != nil {
		return err
	}
	if p.Empty() || p.PlusOnly || len(p.Skipped) > 0 || !(p.W > 0 && p.H > 0 && p.W <= 3200 && p.H <= 3200 && p.W*p.H <= 1920000) {
		return ErrUnsupported
	}
	for _, operation := range p.ops {
		if operation.Kind == opText && !hasTextGlyphs(operation.Text.Font, operation.Text.Text) {
			return ErrUnsupported
		}
	}
	doc := canvas.NewDocSize(p.W, p.H)
	doc.AddPage()
	doc.DrawVector(0, 0, p.W, p.H, func(page *pdfw.Page) {
		emitter := &pdfEmitter{pg: page, doc: doc.PDF(), images: map[image.Image]*pdfw.Image{}}
		for _, operation := range p.ops {
			emitter.op(operation)
		}
		emitter.setClip(nil)
	}, nil)
	return doc.Output(out)
}

// pdfEmitter writes a picture's ops as PDF operators, in the picture's
// points (y down).
type pdfEmitter struct {
	pg     *pdfw.Page
	doc    *pdfw.Document
	clip   *clip
	images map[image.Image]*pdfw.Image
}

func (e *pdfEmitter) raw(format string, args ...any) { e.pg.Raw(fmt.Sprintf(format, args...)) }

// num is a number for the content, short.
func num(v float64) string {
	if !finite(v) {
		v = 0
	}
	s := strconv.FormatFloat(v, 'f', 3, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

func (e *pdfEmitter) pathOps(p path) {
	var b strings.Builder
	for _, s := range p {
		switch s.K {
		case segMove:
			fmt.Fprintf(&b, "%s %s m\n", num(s.P[0].X), num(s.P[0].Y))
		case segLine:
			fmt.Fprintf(&b, "%s %s l\n", num(s.P[0].X), num(s.P[0].Y))
		case segCubic:
			fmt.Fprintf(&b, "%s %s %s %s %s %s c\n", num(s.P[0].X), num(s.P[0].Y), num(s.P[1].X), num(s.P[1].Y),
				num(s.P[2].X), num(s.P[2].Y))
		case segClose:
			b.WriteString("h\n")
		}
	}
	e.pg.Raw(strings.TrimSuffix(b.String(), "\n"))
}

// setClip makes c the clip: the clip in force is in a q … Q of its own.
func (e *pdfEmitter) setClip(c *clip) {
	if c == e.clip {
		return
	}
	if e.clip != nil {
		e.pg.Restore()
	}
	e.clip = c
	if c == nil {
		return
	}
	e.pg.Save()
	for i, p := range c.paths {
		if len(p) == 0 {
			e.raw("0 0 0 0 re W n")
			continue
		}
		e.pathOps(p)
		if c.evenOdd[i] {
			e.raw("W* n")
		} else {
			e.raw("W n")
		}
	}
}

// paint sets a fill (or stroke) colour and its opacity.
func (e *pdfEmitter) color(c color.RGBA, stroke bool) {
	if stroke {
		e.pg.SetStrokeRGB(c.R, c.G, c.B)
	} else {
		e.pg.SetFillRGB(c.R, c.G, c.B)
	}
	a := float64(c.A) / 255
	e.pg.SetAlpha(a, a, "Normal")
}

func (e *pdfEmitter) op(o op) {
	e.setClip(o.Clip)
	switch o.Kind {
	case opFill:
		e.color(o.Fill, false)
		e.pathOps(o.Path)
		if o.EvenOdd {
			e.raw("f*")
		} else {
			e.raw("f")
		}
	case opStroke:
		e.stroke(o.Path, o.Pen)
	case opText:
		e.text(o.Text)
	case opImage:
		e.image(o.Image)
	case opGradient:
		e.gradient(o)
	}
}

func (e *pdfEmitter) stroke(p path, pn pen) {
	e.color(pn.Color, true)
	var b strings.Builder
	fmt.Fprintf(&b, "%s w %d J %d j [", num(pn.Width), pn.Cap, pn.Join)
	for i, d := range pn.Dashes {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(num(d))
	}
	b.WriteString("] 0 d")
	e.raw("%s", b.String())
	e.pathOps(p)
	e.raw("S")
}

// text draws a run in the bundled face with the metafile's letter spacing
// and target width.
func (e *pdfEmitter) text(t *textRun) {
	ps := pieces(t.Font, t.Text)
	natural := naturalWidth(t, ps)
	want := t.Width
	perGlyph := len(t.Advances) == utf8.RuneCountInString(t.Text) && len(t.Advances) != 0
	if t.Advances != nil {
		want = 0
		for _, a := range t.Advances {
			want += a
		}
	}
	hs := 1.0
	if !perGlyph && want > 0 && natural > 0 {
		hs = want / natural
	}
	if !finite(hs) || hs <= 0 {
		hs = 1
	}
	sn, cs := math.Sincos(t.Angle)
	e.pg.Save()
	e.color(t.Color, false)
	e.raw("%s %s %s %s %s %s cm", num(hs*cs), num(-hs*sn), num(-sn), num(-cs), num(t.Origin.X), num(t.Origin.Y))
	x := 0.0
	o := pdfw.TextOptions{CharSpacing: t.Spacing}
	at := 0
	for _, pc := range ps {
		f := e.doc.AddFont(pc.File)
		glyphs := f.Glyphs(pc.Text)
		width := pc.Width*t.Size + t.Spacing*float64(len(glyphs))
		marked := false
		if perGlyph {
			width = 0
			for i := range glyphs {
				advance := t.Advances[at+i]
				glyphs[i].Advance = (advance - t.Spacing) * 1000 / t.Size
				width += advance
			}
			at += len(glyphs)
			// Readers can infer spaces from a large gap in justified text.
			// Printable ASCII can use PDFDocEncoding directly.
			marked = strings.IndexFunc(pc.Text, func(r rune) bool { return r < ' ' || r > '~' }) < 0
			if marked {
				e.pg.BeginMarked("Span", fmt.Sprintf("<< /ActualText <%x> >>", pc.Text))
			}
		}
		e.pg.ShowGlyphs(f, t.Size, x, e.pg.H, glyphs, o)
		if marked {
			e.pg.EndMarked()
		}
		x += width
	}
	if perGlyph {
		natural = x
	}
	// the lines under and through, in text space
	th := math.Max(t.Size*0.06, 0.3)
	for _, l := range []struct {
		on bool
		y  float64
	}{{t.Underline, -t.Size * 0.12}, {t.Strike, t.Size * 0.28}} {
		if l.on {
			e.raw("0 %s %s %s re f", num(l.y-th/2), num(natural), num(th))
		}
	}
	e.pg.Restore()
}

// image places a picture in its parallelogram.
func (e *pdfEmitter) image(im *imageOp) {
	pi := e.images[im.Img]
	if pi == nil {
		pi = e.doc.AddImage(im.Img)
		e.images[im.Img] = pi
	}
	e.pg.Save()
	// the image's unit square (y up) onto the parallelogram (y down)
	e.raw("%s %s %s %s %s %s cm", num(im.X.X), num(im.X.Y), num(-im.Y.X), num(-im.Y.Y),
		num(im.At.X+im.Y.X), num(im.At.Y+im.Y.Y))
	e.pg.SetAlpha(1, 1, "Normal")
	e.pg.DrawImage(pi, 0, e.pg.H-1, 1, 1)
	e.pg.Restore()
}

// gradient fills a path by bands of the gradient's colours, clipped to
// it.
func (e *pdfEmitter) gradient(o op) {
	g := o.Grad
	lo, hi, ok := o.Path.bounds()
	if !ok {
		return
	}
	e.pg.Save()
	e.pathOps(o.Path)
	if o.EvenOdd {
		e.raw("W* n")
	} else {
		e.raw("W n")
	}
	n := g.Steps
	if n <= 1 || n > 128 {
		n = 64
	}
	mix := func(t float64) color.RGBA {
		t = math.Min(math.Max(t, 0), 1)
		m := func(a, b uint8) uint8 { return uint8(math.Round(float64(a) + (float64(b)-float64(a))*t)) }
		return color.RGBA{m(g.From.R, g.To.R), m(g.From.G, g.To.G), m(g.From.B, g.To.B), m(g.From.A, g.To.A)}
	}
	diag := lo.dist(hi) + 1
	if g.Kind == gradRadial {
		e.radialBands(g, lo, hi, n, mix)
	} else {
		e.linearBands(g, diag, n, mix)
	}
	e.pg.Restore()
}

// radialBands paints a radial gradient as ellipses from the outside in.
func (e *pdfEmitter) radialBands(g *gradientOp, lo, hi pt, n int, mix func(float64) color.RGBA) {
	e.color(g.From, false)
	e.raw("%s %s %s %s re f", num(lo.X-1), num(lo.Y-1), num(hi.X-lo.X+2), num(hi.Y-lo.Y+2))
	ry := g.Ry
	if ry == 0 {
		ry = 1
	}
	for i := range n {
		t := float64(i) / float64(n)
		rad := g.R * (1 - t)
		if rad <= 0 {
			break
		}
		e.color(mix(t+0.5/float64(n)), false)
		var p path
		ellipseArc(&p, func(a pt) pt { return a }, g.P0, rad, rad*ry, 0, 2*math.Pi, true)
		p.close()
		e.pathOps(p)
		e.raw("f")
	}
}

// linearBands paints a linear or axial gradient as bands across its
// axis, diag long.
func (e *pdfEmitter) linearBands(g *gradientOp, diag float64, n int, mix func(float64) color.RGBA) {
	d := g.P1.sub(g.P0)
	l := d.len()
	if l == 0 {
		return
	}
	u := d.mul(1 / l)
	nrm := pt{-u.Y, u.X}
	band := func(t0, t1 float64, c color.RGBA) {
		a, b := g.P0.add(u.mul(t0)), g.P0.add(u.mul(t1))
		q := []pt{a.add(nrm.mul(diag)), b.add(nrm.mul(diag)), b.sub(nrm.mul(diag)), a.sub(nrm.mul(diag))}
		e.color(c, false)
		e.pathOps(poly(q, true))
		e.raw("f")
	}
	if g.Kind == gradAxial {
		band(-diag*2, -l, g.From)
		band(l, diag*2, g.From)
		for i := range n {
			t0, t1 := float64(i)/float64(n), float64(i+1)/float64(n)
			c := mix(1 - (t0+t1)/2)
			band(t0*l, t1*l+0.05, c)
			band(-t1*l-0.05, -t0*l, c)
		}
		return
	}
	band(-diag*2, 0, g.From)
	band(l, diag*2, g.To)
	for i := range n {
		t0, t1 := float64(i)/float64(n), float64(i+1)/float64(n)
		band(t0*l, t1*l+0.05, mix((t0+t1)/2))
	}
}
