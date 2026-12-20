package legacyppt

import (
	"encoding/binary"
	"math"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

const ppt4FrameSize = 32

// ppt4FrameAndTextElements joins the positioned text blocks back to their
// frames and emits supported basic frames in their recorded drawing order.
func ppt4FrameAndTextElements(frames []byte, blocks []ppt4TextBlock, originX, originY float64, palette []byte, order binary.ByteOrder, picture func(uint16) officeart.Picture) []Element {
	used := make([]bool, len(blocks))
	var elements []Element
	mac := order == binary.BigEndian
	paletteColor := func(index byte) (uint32, bool) {
		if mac {
			return ppt4MacPaletteColor(palette, uint16(index))
		}
		return ppt4PaletteColor(palette, index)
	}
	if len(frames)%ppt4FrameSize == 0 && len(frames)/ppt4FrameSize <= 16384 {
		for offset := 0; offset < len(frames); offset += ppt4FrameSize {
			frame := frames[offset : offset+ppt4FrameSize]
			frameType := order.Uint16(frame)
			if mac {
				frameType >>= 13
			}
			if frameType != 1 {
				continue
			}
			hasText := order.Uint16(frame[2:])&1 != 0
			if mac {
				hasText = frame[2]&0x80 != 0
			}
			left := float64(int16(order.Uint16(frame[4:]))) / 8
			top := float64(int16(order.Uint16(frame[6:]))) / 8
			right := float64(int16(order.Uint16(frame[8:]))) / 8
			bottom := float64(int16(order.Uint16(frame[10:]))) / 8
			if mac {
				left, top = top, left
				right, bottom = bottom, right
			}
			width, height := right-left, bottom-top
			if width <= 0 || height <= 0 || width > 12000 || height > 12000 {
				continue
			}
			shapeID := int16(order.Uint16(frame[24:]))
			kind, paths, degrees, flipH, ok := ppt4FrameShape(shapeID)
			style := ShapeStyle{}
			solidFill, solidStroke := frame[12] == 1, frame[16] == 1
			fillIndex, strokeIndex := frame[14], frame[18]
			if mac {
				typ := order.Uint16(frame)
				solidFill, solidStroke = (typ>>10)&7 == 1, (typ>>6)&7 == 1 && frame[15] != 0
				fillIndex, strokeIndex = frame[13], frame[17]
			}
			if solidFill {
				if color, ok := paletteColor(fillIndex); ok {
					style.Fill, style.Filled = color, true
				}
			}
			if solidStroke {
				if color, ok := paletteColor(strokeIndex); ok {
					style.Stroke, style.Stroked, style.StrokeWidth = color, true, 1
				}
			}
			frameStart := len(elements)
			if hasText {
				for index, block := range blocks {
					if used[index] || block.Text == "" || !ppt4FrameMatchesText(block.Bounds, originX+left, originY+top, width, height) {
						continue
					}
					elements = append(elements, ppt4TextElement(block))
					used[index] = true
					break
				}
			}
			if ok && (style.Filled || style.Stroked) {
				item := Element{
					Kind: kind, Width: width, Height: height, Style: style, Paths: paths,
					Transform: slidegeom.Shape(slidegeom.Rect{X: originX + left, Y: originY + top, W: width, H: height}, degrees, flipH, false),
				}
				elements = append(elements, item)
			}
			if picture != nil && frame[2]&0x40 != 0 {
				if image := picture(order.Uint16(frame[28:])); !image.Empty() {
					elements = append(elements, Element{
						Image: image, Width: width, Height: height,
						Transform: slidegeom.Translate(originX+left, originY+top),
					})
				}
			}
			if mac && len(elements)-frameStart > 1 && elements[frameStart].TextBox != nil {
				text := elements[frameStart]
				copy(elements[frameStart:], elements[frameStart+1:])
				elements[len(elements)-1] = text
			}
		}
	}
	for index, block := range blocks {
		if !used[index] && block.Text != "" {
			elements = append(elements, ppt4TextElement(block))
		}
	}
	return elements
}

func ppt4FrameMatchesText(box ppt4TextBox, left, top, width, height float64) bool {
	const tolerance = 0.125
	return math.Abs(box.left-left) <= tolerance && math.Abs(box.top-top) <= tolerance &&
		math.Abs(box.width-width) <= tolerance && math.Abs(box.height-height) <= tolerance
}

func ppt4PaletteColor(palette []byte, index byte) (uint32, bool) {
	offset := int(index) * 4
	if index >= 8 || offset+4 > len(palette) {
		return 0, false
	}
	return binary.LittleEndian.Uint32(palette[offset:]) & 0xffffff, true
}

func ppt4FrameShape(raw int16) (uint16, []slidegeom.Path, float64, bool, bool) {
	if raw < 0 {
		switch raw {
		case -1:
			return Ellipse, nil, 0, false, true
		case -2:
			return RoundRectangle, nil, 0, false, true
		case -3:
			return Rectangle, nil, 0, false, true
		default:
			return 0, nil, 0, false, false
		}
	}
	shapeID := uint16(raw) & 0x0fff
	transform := (uint16(raw) >> 12) & 7
	degrees := 0.0
	if transform&1 != 0 {
		degrees -= 90
	}
	if transform&2 != 0 {
		degrees += 180
	}
	flipH := transform&4 != 0
	switch shapeID {
	case 0:
		return Diamond, nil, degrees, flipH, true
	case 1:
		return Triangle, nil, degrees, flipH, true
	case 2:
		return RightTriangle, nil, degrees, flipH, true
	case 3:
		return 0, polygonPath(.25, 0, 1, 0, .75, 1, 0, 1), degrees, flipH, true
	case 4:
		return 0, polygonPath(.25, 0, .75, 0, 1, 1, 0, 1), degrees, flipH, true
	case 5:
		return 0, polygonPath(.3, 0, .7, 0, 1, .3, 1, .7, .7, 1, .3, 1, 0, .7, 0, .3), degrees, flipH, true
	default:
		return 0, nil, degrees, flipH, false
	}
}

func polygonPath(coordinates ...float64) []slidegeom.Path {
	if len(coordinates) < 6 || len(coordinates)%2 != 0 {
		return nil
	}
	segments := make([]slidegeom.Segment, 0, len(coordinates)/2+1)
	for index := 0; index < len(coordinates); index += 2 {
		op := slidegeom.LineTo
		if index == 0 {
			op = slidegeom.MoveTo
		}
		segments = append(segments, slidegeom.Segment{Op: op, Points: [3]slidegeom.Point{{X: coordinates[index], Y: coordinates[index+1]}}})
	}
	segments = append(segments, slidegeom.Segment{Op: slidegeom.ClosePath})
	return []slidegeom.Path{{Segments: segments}}
}
