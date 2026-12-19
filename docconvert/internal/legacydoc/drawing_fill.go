package legacydoc

import (
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
)

const opaqueWordFill = 65536

type wordDrawingFill struct {
	enabled, alternateBounds, unsupported bool
	viewAligned                           bool
	kind, color, back, imageID            uint32
	opacity, backOpacity                  uint32
	angle, focus                          int32
	tile                                  officeart.TileFill
}

func defaultWordDrawingFill() wordDrawingFill {
	return wordDrawingFill{enabled: true, color: 0xffffff, back: 0xffffff,
		opacity: opaqueWordFill, backOpacity: opaqueWordFill}
}

func (f *wordDrawingFill) set(property uint16, value uint32) {
	switch property & 0x3fff {
	case 0x0180:
		f.kind = value
	case 0x0181:
		f.color = value
	case 0x0182:
		f.opacity = value
	case 0x0183:
		f.back = value
	case 0x0184:
		f.backOpacity = value
	case 0x0186:
		if property == 0x4186 {
			f.imageID = value
		} else {
			f.unsupported = f.unsupported || value != 0
		}
	case 0x0187: // An embedded fill may have an informational image name.
	case 0x0189:
		f.tile.Width = int32(value)
	case 0x018a:
		f.tile.Height = int32(value)
	case 0x018b:
		f.angle = int32(value)
	case 0x018c:
		f.focus = int32(value)
	case 0x0195:
		f.tile.SizeMode = value
	case 0x019c:
		// Match the simple linear shading mode supported by the PPT renderer.
		f.unsupported = f.unsupported || value&0x1c != 0 || value&3 == 2
	case 0x01bf:
		if value&(1<<20) != 0 {
			f.enabled = value&(1<<4) != 0
		}
		if value&(1<<22) != 0 {
			f.alternateBounds = value&(1<<6) != 0
		}
		if value&(1<<21) != 0 {
			f.viewAligned = value&(1<<5) == 0
		}
	default:
		f.unsupported = f.unsupported || value != 0
	}
}

func (f wordDrawingFill) apply(member *DrawingMember, resources drawingResources) error {
	if !f.enabled || member.Kind == officeart.PictureFrame ||
		member.Kind == officeart.Line || member.Kind == officeart.StraightConnector {
		return nil
	}
	if f.unsupported || f.opacity > opaqueWordFill || f.backOpacity > opaqueWordFill ||
		f.imageID != 0 && (f.kind < 1 || f.kind > 3) {
		return fmt.Errorf("%w: Word drawing fill properties", ErrUnsupportedLayout)
	}
	switch f.kind {
	case 0:
		if f.color > 0xffffff {
			return fmt.Errorf("%w: Word drawing fill color", ErrUnsupportedLayout)
		}
		if f.opacity == 0 {
			return nil
		}
		member.Fill, member.FillColor = true, f.color
		if f.opacity < opaqueWordFill {
			member.Gradient = f.linear(f.color, f.opacity, 0, false)
		}
	case 4, 7:
		if f.alternateBounds || f.color > 0xffffff || f.back > 0xffffff || f.focus < -100 || f.focus > 100 {
			return fmt.Errorf("%w: Word drawing gradient", ErrUnsupportedLayout)
		}
		member.Fill = f.opacity != 0 || f.backOpacity != 0
		if member.Fill {
			member.Gradient = f.linear(f.back, f.backOpacity, f.focus, f.kind == 7)
		}
	case 1, 2, 3:
		if f.opacity != opaqueWordFill || f.tile.SizeMode > 3 || f.kind != 3 && f.viewAligned ||
			f.kind == 1 && (f.backOpacity != opaqueWordFill || f.color > 0xffffff || f.back > 0xffffff) {
			return fmt.Errorf("%w: Word drawing image fill properties", ErrUnsupportedLayout)
		}
		if f.imageID == 0 || resources.image == nil {
			return fmt.Errorf("%w: Word drawing fill image missing", ErrUnsupportedLayout)
		}
		image, err := resources.image(f.imageID)
		if err != nil {
			return err
		}
		member.Fill, member.FillImage = true, image
		if f.kind != 3 {
			f.tile.Pattern = f.kind == 1
			f.tile.Foreground, f.tile.Back = f.color, f.back
			member.Tile = &f.tile
		}
	default:
		return fmt.Errorf("%w: Word drawing fill type %d", ErrUnsupportedLayout, f.kind)
	}
	return nil
}

func (f wordDrawingFill) linear(back, backOpacity uint32, focus int32, scaled bool) *officeart.LinearGradient {
	stops := []officeart.GradientStop{
		{Color: f.color, Transparency: 1 - float64(f.opacity)/opaqueWordFill},
		{Position: 1, Color: back, Transparency: 1 - float64(backOpacity)/opaqueWordFill},
	}
	return &officeart.LinearGradient{Angle: float64(f.angle) / 65536, Scaled: scaled,
		Stops: officeart.FocusGradientStops(stops, focus)}
}
