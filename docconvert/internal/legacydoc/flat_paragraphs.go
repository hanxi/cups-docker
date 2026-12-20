package legacydoc

import (
	"encoding/binary"
	"fmt"
	"sort"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"
)

func (d *document) readFlatParagraphs(data []byte) error {
	var err error
	d.bteFc, d.btePn, err = flatWordFormattingPages(data, 0xa6)
	if err != nil {
		return err
	}

	sheet, err := flatWordTable(data, 0x5e)
	if err != nil {
		return err
	}
	d.flatParagraphStyles, err = flatWordParaStyles(sheet, d.flatWord1)
	return err
}

func (d *document) flatParagraphAt(cp int) (paraProps, error) {
	normal := d.flatParagraphStyles[0]
	if len(d.btePn) == 0 {
		return normal, nil
	}
	// A fast save can move the paragraph's text and leave its formatting
	// with the mark at the end. Resolve the run using that mark's file offset.
	for cp+1 < len(d.text) {
		ch := d.text[cp]
		if ch == '\r' || ch == '\f' || ch == '\x07' {
			break
		}
		cp++
	}
	fc, ok := d.fcOf(cp)
	if !ok {
		return normal, nil
	}
	page := sort.Search(len(d.bteFc), func(i int) bool { return d.bteFc[i] > uint32(fc) }) - 1
	if page < 0 || page >= len(d.btePn) {
		return normal, nil
	}
	offset := int(d.btePn[page]) * fkpSize
	fkp := d.stream[offset : offset+fkpSize]
	count := int(fkp[fkpSize-1])
	tableEnd := 4*(count+1) + count
	if count == 0 || tableEnd > fkpSize-1 {
		return paraProps{}, fmt.Errorf("%w: invalid early Word paragraph page runs", extraction.ErrMalformedDocument)
	}
	le := binary.LittleEndian
	start, end := le.Uint32(fkp), le.Uint32(fkp[4*count:])
	if uint32(fc) < start || uint32(fc) >= end {
		return normal, nil
	}
	run := sort.Search(count, func(i int) bool { return le.Uint32(fkp[4*(i+1):]) > uint32(fc) })
	if run == count {
		return normal, nil
	}
	record := 2 * int(fkp[4*(count+1)+run])
	if record == 0 {
		return normal, nil
	}
	if record < tableEnd || record >= fkpSize-1 {
		return paraProps{}, fmt.Errorf("%w: invalid early Word paragraph properties offset", extraction.ErrMalformedDocument)
	}
	size := 2 * int(fkp[record])
	if size < 7 || record+1+size > fkpSize-1 {
		return paraProps{}, fmt.Errorf("%w: invalid early Word paragraph properties length", extraction.ErrMalformedDocument)
	}
	p := d.flatParagraphStyles[fkp[record+1]]
	return readFlatParaSprms(p, fkp[record+8:record+1+size])
}

