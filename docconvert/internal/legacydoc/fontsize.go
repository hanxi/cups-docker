package legacydoc

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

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
	if d.flatWordUsesSerif(font) || d.flatWordUsesSans(font) || d.flatWordUsesCondensedSans(font) {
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
	size     uint16 // Half-points.
	font     uint16 // One-based ASCII font index. Zero leaves it unspecified.
	emphasis byte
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
		}
		group = group[length:]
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
	if len(d.bteChpx) < 12 {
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
	return scanWordCharacterProperties(props, d.styles, base), next
}
