package legacyxls

import (
	"bytes"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func TestExcelDrawingGroupsKeepCoordinatesAndObjectOrder(t *testing.T) {
	record := func(kind, flags uint16, body []byte) []byte {
		out := le.AppendUint16(nil, flags)
		out = le.AppendUint16(out, kind)
		out = le.AppendUint32(out, uint32(len(body)))
		return append(out, body...)
	}
	container := func(kind uint16, children ...[]byte) []byte {
		return record(kind, 15, bytes.Join(children, nil))
	}
	bounds := func(kind uint16, coords ...int32) []byte {
		var body []byte
		for _, coordinate := range coords {
			body = le.AppendUint32(body, uint32(coordinate))
		}
		return record(kind, 0, body)
	}
	shape := func(kind uint16, flags uint32, properties ...[]byte) []byte {
		body := le.AppendUint32(le.AppendUint32(nil, 1), flags)
		base := [][]byte{record(0xf00a, kind<<4|2, body), record(0xf011, 0, nil)}
		return container(0xf004, append(base, properties...)...)
	}
	clientAnchor := make([]byte, 18)
	le.PutUint16(clientAnchor[10:], 3) // column D
	le.PutUint16(clientAnchor[14:], 4) // row 5
	drawing := container(0xf002, container(0xf003,
		container(0xf004, record(0xf00a, 2, le.AppendUint64(nil, uint64(5)<<32|1))),
		container(0xf003,
			shape(0, 0x201, record(0xf010, 0, clientAnchor), bounds(0xf009, -20, 30, 100, 230)),
			shape(officeart.Rectangle, 0xa02, bounds(0xf00f, -10, 50, 80, 80)),
			container(0xf003,
				shape(0, 0x243, bounds(0xf00f, 40, 100, 90, 210), bounds(0xf009, 100, 200, 300, 500)),
				shape(officeart.Ellipse, 0xa02, bounds(0xf00f, 140, 260, 250, 470)),
				shape(officeart.Rectangle, 0xa02, bounds(0xf00f, 140, 260, 250, 470)),
				shape(officeart.Rectangle, 0xa02, bounds(0xf00f, 140, 260, 250, 470),
					record(0xf00b, 1<<4|3, le.AppendUint32(le.AppendUint16(nil, 0x03bf), 1<<17|1<<1))),
			),
		),
	))
	s := sink{sheet: "Drawing", next: 1, metadata: []worksheet{{}}, shapes: map[string][]Shape{}}
	objects := []sheetObject{{kind: 0, print: true}, {kind: 2, print: true}, {kind: 0, print: true}, {kind: 3, print: true}, {kind: 2}, {kind: 2, print: true}}
	if err := s.attachDrawings(drawing, objects, false); err != nil {
		t.Fatal(err)
	}
	groups := s.shapes[s.sheet]
	if len(groups) != 1 || len(groups[0].Children) != 2 || groups[0].Anchor.Right != 4 || groups[0].Anchor.Bottom != 5 {
		t.Fatalf("unexpected worksheet drawing groups: %+v", groups)
	}
	first, nested := groups[0].Children[0], groups[0].Children[1]
	if first.Kind != officeart.Rectangle || first.ChildFrame != (slidegeom.Rect{X: 10, Y: 20, W: 90, H: 30}) {
		t.Fatalf("unexpected first shape: %+v", first)
	}
	if !nested.FlipH || nested.ChildFrame != (slidegeom.Rect{X: 60, Y: 70, W: 50, H: 110}) || len(nested.Children) != 1 {
		t.Fatalf("unexpected nested group: %+v", nested)
	}
	oval := nested.Children[0]
	if oval.Kind != officeart.Ellipse || oval.ChildFrame != (slidegeom.Rect{X: 40, Y: 60, W: 110, H: 210}) {
		t.Fatalf("unexpected nested shape: %+v", oval)
	}
}