// The old style sheet has parallel Pascal arrays. Only the paragraph
// array and base-style links affect these paragraph properties.
func flatWordParaStyles(data []byte, word1 bool) (*[256]paraProps, error) {
	resolved := new([256]paraProps)
	for _, style := range []byte{242, 243} { // Footer and Header.
		resolved[style].tabs = []TabStop{{4320, TabCenter}, {8640, TabRight}}
	}
	if len(data) == 0 {
		return resolved, nil
	}
	bad := fmt.Errorf("%w: invalid early Word style sheet", extraction.ErrMalformedDocument)
	le := binary.LittleEndian
	if len(data) < 2 || le.Uint16(data) > 255 {
		return nil, bad
	}
	standard := byte(le.Uint16(data))
	data = data[2:]
	var characters, paragraphs []byte
	for i := range 3 {
		if len(data) < 2 {
			return nil, bad
		}
		n := int(le.Uint16(data))
		if n < 2 || n > len(data) {
			return nil, bad
		}
		if i == 1 {
			characters = data[2:n]
		}
		if i == 2 {
			paragraphs = data[2:n]
		}
		data = data[n:]
	}
	if len(data) < 2 {
		return nil, bad
	}
	count := int(le.Uint16(data))
	links := data[2:]
	if count > 256 || len(links) < 2*count && len(links)%2 != 0 {
		return nil, bad
	}
	var characterGroups, groups [256][]byte
	for i := 0; len(characters) > 0; i++ {
		if i >= 256 {
			return nil, bad
		}
		n := int(characters[0])
		characters = characters[1:]
		if n == 255 {
			continue
		}
		if n > len(characters) {
			return nil, bad
		}
		characterGroups[byte(i)-standard] = characters[:n]
		characters = characters[n:]
	}
	for i := 0; len(paragraphs) > 0; i++ {
		if i >= 256 {
			return nil, bad
		}
		n := int(paragraphs[0])
		paragraphs = paragraphs[1:]
		if n == 0 || n == 255 {
			continue
		}
		if n < 7 || n > len(paragraphs) {
			return nil, bad
		}
		groups[byte(i)-standard] = paragraphs[7:n]
		paragraphs = paragraphs[n:]
	}

	var state [256]uint8
	var resolve func(byte) error
	resolve = func(style byte) error {
		index := int(style + standard)
		if index >= count || state[style] == 2 {
			return nil
		}
		if state[style] == 1 {
			return bad
		}
		state[style] = 1
		// Some Word 2 writers omit trailing links even for styles with
		// their own character and paragraph records. Keep those records
		// and treat the missing base as the nil style.
		base := byte(222)
		if offset := 2*index + 1; offset < len(links) {
			base = links[offset]
		}
		p := resolved[style]
		if base != style && base != 222 {
			if err := resolve(base); err != nil {
				return err
			}
			parent := resolved[base]
			if len(p.tabs) == 0 {
				p.tabs = parent.tabs
			}
			p.spacing = parent.spacing
			p.pagination = parent.pagination
			p.alignment = parent.alignment
			p.leftIndent, p.rightIndent, p.firstLineIndent = parent.leftIndent, parent.rightIndent, parent.firstLineIndent
			p.topRule, p.bottomRule = parent.topRule, parent.bottomRule
			p.fontSize, p.font, p.emphasis = parent.fontSize, parent.font, parent.emphasis
		}
		ch := applyFlatWordCharacter(characterGroups[style], word1, wordCharacterProperties{
			size: p.fontSize, font: p.font, emphasis: p.emphasis,
		})
		p.fontSize, p.font, p.emphasis = ch.size, ch.font, ch.emphasis
		var err error
		resolved[style], err = readFlatParaSprms(p, groups[style])
		state[style] = 2
		return err
	}
	for i := range count {
		if err := resolve(byte(i) - standard); err != nil {
			return nil, err
		}
	}
	return resolved, nil
}

func readFlatParaSprms(p paraProps, data []byte) (paraProps, error) {
	le := binary.LittleEndian
	for len(data) > 0 {
		code := data[0]
		data = data[1:]
		var size int
		switch code {
		case 0, 52:
			continue
		case 2, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 24, 25, 29, 37, 44, 50, 51:
			size = 1
		case 16, 17, 18, 19, 20, 21, 22, 26, 27, 28, 30, 31, 32, 33, 34, 35, 36, 38, 39, 40, 41, 42, 43, 45, 46, 47, 48, 49:
			size = 2
		case 3, 15, 23:
			if len(data) == 0 {
				return p, fmt.Errorf("%w: truncated early Word paragraph property", extraction.ErrMalformedDocument)
			}
			size = 1 + int(data[0])
		default:
			// Some early documents store additional table and drawing
			// modifiers. Their lengths vary, so stop at the first unknown one.
			return p, nil
		}
		if size > len(data) {
			return p, fmt.Errorf("%w: truncated early Word paragraph operand", extraction.ErrMalformedDocument)
		}
		operand := data[:size]
		data = data[size:]
		switch code {
		case 5:
			switch operand[0] {
			case 1:
				p.alignment = "center"
			case 2:
				p.alignment = "right"
			default:
				p.alignment = ""
			}
		case 7:
			p.pagination.override(keepParagraphLines, operand[0] != 0)
		case 8:
			p.pagination.override(keepWithFollowingParagraph, operand[0] != 0)
		case 9:
			p.pagination.override(startParagraphOnNewPage, operand[0] != 0)
		case 15, 23:
			if change, ok := readTabChange(operand[1:], false); ok {
				p.tabs = applyTabChanges(p.tabs, []tabChange{change})
			}
		case 16:
			p.rightIndent = int16(le.Uint16(operand))
		case 17:
			p.leftIndent = int16(le.Uint16(operand))
		case 19:
			p.firstLineIndent = int16(le.Uint16(operand))
		case 20:
			p.spacing.line = LineSpacing{Amount: int16(le.Uint16(operand)), Set: true}
		case 21:
			p.spacing.before, p.spacing.hasBefore = le.Uint16(operand), true
		case 22:
			p.spacing.after, p.spacing.hasAfter = le.Uint16(operand), true
		case 30:
			p.topRule = flatWordRule10(le.Uint16(operand))
		case 32:
			p.bottomRule = flatWordRule10(le.Uint16(operand))
		case 38:
			p.topRule = flatWordRule(le.Uint16(operand))
		case 40:
			p.bottomRule = flatWordRule(le.Uint16(operand))
		case 51:
			p.pagination.override(controlWidowsAndOrphans, operand[0] != 0)
		}
	}
	return p, nil
}
