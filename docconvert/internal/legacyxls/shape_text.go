package legacyxls

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"
)

type drawingText struct {
	units      []uint16
	runs       []byte
	horizontal uint16
	vertical   uint16
	rotation   uint16
}

type drawingFont struct {
	size         float64
	color        uint16
	digitAdvance float64
}

type ShapeText struct {
	Text                     string
	Runs                     []ShapeTextRun
	Left, Top, Right, Bottom float64
	Horizontal, Vertical     uint16
	NoWrap                   bool
}

type ShapeTextRun struct {
	End   int // End byte offset in Text.
	Size  float64
	Color uint32
}

func readDrawingText(data []byte, offset *int, txo []byte, keep bool) (*drawingText, error) {
	if len(txo) < 14 {
		return nil, errors.New("truncated Excel drawing text header")
	}
	chars, runs := int(le.Uint16(txo[10:])), int(le.Uint16(txo[12:]))
	if runs%8 != 0 || chars == 0 && runs != 0 {
		return nil, errors.New("invalid Excel drawing text run count")
	}
	var text *drawingText
	if keep {
		options := le.Uint16(txo)
		text = &drawingText{
			units: make([]uint16, 0, chars), runs: make([]byte, 0, runs),
			horizontal: options >> 1 & 7, vertical: options >> 4 & 7, rotation: le.Uint16(txo[2:]),
		}
	}
	for chars > 0 {
		rec, err := nextRecord(data, offset)
		if err != nil || rec.code != 0x003c || len(rec.data) < 2 || rec.data[0] > 1 {
			return nil, errors.New("invalid Excel drawing text continuation")
		}
		width := 1 + int(rec.data[0])
		raw := rec.data[1:]
		if len(raw)%width != 0 || len(raw)/width > chars {
			return nil, errors.New("invalid Excel drawing text continuation length")
		}
		if text != nil {
			for i := 0; i < len(raw); i += width {
				ch := uint16(raw[i])
				if width == 2 {
					ch = le.Uint16(raw[i:])
				}
				text.units = append(text.units, ch)
			}
		}
		chars -= len(raw) / width
	}
	for runs > 0 {
		rec, err := nextRecord(data, offset)
		if err != nil || rec.code != 0x003c || len(rec.data) == 0 || len(rec.data) > runs {
			return nil, errors.New("invalid Excel drawing text formatting continuation")
		}
		if text != nil {
			text.runs = append(text.runs, rec.data...)
		}
		runs -= len(rec.data)
	}
	return text, nil
}

func (d *drawingText) printable(fonts []drawingFont, palette []uint32, text ShapeText) (*ShapeText, error) {
	if d.rotation != 0 || d.horizontal < 1 || d.horizontal > 3 || d.vertical < 1 || d.vertical > 3 ||
		len(d.runs) < 16 || le.Uint16(d.runs) != 0 || int(le.Uint16(d.runs[len(d.runs)-8:])) != len(d.units) {
		return nil, fmt.Errorf("%w: worksheet drawing text layout or runs", ErrUnsupportedLayout)
	}
	var value strings.Builder
	for i := 0; i < len(d.runs)-8; i += 8 {
		start, end := int(le.Uint16(d.runs[i:])), int(le.Uint16(d.runs[i+8:]))
		id := le.Uint16(d.runs[i+2:])
		if start >= end || end > len(d.units) {
			return nil, fmt.Errorf("%w: invalid worksheet drawing text range", ErrUnsupportedLayout)
		}
		font, ok := drawingFontForID(fonts, id)
		if !ok {
			return nil, fmt.Errorf("%w: unknown worksheet drawing text font", ErrUnsupportedLayout)
		}
		segment := string(utf16.Decode(d.units[start:end]))
		if strings.ContainsRune(segment, '\ufffd') {
			return nil, fmt.Errorf("%w: invalid UTF-16 in worksheet drawing text", ErrUnsupportedLayout)
		}
		rgb, ok := drawingTextColor(font.color, palette)
		if !ok {
			return nil, fmt.Errorf("%w: unknown worksheet drawing text color", ErrUnsupportedLayout)
		}
		value.WriteString(strings.ReplaceAll(segment, "\r", "\n"))
		text.Runs = append(text.Runs, ShapeTextRun{End: value.Len(), Size: font.size, Color: rgb})
	}
	text.Text, text.Horizontal, text.Vertical = value.String(), d.horizontal, d.vertical
	return &text, nil
}

func drawingFontForID(fonts []drawingFont, id uint16) (drawingFont, bool) {
	// BIFF reserves index 4 without a corresponding FONT record.
	if id == 4 {
		return drawingFont{}, false
	}
	if id > 4 {
		id--
	}
	if int(id) >= len(fonts) {
		return drawingFont{}, false
	}
	font := fonts[id]
	return font, font.size > 0 && font.size <= 409
}

func drawingTextColor(index uint16, palette []uint32) (uint32, bool) {
	switch {
	case index < 8:
		return defaultDrawingPalette[index], true
	case index >= 8 && index < 8+uint16(len(defaultDrawingPalette)):
		i := int(index) - 8
		if i < len(palette) {
			return palette[i], true
		}
		return defaultDrawingPalette[i], true
	case index == 0x40 || index == 0x7fff:
		return 0, true
	case index == 0x41:
		return 0xffffff, true
	default:
		return 0, false
	}
}

// BIFF's default indexed palette, stored here in OfficeArt's 0xBBGGRR order.
var defaultDrawingPalette = [...]uint32{
	0x000000, 0xffffff, 0x0000ff, 0x00ff00, 0xff0000, 0x00ffff, 0xff00ff, 0xffff00,
	0x000080, 0x008000, 0x800000, 0x008080, 0x800080, 0x808000, 0xc0c0c0, 0x808080,
	0xff9999, 0x663399, 0xccffff, 0xffffcc, 0x660066, 0x8080ff, 0xcc6600, 0xffcccc,
	0x800000, 0xff00ff, 0x00ffff, 0xffff00, 0x800080, 0x000080, 0x808000, 0xff0000,
	0xffcc00, 0xffffcc, 0xccffcc, 0x99ffff, 0xffcc99, 0xcc99ff, 0xff99cc, 0x99ccff,
	0xff6633, 0xcccc33, 0x00cc99, 0x00ccff, 0x0099ff, 0x0066ff, 0x996666, 0x969696,
	0x663300, 0x669933, 0x003300, 0x003333, 0x006699, 0x663399, 0x993333, 0x333333,
}
