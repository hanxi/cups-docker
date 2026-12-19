package legacydoc

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func TestWordDrawingGroupComposesNestedChildAnchors(t *testing.T) {
	le := binary.LittleEndian
	record := func(kind, header uint16, data []byte) []byte {
		b := le.AppendUint16(nil, header)
		b = le.AppendUint16(b, kind)
		b = le.AppendUint32(b, uint32(len(data)))
		return append(b, data...)
	}
	coords := func(values ...int32) []byte {
		var data []byte
		for _, v := range values {
			data = le.AppendUint32(data, uint32(v))
		}
		return data
	}
	shape := func(id, flags int32, kind uint16, extras ...[]byte) []byte {
		body := record(0xf00a, kind<<4|2, coords(id, flags))
		for _, extra := range extras {
			body = append(body, extra...)
		}
		return record(0xf004, 0xf, body)
	}
	box := func(kind, header uint16, values []int32) []byte {
		for i := range values {
			values[i] *= 20
		}
		return record(kind, header, coords(values...))
	}
	child := func(values ...int32) []byte { return box(0xf00f, 0, values) }
	space := func(values ...int32) []byte { return box(0xf009, 1, values) }
	prop := func(op uint16, value uint32) []byte {
		return record(0xf00b, 0x13, le.AppendUint32(le.AppendUint16(nil, op), value))
	}
	rect := shape(1002, 0xa02, officeart.Rectangle, child(100, 200, 300, 400), prop(0x0181, 255))
	frame := shape(1003, 0x203|wordFlipH, 0, space(-10, 20, 10, 60), child(300, 400, 500, 600))
	picture := shape(1004, 0xa02, officeart.PictureFrame, child(-10, 20, 0, 40), prop(0x4104, 1))
	nested := record(0xf003, 0xf, append(frame, picture...))
	group := shape(1001, 0x201, 0, space(100, 200, 500, 600))
	group = record(0xf003, 0xf, append(append(group, rect...), nested...))
	root := shape(1000, 5, 0, space(0, 0, 0, 0))
	shapes, err := wordDrawingShapes(record(0xf003, 0xf, append(root, group...)))
	if err != nil {
		t.Fatal(err)
	}

	spa := make([]byte, 26)
	le.PutUint32(spa[12:], 4000)
	le.PutUint32(spa[16:], 2000)
	le.PutUint16(spa[20:], 2<<5)
	anchor := shapes[1001]
	drawing, err := anchor.placement(spa)
	if err != nil {
		t.Fatal(err)
	}
	if !drawing.WrapAround || drawing.Width != 200 || drawing.Height != 100 {
		t.Fatalf("unexpected group placement: %#v", drawing)
	}

	var count int
	members, err := anchor.drawingMembers(slidegeom.Rect{W: drawing.Width, H: drawing.Height}, drawingResources{image: func(id uint32) (officeart.Picture, error) {
		if id != 1 {
			t.Fatalf("unexpected BLIP reference %d", id)
		}
		return officeart.Picture{Raster: []byte("original image")}, nil
	}}, &count)
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 2 || count != 3 || members[0].Kind != officeart.Rectangle ||
		!members[0].Fill || members[0].FillColor != 255 || string(members[1].Image.Raster) != "original image" {
		t.Fatalf("unexpected group members in painting order: %#v", members)
	}
	for i, expected := range []slidegeom.Rect{{W: 100, H: 50}, {X: 150, Y: 50, W: 50, H: 25}} {
		member := members[i]
		if actual := member.Transform.Bounds(member.Width, member.Height); actual != expected {
			t.Errorf("member %d bounds = %#v, want %#v", i, actual, expected)
		}
	}
	if members[1].Transform.A >= 0 || math.Abs(members[1].Transform.D-1.25) > .001 {
		t.Fatalf("expected flip and non-uniform scaling, got %#v", members[1].Transform)
	}
}
