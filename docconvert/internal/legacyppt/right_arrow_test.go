package legacyppt

import (
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func TestRightArrowPreservesOfficeArtAdjustments(t *testing.T) {
	for _, tc := range []struct {
		name          string
		custom        bool
		shoulder, top float64
	}{
		{"preset", false, .75, .25},
		{"saved adjustments", true, .5, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transform := slidegeom.Matrix{A: -1, D: 1, X: 120, Y: 20}
			arrow := shape{
				kind: shapeRightArrow, matrix: transform, box: slidegeom.Rect{W: 100, H: 40},
				style: ShapeStyle{Filled: true, Fill: 0x123456}, gradient: gradientProperties{opacity: 65536},
			}
			if tc.custom {
				arrow.setProperty(0x0147, 10800)
				arrow.setProperty(0x0148, 0)
			}
			element, err := (&deck{}).element(arrow, nil, slideTextStyles{}, slideFieldValues{})
			if err != nil {
				t.Fatal(err)
			}
			if len(element.Paths) != 1 || element.Transform != transform || !element.Style.Filled || element.Style.Fill != 0x123456 {
				t.Fatalf("arrow paint and transform = %+v", element)
			}
			path := element.Paths[0].Segments
			if len(path) != 8 || path[0].Op != slidegeom.MoveTo ||
				path[0].Points[0] != (slidegeom.Point{Y: tc.top}) ||
				path[1].Points[0] != (slidegeom.Point{X: tc.shoulder, Y: tc.top}) ||
				path[3].Points[0] != (slidegeom.Point{X: 1, Y: .5}) || path[7].Op != slidegeom.ClosePath {
				t.Fatalf("arrow path = %+v", path)
			}
		})
	}
}
