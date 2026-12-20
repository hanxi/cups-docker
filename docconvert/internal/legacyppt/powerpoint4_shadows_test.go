package legacyppt

import (
	"encoding/binary"
	"os"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func TestPowerPoint34ReadsDropShadowOffsets(t *testing.T) {
	tests := []struct {
		order   binary.ByteOrder
		version uint32
		flag    byte
	}{
		{binary.LittleEndian, 3, 0x80},
		{binary.BigEndian, 3, 1},
		{binary.LittleEndian, 4, 4},
		{binary.BigEndian, 4, 0x10},
	}
	for _, tc := range tests {
		frame := make([]byte, ppt4FrameSize)
		frame[1], frame[19] = tc.flag, 1
		format := make([]byte, 20)
		x, y := int16(-24), int16(40)
		if tc.order == binary.BigEndian {
			x, y = y, x
		}
		tc.order.PutUint16(format[16:], uint16(x))
		tc.order.PutUint16(format[18:], uint16(y))
		palette := []byte{0, 0, 0, 0, 0x34, 0x56, 0x78, 1}
		shadows := ppt4ShapeShadows(frame, format, tc.order, tc.version, palette, ShapeStyle{})
		want := ShapeShadow{Offset: slidegeom.Point{X: -3, Y: 5}, Color: 0x785634}
		if len(shadows) != 1 || shadows[0] != want {
			t.Errorf("version %d %s: shadows = %+v, want %+v", tc.version, tc.order, shadows, want)
		}
	}
}

func TestPowerPoint4OxfordSlideKeepsEmbossedFrames(t *testing.T) {
	data, err := os.ReadFile("../../testdata/legacy/unc-oxford.ppt")
	if err != nil {
		t.Fatal(err)
	}
	slides, err := Read(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	var filled, unfilled int
	for _, el := range slides[28].Elements {
		if len(el.Shadows) == 0 {
			continue
		}
		wantDark, wantLight := uint32(0x999999), uint32(0xffffff)
		if el.Kind == Ellipse && el.Style.Filled {
			filled++
		} else if el.Kind == Rectangle && !el.Style.Filled && !el.Style.Stroked {
			unfilled++
			wantDark, wantLight = 0x990099, 0xff66ff
		} else {
			t.Fatalf("unexpected embossed shape: %+v", el)
		}
		want := [2]ShapeShadow{
			{Offset: slidegeom.Point{X: -1, Y: -1}, Color: wantDark, EdgesOnly: true},
			{Offset: slidegeom.Point{X: 1, Y: 1}, Color: wantLight, EdgesOnly: true},
		}
		if len(el.Shadows) != 2 || el.Shadows[0] != want[0] || el.Shadows[1] != want[1] {
			t.Fatalf("embossed colors or offsets: %+v, want %+v", el.Shadows, want)
		}
	}
	if filled != 3 || unfilled != 3 {
		t.Errorf("got %d filled and %d unfilled embossed shapes, want three of each", filled, unfilled)
	}
}
