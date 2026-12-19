package officeart

import (
	"encoding/binary"
	"fmt"
	"image"
)

const maxPICTRegionRects = 65_536

// QuickDraw records only the changes to the active horizontal inversions at
// each scanline. Reconstruct each horizontal span and keep it until the next
// scanline change.
func (p *pictDecoder) region() ([]image.Rectangle, error) {
	record, err := p.sized(10)
	if err != nil {
		return nil, err
	}
	bounds := pictRect(record[2:])
	if len(record) == 10 {
		return []image.Rectangle{bounds}, nil
	}
	const terminator = 0x7fff
	record = record[10:]
	if bounds.Empty() {
		return nil, fmt.Errorf("%w: invalid QuickDraw region bounds", ErrUnsupportedImage)
	}
	var rects []image.Rectangle
	var active, scratch, delta []int
	previous := bounds.Min.Y - 1
	for len(record) >= 2 {
		next := int(int16(binary.BigEndian.Uint16(record)))
		record = record[2:]
		if next == terminator {
			if len(record) != 0 || len(active) != 0 {
				return nil, fmt.Errorf("%w: unterminated QuickDraw region spans", ErrUnsupportedImage)
			}
			p.regionRects += len(rects)
			return rects, nil
		}
		if next <= previous || next < bounds.Min.Y || next > bounds.Max.Y {
			return nil, fmt.Errorf("%w: invalid QuickDraw region scanline", ErrUnsupportedImage)
		}
		if p.regionRects+len(rects)+len(active)/2 > maxPICTRegionRects {
			return nil, fmt.Errorf("%w: QuickDraw region exceeds render budget", ErrUnsupportedImage)
		}
		for i := 0; i < len(active); i += 2 {
			rects = append(rects, image.Rect(active[i], previous, active[i+1], next))
		}

		delta = delta[:0]
		for len(record) >= 2 && binary.BigEndian.Uint16(record) != terminator {
			x := int(int16(binary.BigEndian.Uint16(record)))
			record = record[2:]
			if x < bounds.Min.X || x > bounds.Max.X || len(delta) > 0 && x <= delta[len(delta)-1] {
				return nil, fmt.Errorf("%w: invalid QuickDraw region inversion point", ErrUnsupportedImage)
			}
			delta = append(delta, x)
		}
		if len(record) < 2 || len(delta)%2 != 0 || len(delta) == 0 {
			return nil, fmt.Errorf("%w: malformed QuickDraw region scanline", ErrUnsupportedImage)
		}
		record = record[2:]
		active, scratch = mergeRegionInversions(scratch[:0], active, delta), active[:0]
		previous = next
	}
	return nil, fmt.Errorf("%w: missing QuickDraw region terminator", ErrUnsupportedImage)
}

func mergeRegionInversions(dst, a, b []int) []int {
	for len(a) != 0 && len(b) != 0 {
		switch {
		case a[0] < b[0]:
			dst = append(dst, a[0])
			a = a[1:]
		case a[0] > b[0]:
			dst = append(dst, b[0])
			b = b[1:]
		default:
			// The same inversion in both scans cancels.
			a, b = a[1:], b[1:]
		}
	}
	return append(append(dst, a...), b...)
}
