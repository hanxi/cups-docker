package legacydoc

import (
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func TestWordFloatingPicturesUseStoryAnchorAndDelayedBLIP(t *testing.T) {
	le := binary.LittleEndian
	record := func(kind, header uint16, data []byte) []byte {
		b := make([]byte, 8, 8+len(data))
		le.PutUint16(b, header)
		le.PutUint16(b[2:], kind)
		le.PutUint32(b[4:], uint32(len(data)))
		return append(b, data...)
	}

	const png = "\x89PNG\r\n\x1a\n"
	const imageOffset = 1024
	body := append(make([]byte, 17), png...)
	stream := append(make([]byte, imageOffset), record(0xf01e, 0x6e00, body)...)
	entry := make([]byte, 36)
	le.PutUint32(entry[28:], imageOffset)
	store := record(0xf001, 0x1f, record(0xf007, 0x62, entry))
	drawing := record(0xf000, 0xf, store)
	fsp := make([]byte, 8)
	le.PutUint32(fsp, 1025)
	le.PutUint32(fsp[4:], 0xa00|wordFlipH)
	props := make([]byte, 18)
	le.PutUint16(props, 0x4104)
	le.PutUint32(props[2:], 1)
	le.PutUint16(props[6:], 0x0101)
	le.PutUint32(props[8:], 32768)
	le.PutUint16(props[12:], 0x0004)
	le.PutUint32(props[14:], 15*65536)
	shape := record(0xf004, 0xf, append(record(0xf00a, 0x4b2, fsp), record(0xf00b, 0x33, props)...))
	drawing = append(drawing, 0)
	drawing = append(drawing, record(0xf002, 0xf, record(0xf003, 0xf, shape))...)

	anchor := make([]byte, 4+4+26)
	le.PutUint32(anchor, 1)
	le.PutUint32(anchor[4:], 4)
	le.PutUint32(anchor[8:], 1025)
	le.PutUint32(anchor[12:], 400)
	le.PutUint32(anchor[16:], 200)
	le.PutUint32(anchor[20:], 1400)
	le.PutUint32(anchor[24:], 1000)
	le.PutUint16(anchor[28:], 1<<5|FloatPage<<1|FloatText<<3)
	le.PutUint32(stream[0x1de:], uint32(len(anchor)))
	le.PutUint32(stream[0x22a:], uint32(len(anchor)))
	le.PutUint32(stream[0x22e:], uint32(len(drawing)))

	doc := document{stream: stream, ccpText: 4, text: []rune{'A', 8, 'B', '\r'}}
	if err := doc.readFloatingPictures(t.Context(), append(anchor, drawing...)); err != nil {
		t.Fatal(err)
	}
	blocks, err := doc.paragraphs(t.Context(), 0, len(doc.text), false, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 1 || blocks[0].Text != "AB" || len(blocks[0].Floating) != 1 {
		t.Fatalf("unexpected print paragraphs: %#v", blocks)
	}
	p := blocks[0].Floating[0]
	if p.X != 20 || p.Y != 10 || p.Width != 50 || p.Height != 40 ||
		p.HorizontalOrigin != FloatPage || p.VerticalOrigin != FloatText ||
		!p.WrapTopBottom || p.Behind || string(p.Image.Raster) != png ||
		p.Style.Crop.Bottom != .5 || p.Style.Rotation != 15 || !p.Style.FlipH || p.Style.FlipV {
		t.Fatalf("unexpected anchored picture: %#v", p)
	}
	le.PutUint16(anchor[28:], 2<<5|WrapRightSide<<9)
	if err := doc.readFloatingPictures(t.Context(), append(anchor, drawing...)); err != nil {
		t.Fatal(err)
	}
	if square := doc.floating[1]; !square.WrapAround || square.WrapSide != WrapRightSide ||
		square.WrapDistances.Left != 9 || square.WrapDistances.Right != 9 {
		t.Fatalf("unexpected square wrap: %#v", square)
	}
	le.PutUint16(anchor[28:], 6<<5) // reserved wrap mode
	if err := doc.readFloatingPictures(t.Context(), append(anchor, drawing...)); !errors.Is(err, ErrUnsupportedLayout) {
		t.Fatalf("expected explicit unsupported-layout error, got %v", err)
	}
}

func TestWordFloatingDrawingOriginsUseSeparateEnumerations(t *testing.T) {
	le := binary.LittleEndian
	anchor := make([]byte, 26)
	le.PutUint32(anchor[12:], 1000)
	le.PutUint32(anchor[16:], 1000)
	for _, origin := range []uint8{FloatMargin, FloatPage, FloatText} {
		le.PutUint16(anchor[20:], uint16(origin)<<1|uint16(origin)<<3|1<<5)
		shape := wordDrawingShape{kind: officeart.PictureFrame, flags: 0x0a00, hasHRel: true, hasVRel: true}
		shape.hRel, shape.vRel = uint32(origin)+1, uint32(origin)+1
		picture, err := shape.placement(anchor)
		if err != nil || picture.HorizontalOrigin != origin || picture.VerticalOrigin != origin {
			t.Fatalf("origin %d: got horizontal %d, vertical %d, error %v", origin, picture.HorizontalOrigin, picture.VerticalOrigin, err)
		}
		// Some Word files repeat the Spa's zero-based origins in OfficeArt.
		shape.hRel, shape.vRel = uint32(origin), uint32(origin)
		picture, err = shape.placement(anchor)
		if err != nil || picture.HorizontalOrigin != origin || picture.VerticalOrigin != origin {
			t.Fatalf("repeated Spa origin %d: got horizontal %d, vertical %d, error %v", origin, picture.HorizontalOrigin, picture.VerticalOrigin, err)
		}
		shape.hRel = 4 // Character anchoring has no equivalent Spa origin.
		if _, err := shape.placement(anchor); !errors.Is(err, ErrUnsupportedLayout) {
			t.Fatalf("expected an explicit error for character anchoring, got %v", err)
		}
	}
}

func TestWordWrapPolygonPropertiesUseGeometrySpace(t *testing.T) {
	le := binary.LittleEndian
	vertices := le.AppendUint16(nil, 4)
	vertices = le.AppendUint16(vertices, 4)
	vertices = le.AppendUint16(vertices, 0xfff0)
	for _, v := range []int16{-10, 10, 30, 10, 30, 30, -10, 30} {
		vertices = le.AppendUint16(vertices, uint16(v))
	}
	fopt := make([]byte, 8)
	property := func(op uint16, value uint32) {
		fopt = le.AppendUint16(fopt, op)
		fopt = le.AppendUint32(fopt, value)
	}
	property(0x0140, ^uint32(9))
	property(0x0141, 10)
	property(0x0142, 30)
	property(0x0143, 30)
	property(0xc105, 2) // The embedded picture name precedes the complex polygon.
	property(0xc383, uint32(len(vertices)-6))
	fopt = append(fopt, 0, 0)
	fopt = append(fopt, vertices...)
	le.PutUint16(fopt, 0x63)
	le.PutUint16(fopt[2:], 0xf00b)
	le.PutUint32(fopt[4:], uint32(len(fopt)-8))

	_, shape, err := readWordDrawingShape(fopt)
	if err != nil {
		t.Fatal(err)
	}
	points, err := shape.normalizedWrapPolygon()
	if err != nil {
		t.Fatal(err)
	}
	want := []slidegeom.Point{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	if !slices.Equal(points, want) {
		t.Fatalf("polygon = %v, want %v", points, want)
	}
	if _, invalid := wordWrapPolygon(nil, vertices[:len(vertices)-1], uint32(len(vertices))); !invalid {
		t.Fatal("accepted a truncated contour")
	}
}
