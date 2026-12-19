package legacyppt

import (
	"math"
	"slices"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func TestLegacyGradientAcceptedOnNonRectangularPrimitive(t *testing.T) {
	shape := shape{
		kind: Diamond, fillType: 7, box: slidegeom.Rect{W: 120, H: 80},
		style:    ShapeStyle{Filled: true, Fill: 0xff, Stroked: true, StrokeWidth: 2},
		gradient: gradientProperties{opacity: 65536, backOpacity: 65536, backColor: 0xff0000},
	}
	element, err := (&deck{}).element(shape, nil, slideTextStyles{}, slideFieldValues{})
	if err != nil {
		t.Fatal(err)
	}
	if element.Kind != Diamond || element.Gradient == nil || !element.Gradient.Scaled ||
		element.Style.Filled || !element.Style.Stroked {
		t.Fatalf("wrong gradient artwork: %+v", element)
	}
}

func TestLegacyGradientOpacityFollowsFocusedStops(t *testing.T) {
	p := gradientProperties{opacity: 0, backOpacity: 65536, backColor: 0x00ff00, focus: 50}
	gradient, err := p.linear(0x0000ff, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []GradientStop{
		{Color: 0x0000ff, Transparency: 1},
		{Position: .5, Color: 0x00ff00},
		{Position: 1, Color: 0x0000ff, Transparency: 1},
	}
	if !slices.Equal(gradient.Stops, want) {
		t.Fatalf("focused stops = %+v, want %+v", gradient.Stops, want)
	}
}

func TestFocusedStops(t *testing.T) {
	// MS-ODRAW Figure 5 uses blue as the first color and red as the last.
	const blue, red = 0xff0000, 0x0000ff
	source := []GradientStop{{Color: blue}, {Position: 1, Color: red}}
	for _, tc := range []struct {
		focus int32
		want  []GradientStop
	}{
		{0, source},
		{80, []GradientStop{{Color: blue}, {Position: .2, Color: red}, {Position: 1, Color: blue}}},
		{-20, []GradientStop{{Color: red}, {Position: .2, Color: blue}, {Position: 1, Color: red}}},
		{100, []GradientStop{{Color: red}, {Position: 1, Color: blue}}},
		{-100, []GradientStop{{Color: red}, {Position: 1, Color: blue}}},
	} {
		got := officeart.FocusGradientStops(source, tc.focus)
		if len(got) != len(tc.want) {
			t.Fatalf("focus %d has %d stops, want %d", tc.focus, len(got), len(tc.want))
		}
		for i, stop := range got {
			want := tc.want[i]
			if stop.Color != want.Color || math.Abs(stop.Position-want.Position) > 1e-12 {
				t.Errorf("focus %d stop %d = %+v, want %+v", tc.focus, i, stop, want)
			}
		}
	}
}

func TestLegacyBandedGradientUsesShadesOfForeground(t *testing.T) {
	p := gradientProperties{shadeType: 0x4000000b, opacity: 65536, backOpacity: 32768, backColor: 0x108001f0}
	gradient, err := p.linear(0x806040, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []GradientStop{
		{Position: 0, Color: 0x806040},
		{Position: .25, Color: 0x806040, Transparency: .125},
		{Position: 1, Color: 0x403020, Transparency: .5},
	}
	if !slices.Equal(gradient.Stops, want) {
		t.Fatalf("banded shade = %+v, want %+v", gradient.Stops, want)
	}
}
