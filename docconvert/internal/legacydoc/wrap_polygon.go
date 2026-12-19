package legacydoc

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

const maxWrapPolygonPoints = 512

// wordWrapPolygon finds the IMsoArray after any earlier OfficeArt complex
// properties. Office producers can omit the six-byte array header from the
// property's declared length.
func wordWrapPolygon(prefix, data []byte, declared uint32) ([]slidegeom.Point, bool) {
	le := binary.LittleEndian
	for len(prefix) >= 6 {
		op, value := le.Uint16(prefix), le.Uint32(prefix[2:])
		prefix = prefix[6:]
		if op&0x8000 == 0 {
			continue
		}
		length := uint64(value)
		switch op & 0x3fff {
		case 0x0145, 0x0146, 0x0151, 0x0152, 0x0155, 0x0156, 0x0157, 0x0159, 0x0197, 0x01cf:
			if len(data) >= 6 {
				width := le.Uint16(data[4:])
				if width == 0xfff0 {
					width = 4
				}
				if length == uint64(le.Uint16(data))*uint64(width) && length != 0 {
					length += 6
				}
			}
		}
		if length > uint64(len(data)) {
			return nil, true
		}
		data = data[int(length):]
	}
	if len(data) < 6 {
		return nil, true
	}
	count, allocated, width := int(le.Uint16(data)), int(le.Uint16(data[2:])), int(le.Uint16(data[4:]))
	if width == 0xfff0 {
		width = 4
	}
	if (width != 4 && width != 8) || count < 3 || count > maxWrapPolygonPoints || allocated < count {
		return nil, true
	}
	size := count * width
	if (declared != uint32(size) && declared != uint32(size+6)) || len(data)-6 < size {
		return nil, true
	}
	points := make([]slidegeom.Point, count)
	for i := range points {
		p := data[6+i*width:]
		if width == 4 {
			points[i] = slidegeom.Point{X: float64(int16(le.Uint16(p))), Y: float64(int16(le.Uint16(p[2:])))}
		} else {
			points[i] = slidegeom.Point{X: float64(int32(le.Uint32(p))), Y: float64(int32(le.Uint32(p[4:])))}
		}
	}
	return points, false
}

func (shape wordDrawingShape) normalizedWrapPolygon() ([]slidegeom.Point, error) {
	if shape.invalidWrapPolygon {
		return nil, fmt.Errorf("%w: invalid Word wrap polygon", ErrUnsupportedLayout)
	}
	if len(shape.wrapPolygon) == 0 {
		return nil, nil
	}
	left, top := float64(shape.wrapGeometry[0]), float64(shape.wrapGeometry[1])
	w, h := float64(shape.wrapGeometry[2])-left, float64(shape.wrapGeometry[3])-top
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("%w: invalid Word wrap geometry", ErrUnsupportedLayout)
	}
	points := make([]slidegeom.Point, len(shape.wrapPolygon))
	for i, point := range shape.wrapPolygon {
		x, y := (point.X-left)/w, (point.Y-top)/h
		if max(math.Abs(x), math.Abs(y)) > 16 {
			return nil, fmt.Errorf("%w: Word wrap polygon outside supported bounds", ErrUnsupportedLayout)
		}
		points[i] = slidegeom.Point{X: x, Y: y}
	}
	return points, nil
}
