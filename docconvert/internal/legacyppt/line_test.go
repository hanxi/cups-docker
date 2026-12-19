package legacyppt

import (
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func TestOfficeArtVectorLineProperties(t *testing.T) {
	le := binary.LittleEndian
	var props []byte
	for _, prop := range []struct {
		id    uint16
		value uint32
	}{
		{0x01cb, 50800}, {0x01cd, 4}, {0x01ce, 6}, {0x01d1, 1}, {0x01d4, 2},
	} {
		props = le.AppendUint32(le.AppendUint16(props, prop.id), prop.value)
	}
	shape := pptRecord(rtArtSpContainer, 15, slices.Concat(
		pptRecord(rtArtFSP, Line<<4|2, le.AppendUint64(nil, 1025)),
		pptRecord(0xf00b, 5<<4|3, props),
	))
	entry, err := readRecord(shape, 0)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := parseShape(entry, nil)
	if err != nil {
		t.Fatal(err)
	}
	parsed.box = slidegeom.Rect{W: 150, H: minLineExtent}
	item, err := (&deck{}).element(parsed, nil, slideTextStyles{}, slideFieldValues{})
	if err != nil {
		t.Fatal(err)
	}
	if item.Style.StrokeWidth != 4 || item.Line == nil || !item.Line.Horizontal || item.Line.Vertical ||
		!slices.Equal(item.Line.Dashes, []float64{4, 3}) || len(item.Line.Bands) != 3 ||
		item.Line.End != (Arrowhead{Kind: TriangleArrowhead, Width: 5, Length: 3}) {
		t.Fatalf("unexpected line style: %+v, %+v", item.Style, item.Line)
	}
	parsed.kind = Rectangle
	if _, err := (&deck{}).element(parsed, nil, slideTextStyles{}, slideFieldValues{}); !errors.Is(err, ErrUnsupportedLayout) {
		t.Fatalf("compound stroke on a closed shape needs its own renderer, got %v", err)
	}
	parsed.line = lineProperties{dash: 2}
	item, err = (&deck{}).element(parsed, nil, slideTextStyles{}, slideFieldValues{})
	if err != nil {
		t.Fatal(err)
	}
	if item.Line != nil || !slices.Equal(item.Style.StrokeDashes, []float64{1, 1}) {
		t.Fatalf("unexpected closed shape stroke: %+v", item)
	}
}

func TestOfficeArtCurveArrowRequiresAnOpenStroke(t *testing.T) {
	spec := lineProperties{dash: 1, end: arrowProperties{kind: 1, width: 1, length: 1}}
	element := Element{
		Paths: []slidegeom.Path{{Segments: []slidegeom.Segment{
			{Op: slidegeom.MoveTo},
			{Op: slidegeom.CubicTo, Points: [3]slidegeom.Point{{X: .75}, {X: 1, Y: .5}, {X: 1, Y: 1}}},
		}}},
	}
	if err := spec.apply(&element); err != nil {
		t.Fatal(err)
	}
	if element.Line == nil || element.Line.End.Kind != TriangleArrowhead || len(element.Style.StrokeDashes) == 0 {
		t.Fatalf("missing source arrow or dash pattern: %+v", element)
	}
	element.Paths[0].Segments = append(element.Paths[0].Segments, slidegeom.Segment{Op: slidegeom.ClosePath})
	if err := spec.apply(&element); !errors.Is(err, ErrUnsupportedLayout) {
		t.Fatalf("closed shape arrow was accepted: %v", err)
	}
}
