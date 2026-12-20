package legacydoc

import (
	"encoding/binary"
	"fmt"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"
)

func flatWordTable(data []byte, slot int) ([]byte, error) {
	le := binary.LittleEndian
	offset, length := le.Uint32(data[slot:]), uint32(le.Uint16(data[slot+4:]))
	if length == 0 {
		return nil, nil
	}
	if offset < flatWordHeaderSize || uint64(offset)+uint64(length) > uint64(len(data)) {
		return nil, fmt.Errorf("%w: invalid early Word table at FIB slot %#x", extraction.ErrMalformedDocument, slot)
	}
	return data[offset : offset+length], nil
}

func flatWordSections(data []byte, bodyLength int, word1 bool) ([]sectionRange, error) {
	le := binary.LittleEndian
	base := defaultSection()
	base.StartingNumber = 1
	if word1 {
		dop, err := flatWordTable(data, 0x106)
		if err != nil {
			return nil, err
		}
		if len(dop) != 0 {
			if len(dop) < 24 {
				return nil, fmt.Errorf("%w: truncated Word 1 document properties", extraction.ErrMalformedDocument)
			}
			base.Height = float64(le.Uint16(dop[10:])) / 20
			base.Width = float64(le.Uint16(dop[12:])) / 20
			base.Top = float64(int16(le.Uint16(dop[14:]))) / 20
			base.Left = float64(le.Uint16(dop[16:])) / 20
			base.Bottom = float64(int16(le.Uint16(dop[18:]))) / 20
			base.Right = float64(le.Uint16(dop[20:])) / 20
			base.Left += float64(le.Uint16(dop[22:])) / 20
		}
	}

	plc, err := flatWordTable(data, 0x7c)
	if err != nil {
		return nil, err
	}
	if len(plc) == 0 {
		if err := readSectionProperties(&base, nil, true); err != nil {
			return nil, err
		}
		return []sectionRange{{end: bodyLength, page: base}}, nil
	}
	if len(plc) < 14 || (len(plc)-4)%10 != 0 || le.Uint32(plc) != 0 {
		return nil, fmt.Errorf("%w: invalid early Word section table", extraction.ErrMalformedDocument)
	}

	count := (len(plc) - 4) / 10
	ranges := make([]sectionRange, 0, count)
	for i := range count {
		start, end := le.Uint32(plc[4*i:]), le.Uint32(plc[4*(i+1):])
		// The final CP can extend into the following stories.
		if i == count-1 {
			end = min(end, uint32(bodyLength))
		}
		if end < start || end > uint32(bodyLength) {
			return nil, fmt.Errorf("%w: invalid early Word section range", extraction.ErrMalformedDocument)
		}
		desc := plc[4*(count+1)+6*i:]
		offset := le.Uint32(desc[2:])
		page := base
		var properties []byte
		if offset != 0xffffffff {
			if offset < flatWordHeaderSize || uint64(offset) >= uint64(len(data)) {
				return nil, fmt.Errorf("%w: invalid early Word section properties offset", extraction.ErrMalformedDocument)
			}
			n := int(data[offset])
			if n > len(data)-int(offset)-1 {
				return nil, fmt.Errorf("%w: truncated early Word section properties", extraction.ErrMalformedDocument)
			}
			properties = data[int(offset)+1 : int(offset)+1+n]
		}
		if err := readFlatWordSectionProperties(&page, properties); err != nil {
			return nil, err
		}
		ranges = append(ranges, sectionRange{start: int(start), end: int(end), page: page})
	}
	if ranges[len(ranges)-1].end != bodyLength {
		return nil, fmt.Errorf("%w: early Word sections do not cover body", extraction.ErrMalformedDocument)
	}
	return ranges, nil
}

// The early one-byte section opcodes 115–145 are numbered 25 below the
// corresponding Word 6 opcodes. Translate the supported operands so both
// formats use the same page and column validation.
func readFlatWordSectionProperties(page *Section, properties []byte) error {
	var word6 []byte
	var gutter uint32
	left := uint32(page.Left * 20)
	for len(properties) > 0 {
		code := properties[0]
		properties = properties[1:]
		var size int
		switch code {
		case 0:
			continue // Padding.
		case 117, 118, 121, 122, 125, 126, 127, 128, 133, 134, 137, 138:
			size = 1
		case 115, 116, 119, 120, 123, 124, 129, 130, 131, 132, 135, 136, 139, 140, 141, 142, 143, 144, 145:
			size = 2
		default:
			return fmt.Errorf("%w: early Word section property %d", ErrUnsupportedLayout, code)
		}
		if len(properties) < size {
			return fmt.Errorf("%w: truncated early Word section operand", extraction.ErrMalformedDocument)
		}
		operand := properties[:size]
		properties = properties[size:]
		switch code {
		case 117, 118, 119, 120, 122, 125, 126, 128, 131, 132, 136, 137, 139, 140, 141, 142, 143, 144:
			if code == 141 {
				left = uint32(binary.LittleEndian.Uint16(operand))
			}
			word6 = append(word6, code+25)
			word6 = append(word6, operand...)
		case 145:
			gutter = uint32(binary.LittleEndian.Uint16(operand))
		}
	}
	if gutter != 0 {
		if left+gutter > 65535 {
			return ErrUnsupportedLayout
		}
		word6 = append(word6, 166) // sprmSDxaLeft
		word6 = binary.LittleEndian.AppendUint16(word6, uint16(left+gutter))
	}
	return readSectionProperties(page, word6, true)
}
