package legacydoc

import (
	"encoding/binary"
	"image/color"
)

// LineSpacing is the Word LSPD setting, in twips or units of 1/240 of the font size.
type LineSpacing struct {
	Amount   int16
	Multiple bool
	Set      bool
}

// Height resolves the line advance. An omitted LSPD keeps the layout's
// normal single-line metrics.
func (s LineSpacing) Height(fontSize, singleHeight float64) float64 {
	switch {
	case !s.Set:
		return singleHeight
	case s.Amount < 0:
		return -float64(s.Amount) / 20
	case s.Multiple && s.Amount > 0:
		return fontSize * float64(s.Amount) / 240
	default:
		return max(singleHeight, float64(s.Amount)/20)
	}
}

type paragraphSpacing struct {
	before, after       uint16
	hasBefore, hasAfter bool
	line                LineSpacing
}

func (s *paragraphSpacing) inherit(parent paragraphSpacing) {
	if !s.hasBefore {
		s.before, s.hasBefore = parent.before, parent.hasBefore
	}
	if !s.hasAfter {
		s.after, s.hasAfter = parent.after, parent.hasAfter
	}
	if !s.line.Set {
		s.line = parent.line
	}
}

type paragraphIndents struct {
	leftIndent, rightIndent       int16 // Twips.
	firstLineIndent               int16 // Relative to leftIndent.
	hasLeftIndent, hasRightIndent bool
	hasFirstLineIndent            bool
}

func (p *paragraphIndents) inherit(parent paragraphIndents) {
	if !p.hasLeftIndent {
		p.leftIndent, p.hasLeftIndent = parent.leftIndent, parent.hasLeftIndent
	}
	if !p.hasRightIndent {
		p.rightIndent, p.hasRightIndent = parent.rightIndent, parent.hasRightIndent
	}
	if !p.hasFirstLineIndent {
		p.firstLineIndent, p.hasFirstLineIndent = parent.firstLineIndent, parent.hasFirstLineIndent
	}
}

const (
	wordParagraphStyle = 1
	wordCharacterStyle = 2
)

const (
	keepParagraphLines uint8 = 1 << iota
	keepWithFollowingParagraph
	startParagraphOnNewPage
	controlWidowsAndOrphans
)

type paragraphPagination struct {
	value uint8
	set   uint8
}

func (p paragraphPagination) widowControl() bool {
	return p.set&controlWidowsAndOrphans == 0 || p.value&controlWidowsAndOrphans != 0
}

func (p *paragraphPagination) override(flag uint8, enabled bool) {
	p.set |= flag
	p.value &^= flag
	if enabled {
		p.value |= flag
	}
}

func (p *paragraphPagination) inherit(parent paragraphPagination) {
	p.value |= parent.value &^ p.set
	p.set |= parent.set
}

type wordStyle struct {
	kind       uint16
	size       uint16 // half-points
	font       uint16 // One-based ASCII font index.
	foreground color.NRGBA
	emphasis   byte
	alignment  string
	spacing    paragraphSpacing
	pagination paragraphPagination
	paragraphRules
	paragraphIndents
	tabs []TabStop
	list listProperties
}

// wordStyles resolves the supported inherited properties from the stylesheet.
func wordStyles(table []byte) []wordStyle {
	return readWordStyles(table, false)
}

