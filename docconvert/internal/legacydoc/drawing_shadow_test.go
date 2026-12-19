package legacydoc

import (
	"errors"
	"reflect"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func TestWordDrawingOffsetShadowProperties(t *testing.T) {
	shadow := defaultWordShadow()
	shape := DrawingMember{Kind: officeart.Ellipse, Fill: true, Stroke: true}
	shadow.set(0x023f, 2) // The value bit is ignored without its use bit.
	if layers, err := shadow.layers(shape); err != nil || len(layers) != 0 {
		t.Fatalf("disabled shadow returned %v, %v", layers, err)
	}
	shadow.set(0x023f, 0x20002)
	shadow.set(0x0200, 1)
	shadow.set(0x0205, 50800)
	shadow.set(0x0206, ^uint32(25399))
	shadow.set(0x0201, 0x030201)
	shadow.set(0x0204, 0x8000)
	want := []DrawingShadow{
		{Point: slidegeom.Point{X: -4, Y: 2}, Color: 0xcbcbcb, Opacity: .5},
		{Point: slidegeom.Point{X: 4, Y: -2}, Color: 0x030201, Opacity: .5},
	}
	if layers, err := shadow.layers(shape); err != nil || !reflect.DeepEqual(layers, want) {
		t.Fatalf("double shadow layers = %v, %v; want %v", layers, err, want)
	}
	shadow.set(0x0200, 2)
	if _, err := shadow.layers(shape); !errors.Is(err, ErrUnsupportedLayout) {
		t.Fatalf("expected explicit fallback for perspective shadow, got %v", err)
	}
}
