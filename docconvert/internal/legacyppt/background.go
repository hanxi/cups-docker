package legacyppt

import (
	"encoding/binary"
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
)

type Background struct {
	Color       uint32
	Image       officeart.Picture
	Gradient    *LinearGradient
	Rectangular *RectangularGradient
	Tile        *TileFill
}

type TileFill = officeart.TileFill

const (
	flagMasterScheme     = 1 << 1
	flagMasterBackground = 1 << 2
	flagShapeBackground  = 1 << 10
)

// background follows the OfficeArt drawing outside the group of slide shapes.
// Title masters can inherit the background from their main master.
func (d *deck) background(slide record) (*Background, error) {
	seen := make(map[uint32]bool)
	for {
		atom, _ := find(slide, rtSlideAtom)
		if len(atom.body) < 22 || binary.LittleEndian.Uint16(atom.body[20:])&flagMasterBackground == 0 {
			break
		}
		id := binary.LittleEndian.Uint32(atom.body[12:])
		if seen[id] {
			return nil, malformed("cyclic slide background inheritance")
		}
		if len(seen) >= 64 {
			return nil, fmt.Errorf("%w: slide background inheritance limit", ErrUnsupportedLayout)
		}
		seen[id] = true
		master, ok := d.master(id)
		if !ok {
			return nil, malformed("missing slide background master %d", id)
		}
		slide = master
	}

	drawing, _ := find(slide, rtPPDrawing)
	dg, _ := find(drawing, rtArtDgContainer)
	for _, part := range children(dg) {
		if part.typ != rtArtSpContainer {
			continue
		}
		shape, _ := find(part, rtArtFSP)
		if len(shape.body) < 8 {
			return nil, malformed("invalid slide background shape")
		}
		flags := binary.LittleEndian.Uint32(shape.body[4:])
		if flags&flagShapeBackground == 0 || flags&flagDeleted != 0 {
			continue
		}
		return d.backgroundFill(part, d.slideColors(slide))
	}
	return nil, nil
}

func (d *deck) backgroundFill(shape record, scheme []byte) (*Background, error) {
	var fillType, pictureID uint32
	var tile TileFill
	var origins [4]uint32
	var gradientFocusX, gradientFocusY int32
	var gradientToLeft, gradientToTop int32
	var alternateBounds bool
	color := uint32(0xffffff)
	gradient := gradientProperties{opacity: 65536, backColor: 0xffffff, backOpacity: 65536, shadeType: 0x40000003}
	filled := true
	for _, properties := range children(shape) {
		switch properties.typ {
		case 0xf00b, 0xf121, 0xf122:
		default:
			continue
		}
		count := int(properties.instance)
		if count*6 > len(properties.body) {
			return nil, malformed("truncated slide background properties")
		}
		lastShade := -1
		for i := 0; i < count; i++ {
			if binary.LittleEndian.Uint16(properties.body[i*6:]) == 0x8000|fillShadeColors {
				lastShade = i
			}
		}
		complex := properties.body[count*6:]
		for i := 0; i < count; i++ {
			entry := properties.body[i*6:]
			id := binary.LittleEndian.Uint16(entry)
			value := binary.LittleEndian.Uint32(entry[2:])
			kind := id & 0x3fff
			if id&0x8000 != 0 {
				if kind == 0x0186 {
					pictureID = 0
				}
				if i > lastShade {
					continue
				}
				var data []byte
				var err error
				data, complex, err = officeArtComplexProperty(kind, value, complex)
				if err != nil {
					return nil, err
				}
				if kind == fillShadeColors {
					gradient.colors = data
				}
				continue
			}
			switch kind {
			case 0x0180: // fillType
				fillType = value
			case 0x0181: // fillColor
				color = value
			case 0x0182: // fillOpacity
				gradient.opacity = value
			case 0x0183: // fillBackColor
				gradient.backColor = value
			case 0x0184: // fillBackOpacity
				gradient.backOpacity = value
			case 0x0186: // fillBlip with fBid set and no inline data
				if id&0x4000 != 0 {
					pictureID = value
				} else {
					pictureID = 0
				}
			case 0x0189:
				tile.Width = int32(value)
			case 0x018a:
				tile.Height = int32(value)
			case 0x018b: // fillAngle
				gradient.angle = int32(value)
			case 0x018c: // fillFocus
				gradient.focus = int32(value)
			case 0x018d: // fillToLeft
				gradientToLeft = int32(value)
			case 0x018e: // fillToTop
				gradientToTop = int32(value)
			case 0x018f: // fillToRight
				gradientFocusX = int32(value)
			case 0x0190: // fillToBottom
				gradientFocusY = int32(value)
			case 0x019c: // fillShadeType
				gradient.shadeType = value
			case 0x0195: // fillDztype
				tile.SizeMode = value
			case 0x0198, 0x0199, 0x019a, 0x019b:
				origins[kind-0x0198] = value
			case 0x01bf: // Fill Boolean Properties
				if value&(1<<20) != 0 {
					filled = value&(1<<4) != 0
				}
				if value&(1<<22) != 0 {
					alternateBounds = value&(1<<6) != 0
				}
			}
		}
	}
	isGradient := fillType == 4 || fillType == 5 || fillType == 7
	if !filled || gradient.opacity == 0 && (!isGradient || gradient.backOpacity == 0) {
		return nil, nil
	}
	if !isGradient && gradient.opacity != 65536 {
		return nil, fmt.Errorf("%w: translucent slide background", ErrUnsupportedLayout)
	}
	switch fillType {
	case 0:
		rgb, err := drawingColor(color, scheme)
		if err != nil {
			return nil, err
		}
		return &Background{Color: rgb}, nil
	case 1, 2, 3:
		image, err := d.image(pictureID)
		if err != nil {
			return nil, err
		}
		if fillType == 3 {
			return &Background{Image: image}, nil
		}
		if tile.SizeMode > 3 || origins != [4]uint32{} || (fillType == 1 && gradient.backOpacity != 65536) {
			return nil, fmt.Errorf("%w: slide pattern or texture geometry or opacity", ErrUnsupportedLayout)
		}
		tile.Pattern = fillType == 1
		if tile.Pattern {
			tile.Foreground, err = drawingColor(color, scheme)
			if err != nil {
				return nil, err
			}
			tile.Back, err = drawingColor(gradient.backColor, scheme)
			if err != nil {
				return nil, err
			}
		}
		return &Background{Image: image, Tile: &tile}, nil
	case 4, 7: // msofillShade, msofillShadeScale
		value, err := gradient.linear(color, scheme, fillType == 7)
		if err != nil {
			return nil, err
		}
		return &Background{Gradient: value}, nil
	case 5: // msofillShadeCenter
		if alternateBounds || gradient.angle != 0 || gradientFocusX < 0 || gradientFocusX > 65536 ||
			gradientFocusY < 0 || gradientFocusY > 65536 ||
			gradientToLeft != 0 && gradientToLeft != gradientFocusX ||
			gradientToTop != 0 && gradientToTop != gradientFocusY {
			return nil, fmt.Errorf("%w: rectangular slide gradient geometry", ErrUnsupportedLayout)
		}
		gradient.focus = 0 // fillFocus only controls linear ramps.
		value, err := gradient.linear(color, scheme, false)
		if err != nil {
			return nil, err
		}
		return &Background{Rectangular: &RectangularGradient{
			FocusX: float64(gradientFocusX) / 65536, FocusY: float64(gradientFocusY) / 65536, Stops: value.Stops,
		}}, nil
	default:
		return nil, fmt.Errorf("%w: slide background fill type %d", ErrUnsupportedLayout, fillType)
	}
}
