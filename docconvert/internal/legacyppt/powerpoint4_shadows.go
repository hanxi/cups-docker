package legacyppt

import (
	"encoding/binary"
	"math/bits"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func ppt4ShapeShadows(frame, format []byte, order binary.ByteOrder, version uint32, palette []byte, style ShapeStyle) []ShapeShadow {
	mac := order == binary.BigEndian
	flags := byte(order.Uint16(frame) >> 10)
	if version == 3 {
		flags = frame[1]
		if !mac {
			flags = bits.Reverse8(flags)
		}
	} else if mac {
		flags = frame[1] >> 4
	}
	switch flags & 3 {
	case 1:
		color, _ := ppt4PaletteColor(palette, uint16(frame[19]))
		offset := slidegeom.Point{X: 6, Y: 6}
		if len(format) >= 20 {
			x := float64(int16(order.Uint16(format[16:]))) / 8
			y := float64(int16(order.Uint16(format[18:]))) / 8
			if mac {
				x, y = y, x
			}
			if x != 0 || y != 0 {
				offset = slidegeom.Point{X: x, Y: y}
			}
		}
		return []ShapeShadow{{Offset: offset, Color: color}}
	case 2, 3:
		// PowerPoint 2001 migrates the early emboss preset to two opposing
		// one-point edges. It darkens the outline (or fill) to 60% for the
		// upper-left edge and adds 102 to each channel of the result for
		// the lower-right highlight.
		base := style.Fill
		if style.Stroked {
			base = style.Stroke
		} else if !style.Filled {
			// The migrated unfilled frames use the scheme accent as
			// their otherwise invisible fill.
			base, _ = ppt4PaletteColor(palette, 4)
		}
		var dark, light uint32
		for shift := range 3 {
			channel := uint32(uint8(base>>(8*shift))) * 3 / 5
			dark |= channel << (8 * shift)
			light |= (channel + 102) << (8 * shift)
		}
		return []ShapeShadow{
			{Offset: slidegeom.Point{X: -1, Y: -1}, Color: dark, EdgesOnly: true},
			{Offset: slidegeom.Point{X: 1, Y: 1}, Color: light, EdgesOnly: true},
		}
	default:
		return nil
	}
}
