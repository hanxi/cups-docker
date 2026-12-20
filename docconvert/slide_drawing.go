package docconvert

import (
	"bytes"
	"fmt"
	"math"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"github.com/signintech/gopdf"
)

// drawSlideShape renders in the shape's own coordinate space. Transformed
// shapes use a vector PDF form so text and paths share the same matrix.
func (l *layout) drawSlideShape(m slidegeom.Matrix, w, h, strokeWidth float64, draw func(*layout, float64, float64) error) error {
	if w <= 0 || h <= 0 || w > 12000 || h > 12000 {
		return ErrInvalidOfficeDocument
	}
	if m.A == 1 && m.D == 1 && m.B == 0 && m.C == 0 && math.Abs(m.X) <= 12000 && math.Abs(m.Y) <= 12000 {
		return draw(l, m.X, m.Y)
	}
	return l.drawTransformedOfficeShape(m, w, h, strokeWidth, draw, nil)
}

func (l *layout) drawTransformedOfficeShape(m slidegeom.Matrix, w, h, strokeWidth float64, draw func(*layout, float64, float64) error,
	decorate func(types.Dict) (prefix, suffix string)) error {
	if w <= 0 || h <= 0 || w > 12000 || h > 12000 {
		return ErrInvalidOfficeDocument
	}
	// Include space for strokes centered on the shape boundary.
	pad := max(2, strokeWidth/2+1)
	m = m.Then(slidegeom.Translate(-pad, -pad))
	w, h = w+2*pad, h+2*pad
	bounds := m.Bounds(w, h)
	left, top, outW, outH := bounds.X, bounds.Y, bounds.W, bounds.H
	right, bottom := left+outW, top+outH
	if !(outW >= .01 && outH >= .01 && max(math.Abs(left), math.Abs(right), math.Abs(top), math.Abs(bottom)) <= 12000) {
		return ErrInvalidOfficeDocument
	}
	layer, err := newOfficeLayout(l.ctx, l.warnings, l.font)
	if err != nil {
		return err
	}
	layer.width, layer.height = w, h
	if err := layer.page(); err != nil {
		return err
	}
	if err := draw(layer, pad, pad); err != nil {
		return err
	}
	var artwork bytes.Buffer
	if err := layer.write(&artwork); err != nil {
		return err
	}
	conf := model.NewStatelessConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	conf.WriteXRefStream, conf.WriteObjectStream = false, false
	document, err := api.ReadValidateAndOptimize(l.ctx, bytes.NewReader(artwork.Bytes()), conf, nil)
	if err != nil {
		return err
	}
	page, _, inherited, err := document.PageDict(l.ctx, 1, false)
	if err != nil {
		return err
	}
	// PDF coordinates are measured from the lower left.
	transform := fmt.Sprintf("q\n%.9f %.9f %.9f %.9f %.9f %.9f cm\n",
		m.A, -m.B, -m.C, m.D, m.C*h+m.X-left, bottom-m.Y-m.D*h)
	if contents, ok := page["Contents"]; ok {
		suffix := "\nQ\n"
		if decorate != nil {
			resources := inherited.Resources
			if resources == nil {
				resources = types.NewDict()
			}
			prefix, end := decorate(resources)
			transform += prefix
			suffix = end + suffix
			page.Update("Resources", resources)
		}
		if err := wrapPDFContentWithSuffix(document, page, contents, transform, suffix); err != nil {
			return err
		}
	}
	page.Update("MediaBox", types.NewNumberArray(0, 0, outW, outH))
	artwork.Reset()
	if err := api.WriteContext(l.ctx, document, &artwork); err != nil {
		return err
	}
	return l.drawImage(localImage{vector: artwork.Bytes()}, left, top, &gopdf.Rect{W: outW, H: outH})
}

func drawSlideEllipse(pdf *gopdf.GoPdf, x, y, w, h float64, style string) {
	pdf.Polygon(slideEllipsePoints(x, y, w, h), style)
}

func slideRoundRectanglePoints(x, y, w, h float64) []gopdf.Point {
	radius := math.Min(w, h) / 6
	points := make([]gopdf.Point, 0, 36)
	corners := [...]gopdf.Point{{X: x + w - radius, Y: y + radius}, {X: x + w - radius, Y: y + h - radius}, {X: x + radius, Y: y + h - radius}, {X: x + radius, Y: y + radius}}
	for corner, center := range corners {
		for i := range 9 {
			sin, cos := math.Sincos(float64((corner-1)*8+i) * math.Pi / 16)
			points = append(points, gopdf.Point{X: center.X + radius*cos, Y: center.Y + radius*sin})
		}
	}
	return points
}

func slideEllipsePoints(x, y, w, h float64) []gopdf.Point {
	points := make([]gopdf.Point, 48)
	for i := range points {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(len(points)))
		points[i] = gopdf.Point{X: x + w*(1+cos)/2, Y: y + h*(1+sin)/2}
	}
	return points
}

