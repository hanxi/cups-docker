package legacyppt

import "github.com/hanxi/cups-web/docconvert/internal/slidegeom"

func (s shape) cornerRadius() float64 {
	// OfficeArt measures the adjustment on a 21600-unit square. Use the
	// shorter side so corners remain circular on a stretched rectangle.
	return min(s.box.W, s.box.H) * float64(min(10800, max(0, s.adjustment(0, 3600)))) / 21600
}

func (s shape) roundedRectangle() slidegeom.Path {
	radius := s.cornerRadius()
	rx, ry := radius/s.box.W, radius/s.box.H
	const circleControl = .5522847498307936
	dx, dy := rx*(1-circleControl), ry*(1-circleControl)
	move := func(x, y float64) slidegeom.Segment {
		return slidegeom.Segment{Op: slidegeom.MoveTo, Points: [3]slidegeom.Point{{X: x, Y: y}}}
	}
	line := func(x, y float64) slidegeom.Segment {
		return slidegeom.Segment{Op: slidegeom.LineTo, Points: [3]slidegeom.Point{{X: x, Y: y}}}
	}
	curve := func(x1, y1, x2, y2, x, y float64) slidegeom.Segment {
		return slidegeom.Segment{Op: slidegeom.CubicTo, Points: [3]slidegeom.Point{{X: x1, Y: y1}, {X: x2, Y: y2}, {X: x, Y: y}}}
	}
	return slidegeom.Path{Segments: []slidegeom.Segment{
		move(rx, 0),
		line(1-rx, 0), curve(1-dx, 0, 1, dy, 1, ry),
		line(1, 1-ry), curve(1, 1-dy, 1-dx, 1, 1-rx, 1),
		line(rx, 1), curve(dx, 1, 0, 1-dy, 0, 1-ry),
		line(0, ry), curve(0, dy, dx, 0, rx, 0),
		{Op: slidegeom.ClosePath},
	}}
}
