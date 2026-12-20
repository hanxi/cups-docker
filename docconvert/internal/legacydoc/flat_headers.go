package legacydoc

import (
	"context"
	"encoding/binary"
	"fmt"
	"math/bits"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"
)

func (d *document) readFlatWordHeaders(ctx context.Context, data []byte, sections []Section, word1 bool) error {
	if d.ccpHdd == 0 {
		return nil
	}
	dopSlot := 0x112
	if word1 {
		dopSlot = 0x106
	}
	dop, err := flatWordTable(data, dopSlot)
	if err != nil {
		return err
	}
	facingPages := len(dop) != 0 && dop[0]&1 != 0

	plc, err := flatWordTable(data, 0x9a)
	if err != nil {
		return err
	}
	count := 0
	for _, section := range sections {
		count += bits.OnesCount8(section.word6Headers & 0x3f)
	}
	if count == 0 {
		return nil
	}
	if len(plc)%4 != 0 || len(plc)/4 < count+1 || binary.LittleEndian.Uint32(plc) != 0 {
		return fmt.Errorf("%w: invalid early Word header story table", extraction.ErrMalformedDocument)
	}

	position := func(i int) uint32 { return binary.LittleEndian.Uint32(plc[4*i:]) }
	for i := 1; i < len(plc)/4; i++ {
		limit := uint32(d.ccpHdd)
		if i+1 == len(plc)/4 && i > count {
			limit += 4 // The final unused sentinel can extend past the story.
		}
		if at := position(i); at < position(i-1) || at > limit {
			return fmt.Errorf("%w: invalid early Word header story range", extraction.ErrMalformedDocument)
		}
	}

	index, offset := 0, d.ccpText+d.ccpFtn
	for i := range sections {
		page := &sections[i]
		page.FacingPages = facingPages
		for slot := range headerStoriesPerSection {
			if page.word6Headers&(1<<slot) == 0 {
				if i > 0 {
					page.Furniture[slot] = sections[i-1].Furniture[slot]
				}
				continue
			}
			start, end := offset+int(position(index)), offset+int(position(index+1))
			index++
			// A second paragraph mark terminates a populated header story.
			// Remove it without losing the line ending of the printable text.
			if end-start >= 4 && d.text[end-4] == '\r' && d.text[end-3] == '\n' &&
				d.text[end-2] == '\r' && d.text[end-1] == '\n' {
				end -= 2
			}
			if start == end || end-start == 2 && d.text[start] == '\r' && d.text[start+1] == '\n' {
				continue // This slot explicitly clears an inherited story.
			}
			blocks, err := d.paragraphs(ctx, start, end, true, false)
			if err != nil {
				return fmt.Errorf("early Word header or footer: %w", err)
			}
			page.Furniture[slot] = blocks
		}
	}
	return nil
}
