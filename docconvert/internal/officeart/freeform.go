package officeart

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

const maxPathSegments = 16384

var ErrUnsupportedPath = errors.New("unsupported OfficeArt path")

// Freeform describes the OfficeArt geometry and its vertex and segment arrays.
type Freeform struct {
	Left, Top, Right, Bottom int32
	Mode                     uint32
	Vertices, Segments       []byte
}

func ComplexProperty(kind uint16, declared uint32, payload []byte) (data, remaining []byte, err error) {
	n := uint64(declared)
	if isOfficeArtArray(kind) && n > 0 {
		_, count, width, err := ArrayHeader(payload)
		if err != nil {
			return nil, nil, err
		}
		// The property values of some OfficeArt writers exclude the IMsoArray header.
		if n == uint64(count*width) {
			n += 6
		}
	}
	if n > uint64(len(payload)) {
		return nil, nil, fmt.Errorf("truncated OfficeArt complex property 0x%04x", kind)
	}
	return payload[:int(n)], payload[int(n):], nil
}

func isOfficeArtArray(id uint16) bool {
	switch id {
	case 0x0145, 0x0146, 0x0151, 0x0152, 0x0155, 0x0156, 0x0157, 0x0159, 0x0197, 0x01cf, 0x0383, 0x03a0:
		return true
	}
	return false
}

func ArrayHeader(data []byte) ([]byte, int, int, error) {
	if len(data) < 6 {
		return nil, 0, 0, fmt.Errorf("truncated OfficeArt array header")
	}
	count := int(binary.LittleEndian.Uint16(data))
	width := int(int16(binary.LittleEndian.Uint16(data[4:])))
	if width < 0 {
		width = -width / 4
	}
	return data[6:], count, width, nil
}

func (f Freeform) Paths() ([]slidegeom.Path, error) {
	vertices, count, width, err := ArrayHeader(f.Vertices)
	if err != nil {
		return nil, err
	}
	if (width != 4 && width != 8) || count > maxPathSegments || count == 0 || count*width > len(vertices) {
		return nil, fmt.Errorf("invalid OfficeArt vertex array")
	}
	w, h := float64(f.Right)-float64(f.Left), float64(f.Bottom)-float64(f.Top)
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("invalid OfficeArt geometry bounds")
	}
	points := make([]slidegeom.Point, count)
	for i := range points {
		p := vertices[i*width:]
		var x, y int32
		if width == 4 {
			x, y = int32(int16(binary.LittleEndian.Uint16(p))), int32(int16(binary.LittleEndian.Uint16(p[2:])))
		} else {
			x, y = int32(binary.LittleEndian.Uint32(p)), int32(binary.LittleEndian.Uint32(p[4:]))
			if uint32(x)-0x80000000 < 128 || uint32(y)-0x80000000 < 128 {
				return nil, fmt.Errorf("%w: formula-based OfficeArt vertices", ErrUnsupportedPath)
			}
		}
		points[i] = slidegeom.Point{X: (float64(x) - float64(f.Left)) / w, Y: (float64(y) - float64(f.Top)) / h}
	}
	if len(f.Segments) == 0 {
		return f.implicitPath(points)
	}
	return decodePathSegments(f.Segments, points)
}

func (f Freeform) implicitPath(points []slidegeom.Point) ([]slidegeom.Path, error) {
	path := slidegeom.Path{Segments: []slidegeom.Segment{{Op: slidegeom.MoveTo, Points: [3]slidegeom.Point{points[0]}}}}
	points = points[1:]
	op, stride := slidegeom.LineTo, 1
	switch f.Mode {
	case 0, 1:
	case 2, 3:
		op, stride = slidegeom.CubicTo, 3
	default:
		return nil, fmt.Errorf("%w: OfficeArt path mode %d without segments", ErrUnsupportedPath, f.Mode)
	}
	if len(points) == 0 || len(points)%stride != 0 {
		return nil, fmt.Errorf("wrong number of points in OfficeArt path")
	}
	for i := 0; i < len(points); i += stride {
		path.Segments = append(path.Segments, pathSegment(op, points[i:i+stride]))
	}
	if f.Mode == 1 || f.Mode == 3 {
		path.Segments = append(path.Segments, slidegeom.Segment{Op: slidegeom.ClosePath})
	}
	return []slidegeom.Path{path}, nil
}

func pathSegment(op slidegeom.PathOp, points []slidegeom.Point) slidegeom.Segment {
	s := slidegeom.Segment{Op: op}
	copy(s.Points[:], points)
	return s
}

func decodePathSegments(data []byte, points []slidegeom.Point) ([]slidegeom.Path, error) {
	segments, count, width, err := ArrayHeader(data)
	if err != nil {
		return nil, err
	}
	if width != 2 || count > maxPathSegments || count*width > len(segments) {
		return nil, fmt.Errorf("invalid OfficeArt segment array")
	}
	var paths []slidegeom.Path
	var path slidegeom.Path
	for i := 0; i < count; i++ {
		word := binary.LittleEndian.Uint16(segments[i*2:])
		repeat := int(word & 0x1fff)
		op, stride := slidegeom.MoveTo, 1
		switch word >> 13 {
		case 0: // lineTo
			op = slidegeom.LineTo
		case 1: // curveTo
			op, stride = slidegeom.CubicTo, 3
		case 2: // moveTo
			repeat = 1
		case 3: // close
			if len(path.Segments) == 0 {
				return nil, fmt.Errorf("OfficeArt close before move")
			}
			path.Segments = append(path.Segments, slidegeom.Segment{Op: slidegeom.ClosePath})
			continue
		case 4: // end
			if len(path.Segments) != 0 {
				paths = append(paths, path)
			}
			path = slidegeom.Path{}
			continue
		case 5: // escape
			escape, consumed := word>>8&31, int(word&255)
			switch {
			case escape == 10 && consumed == 0: // no fill
				path.NoFill = true
			case escape == 11 && consumed == 0: // no line
				path.NoStroke = true
			case escape >= 12 && escape <= 20 && consumed == 0:
				// Editing hints. The following line or curve supplies the vertices.
			default:
				return nil, fmt.Errorf("%w: OfficeArt path escape %d", ErrUnsupportedPath, escape)
			}
			continue
		default:
			return nil, fmt.Errorf("%w: OfficeArt path segment 0x%04x", ErrUnsupportedPath, word)
		}
		if repeat*stride > len(points) || repeat == 0 || (op != slidegeom.MoveTo && len(path.Segments) == 0) {
			return nil, fmt.Errorf("OfficeArt segment consumes invalid vertices")
		}
		for range repeat {
			path.Segments = append(path.Segments, pathSegment(op, points[:stride]))
			points = points[stride:]
		}
	}
	if len(points) != 0 || len(path.Segments) != 0 || len(paths) == 0 {
		return nil, fmt.Errorf("unterminated OfficeArt path or unused vertices")
	}
	return paths, nil
}
