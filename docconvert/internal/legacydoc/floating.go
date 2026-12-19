package legacydoc

import (
	"context"
	"encoding/binary"
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

// FloatingPicture is a Word drawing anchored to a paragraph.
// Its position is relative to the SPA origin, with optional OfficeArt alignment.
type FloatingPicture struct {
	Members                                []DrawingMember
	WordArt                                *DrawingWordArt
	Header                                 bool
	Style                                  PictureStyle
	BorderWidth                            float64
	BorderColor                            uint32
	Image                                  officeart.Picture
	X, Y, Width, Height                    float64
	HorizontalOrigin, VerticalOrigin       uint8
	HorizontalAlignment, VerticalAlignment uint8
	WrapAround, WrapThrough                bool
	WrapPolygon                            []slidegeom.Point
	WrapSide                               uint8
	WrapDistances                          WrapDistances
	Behind, WrapTopBottom                  bool
	Group                                  bool
	FittedTextBox                          bool
	Order                                  int
}

type WrapDistances struct{ Left, Top, Right, Bottom float64 }

const (
	WrapBothSides = iota
	WrapLeftSide
	WrapRightSide
	WrapLargestSide
)

const (
	FloatMargin = iota
	FloatPage
	FloatText // column horizontally, anchor paragraph vertically
)

func (d *document) readFloatingPictures(ctx context.Context, table []byte) error {
	const drawing = 0x22a // FibRgFcLcb97.fcDggInfo
	readRegion := func(fib int, name string) ([]byte, error) {
		if len(d.stream) < fib+8 || binary.LittleEndian.Uint32(d.stream[fib+4:]) == 0 {
			return nil, nil
		}
		return slice(table, int(binary.LittleEndian.Uint32(d.stream[fib:])), int(binary.LittleEndian.Uint32(d.stream[fib+4:])), name)
	}
	body := wordDrawingStory{length: d.ccpText}
	header := wordDrawingStory{start: d.ccpText + d.ccpFtn, length: d.ccpHdd}
	storyAnchors := [2]wordDrawingStory{body, header}
	total := 0
	for i, name := range []string{"PlcfSpaMom", "PlcfSpaHdr"} {
		story := &storyAnchors[i]
		anchors, err := readRegion(0x1da+i*8, name)
		if err != nil {
			return err
		}
		if len(anchors) == 0 {
			continue
		}
		if len(anchors) < 4 || (len(anchors)-4)%30 != 0 {
			return fmt.Errorf("%w: invalid Word drawing anchors", ErrUnsupportedLayout)
		}
		story.anchors = anchors
		story.count = (len(anchors) - 4) / 30
		total += story.count
		if story.count > story.length || total > 4096 {
			return fmt.Errorf("%w: invalid Word drawing table", ErrUnsupportedLayout)
		}
	}
	if total == 0 {
		return nil
	}
	art, err := readRegion(drawing, "OfficeArtContent")
	if err != nil {
		return err
	}
	kind, _, group, stories := pictureRecord(art)
	if kind != 0xf000 {
		return fmt.Errorf("%w: missing Word drawing group", ErrUnsupportedLayout)
	}
	var images [][]byte
	for len(group) > 0 {
		kind, _, body, rest := pictureRecord(group)
		if kind == 0 {
			return ErrUnsupportedLayout
		}
		if kind == 0xf001 {
			if images != nil {
				return ErrUnsupportedLayout
			}
			images = make([][]byte, 0)
			for len(body) > 0 {
				kind, _, entry, tail := pictureRecord(body)
				if kind != 0xf007 || len(images) >= 4096 {
					return ErrUnsupportedLayout
				}
				images = append(images, entry)
				body = tail
			}
		}
		group = rest
	}
	var shapes [2]map[uint32]wordDrawingShape
	for len(stories) > 0 {
		story := stories[0]
		kind, _, body, rest := pictureRecord(stories[1:])
		if kind != 0xf002 || story > 1 {
			return ErrUnsupportedLayout
		}
		if storyAnchors[story].count != 0 {
			if shapes[story] != nil {
				return ErrUnsupportedLayout
			}
			shapes[story], err = wordDrawingShapes(body)
			if err != nil {
				return err
			}
		}
		stories = rest
	}
	d.floating = make(map[int]FloatingPicture, total)
	cache := make(map[uint32]officeart.Picture)
	var imageBytes, memberCount int
	imageFor := func(id uint32) (officeart.Picture, error) {
		if id == 0 || uint64(id) > uint64(len(images)) {
			return officeart.Picture{}, fmt.Errorf("%w: unresolved Word drawing image", ErrUnsupportedLayout)
		}
		if image, ok := cache[id]; ok {
			return image, nil
		}
		image, err := wordDrawingImage(images[id-1], d.stream)
		if err != nil {
			return image, err
		}
		imageBytes += len(image.Raster) + len(image.Vector)
		if imageBytes > 64<<20 {
			return image, fmt.Errorf("%w: Word drawing image budget exceeded", ErrUnsupportedLayout)
		}
		cache[id] = image
		return image, nil
	}
	resources := drawingResources{image: imageFor, textBox: func(shape wordDrawingShape) (*DrawingTextBox, error) {
		return d.drawingTextBox(ctx, shape)
	}}
	for i, story := range storyAnchors {
		if err := d.attachStoryDrawings(ctx, story, shapes[i], i == 1, resources, &memberCount); err != nil {
			return err
		}
	}
	return nil
}

type wordDrawingStory struct {
	anchors              []byte
	start, length, count int
}

func (d *document) attachStoryDrawings(ctx context.Context, story wordDrawingStory, shapes map[uint32]wordDrawingShape, header bool, resources drawingResources, memberCount *int) error {
	prev := -1
	for i := range story.count {
		if err := ctx.Err(); err != nil {
			return err
		}
		offset := int(binary.LittleEndian.Uint32(story.anchors[i*4:]))
		cp := story.start + offset
		if offset <= prev || offset >= story.length || cp >= len(d.text) || d.text[cp] != 8 {
			return fmt.Errorf("%w: invalid Word drawing character position", ErrUnsupportedLayout)
		}
		prev = offset
		spa := story.anchors[4*(story.count+1)+26*i:][:26]
		shape := shapes[binary.LittleEndian.Uint32(spa)]
		pic, err := shape.placement(spa)
		if err != nil {
			return fmt.Errorf("Word drawing at CP %d: %w", cp, err)
		}
		pic.Header = header
		if header && (pic.WrapAround || pic.WrapTopBottom) {
			return fmt.Errorf("%w: Word header or footer drawing wraps text", ErrUnsupportedLayout)
		}
		switch {
		case shape.kind == officeart.TextPlainText:
			pic.WordArt, err = shape.drawingWordArt()
		case shape.groupMembers != nil:
			pic.Group = true
			frame := slidegeom.Rect{W: pic.Width, H: pic.Height}
			pic.Members, err = shape.drawingMembers(frame, resources, memberCount)
		case shape.kind == officeart.PictureFrame:
			pic.Image, err = resources.image(shape.blip)
		default:
			var member DrawingMember
			member, err = shape.drawingMember(pic.Width, pic.Height, slidegeom.Translate(0, 0), resources)
			pic.Members = []DrawingMember{member}
		}
		if err != nil {
			return fmt.Errorf("Word drawing at CP %d: %w", cp, err)
		}
		d.floating[cp] = pic
	}
	return nil
}

const (
	wordFlipH = 1 << 6
	wordFlipV = 1 << 7
)

// PictureStyle describes how the original BLIP fits within its drawing frame.
type PictureStyle struct {
	Crop         slidegeom.Crop
	Rotation     float64
	FlipH, FlipV bool
	Effects      PictureEffects
}

// PictureEffects holds the raster adjustments relative to OfficeArt defaults.
// Contrast and gamma are signed deltas from one in 16.16 fixed point.
type PictureEffects struct {
	Brightness, Contrast, Gamma int32
	Grayscale, Monochrome       bool
}

type wordDrawingShape struct {
	id                                   uint32
	textID                               uint32
	wordArt                              wordArtProperties
	textBox                              DrawingTextBox
	textWrap, textFlow, textDirection    uint32
	shadow                               wordShadow
	groupBounds, childAnchor             *slidegeom.Rect
	groupMembers                         []byte
	fill                                 wordDrawingFill
	customGeometry                       bool
	style                                PictureStyle
	wrapDistances                        WrapDistances
	wrapPolygon                          []slidegeom.Point
	wrapGeometry                         [4]int32
	invalidWrapPolygon                   bool
	borderWidth                          float64
	borderColor                          uint32
	borderDash                           uint32
	border, borderSet, unsupportedBorder bool
	kind                                 uint16
	flags                                uint32
	order                                int
	blip                                 uint32
	hAlign, hRel, vAlign, vRel           uint32
	hasHRel, hasVRel                     bool
	invalidPictureEffects                bool
	unsupported                          bool
}

func wordDrawingShapes(data []byte) (map[uint32]wordDrawingShape, error) {
	shapes := make(map[uint32]wordDrawingShape)
	for len(data) > 0 {
		kind, _, body, rest := pictureRecord(data)
		if kind == 0 {
			return nil, ErrUnsupportedLayout
		}
		if kind == 0xf003 { // drawing root group; nested groups require transforms
			for len(body) > 0 {
				kind, _, shape, tail := pictureRecord(body)
				if kind == 0 {
					return nil, ErrUnsupportedLayout
				}
				if kind == 0xf004 || kind == 0xf003 {
					id, parsed, err := readWordDrawingMember(kind, shape)
					if err != nil {
						return nil, err
					}
					if _, duplicate := shapes[id]; duplicate || len(shapes) >= 4096 {
						return nil, ErrUnsupportedLayout
					}
					parsed.order = len(shapes)
					shapes[id] = parsed
				}
				body = tail
			}
		}
		data = rest
	}
	return shapes, nil
}

func readWordDrawingShape(data []byte) (uint32, wordDrawingShape, error) {
	shape := wordDrawingShape{wrapDistances: WrapDistances{Left: 9, Right: 9}, borderWidth: .75, fill: defaultWordDrawingFill(), wrapGeometry: [4]int32{0, 0, 21600, 21600}, shadow: defaultWordShadow(), textBox: DrawingTextBox{Left: 7.2, Right: 7.2, Top: 3.6, Bottom: 3.6}}
	var id uint32
	for len(data) > 0 {
		kind, instance, body, rest := pictureRecord(data)
		switch kind {
		case 0:
			return 0, shape, ErrUnsupportedLayout
		case 0xf00a:
			if len(body) != 8 || id != 0 {
				return 0, shape, ErrUnsupportedLayout
			}
			id = binary.LittleEndian.Uint32(body)
			shape.kind, shape.flags = instance, binary.LittleEndian.Uint32(body[4:])
		case 0xf00b, 0xf121, 0xf122:
			if 6*int(instance) > len(body) {
				return 0, shape, ErrUnsupportedLayout
			}
			for i := range int(instance) {
				prop := binary.LittleEndian.Uint16(body[i*6:])
				value := binary.LittleEndian.Uint32(body[i*6+2:])
				fixedPoint := float64(int32(value)) / 65536
				switch prop & 0x3fff {
				case 0x0004: // clockwise rotation
					shape.style.Rotation = fixedPoint
				case 0x0081:
					shape.textBox.Left = float64(int32(value)) / 12700
				case 0x0082:
					shape.textBox.Top = float64(int32(value)) / 12700
				case 0x0083:
					shape.textBox.Right = float64(int32(value)) / 12700
				case 0x0084:
					shape.textBox.Bottom = float64(int32(value)) / 12700
				case 0x0085:
					shape.textWrap = value
				case 0x0087:
					shape.textBox.Anchor = value
				case 0x0088:
					shape.textFlow = value
				case 0x008b:
					shape.textDirection = value
				case 0x00bf: // Text Boolean Properties.
					const useFitShapeToText, fitShapeToText = 1 << 17, 1 << 1
					if value&useFitShapeToText != 0 {
						shape.textBox.FitToText = value&fitShapeToText != 0
					}
				case 0x0100:
					shape.style.Crop.Top = fixedPoint
				case 0x0101:
					shape.style.Crop.Bottom = fixedPoint
				case 0x0102:
					shape.style.Crop.Left = fixedPoint
				case 0x0103:
					shape.style.Crop.Right = fixedPoint
				case 0x0104: // pib
					if prop != 0x4104 {
						shape.unsupported = true
					}
					shape.blip = value
				case 0x0140, 0x0141, 0x0142, 0x0143: // geometry left, top, right, bottom
					shape.wrapGeometry[(prop&0x3fff)-0x0140] = int32(value)
				case 0x0147:
					shape.wordArt.adjust = value
				case 0x0145, 0x0146, 0x0148, 0x0149, 0x014a, 0x014b, 0x014c, 0x014d, 0x014e:
					shape.customGeometry = shape.customGeometry || value != 0
				case 0x00c0, 0x00c2, 0x00c3, 0x00c4, 0x00ff, 0x0380:
					shape.wordArt.set(prop, value, body[:i*6], body[6*int(instance):])
				case 0x0383:
					if prop&0x8000 != 0 {
						shape.wrapPolygon, shape.invalidWrapPolygon = wordWrapPolygon(body[:i*6], body[6*int(instance):], value)
					}
				case 0x0384:
					shape.wrapDistances.Left = float64(int32(value)) / 12700
				case 0x0385:
					shape.wrapDistances.Top = float64(int32(value)) / 12700
				case 0x0386:
					shape.wrapDistances.Right = float64(int32(value)) / 12700
				case 0x0387:
					shape.wrapDistances.Bottom = float64(int32(value)) / 12700
				case 0x038f:
					shape.hAlign = value
				case 0x0390:
					shape.hRel, shape.hasHRel = value, true
				case 0x0391:
					shape.vAlign = value
				case 0x0392:
					shape.vRel, shape.hasVRel = value, true
				case 0x0106: // pibFlags: zero or an embedded image with a comment
					shape.unsupported = shape.unsupported || value != 0 && value != 2
				case 0x010b, 0x010f, 0x0110, // effects and print alternate
					0x0395, 0x0396, 0x07c2, 0x07c3:
					shape.unsupported = shape.unsupported || value != 0
				case 0x07c0, 0x07c1: // MS-ODRAW recommends using the stored anchor size.
					shape.unsupported = shape.unsupported || prop&0xc000 != 0 || value > 10000
				case 0x0107: // transparent color
					shape.unsupported = shape.unsupported || value != 0xffffffff
				case 0x0108: // contrast
					shape.invalidPictureEffects = shape.invalidPictureEffects || int32(value) < 0
					shape.style.Effects.Contrast = int32(value) - 65536
				case 0x0109: // brightness
					brightness := int32(value)
					shape.invalidPictureEffects = shape.invalidPictureEffects || brightness < -32768 || brightness > 32768
					shape.style.Effects.Brightness = brightness
				case 0x010a: // gamma
					shape.invalidPictureEffects = shape.invalidPictureEffects || value == 0 || value > 655360
					shape.style.Effects.Gamma = int32(value) - 65536
				case 0x013f: // Blip Boolean Properties.
					if value&(1<<18) != 0 {
						shape.style.Effects.Grayscale = value&(1<<2) != 0
					}
					if value&(1<<17) != 0 {
						shape.style.Effects.Monochrome = value&(1<<1) != 0
					}
				case 0x03bf:
					shape.unsupported = shape.unsupported || unsupportedWordGroupFlags(value)
				case 0x01c0:
					shape.borderColor = value
				case 0x01cb:
					shape.borderWidth = float64(int32(value)) / 12700
				case 0x01c1:
					shape.unsupportedBorder = shape.unsupportedBorder || value != 0x10000
				case 0x01ce: // lineDashing
					shape.borderDash = value
				case 0x01c3, 0x01c4, 0x01cd, 0x01cf, 0x01d0, 0x01d1:
					shape.unsupportedBorder = shape.unsupportedBorder || value != 0
				case 0x01ff:
					if value&(1<<19) != 0 {
						shape.borderSet = true
						shape.border = value&(1<<3) != 0
					}
					shape.unsupportedBorder = shape.unsupportedBorder || value&0x00400040 == 0x00400040 ||
						value&0x02000200 == 0x02000200
					shape.unsupported = shape.unsupported || value&0x00010001 == 0x00010001
				case 0x0200, 0x0201, 0x0202, 0x0204, 0x0205, 0x0206, 0x0207, 0x0208, 0x023f:
					shape.shadow.set(prop&0x3fff, value)
				default:
					if id := prop & 0x3fff; id >= 0x0180 && id <= 0x01bf {
						shape.fill.set(prop, value)
					}
				}
			}
		case 0xf009:
			shape.groupBounds = wordDrawingBox(body)
		case 0xf00f:
			shape.childAnchor = wordDrawingBox(body)
			shape.unsupported = shape.unsupported || shape.childAnchor == nil
		case 0xf00d:
			if len(body) != 4 || shape.textID != 0 {
				shape.unsupported = true
			} else {
				shape.textID = binary.LittleEndian.Uint32(body)
			}
		}
		data = rest
	}
	shape.id = id
	shape.unsupported = shape.unsupported || shape.invalidPictureEffects
	shape.customGeometry = shape.customGeometry || shape.kind != officeart.TextPlainText && shape.wordArt.adjust != 0
	shape.style.FlipH = shape.flags&wordFlipH != 0
	shape.style.FlipV = shape.flags&wordFlipV != 0
	return id, shape, nil
}

func (shape wordDrawingShape) placement(spa []byte) (FloatingPicture, error) {
	var pic FloatingPicture
	flags := binary.LittleEndian.Uint16(spa[20:])
	wrap := (flags >> 5) & 15
	if wrap > 5 {
		return pic, fmt.Errorf("%w: Word floating drawing with text wrapping", ErrUnsupportedLayout)
	}
	const attachedWithType = 0x0a00 // fHaveAnchor | fHaveSpt
	objectFlags := shape.flags &^ (wordFlipH | wordFlipV)
	group := shape.groupMembers != nil
	if (!group && (objectFlags != attachedWithType || shape.kind != officeart.PictureFrame && shape.kind != officeart.TextBox && shape.kind != officeart.TextPlainText && !wordPrimitive(shape.kind))) ||
		(group && (objectFlags&^0x800 != 0x201 || shape.groupBounds == nil)) ||
		shape.unsupported || shape.childAnchor != nil || shape.hAlign > 3 || shape.vAlign > 3 {
		return pic, fmt.Errorf("%w: Word floating drawing geometry", ErrUnsupportedLayout)
	}
	if shape.textID != 0 && (group || shape.kind == officeart.PictureFrame) {
		return pic, fmt.Errorf("%w: text on a Word picture or group frame", ErrUnsupportedLayout)
	}
	if shape.shadow.enabled && (group || shape.kind == officeart.PictureFrame) {
		return pic, fmt.Errorf("%w: shadow on a Word picture or group", ErrUnsupportedLayout)
	}
	pic.HorizontalOrigin, pic.VerticalOrigin = uint8((flags>>1)&3), uint8((flags>>3)&3)
	// Word files may store a zero-based origin in OfficeArt. Value zero
	// identifies that convention when aligning from the page margins.
	matchesSpa := shape.hasHRel && shape.hasVRel &&
		shape.hRel == uint32(pic.HorizontalOrigin) && shape.vRel == uint32(pic.VerticalOrigin)
	if !matchesSpa && shape.hasHRel && shape.hasVRel && min(shape.hRel, shape.vRel) == 0 &&
		max(shape.hRel, shape.vRel) <= FloatText {
		if shape.hAlign > 0 {
			pic.HorizontalOrigin = uint8(shape.hRel)
		}
		if shape.vAlign > 0 {
			pic.VerticalOrigin = uint8(shape.vRel)
		}
		matchesSpa = shape.hRel == uint32(pic.HorizontalOrigin) && shape.vRel == uint32(pic.VerticalOrigin)
	}
	if pic.HorizontalOrigin > FloatText || pic.VerticalOrigin > FloatText ||
		pic.VerticalOrigin == FloatText && shape.vAlign > 1 ||
		!matchesSpa && (shape.hasHRel && shape.hRel != uint32(pic.HorizontalOrigin)+1 ||
			shape.hasVRel && shape.vRel != uint32(pic.VerticalOrigin)+1) {
		return pic, fmt.Errorf("%w: Word floating drawing origin", ErrUnsupportedLayout)
	}
	readTwips := func(off int) float64 { return float64(int32(binary.LittleEndian.Uint32(spa[off:]))) / 20 }
	pic.X, pic.Y = readTwips(4), readTwips(8)
	pic.Width, pic.Height = readTwips(12)-pic.X, readTwips(16)-pic.Y
	line := shape.kind == officeart.Line || shape.kind == officeart.StraightConnector
	if pic.Width < 0 || pic.Height < 0 || min(pic.Width, pic.Height) == 0 && !line ||
		max(pic.Width, pic.Height) <= 0 || max(pic.Width, pic.Height) > 1584 {
		return pic, fmt.Errorf("%w: Word floating drawing dimensions", ErrUnsupportedLayout)
	}
	pic.HorizontalAlignment, pic.VerticalAlignment = uint8(shape.hAlign), uint8(shape.vAlign)
	pic.WrapAround = wrap == 0 || wrap == 2 || wrap == 4 || wrap == 5
	pic.WrapThrough = wrap == 5
	if wrap == 4 || wrap == 5 {
		var err error
		pic.WrapPolygon, err = shape.normalizedWrapPolygon()
		if err != nil {
			return pic, err
		}
	}
	pic.WrapSide = uint8((flags >> 9) & 15)
	pic.WrapDistances = shape.wrapDistances
	dist := pic.WrapDistances
	if (pic.WrapAround && pic.WrapSide > WrapLargestSide) ||
		(wrap != 3 && (min(dist.Left, dist.Right, dist.Top, dist.Bottom) < 0 || max(dist.Left, dist.Right, dist.Top, dist.Bottom) > 1584)) {
		return pic, fmt.Errorf("%w: Word floating drawing wrap settings", ErrUnsupportedLayout)
	}
	pic.Style = shape.style
	if shape.border && !group {
		if shape.unsupportedBorder || shape.borderWidth < 0 || shape.borderWidth > 256 || shape.borderColor > 0xffffff ||
			shape.kind == officeart.PictureFrame && shape.borderDash != 0 {
			return pic, fmt.Errorf("%w: Word picture border style", ErrUnsupportedLayout)
		}
		pic.BorderWidth, pic.BorderColor = shape.borderWidth, shape.borderColor
	}
	pic.WrapTopBottom = wrap == 1
	pic.Behind = wrap == 3 && flags&(1<<14) != 0
	pic.Order = shape.order
	return pic, nil
}

func wordDrawingImage(entry, stream []byte) (officeart.Picture, error) {
	if len(entry) < 36 {
		return officeart.Picture{}, ErrUnsupportedLayout
	}
	start := 36 + int(entry[33])
	if start > len(entry) || entry[33]%2 != 0 {
		return officeart.Picture{}, ErrUnsupportedLayout
	}
	data := entry[start:]
	if len(data) == 0 {
		off := binary.LittleEndian.Uint32(entry[28:])
		if off == 0 || uint64(off) >= uint64(len(stream)) {
			return officeart.Picture{}, ErrUnsupportedLayout
		}
		data = stream[off:]
	}
	kind, instance, body, _ := pictureRecord(data)
	pic, err := officeart.DecodeBLIP(kind, instance, body)
	if err != nil {
		return pic, fmt.Errorf("%w: %w", ErrUnsupportedLayout, err)
	}
	return pic, nil
}

// The main-story SPA supplies the layer. Cell layout has no effect here,
// and explicitly retaining visibility or the default overlap is inert.
func unsupportedWordGroupFlags(value uint32) bool {
	const (
		layoutInCell   = 0x80008000
		behindDocument = 0x00200020
		hidden         = 0x00020002
		allowOverlap   = 0x02000200
	)
	return value&^(layoutInCell|behindDocument|hidden|allowOverlap) != 0 ||
		value&hidden == hidden || value&allowOverlap == 0x02000000
}
