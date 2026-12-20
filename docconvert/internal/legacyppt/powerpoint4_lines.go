package legacyppt

import (
	"encoding/binary"
	"math"
	"math/bits"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func ppt4Stroke(frame []byte, order binary.ByteOrder, version uint32, palette []byte) (ShapeStyle, bool) {
	var style ShapeStyle
	mac := order == binary.BigEndian
	dash := byte(order.Uint16(frame)>>6) & 7
	if version == 3 {
		dash = frame[1] & 3
		if mac {
			dash = frame[1] >> 4 & 3
		}
	}
	if dash == 0 || dash == 2 || dash == 7 || (version == 3 && dash != 1) {
		return style, false
	}
	penWidths := [...]float64{0, 1, 2, 3, 6, 12, 16, 3, 4, 4, 6}
	pen := int(frame[15])
	if pen == 0 || pen >= len(penWidths) {
		return style, false
	}
	color, ok := ppt4PaletteColor(palette, uint16(frame[17]))
	if !ok {
		return style, false
	}
	strokeWidth := penWidths[pen]

	style = ShapeStyle{Stroke: color, Stroked: true, StrokeWidth: strokeWidth}
	// These older dash lengths were stored as fixed presets in points.
	switch dash {
	case 3:
		style.StrokeDashes = []float64{1 / strokeWidth, 1 / strokeWidth}
	case 4:
		style.StrokeDashes = []float64{2 / strokeWidth, 2 / strokeWidth}
	case 5:
		style.StrokeDashes = []float64{4 / strokeWidth, 4 / strokeWidth}
	case 6:
		style.StrokeDashes = []float64{2 / strokeWidth, 2 / strokeWidth, 1 / strokeWidth, 2 / strokeWidth}
	}
	return style, true
}

func ppt4Line(frame []byte, order binary.ByteOrder, version uint32, palette []byte, x0, y0, x1, y1 float64) (Element, bool) {
	stroke, ok := ppt4Stroke(frame, order, version, palette)
	if !ok {
		return Element{}, false
	}
	width, height := math.Abs(x1-x0), math.Abs(y1-y0)
	if width == 0 && height == 0 || max(width, height) > 12000 {
		return Element{}, false
	}
	style := &LineStyle{
		Bands: compoundBands[0], Dashes: stroke.StrokeDashes, Horizontal: height == 0, Vertical: width == 0,
		ReverseX: x1 < x0, ReverseY: y1 < y0,
	}
	switch frame[15] {
	case 7:
		style.Bands = compoundBands[1]
	case 8:
		style.Bands = compoundBands[3]
	case 9:
		style.Bands = compoundBands[2]
	case 10:
		style.Bands = []StrokeBand{{-5.0 / 12, 1.0 / 6}, {0, 1.0 / 3}, {5.0 / 12, 1.0 / 6}}
	}
	flags := frame[2]
	if order != binary.BigEndian {
		flags = bits.Reverse8(flags)
	}
	base := max(2, stroke.StrokeWidth)
	arrow := Arrowhead{Kind: TriangleArrowhead, Width: 5 / base, Length: 7.5 / base}
	if flags&0x10 != 0 {
		style.Start = arrow
	}
	if flags&0x08 != 0 {
		style.End = arrow
	}
	return Element{
		Kind: Line, Width: max(.125, width), Height: max(.125, height), Line: style,
		Style:     stroke,
		Transform: slidegeom.Translate(min(x0, x1), min(y0, y1)),
	}, true
}
