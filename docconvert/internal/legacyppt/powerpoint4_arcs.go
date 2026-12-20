package legacyppt

import (
	"encoding/binary"
	"math"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func ppt4Arc(frame []byte, order binary.ByteOrder, filled bool) []slidegeom.Path {
	start := int(int16(order.Uint16(frame[24:])))
	sweep := int(int16(order.Uint16(frame[26:])))
	if sweep == 0 {
		return nil
	}
	if sweep < 0 {
		start += sweep
		sweep = -sweep
	}
	const turn, maxStep = 360 * 16, 45 * 16
	sweep = min(sweep, turn)
	full := sweep == turn
	start = (start%turn + turn) % turn

	at := func(angle int) (slidegeom.Point, slidegeom.Point) {
		sine, cosine := math.Sincos(float64(angle%turn) * math.Pi / (180 * 16))
		// The record's angle increases counterclockwise in slide space.
		return slidegeom.Point{X: .5 + .5*cosine, Y: .5 - .5*sine},
			slidegeom.Point{X: -.5 * sine, Y: -.5 * cosine}
	}
	first, _ := at(start)
	segments := make([]slidegeom.Segment, 0, 12)
	if filled && !full {
		segments = append(segments, slidegeom.Segment{Op: slidegeom.MoveTo, Points: [3]slidegeom.Point{{X: .5, Y: .5}}})
		segments = append(segments, slidegeom.Segment{Op: slidegeom.LineTo, Points: [3]slidegeom.Point{first}})
	} else {
		segments = append(segments, slidegeom.Segment{Op: slidegeom.MoveTo, Points: [3]slidegeom.Point{first}})
	}
	// Split at the ellipse extrema so each cubic stays inside its
	// beginning and ending coordinates, even across the zero angle.
	for current, end := start, start+sweep; current < end; {
		next := min(end, (current/maxStep+1)*maxStep)
		p0, d0 := at(current)
		p1, d1 := at(next)
		tangent := (4.0 / 3) * math.Tan(float64(next-current)*math.Pi/(4*180*16))
		segments = append(segments, slidegeom.Segment{Op: slidegeom.CubicTo, Points: [3]slidegeom.Point{
			{X: p0.X + tangent*d0.X, Y: p0.Y + tangent*d0.Y},
			{X: p1.X - tangent*d1.X, Y: p1.Y - tangent*d1.Y},
			p1,
		}})
		current = next
	}
	if filled || full {
		segments = append(segments, slidegeom.Segment{Op: slidegeom.ClosePath})
	}
	return []slidegeom.Path{{Segments: segments, NoFill: !filled}}
}
