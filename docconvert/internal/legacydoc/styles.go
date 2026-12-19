package legacydoc

import "encoding/binary"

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
	after    uint16
	hasAfter bool
	line     LineSpacing
}

func (s *paragraphSpacing) inherit(parent paragraphSpacing) {
	if !s.hasAfter {
		s.after, s.hasAfter = parent.after, parent.hasAfter
	}
	if !s.line.Set {
		s.line = parent.line
	}
}

// wordStyleSpacing resolves paragraph spacing from the Word 97 stylesheet.
func wordStyleSpacing(table []byte) []paragraphSpacing {
	const noParent = 0xfff
	le := binary.LittleEndian
	if len(table) < 6 {
		return nil
	}
	headerEnd := 2 + int(le.Uint16(table))
	count, baseSize := int(le.Uint16(table[2:])), int(le.Uint16(table[4:]))
	if headerEnd < 6 || headerEnd > len(table) || count >= 0xffe || (baseSize != 10 && baseSize != 18) {
		return nil
	}
	type paragraphStyle struct {
		parent  uint16
		spacing paragraphSpacing
	}
	styles := make([]paragraphStyle, count)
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
		if len(entry) < baseSize+4 || le.Uint16(entry[2:])&15 != 1 {
			continue
		}
		// The UTF-16 name is length-prefixed and NUL-terminated.
		upx := baseSize + 4 + 2*int(le.Uint16(entry[baseSize:]))
		if upx+4 > len(entry) {
			continue
		}
		length = int(le.Uint16(entry[upx:]))
		if length < 2 || upx+2+length > len(entry) {
			continue
		}
		props := scanParaSprms(entry[upx+4 : upx+2+length])
		styles[i] = paragraphStyle{parent: le.Uint16(entry[2:]) >> 4, spacing: props.spacing}
	}
	result := make([]paragraphSpacing, count)
	for i := range styles {
		// Limit the walk for cyclic or deeply nested styles in malformed files.
		for parent, depth := i, 0; parent < count && depth < 64; depth++ {
			style := styles[parent]
			result[i].inherit(style.spacing)
			if result[i].hasAfter && result[i].line.Set {
				break
			}
			parent = int(style.parent)
		}
	}
	return result
}
