package legacyppt

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func TestPowerPoint34ArcFramesKeepTheirSweepAndClosure(t *testing.T) {
	for _, tc := range []struct {
		name        string
		start       int16
		sweep       int16
		filled      bool
		curves      int
		first, last slidegeom.Point
	}{
		{"open", 0, 90, false, 2, slidegeom.Point{X: 1, Y: .5}, slidegeom.Point{X: .5}},
		{"sector", 0, 90, true, 2, slidegeom.Point{X: 1, Y: .5}, slidegeom.Point{X: .5}},
		{"negative sweep", 45, -225, true, 5, slidegeom.Point{Y: .5}, slidegeom.Point{X: .8535533906, Y: .1464466094}},
		{"wrap around zero", 350, 100, true, 3, slidegeom.Point{X: .9924038765, Y: .5868240888}, slidegeom.Point{X: .5}},
		{"complete ellipse", 0, 360, true, 8, slidegeom.Point{X: 1, Y: .5}, slidegeom.Point{X: 1, Y: .5}},
		{"ellipse outline", 0, 360, false, 8, slidegeom.Point{X: 1, Y: .5}, slidegeom.Point{X: 1, Y: .5}},
		{"empty sweep", 90, 0, true, 0, slidegeom.Point{}, slidegeom.Point{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
				frame := make([]byte, ppt4FrameSize)
				paint := uint16(0)
				if tc.filled {
					paint = 1
				}
				if order == binary.BigEndian {
					order.PutUint16(frame, 3<<13|paint<<10|1<<6)
					order.PutUint16(frame[8:], 640)
					order.PutUint16(frame[10:], 800)
				} else {
					order.PutUint16(frame, 3|paint<<3|1<<6)
					order.PutUint16(frame[8:], 800)
					order.PutUint16(frame[10:], 640)
				}
				frame[13], frame[15], frame[17] = 1, 2, 1
				order.PutUint16(frame[24:], uint16(tc.start*16))
				order.PutUint16(frame[26:], uint16(tc.sweep*16))
				shapes := ppt4FrameAndTextElements(frame, nil, nil, nil, 70, 12,
					[]byte{0, 0, 0, 0, 192, 192, 192, 1}, order, 4, nil, nil)
				if tc.curves == 0 {
					if len(shapes) != 0 {
						t.Fatalf("%s: zero sweep produced a shape", order)
					}
					continue
				}
				if len(shapes) != 1 || len(shapes[0].Paths) != 1 {
					t.Fatalf("%s: no vector arc: %+v", order, shapes)
				}
				shape := shapes[0]
				path := shape.Paths[0]
				if shape.Width != 100 || shape.Height != 80 || shape.Transform.X != 70 || shape.Transform.Y != 12 ||
					shape.Style.StrokeWidth != 2 || shape.Style.Filled != tc.filled || path.NoFill == tc.filled {
					t.Fatalf("%s: wrong arc frame: %+v", order, shape)
				}
				firstCurve := 1
				if tc.filled && tc.sweep != 360 {
					center := slidegeom.Point{X: .5, Y: .5}
					if path.Segments[0].Points[0] != center || path.Segments[1].Op != slidegeom.LineTo {
						t.Fatalf("%s: sector has no radial edge", order)
					}
					firstCurve++
				}
				end := len(path.Segments)
				if tc.filled || tc.sweep == 360 {
					end--
					if path.Segments[end].Op != slidegeom.ClosePath {
						t.Fatalf("%s: path is open", order)
					}
				}
				if end-firstCurve != tc.curves {
					t.Fatalf("%s: expected %d curves, got %d", order, tc.curves, end-firstCurve)
				}
				for _, seg := range path.Segments[firstCurve:end] {
					if seg.Op != slidegeom.CubicTo {
						t.Fatalf("%s: curve flattened to line segments", order)
					}
				}
				first, last := path.Segments[firstCurve-1].Points[0], path.Segments[end-1].Points[2]
				if math.Hypot(first.X-tc.first.X, first.Y-tc.first.Y) > 1e-8 ||
					math.Hypot(last.X-tc.last.X, last.Y-tc.last.Y) > 1e-8 {
					t.Fatalf("%s: wrong endpoints: %+v to %+v", order, first, last)
				}
			}
		})
	}
}
