package docconvert

import (
	"math"

	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"github.com/signintech/gopdf"
)

func decoratedLineExtent(style *legacyppt.LineStyle, width float64) float64 {
	extent := width
	for _, arrow := range []legacyppt.Arrowhead{style.Start, style.End} {
		if arrow.Kind != legacyppt.NoArrowhead {
			extent = max(extent, max(arrow.Width, arrow.Length)*max(2, width)+width)
		}
	}
	return extent
}

func (l *layout) drawDecoratedLine(box legacyppt.Element, x, y float64) {
	dx, dy := box.Width, box.Height
	// The shape parser reserves a small nonzero bound for flat lines.
	// Restore the horizontal or vertical endpoint within that bound.
	if box.Line.Vertical {
		dx = 0
	}
	if box.Line.Horizontal {
		dy = 0
	}
	if box.Line.ReverseX {
		x += dx
		dx = -dx
	}
	if box.Line.ReverseY {
		y += dy
		dy = -dy
	}
	length := math.Hypot(dx, dy)
	if length == 0 {
		return
	}
	ux, uy := dx/length, dy/length
	nx, ny := -uy, ux
	point := func(along, across float64) gopdf.Point {
		return gopdf.Point{X: x + along*ux + across*nx, Y: y + along*uy + across*ny}
	}

	pdf := &l.pdf
	pdf.SaveGraphicsState()
	defer pdf.RestoreGraphicsState()
	style := box.Line
	width := box.Style.StrokeWidth
	r, g, b := uint8(box.Style.Stroke), uint8(box.Style.Stroke>>8), uint8(box.Style.Stroke>>16)
	pdf.SetStrokeColor(r, g, b)
	pdf.SetFillColor(r, g, b)
	startWidth, startLength := arrowDimensions(style.Start, width, length/2)
	endWidth, endLength := arrowDimensions(style.End, width, length/2)
	from := arrowTrim(style.Start.Kind, startLength)
	to := length - arrowTrim(style.End.Kind, endLength)
	if len(style.Dashes) != 0 {
		setLegacyStrokeDashes(pdf, style.Dashes, width)
	}
	for _, band := range style.Bands {
		pdf.SetLineWidth(width * band.Width)
		a, b := point(from, width*band.Offset), point(to, width*band.Offset)
		pdf.Line(a.X, a.Y, b.X, b.Y)
	}
	if len(style.Dashes) != 0 {
		pdf.SetCustomLineType(nil, 0)
	}
	pdf.SetLineWidth(width)
	drawLegacyArrow(pdf, style.Start.Kind, startWidth, startLength, point)
	drawLegacyArrow(pdf, style.End.Kind, endWidth, endLength, func(along, across float64) gopdf.Point {
		return point(length-along, across)
	})
}

func (l *layout) drawFreeformArrows(box legacyppt.Element, x, y float64) {
	segments := box.Paths[0].Segments
	if len(segments) < 2 {
		return
	}
	p := &l.pdf
	p.SaveGraphicsState()
	defer p.RestoreGraphicsState()
	c, width := box.Style.Stroke, box.Style.StrokeWidth
	p.SetFillColor(uint8(c), uint8(c>>8), uint8(c>>16))
	p.SetStrokeColor(uint8(c), uint8(c>>8), uint8(c>>16))
	p.SetLineWidth(width)
	draw := func(arrow legacyppt.Arrowhead, tip slidegeom.Point, near slidegeom.Point) bool {
		dx, dy := (near.X-tip.X)*box.Width, (near.Y-tip.Y)*box.Height
		length := math.Hypot(dx, dy)
		if length < .01 {
			return false
		}
		aw, al := arrowDimensions(arrow, width, length)
		drawLegacyArrow(p, arrow.Kind, aw, al, func(along, across float64) gopdf.Point {
			return gopdf.Point{X: x + tip.X*box.Width + (along*dx-across*dy)/length,
				Y: y + tip.Y*box.Height + (along*dy+across*dx)/length}
		})
		return true
	}
	pointCount := func(segment slidegeom.Segment) int {
		if segment.Op == slidegeom.CubicTo {
			return 3
		}
		return 1
	}
	// A cubic's first and last control points give the endpoint tangents.
	// Coincident control points contribute no direction.
	if box.Line.Start.Kind != legacyppt.NoArrowhead {
		tip := segments[0].Points[0]
	startArrow:
		for _, segment := range segments[1:] {
			for i := range pointCount(segment) {
				if draw(box.Line.Start, tip, segment.Points[i]) {
					break startArrow
				}
			}
		}
	}
	if box.Line.End.Kind != legacyppt.NoArrowhead {
		last := segments[len(segments)-1]
		tip := last.Points[pointCount(last)-1]
		for i := len(segments) - 1; i >= 0; i-- {
			segment := segments[i]
			for j := pointCount(segment) - 1; j >= 0; j-- {
				if draw(box.Line.End, tip, segment.Points[j]) {
					return
				}
			}
		}
	}
}

func setLegacyStrokeDashes(pdf *gopdf.GoPdf, pattern []float64, strokeWidth float64) {
	dashes := make([]float64, len(pattern))
	for i, dash := range pattern {
		dashes[i] = dash * max(strokeWidth, .25)
	}
	pdf.SetCustomLineType(dashes, 0)
}

func arrowDimensions(arrow legacyppt.Arrowhead, strokeWidth, limit float64) (width, length float64) {
	if arrow.Kind == legacyppt.NoArrowhead {
		return 0, 0
	}
	base := min(max(2, strokeWidth), limit/arrow.Length)
	return arrow.Width * base, arrow.Length * base
}

func arrowTrim(kind legacyppt.ArrowheadKind, length float64) float64 {
	switch kind {
	case legacyppt.TriangleArrowhead:
		return length * .8
	case legacyppt.StealthArrowhead:
		return length * .55
	default:
		return 0
	}
}

func drawLegacyArrow(pdf *gopdf.GoPdf, kind legacyppt.ArrowheadKind, width, length float64, point func(float64, float64) gopdf.Point) {
	half := width / 2
	var polygon []gopdf.Point
	switch kind {
	case legacyppt.TriangleArrowhead:
		polygon = []gopdf.Point{point(0, 0), point(length, half), point(length, -half)}
	case legacyppt.StealthArrowhead:
		polygon = []gopdf.Point{point(0, 0), point(length, half), point(length*.6, 0), point(length, -half)}
	case legacyppt.DiamondArrowhead:
		polygon = []gopdf.Point{point(-length/2, 0), point(0, half), point(length/2, 0), point(0, -half)}
	case legacyppt.OvalArrowhead:
		polygon = slideEllipsePoints(-length/2, -half, length, width)
		for i, p := range polygon {
			polygon[i] = point(p.X, p.Y)
		}
	case legacyppt.OpenArrowhead:
		left, tip, right := point(length, half), point(0, 0), point(length, -half)
		pdf.Line(left.X, left.Y, tip.X, tip.Y)
		pdf.Line(tip.X, tip.Y, right.X, right.Y)
	default:
		return
	}
	pdf.Polygon(polygon, "F")
}
