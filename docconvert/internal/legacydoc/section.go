package legacydoc

import (
	"encoding/binary"
	"errors"
	"math"
)

// Section carries physical page geometry in PDF points. Break is the Word
// section-break kind: continuous (0), new page (2), even (3), or odd (4).
// Negative top and bottom margins are fixed at their absolute values.
type Section struct {
	Width, Height                  float64
	Left, Right, Top, Bottom       float64
	Break                          int
	Columns                        []Column
	NoColumnBalance                bool
	Blocks                         []Block
	HeaderDistance, FooterDistance float64
	FirstPage, FacingPages         bool
	RestartNumber                  bool
	StartingNumber                 int64
	NumberFormat                   byte
	Furniture                      [6][]Block
	NoteStories                    *NoteStories
	FlushEndnotes                  bool
	footnote, endnote              noteSettings
	suppressEndnotes               bool
	word6Headers                   byte
}

// Column describes the printable interval of a text column, in PDF points.
type Column struct {
	Left, Width float64
}

const maxWordColumns = 44

type sectionRange struct {
	start, end int
	page       Section
}

func hasWordColumns(span sectionRange) bool {
	return len(span.page.Columns) > 1
}

func defaultSection() Section {
	return Section{Width: 612, Height: 792, Left: 90, Right: 90, Top: 72, Bottom: 72, Break: 2, HeaderDistance: 36, FooterDistance: 36, footnote: noteSettings{position: 1}, endnote: noteSettings{format: 2}}
}

func parseSections(word, plc []byte, length int, word6 bool) ([]sectionRange, error) {
	if len(plc) < 20 || (len(plc)-4)%16 != 0 || length < 0 || binary.LittleEndian.Uint32(plc) != 0 {
		return nil, errors.New("invalid legacy Word section table")
	}
	count := (len(plc) - 4) / 16
	ranges := make([]sectionRange, 0, count)
	for i := range count {
		start := int(binary.LittleEndian.Uint32(plc[4*i:]))
		end := int(binary.LittleEndian.Uint32(plc[4*(i+1):]))
		if i == count-1 {
			end = min(end, length)
		}
		if start < 0 || end < start || end > length {
			return nil, errors.New("invalid legacy Word section range")
		}
		descriptor := plc[4*(count+1)+12*i:]
		location := binary.LittleEndian.Uint32(descriptor[2:])
		page := defaultSection()
		if location != 0xffffffff {
			if uint64(location)+2 > uint64(len(word)) {
				return nil, errors.New("invalid legacy Word section properties location")
			}
			offset := int(location)
			size := int(binary.LittleEndian.Uint16(word[offset:]))
			if size > len(word)-offset-2 {
				return nil, errors.New("truncated legacy Word section properties")
			}
			if err := readSectionProperties(&page, word[offset+2:offset+2+size], word6); err != nil {
				return nil, err
			}
		}
		ranges = append(ranges, sectionRange{start: start, end: end, page: page})
	}
	if ranges[len(ranges)-1].end != length {
		return nil, errors.New("legacy Word section table does not cover the document")
	}
	return ranges, nil
}

