package legacyppt

import (
	"encoding/binary"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

// ppt4PolygonStream advances in frame order, including invisible frames and
// unsupported records. A truncated record makes later indices unknowable.
type ppt4PolygonStream struct {
	data     []byte
	vertices int
}

func (s *ppt4PolygonStream) next(order binary.ByteOrder) []slidegeom.Path {
	const headerSize, vertexSize = 12, 4
	if len(s.data) < headerSize {
		return nil
	}
	count := int(order.Uint16(s.data))
	size := headerSize + count*vertexSize
	if size > len(s.data) || s.vertices+count > 65536 {
		s.data = nil
		return nil
	}
	record := s.data[:size]
	s.data = s.data[size:]
	s.vertices += count
	kind := order.Uint16(record[2:])
	if count < 2 || count > 4096 || kind > 1 || kind == 1 && count < 3 {
		return nil
	}

	point := func(data []byte) slidegeom.Point {
		a, b := float64(int16(order.Uint16(data))), float64(int16(order.Uint16(data[2:])))
		if order == binary.BigEndian {
			a, b = b, a
		}
		return slidegeom.Point{X: a, Y: b}
	}
	first, last := point(record[4:]), point(record[8:])
	raw := record[headerSize:]
	lo, hi := point(raw), point(raw)
	for offset := vertexSize; offset < len(raw); offset += vertexSize {
		p := point(raw[offset:])
		lo.X, lo.Y = min(lo.X, p.X), min(lo.Y, p.Y)
		hi.X, hi.Y = max(hi.X, p.X), max(hi.Y, p.Y)
	}
	if first.X > lo.X || first.Y > lo.Y || last.X < hi.X || last.Y < hi.Y {
		first, last = lo, hi
	}
	dx, dy := max(1, last.X-first.X), max(1, last.Y-first.Y)
	segments := make([]slidegeom.Segment, 0, count+1)
	for offset := 0; offset < len(raw); offset += vertexSize {
		p := point(raw[offset:])
		op := slidegeom.LineTo
		if offset == 0 {
			op = slidegeom.MoveTo
		}
		segments = append(segments, slidegeom.Segment{Op: op, Points: [3]slidegeom.Point{
			{X: (p.X - first.X) / dx, Y: (p.Y - first.Y) / dy},
		}})
	}
	if kind == 1 {
		segments = append(segments, slidegeom.Segment{Op: slidegeom.ClosePath})
	}
	return []slidegeom.Path{{Segments: segments, NoFill: kind == 0}}
}