type slidePathStyle struct {
	fill, stroke *[3]uint8
	width        float64
	join, cap    int
	dashes       []float64
	transparency float64
	nonZeroFill  bool
}

func legacyPathColor(value uint32) *[3]uint8 {
	return &[3]uint8{uint8(value), uint8(value >> 8), uint8(value >> 16)}
}

// drawSlidePaths emits actual PDF path operators, including compound fills and
// cubic curves. The normalized source coordinates are relative to the anchor.
func (l *layout) drawSlidePaths(paths []slidegeom.Path, style slidePathStyle, x, y, w, h float64) error {
	if style.fill == nil && style.stroke == nil {
		return nil
	}
	left, top, right, bottom := 0.0, 0.0, w, h
	for _, path := range paths {
		for _, segment := range path.Segments {
			for _, p := range segment.Points {
				left, top = min(left, p.X*w), min(top, p.Y*h)
				right, bottom = max(right, p.X*w), max(bottom, p.Y*h)
			}
		}
	}
	pad := max(1, 5*style.width) // Account for the default PDF miter limit.
	left, top, right, bottom = left-pad, top-pad, right+pad, bottom+pad
	if max(right-left, bottom-top) > 24000 {
		return ErrInvalidOfficeDocument
	}
	var contents bytes.Buffer
	if c := style.fill; c != nil {
		fmt.Fprintf(&contents, "%.6f %.6f %.6f rg\n", float64(c[0])/255, float64(c[1])/255, float64(c[2])/255)
	}
	if c := style.stroke; c != nil {
		fmt.Fprintf(&contents, "%.6f %.6f %.6f RG\n%.8f w\n%d j\n%d J\n", float64(c[0])/255, float64(c[1])/255, float64(c[2])/255, style.width, style.join, style.cap)
		if len(style.dashes) != 0 {
			contents.WriteByte('[')
			for _, dash := range style.dashes {
				fmt.Fprintf(&contents, "%.6f ", dash*max(style.width, .25))
			}
			contents.WriteString("] 0 d\n")
		}
	}
	for _, path := range paths {
		fill, stroke := style.fill != nil && !path.NoFill, style.stroke != nil && !path.NoStroke
		if !fill && !stroke {
			continue
		}
		for _, segment := range path.Segments {
			p := segment.Points
			switch segment.Op {
			case slidegeom.MoveTo:
				fmt.Fprintf(&contents, "%.8f %.8f m\n", p[0].X*w-left, bottom-p[0].Y*h)
			case slidegeom.LineTo:
				fmt.Fprintf(&contents, "%.8f %.8f l\n", p[0].X*w-left, bottom-p[0].Y*h)
			case slidegeom.CubicTo:
				fmt.Fprintf(&contents, "%.8f %.8f %.8f %.8f %.8f %.8f c\n",
					p[0].X*w-left, bottom-p[0].Y*h, p[1].X*w-left, bottom-p[1].Y*h, p[2].X*w-left, bottom-p[2].Y*h)
			case slidegeom.ClosePath:
				contents.WriteString("h\n")
			}
		}
		switch {
		case fill && stroke:
			contents.WriteString("B*\n")
		case fill && style.nonZeroFill:
			contents.WriteString("f\n")
		case fill:
			contents.WriteString("f*\n")
		case stroke:
			contents.WriteString("S\n")
		}
	}
	if contents.Len() == 0 {
		return nil
	}
	size := gopdf.Rect{W: right - left, H: bottom - top}
	page := officeart.VectorPageWithOpacity(size.W, size.H, 1-style.transparency, &contents)
	return l.drawImage(localImage{vector: page}, x+left, y+top, &size)
}

// drawOfficePicture positions the original image under a scoped clip. This
// preserves the BLIP pixels or vector content and clips in the shape's space.
func (l *layout) drawOfficePicture(img localImage, crop slidegeom.Crop, x, y, w, h float64) error {
	if crop == (slidegeom.Crop{}) {
		return l.drawImage(img, x, y, &gopdf.Rect{W: w, H: h})
	}
	viewW, viewH := 1-(crop.Left+crop.Right), 1-(crop.Top+crop.Bottom)
	if (viewW == 0 && viewH >= 0) || (viewH == 0 && viewW >= 0) {
		return nil
	}
	if !(viewW > 0 && viewH > 0) {
		return ErrInvalidOfficeDocument
	}
	width, height := w/viewW, h/viewH
	dx, dy := crop.Left*width, crop.Top*height
	if !(width > 0 && height > 0 && max(width, height, math.Abs(dx), math.Abs(dy)) <= 120000) {
		return ErrInvalidOfficeDocument
	}
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	l.pdf.ClipPolygon([]gopdf.Point{{X: x, Y: y}, {X: x + w, Y: y}, {X: x + w, Y: y + h}, {X: x, Y: y + h}})
	return l.drawImage(img, x-dx, y-dy, &gopdf.Rect{W: width, H: height})
}
