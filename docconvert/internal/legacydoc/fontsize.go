package legacydoc

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"strings"
	"unicode/utf16"
)

// Word 6/95 stores ANSI FFNs after a two-byte string table size.
func (d *document) word6FontNames(table []byte) []string {
	if len(table) < 2 || int(binary.LittleEndian.Uint16(table)) > len(table) {
		return nil
	}
	table = table[2:]
	var names []string
	for len(table) >= 7 && len(names) < 0x7ff0 {
		end := int(table[0]) + 1
		if end < 7 || end > len(table) {
			break
		}
		name, _, _ := bytes.Cut(table[6:end], []byte{0})
		decoded, _ := d.word6Text.codePage.NewDecoder().Bytes(name)
		names = append(names, string(decoded))
		table = table[end:]
	}
	return names
}

// wordFontNames reads the consecutive length-prefixed FFN records in SttbfFfn.
func wordFontNames(table []byte) []string {
	le := binary.LittleEndian
	if len(table) < 4 || le.Uint16(table[2:]) != 0 {
		return nil
	}
	count := int(le.Uint16(table))
	table = table[4:]
	const nameOffset = 40 // The size byte followed by FFID, weight, charset, alternate index, PANOSE and signature.
	if count > 0x7ff0 || count > len(table)/(nameOffset+2) {
		return nil
	}
	names := make([]string, count)
	for i := range names {
		if len(table) < nameOffset+2 {
			return nil
		}
		end := int(table[0]) + 1
		if end < nameOffset+2 || end > len(table) {
			return nil
		}
		name := table[nameOffset:end]
		units := make([]uint16, 0, len(name)/2)
		for len(name) >= 2 {
			unit := le.Uint16(name)
			if unit == 0 {
				names[i] = string(utf16.Decode(units))
				break
			}
			units = append(units, unit)
			name = name[2:]
		}
		table = table[end:]
	}
	return names
}

func (d *document) fontName(font uint16) string {
	if font == 0 || int(font) > len(d.fontNames) {
		return ""
	}
	return strings.ToLower(d.fontNames[font-1])
}

func (d *document) fontFace(font uint16) FontFace {
	switch d.fontName(font) {
	case "arial narrow", "dejavu sans":
		return DejaVuSans
	case "arial black", "dejavu sans bold":
		return DejaVuSansBold
	default:
		return DefaultFont
	}
}

func (d *document) fontLineHeightScale(font uint16) float64 {
	// Match the ascent, descent and line gap of the same Liberation and
	// DejaVu substitutes used by the existing conversion environment.
	if d.earlyWordUsesSerif(font) || d.earlyWordUsesSans(font) || d.earlyWordUsesCondensedSans(font) {
		return 2355.0 / 2048
	}
	switch d.fontName(font) {
	case "times new roman", "liberation serif", "arial", "liberation sans":
		return 2355.0 / 2048
	case "courier new", "liberation mono":
		return 2320.0 / 2048
	case "arial narrow", "arial black", "dejavu sans", "dejavu sans bold":
		return 2384.0 / 2048
	default:
		return 0
	}
}

type wordCharacterProperties struct {
	size       uint16 // Half-points.
	font       uint16 // One-based ASCII font index. Zero leaves it unspecified.
	emphasis   byte
	foreground color.NRGBA
}

func scanWordFontSize(group []byte, styles []wordStyle, base uint16) uint16 {
	return scanWordCharacterProperties(group, styles, wordCharacterProperties{size: base}).size
}

