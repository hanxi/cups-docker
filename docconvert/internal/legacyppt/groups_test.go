package legacyppt

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func pptRecord(kind, options uint16, body []byte) []byte {
	var header [8]byte
	binary.LittleEndian.PutUint16(header[:], options)
	binary.LittleEndian.PutUint16(header[2:], kind)
	binary.LittleEndian.PutUint32(header[4:], uint32(len(body)))
	return append(header[:], body...)
}

func pptContainer(kind uint16, records ...[]byte) []byte {
	return pptRecord(kind, 15, bytes.Join(records, nil))
}

func testAnchor(kind uint16, coords ...int32) []byte {
	data := make([]byte, 4*len(coords))
	for i, value := range coords {
		binary.LittleEndian.PutUint32(data[i*4:], uint32(value))
	}
	return pptRecord(kind, 0, data)
}

func TestLegacyPowerPointNestedGroupAnchors(t *testing.T) {
	leaf := func(kind, flags uint16, coords ...int32) []byte {
		shape := testAnchor(rtArtFSP, 123, int32(flags))
		binary.LittleEndian.PutUint16(shape, kind<<4|2)
		return pptContainer(rtArtSpContainer, shape, testAnchor(rtArtChildAnchor, coords...))
	}
	rotation := []byte{4, 0, 0, 0, 90, 0}
	nested := pptContainer(rtArtSpgrContainer,
		pptContainer(rtArtSpContainer,
			testAnchor(rtArtFSPGR, 0, 0, 160, 240),
			testAnchor(rtArtFSP, 1, flagFlipH|1),
			pptRecord(0xF00B, 1<<4|3, rotation),
			testAnchor(rtArtChildAnchor, 160, 96, 480, 576)),
		leaf(Triangle, 0, 0, 0, 160, 240),
		leaf(Diamond, flagDeleted, 0, 0, 160, 240))
	data := pptContainer(rtSlide, pptContainer(rtPPDrawing, pptContainer(rtArtDgContainer,
		pptContainer(rtArtSpgrContainer, pptContainer(rtArtSpContainer),
			pptContainer(rtArtSpgrContainer,
				pptContainer(rtArtSpContainer,
					testAnchor(rtArtFSPGR, 80, 80, 880, 880),
					testAnchor(rtArtClientAnchor, 160, 320, 1920, 960)),
				leaf(Rectangle, 0, 80, 80, 400, 240),
				nested,
				leaf(Ellipse, 0, 240, 240, 560, 560))))))
	slide, err := readRecord(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	shapes, err := drawingShapes(t.Context(), slide, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(shapes) != 3 || shapes[0].kind != Rectangle || shapes[1].kind != Triangle || shapes[2].kind != Ellipse {
		t.Fatalf("unexpected paint order or deleted shape: %+v", shapes)
	}
	check := func(m slidegeom.Matrix, x, y, wantX, wantY float64) {
		t.Helper()
		gotX, gotY := m.Apply(x, y)
		if math.Abs(gotX-wantX) > 1e-8 || math.Abs(gotY-wantY) > 1e-8 {
			t.Fatalf("point (%g,%g) became (%g,%g), want (%g,%g)", x, y, gotX, gotY, wantX, wantY)
		}
	}
	check(shapes[0].matrix, 0, 0, 40, 20)
	check(shapes[0].matrix, 40, 20, 120, 40)
	check(shapes[1].matrix, 0, 0, 160, 72)
	check(shapes[1].matrix, 20, 30, 40, 32)
	check(shapes[2].matrix, 0, 0, 80, 40)
}

func TestLegacyPowerPointIgnoresUnpaintedDegenerateRectangles(t *testing.T) {
	le := binary.LittleEndian
	unpainted := le.AppendUint32(le.AppendUint16(nil, 0x01bf), 1<<20)
	unpainted = le.AppendUint32(le.AppendUint16(unpainted, 0x01ff), 1<<19)
	leaf := func(id int32, style []byte) []byte {
		shape := testAnchor(rtArtFSP, id, 0)
		le.PutUint16(shape, Rectangle<<4|2)
		return pptContainer(rtArtSpContainer, shape, style, testAnchor(rtArtChildAnchor, 0, 120, 5760, 120))
	}
	group := pptContainer(rtArtSpgrContainer, pptContainer(rtArtSpContainer),
		leaf(101, pptRecord(0xf00b, 2<<4|3, unpainted)),
		leaf(102, nil))
	record, err := readRecord(group, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []shape
	count := 0
	if err := walkGroup(t.Context(), record, nil, slidegeom.Translate(0, 0), 0, &count, &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || !out[0].style.Stroked {
		t.Fatalf("expected only the rectangle with a visible stroke, got %+v", out)
	}
}