func readWordStyles(table []byte, word6 bool) []wordStyle {
	const noParent = 0xfff
	le := binary.LittleEndian
	if len(table) < 6 {
		return nil
	}
	headerEnd := 2 + int(le.Uint16(table))
	count, baseSize := int(le.Uint16(table[2:])), int(le.Uint16(table[4:]))
	validBase := baseSize == 10 || baseSize == 18
	if word6 {
		validBase = baseSize == 6 || baseSize == 8 || baseSize == 10
	}
	if headerEnd < 6 || headerEnd > len(table) || count >= 0xffe || !validBase {
		return nil
	}
	type styleRecord struct {
		parent     uint16
		tabChanges []tabChange
		oldChpx    []byte
		wordStyle
	}
	styles := make([]styleRecord, count)
	data := table[headerEnd:]
	for i := range styles {
		styles[i].parent = noParent
		if len(data) < 2 {
			return nil
		}
		length := int(le.Uint16(data))
		if length > len(data)-2 {
			return nil
		}
		entry := data[2 : 2+length]
		data = data[2+length:]
		if len(entry) < baseSize+2 {
			continue
		}
		header := le.Uint16(entry[2:])
		kind := header & 15
		if kind != wordParagraphStyle && kind != wordCharacterStyle {
			continue
		}
		// Both name formats include a length and trailing NUL. The first UPX
		// starts at the next word boundary after the name.
		upx := baseSize + 4 + 2*int(le.Uint16(entry[baseSize:]))
		if word6 {
			upx = baseSize + 2 + int(entry[baseSize])
			upx += upx % 2
		}
		if upx > len(entry) {
			continue
		}
		styles[i] = styleRecord{parent: header >> 4, wordStyle: wordStyle{kind: kind}}
		upxCount := entry[4] & 15
		if kind == wordParagraphStyle {
			papx, next := wordStyleUPX(entry, upx)
			if len(papx) < 2 {
				continue
			}
			var props paraProps
			if word6 {
				props, _ = scanWord6ParaSprms(papx[2:])
			} else {
				props, _ = scanParaSprms(papx[2:], nil)
			}
			styles[i].alignment = props.alignment
			styles[i].spacing = props.spacing
			styles[i].pagination = props.pagination
			styles[i].paragraphRules = props.paragraphRules
			styles[i].paragraphIndents = props.paragraphIndents
			styles[i].tabChanges = props.tabChanges
			styles[i].list = props.list
			upx = next
			if upxCount < 2 {
				continue
			}
		} else if upxCount == 0 {
			continue
		}
		chpx, _ := wordStyleUPX(entry, upx)
		if word6 {
			styles[i].oldChpx = chpx
			continue
		}
		character := scanWordCharacterProperties(chpx, nil, wordCharacterProperties{})
		styles[i].size, styles[i].font = character.size, character.font
		styles[i].foreground = character.foreground
	}
	result := make([]wordStyle, count)
	for i := range styles {
		result[i].kind = styles[i].kind
		var inheritedTabs [][]tabChange
		var inheritedChpx [][]byte
		// Limit the walk for cyclic or deeply nested styles in malformed files.
		for parent, depth := i, 0; parent < count && depth < 64; depth++ {
			style := styles[parent]
			if style.kind != result[i].kind {
				break
			}
			result[i].spacing.inherit(style.spacing)
			result[i].pagination.inherit(style.pagination)
			result[i].paragraphRules.inherit(style.paragraphRules)
			result[i].paragraphIndents.inherit(style.paragraphIndents)
			result[i].list.inherit(style.list)
			if result[i].alignment == "" {
				result[i].alignment = style.alignment
			}
			if len(style.oldChpx) != 0 {
				inheritedChpx = append(inheritedChpx, style.oldChpx)
			}
			if len(style.tabChanges) != 0 {
				inheritedTabs = append(inheritedTabs, style.tabChanges)
			}
			if result[i].size == 0 {
				result[i].size = style.size
			}
			if result[i].font == 0 {
				result[i].font = style.font
			}
			if result[i].foreground.A == 0 {
				result[i].foreground = style.foreground
			}
			parent = int(style.parent)
		}
		for j := len(inheritedTabs) - 1; j >= 0; j-- {
			result[i].tabs = applyTabChanges(result[i].tabs, inheritedTabs[j])
		}
		if word6 {
			var ch wordCharacterProperties
			for j := len(inheritedChpx) - 1; j >= 0; j-- {
				ch = scanWord6CharacterProperties(inheritedChpx[j], ch)
			}
			result[i].size, result[i].font = ch.size, ch.font
			result[i].foreground, result[i].emphasis = ch.foreground, ch.emphasis
		}
	}
	return result
}

// An LPUpx is padded to a two-byte boundary before the next LPUpx.
func wordStyleUPX(entry []byte, start int) ([]byte, int) {
	if start+2 > len(entry) {
		return nil, len(entry)
	}
	length := int(binary.LittleEndian.Uint16(entry[start:]))
	end := start + 2 + length
	if end > len(entry) {
		return nil, len(entry)
	}
	return entry[start+2 : end], end + length%2
}
