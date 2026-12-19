package legacyppt

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func TestRoundedRectangleRespectsOfficeArtCornerAdjustment(t *testing.T) {
	for _, tc := range []struct {
		name   string
		adjust uint32
		want   float64
	}{
		{"preset default", 3600, 20},
		{"custom radius", 7200, 40},
		{"square corners", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			le := binary.LittleEndian
			records := pptRecord(rtArtFSP, RoundRectangle<<4|2, le.AppendUint64(nil, 1025))
			if tc.name != "preset default" {
				adjust := le.AppendUint32(le.AppendUint16(nil, 0x0147), tc.adjust)
				records = append(records, pptRecord(0xf00b, 1<<4|3, adjust)...)
			}
			container, err := readRecord(pptRecord(rtArtSpContainer, 15, records), 0)
			if err != nil {
				t.Fatal(err)
			}
			shape, err := parseShape(container, nil)
			if err != nil {
				t.Fatal(err)
			}
			shape.box = slidegeom.Rect{W: 240, H: 120}
			shape.text = &text{chars: "Rounded label"}
			item, err := (&deck{}).element(shape, nil, slideTextStyles{}, slideFieldValues{})
			if err != nil {
				t.Fatal(err)
			}
			if len(item.Paths) != 1 || !item.Style.Filled || !item.Style.Stroked {
				t.Fatalf("expected a filled and stroked outline: %+v", item)
			}
			outline := item.Paths[0].Segments
			if len(outline) != 10 || outline[2].Op != slidegeom.CubicTo || outline[9].Op != slidegeom.ClosePath {
				t.Fatalf("expected a closed curved outline: %+v", outline)
			}
			if x, y := outline[0].Points[0].X*item.Width, outline[2].Points[2].Y*item.Height; x != tc.want || y != tc.want {
				t.Errorf("corner radii = %g x %g, want %g pt", x, y, tc.want)
			}
			if item.Text != "Rounded label" || item.TextBox == nil || math.Abs(item.TextBox.Left-tc.want*(1-1/math.Sqrt2)) > .001 {
				t.Errorf("expected searchable text inset from the corners: %+v", item.TextBox)
			}
		})
	}
}