func scanWordCharacterProperties(group []byte, styles []wordStyle, base wordCharacterProperties) wordCharacterProperties {
	props := base
	for len(group) >= 2 {
		sprm := binary.LittleEndian.Uint16(group)
		group = group[2:]
		length := [...]int{1, 1, 2, 4, 2, 2, 0, 3}[sprm>>13]
		if length == 0 && len(group) > 0 {
			length = 1 + int(group[0])
		}
		if length == 0 || length > len(group) {
			break
		}
		switch sprm {
		case 0x4a30: // sprmCIstd
			style := binary.LittleEndian.Uint16(group)
			props = base
			if int(style) < len(styles) && styles[style].kind == wordCharacterStyle {
				if styles[style].size != 0 {
					props.size = styles[style].size
				}
				if styles[style].font != 0 {
					props.font = styles[style].font
				}
				if styles[style].foreground.A != 0 {
					props.foreground = styles[style].foreground
				}
			}
		case 0x2a33: // sprmCPlain
			props = base
		case 0x4a43: // sprmCHps
			if halfPoints := binary.LittleEndian.Uint16(group); halfPoints >= 2 && halfPoints <= 3276 {
				props.size = halfPoints
			}
		case 0x4a4f: // sprmCRgFtc0
			if index := binary.LittleEndian.Uint16(group); index < 0x8000 {
				props.font = index + 1
			}
		case 0x2a42: // sprmCIco
			props.foreground = wordTextPalette(group[0])
		case 0x6870: // sprmCCv
			if group[3] == 0xff {
				props.foreground = color.NRGBA{A: 255}
			} else if group[3] == 0 {
				props.foreground = color.NRGBA{R: group[0], G: group[1], B: group[2], A: 255}
			}
		}
		group = group[length:]
	}
	return props
}

func wordTextPalette(index byte) color.NRGBA {
	colors := [...]uint32{
		0, 0, 0x0000ff, 0x00ffff, 0x00ff00, 0xff00ff, 0xff0000, 0xffff00, 0xffffff,
		0x000080, 0x008080, 0x008000, 0x800080, 0x800000, 0x808000, 0x808080, 0xc0c0c0,
	}
	if int(index) >= len(colors) {
		return color.NRGBA{}
	}
	rgb := colors[index]
	return color.NRGBA{R: uint8(rgb >> 16), G: uint8(rgb >> 8), B: uint8(rgb), A: 255}
}

func scanWord6CharacterProperties(group []byte, base wordCharacterProperties) wordCharacterProperties {
	props := base
	for len(group) != 0 {
		code, operand := group[0], group[1:]
		size := 1
		switch code {
		case 65, 66, 67, 71, 85, 86, 87, 88, 89, 90, 91, 92, 94, 98, 99, 100, 101, 102, 104, 117, 118:
		case 69, 72, 80, 93, 96, 97, 107, 109, 110:
			size = 2
		case 73, 95:
			size = 3
		case 70:
			size = 4
		case 83:
			size = 0
		case 68, 74, 81, 82, 103, 105, 106, 108:
			if len(operand) == 0 {
				return props
			}
			size = 1 + int(operand[0])
		default:
			return props
		}
		if size > len(operand) {
			return props
		}
		switch code {
		case 83: // sprmCPlain
			props = base
		case 85, 86: // sprmCFBold and sprmCFItalic
			mask := byte(1 << (code - 85))
			switch operand[0] {
			case 0:
				props.emphasis &^= mask
			case 1:
				props.emphasis |= mask
			case 0x80:
				props.emphasis = props.emphasis&^mask | base.emphasis&mask
			case 0x81:
				props.emphasis = props.emphasis&^mask | (^base.emphasis)&mask
			}
		case 98: // sprmCIco
			props.foreground = wordTextPalette(operand[0])
		case 93: // sprmCFtc
			if index := binary.LittleEndian.Uint16(operand); index < 0x8000 {
				props.font = index + 1
			}
		case 99: // sprmCHps
			if operand[0] >= 2 {
				props.size = uint16(operand[0])
			}
		}
		group = operand[size:]
	}
	return props
}

// characterRunAt resolves formatting for a character along with the next CP
// where direct formatting may change. A character run cannot cross a piece.
func (d *document) characterRunAt(cp int, base wordCharacterProperties) (wordCharacterProperties, int) {
	p, ok := d.pieceAt(cp)
	if !ok {
		return base, cp + 1
	}
	if d.flatParagraphStyles != nil {
		return d.flatCharacterRunAt(cp, p, base)
	}
	if len(d.bteChpx) == 0 {
		return base, p.cpEnd
	}
	stride := 2
	if p.compressed {
		stride = 1
	}
	fc := uint32(p.fc + stride*(cp-p.cpStart))
	props, limit := d.chpxRun(fc)
	next := cp + 1
	if limit > fc {
		runLength := (uint64(limit-fc) + uint64(stride-1)) / uint64(stride)
		next = cp + int(min(uint64(p.cpEnd-cp), runLength))
	}
	if d.word6 {
		return scanWord6CharacterProperties(props, base), next
	}
	return scanWordCharacterProperties(props, d.styles, base), next
}
