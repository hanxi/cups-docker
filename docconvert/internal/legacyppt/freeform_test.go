package legacyppt

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func TestFreeformOfficeArtArrayLengthsAndSegments(t *testing.T) {
	asWords := func(words ...uint16) []byte {
		data := make([]byte, 2*len(words))
		for i, word := range words {
			binary.LittleEndian.PutUint16(data[2*i:], word)
		}
		return data
	}
	// The vertex property excludes its array header and stores signed 16-bit
	// points. The segment property includes the header in its size.
	vertices := asWords(7, 7, 0xfff0, 0, 0, 25, 20, 50, 0, 100, 20, 100, 60, 75, 100, 25, 100)
	segments := asWords(9, 9, 2, 0x4000, 0xac00, 1, 0x2001, 0x6001, 0x8000, 0xab00, 0x4000, 0x8000)
	var properties []byte
	for _, entry := range []struct {
		id    uint16
		value uint32
	}{
		{0x0142, 100}, {0x0143, 100}, {geometryPath, 4},
		{geometryVertices | 0x8000, uint32(len(vertices) - 6)},
		{geometrySegments | 0x8000, uint32(len(segments))},
	} {
		properties = append(properties, asWords(entry.id, uint16(entry.value), uint16(entry.value>>16))...)
	}
	properties = append(properties, vertices...)
	properties = append(properties, segments...)
	var s shape
	if err := s.readProperties(record{instance: 5, body: properties}); err != nil {
		t.Fatal(err)
	}
	// Omitting the second line leaves its vertex unconsumed.
	if _, err := s.freeformPaths(); err == nil || !strings.Contains(err.Error(), "unused vertices") {
		t.Fatalf("expected an unused vertex error, got %v", err)
	}
	s.path.Segments = asWords(10, 10, 2, 0x4000, 0xac00, 1, 0x2001, 0x6001, 0x8000, 0xab00, 0x4000, 1, 0x8000)
	paths, err := s.freeformPaths()
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || paths[0].NoStroke || !paths[1].NoStroke {
		t.Fatalf("wrong subpath flags: %+v", paths)
	}
	curve := paths[0].Segments[2]
	if curve.Op != slidegeom.CubicTo || curve.Points[0] != (slidegeom.Point{X: .5}) || curve.Points[2] != (slidegeom.Point{X: 1, Y: .6}) {
		t.Fatalf("wrong cubic: %+v", curve)
	}
}