func readSectionProperties(page *Section, properties []byte, word6 bool) error {
	var landscape bool
	var unequal, columnRules, columnRTL bool
	columns, gap := 1, 36.0
	var widths, gaps [maxWordColumns]float64
	for len(properties) > 0 {
		var op uint16
		var operand []byte
		var size int
		if word6 {
			operand = properties[1:]
			var ok bool
			op, size, ok = word6SectionOperand(properties[0], operand)
			if !ok {
				return ErrUnsupportedLayout
			}
		} else {
			if len(properties) < 3 {
				return errors.New("truncated legacy Word section SPRM")
			}
			op = binary.LittleEndian.Uint16(properties)
			operand = properties[2:]
			sizes := [...]int{1, 1, 2, 4, 2, 2, 0, 3}
			size = sizes[op>>13]
			if size == 0 {
				size = 1 + int(operand[0])
			}
		}
		if len(operand) < size {
			return errors.New("truncated legacy Word section SPRM operand")
		}
		switch op {
		case 0x3005: // sprmSFEvenlySpaced
			unequal = operand[0] == 0
		case 0x3009: // sprmSBkc
			page.Break = int(operand[0])
			if page.Break == 1 || page.Break > 4 {
				return ErrUnsupportedLayout
			}
		case 0x300A:
			page.FirstPage = operand[0] != 0
		case 0x300E:
			page.NumberFormat = operand[0]
		case 0x3011:
			page.RestartNumber = operand[0] != 0
		case 0x3012:
			page.suppressEndnotes = operand[0] == 0
		case 0x3014:
			if word6 {
				page.word6Headers = operand[0]
			}
		case 0x303B:
			page.footnote.position = operand[0]
		case 0x303C:
			page.footnote.restart = operand[0]
		case 0x303E:
			page.endnote.restart = operand[0]
		case 0x503F:
			page.footnote.offset = int(binary.LittleEndian.Uint16(operand)) - 1
		case 0x5040:
			page.footnote.format = binary.LittleEndian.Uint16(operand)
		case 0x5041:
			page.endnote.offset = int(binary.LittleEndian.Uint16(operand)) - 1
		case 0x5042:
			page.endnote.format = binary.LittleEndian.Uint16(operand)
		case 0x501C:
			page.StartingNumber = int64(binary.LittleEndian.Uint16(operand))
		case 0x7044:
			n := binary.LittleEndian.Uint32(operand)
			if n > 2147483646 {
				return ErrUnsupportedLayout
			}
			page.StartingNumber = int64(n)
		case 0xB017:
			page.HeaderDistance = float64(binary.LittleEndian.Uint16(operand)) / 20
		case 0xB018:
			page.FooterDistance = float64(binary.LittleEndian.Uint16(operand)) / 20
		case 0x500B: // sprmSCcolumns, columns minus one
			columns = 1 + int(binary.LittleEndian.Uint16(operand))
			if columns > maxWordColumns {
				return ErrUnsupportedLayout
			}
		case 0x900C: // sprmSDxaColumns
			gap = float64(binary.LittleEndian.Uint16(operand)) / 20
		case 0xF203, 0xF204: // Column width or gap after a particular column.
			index := int(operand[0])
			value := float64(binary.LittleEndian.Uint16(operand[1:])) / 20
			if index >= maxWordColumns {
				return ErrUnsupportedLayout
			}
			if op == 0xF203 {
				widths[index] = value
			} else {
				gaps[index] = value
			}
		case 0x3019: // sprmSLBetween
			columnRules = operand[0] != 0
		case 0x3228: // sprmSFBiDi
			columnRTL = operand[0] != 0
		case 0x301D:
			landscape = operand[0] == 2
		case 0xB01F:
			page.Width = float64(binary.LittleEndian.Uint16(operand)) / 20
		case 0xB020:
			page.Height = float64(binary.LittleEndian.Uint16(operand)) / 20
		case 0xB021:
			page.Left = float64(binary.LittleEndian.Uint16(operand)) / 20
		case 0xB022:
			page.Right = float64(binary.LittleEndian.Uint16(operand)) / 20
		case 0x9023:
			page.Top = float64(int16(binary.LittleEndian.Uint16(operand))) / 20
		case 0x9024:
			page.Bottom = float64(int16(binary.LittleEndian.Uint16(operand))) / 20
		}
		properties = operand[size:]
	}
	if landscape && page.Width < page.Height {
		page.Width, page.Height = page.Height, page.Width
	}
	if page.Width < 36 || page.Height < 36 || page.Width > 3000 || page.Height > 3000 ||
		page.Left+page.Right >= page.Width || math.Abs(page.Top)+math.Abs(page.Bottom) >= page.Height {
		return ErrUnsupportedLayout
	}
	if columns > 1 {
		if columnRules || columnRTL {
			return ErrUnsupportedLayout
		}
		if !unequal {
			width := (page.Width - page.Left - page.Right - float64(columns-1)*gap) / float64(columns)
			for i := range columns {
				widths[i], gaps[i] = width, gap
			}
		}
		left := page.Left
		for i := range columns {
			if widths[i] <= 0 || left+widths[i] > page.Width-page.Right+.05 {
				return ErrUnsupportedLayout
			}
			page.Columns = append(page.Columns, Column{Left: left, Width: widths[i]})
			left += widths[i] + gaps[i]
		}
	}
	return nil
}

// Word 6/95 stores one-byte SPRM codes. Map supported properties to their
// modern equivalents while consuming the original operand widths.
func word6SectionOperand(code byte, operand []byte) (uint16, int, bool) {
	switch code {
	case 142:
		return 0x3009, 1, true // break kind
	case 143:
		return 0x300A, 1, true // title page
	case 144:
		return 0x500B, 2, true // column count
	case 145:
		return 0x900C, 2, true // default inter-column gap
	case 147:
		return 0x300E, 1, true // page number format
	case 150:
		return 0x3011, 1, true // restart page numbers
	case 151:
		return 0x3012, 1, true // show endnotes
	case 153:
		return 0x3014, 1, true // packed header flags
	case 156, 157:
		return 0xB017 + uint16(code-156), 2, true // header and footer distances
	case 161:
		return 0x501C, 2, true // starting page number
	case 162:
		return 0x301D, 1, true // orientation
	case 164, 165, 166, 167:
		return 0xB01F + uint16(code-164), 2, true // paper size and horizontal margins
	case 168, 169:
		return 0x9023 + uint16(code-168), 2, true // vertical margins
	case 131, 132, 138, 139, 146, 152, 158, 159:
		return 0, 1, true
	case 140, 141, 148, 149, 154, 155, 160, 170, 171:
		return 0, 2, true
	case 136, 137:
		return 0, 3, true
	case 163:
		return 0, 0, true
	case 133:
		if len(operand) > 0 {
			return 0, 1 + int(operand[0]), true
		}
	}
	return 0, 0, false
}
