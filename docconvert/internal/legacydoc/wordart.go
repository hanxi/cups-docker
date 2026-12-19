package legacydoc

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
)

type DrawingWordArt struct {
	Text                    string
	Color                   uint32
	Opacity, Size           float64
	Alignment               uint32
	Stretch, FitLine        bool
	UseFontHeightForStretch bool
}

type wordArtProperties struct {
	text, name                      string
	flags, alignment, size, spacing uint32
	adjust                          uint32
	alignmentSet, malformed         bool
}

func (a *wordArtProperties) set(property uint16, value uint32, preceding, payload []byte) {
	le := binary.LittleEndian
	id := property & 0x3fff
	switch id {
	case 0x00c0, 0x0380: // Geometry text and drawing name.
		if property&0x8000 == 0 || value > 8192 {
			a.malformed = true
			return
		}
		for i := 0; i < len(preceding); i += 6 {
			prop := le.Uint16(preceding[i:])
			if prop&0x8000 == 0 {
				continue
			}
			var err error
			_, payload, err = officeart.ComplexProperty(prop&0x3fff, le.Uint32(preceding[i+2:]), payload)
			if err != nil {
				a.malformed = true
				return
			}
		}
		if value < 2 || value%2 != 0 || uint64(value) > uint64(len(payload)) || le.Uint16(payload[value-2:]) != 0 {
			a.malformed = true
			return
		}
		units := make([]uint16, (value-2)/2)
		for i := range units {
			units[i] = le.Uint16(payload[i*2:])
		}
		text := string(utf16.Decode(units))
		if id == 0x00c0 {
			a.text = text
		} else {
			a.name = text
		}
	case 0x00c2:
		a.alignment, a.alignmentSet = value, true
	case 0x00c3:
		a.size = value
	case 0x00c4:
		a.spacing = value
	case 0x00ff:
		a.flags = value
	}
}

func (shape wordDrawingShape) drawingWordArt() (*DrawingWordArt, error) {
	const (
		fitLine = 0x0100
		shrink  = 0x0200
		stretch = 0x0400
		textArt = 0x4000
	)
	a := shape.wordArt
	flags := a.flags & (a.flags >> 16)
	fill := shape.fill
	if a.malformed || strings.TrimSpace(a.text) == "" || strings.ContainsRune(a.text, unicode.ReplacementChar) ||
		strings.IndexFunc(a.text, unicode.IsControl) >= 0 ||
		flags&textArt == 0 || flags&^(textArt|fitLine|shrink|stretch) != 0 ||
		a.adjust != 0 && a.adjust != 10800 || a.spacing != 0 && a.spacing != 65536 ||
		shape.customGeometry || shape.textID != 0 || shape.shadow.enabled || shape.border ||
		fill.kind != 0 || fill.color > 0xffffff || fill.opacity > opaqueWordFill || fill.unsupported ||
		a.alignmentSet && a.alignment > 3 {
		return nil, fmt.Errorf("%w: WordArt text layout or effects", ErrUnsupportedLayout)
	}
	size := float64(a.size) / 65536
	if size == 0 {
		size = 36
	}
	if size > 1000 {
		return nil, fmt.Errorf("%w: WordArt font size", ErrUnsupportedLayout)
	}
	align := a.alignment
	if !a.alignmentSet {
		align = 1
	}
	// Word names its built-in text watermarks this way. These use the font's
	// line-height-to-width ratio when the stored shape has extra vertical space.
	watermark := strings.HasPrefix(a.name, "PowerPlusWaterMarkObject")
	opacity := 0.0
	if fill.enabled {
		opacity = float64(fill.opacity) / opaqueWordFill
	}
	return &DrawingWordArt{
		Text: a.text, Color: fill.color, Opacity: opacity, Size: size, Alignment: align,
		Stretch: flags&stretch != 0, FitLine: flags&fitLine != 0 || align == 0,
		UseFontHeightForStretch: watermark && flags&shrink == 0,
	}, nil
}
