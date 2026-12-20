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
func ppt4FrameAndTextElements(frames, formats, polygonData []byte, blocks []ppt4TextBlock, originX, originY float64, palette []byte, order binary.ByteOrder, version uint32, picture func(uint16) officeart.Picture, masterPlaceholders *[2]uint16) []Element {
	used := make([]bool, len(blocks))
	var elements []Element
	mac := order == binary.BigEndian
	polygons := ppt4PolygonStream{data: polygonData}
	formatSize, formatFlag, pictureFlag := 26, byte(4), byte(2)
	if version == 3 {
		formatSize = 20
	}
	if mac {
		formatFlag, pictureFlag = 0x20, 0x40
	}
	if len(frames)%ppt4FrameSize == 0 && len(frames)/ppt4FrameSize <= 16384 {
		paint := ppt4GroupPaintOrder(frames, order, version)
		var starts []int
		if paint != nil {
			starts = make([]int, len(paint)+1)
		}
		for offset := 0; offset < len(frames); offset += ppt4FrameSize {
			frameIndex := offset / ppt4FrameSize
			if starts != nil {
				starts[frameIndex] = len(elements)
			}
			frame := frames[offset : offset+ppt4FrameSize]
			frameType, fillMode := ppt4FramePaintKind(frame, order, version)
			var format []byte
			// Format records run in frame order, including frames we cannot draw.
			if frame[2]&formatFlag != 0 && len(formats) >= formatSize {
				format = formats[:formatSize]
				formats = formats[formatSize:]
			}
			var polygon []slidegeom.Path
			if frameType == 2 {
				polygon = polygons.next(order)
			}
			if masterPlaceholders != nil && (uint16(frameIndex) == masterPlaceholders[0] || uint16(frameIndex) == masterPlaceholders[1]) {
				continue
			}
			if frameType > 3 {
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
			if frameType == 0 {
				if item, ok := ppt4Line(frame, order, version, palette, originX+left, originY+top, originX+right, originY+bottom); ok {
					item.Shadows = ppt4ShapeShadows(frame, format, order, version, palette, item.Style)
					elements = append(elements, item)
				}
				continue
			}
			width, height := right-left, bottom-top
			if width <= 0 || height <= 0 || width > 12000 || height > 12000 {
				continue
			}
			shapeID := int16(order.Uint16(frame[24:]))
			kind, paths, degrees, flipH, ok := ppt4FrameShape(shapeID)
			style := ShapeStyle{}
			solidStroke := frame[16] == 1
			fillIndex, strokeIndex := frame[13], frame[18]
			if mac {
				typ := order.Uint16(frame)
				solidStroke = (typ>>6)&7 == 1 && frame[15] != 0
				strokeIndex = frame[17]
			} else if fillMode == 0 && order.Uint16(frame) == 1 && frame[12] == 1 {
				// Keep the paint exposed by the Windows PP40 frame records
				// whose type word and paint slot both carry the value 1.
				fillMode, fillIndex = 1, frame[14]
			}
			if fillMode == 1 || fillMode == 2 {
				if fillMode == 2 {
					fillIndex = 0
				}
				if color, ok := ppt4PaletteColor(palette, uint16(fillIndex)); ok {
					style.Fill, style.Filled = color, true
				}
			}
			if solidStroke {
				if color, ok := ppt4PaletteColor(palette, uint16(strokeIndex)); ok {
					style.Stroke, style.Stroked, style.StrokeWidth = color, true, 1
				}
			}
			if frameType == 2 || frameType == 3 {
				paths = polygon
				if frameType == 3 {
					paths = ppt4Arc(frame, order, fillMode >= 1 && fillMode <= 4)
				}
				kind, degrees, flipH, ok = 0, 0, false, len(paths) != 0
				stroke, visible := ppt4Stroke(frame, order, version, palette)
				style.Stroke, style.Stroked, style.StrokeWidth, style.StrokeDashes = stroke.Stroke, visible, stroke.StrokeWidth, stroke.StrokeDashes
			}
			frameStart := len(elements)
			if hasText {
				for index, block := range blocks {
					if used[index] || block.Text == "" ||
						!ppt4FrameMatchesText(block.Bounds, originX+left, originY+top, width, height, masterPlaceholders != nil) {
						continue
					}
					elements = append(elements, ppt4TextElement(block))
					used[index] = true
					break
				}
			}
			var gradient *LinearGradient
			var rectangular *RectangularGradient
			var tile *TileFill
			fillable := frameType < 2 || len(paths) != 0 && !paths[0].NoFill
			if !fillable {
				style.Filled = false
			} else if fillMode == 3 {
				tile = ppt4Pattern(frame, palette)
			} else if fillMode == 4 {
				if color, valid := ppt4PaletteColor(palette, uint16(fillIndex)); valid {
					var tone *int16
					if format != nil {
						value := int16(order.Uint16(format[10:]))
						tone = &value
					}
					gradient, rectangular = ppt4FrameGradient(frame[12], color, tone)
					if gradient == nil && rectangular == nil {
						style.Fill, style.Filled = color, true
					}
				}
			}
			shadows := ppt4ShapeShadows(frame, format, order, version, palette, style)
			hasEmboss := len(shadows) != 0 && shadows[0].EdgesOnly
			if ok && (style.Filled || style.Stroked || tile != nil || gradient != nil || rectangular != nil || hasEmboss) {
				item := Element{
					Kind: kind, Width: width, Height: height, Style: style, Paths: paths,
					Gradient: gradient, Rectangular: rectangular, Tile: tile,
					Shadows:   shadows,
					Transform: slidegeom.Shape(slidegeom.Rect{X: originX + left, Y: originY + top, W: width, H: height}, degrees, flipH, false),
				}
				elements = append(elements, item)
			}
			if frameType == 1 && picture != nil && frame[2]&pictureFlag != 0 {
				if image := picture(order.Uint16(frame[28:])); !image.Empty() {
					elements = append(elements, Element{
						Image: image, Width: width, Height: height,
						Transform: slidegeom.Translate(originX+left, originY+top),
					})
				}
			}
			if len(elements)-frameStart > 1 && elements[frameStart].TextBox != nil {
				text := elements[frameStart]
				copy(elements[frameStart:], elements[frameStart+1:])
				elements[len(elements)-1] = text
			}
		}
		if starts != nil {
			starts[len(paint)] = len(elements)
			reordered := make([]Element, 0, len(elements))
			for _, frame := range paint {
				reordered = append(reordered, elements[starts[frame]:starts[frame+1]]...)
			}
			elements = reordered
		}
	}
	if masterPlaceholders != nil {
		// Unowned master text can include title and body prompts.
		return elements
	}
	for index, block := range blocks {
		if !used[index] && block.Text != "" {
			elements = append(elements, ppt4TextElement(block))
		}
	}
	return elements
}

func ppt4FramePaintKind(frame []byte, order binary.ByteOrder, version uint32) (uint16, byte) {
	mac := order == binary.BigEndian
	if version == 3 {
		if mac {
			return uint16(frame[0]>>4) & 7, frame[0] & 7
		}
		return uint16(frame[0] & 7), (frame[0] >> 4) & 7
	}
	typ := order.Uint16(frame)
	if mac {
		return typ >> 13, byte(typ>>10) & 7
	}
	return typ & 7, byte(typ>>3) & 7
}

func ppt4FrameGradient(pattern byte, color uint32, tone *int16) (*LinearGradient, *RectangularGradient) {
	kind, variant := pattern>>4, pattern&15
	if variant > 3 {
		return nil, nil
	}
	shade := uint32(0)
	if tone != nil {
		delta := max(-10, min(10, int(*tone)))
		for shift := range 3 {
			c := int(uint8(color >> (8 * shift)))
			if delta >= 0 {
				c += (255 - c) * delta / 10
			} else {
				c += c * delta / 10
			}
			shade |= uint32(c) << (8 * shift)
		}
	}
	a, b := color, shade
	if variant&1 != 0 && kind != 5 {
		a, b = b, a
	}
	stops := []GradientStop{{Position: 0, Color: a}, {Position: 1, Color: b}}
	switch kind {
	case 1, 2, 3, 4:
		if variant >= 2 {
			stops[1].Position = .5
			stops = append(stops, GradientStop{Position: 1, Color: a})
		}
		angles := [...]float64{0, 90, 45, 315}
		return &LinearGradient{Angle: angles[kind-1], Stops: stops}, nil
	case 5:
		return nil, &RectangularGradient{FocusX: float64(variant & 1), FocusY: float64(variant >> 1), Stops: stops}
	case 7:
		return nil, &RectangularGradient{FocusX: .5, FocusY: .5, Stops: stops}
	default:
		return nil, nil
	}
}

func ppt4FrameMatchesText(box ppt4TextBox, left, top, width, height float64, allowInset bool) bool {
	const tolerance = 0.125
	if allowInset && box.width <= width+tolerance && box.height <= height+tolerance {
		// Master text rectangles store the usable area inside the frame.
		return math.Abs(box.left+box.width/2-left-width/2) <= tolerance &&
			math.Abs(box.top+box.height/2-top-height/2) <= tolerance
	}
	return math.Abs(box.left-left) <= tolerance && math.Abs(box.top-top) <= tolerance &&
		math.Abs(box.width-width) <= tolerance && math.Abs(box.height-height) <= tolerance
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
	case 9, 10:
		shaft := 1.0 / 3
		if shapeID == 10 {
			shaft = .2
		}
		paths := horizontalArrowPath(.7, shaft)
		// Rotate and mirror the preset within the unit square before stretching
		// it to the saved frame. A quarter turn still fits the original frame.
		square := slidegeom.Rect{W: 1, H: 1}
		transform := slidegeom.Shape(square, 0, flipH, false).Then(slidegeom.Shape(square, degrees, false, false))
		for i := range paths[0].Segments {
			segment := &paths[0].Segments[i]
			if segment.Op != slidegeom.ClosePath {
				p := &segment.Points[0]
				p.X, p.Y = transform.Apply(p.X, p.Y)
			}
		}
		return 0, paths, 0, false, true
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
