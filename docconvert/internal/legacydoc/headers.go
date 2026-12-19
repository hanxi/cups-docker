package legacydoc

import (
	"context"
	"encoding/binary"
	"fmt"
	"math/bits"
	"strings"
)

const (
	EvenHeader = iota
	OddHeader
	EvenFooter
	OddFooter
	FirstHeader
	FirstFooter
	headerStoriesPerSection
)

const (
	NoteSeparator = iota
	NoteContinuationSeparator
	NoteContinuationNotice
	noteStoryCount
)

// NoteStories holds the document-wide separator and notice stories for
// footnotes and endnotes, respectively.
type NoteStories [2][noteStoryCount]NoteDecoration

type NoteDecoration struct {
	Custom bool
	Rule   rune // U+0003 is a short separator; U+0004 is a continuation rule.
	Blocks []Block
}

// These markers are only introduced by the header field decoder. Literal
// control characters in the Word text are discarded by the paragraph reader.
const (
	PageNumberMarker = '\x02'
	PageCountMarker  = '\x03'
	ArabicPageMarker = '\x04'
)

func (d *document) readHeaders(ctx context.Context, sections []Section) error {
	if d.ccpHdd == 0 {
		return nil
	}
	if d.word6 {
		return d.readWord6Headers(ctx, sections)
	}
	const separatorStories = 2 * noteStoryCount
	const wordSize = 4
	count := separatorStories + len(sections)*headerStoriesPerSection
	if len(d.headerTable) != (count+2)*wordSize {
		return fmt.Errorf("%w: header story count", ErrUnsupportedLayout)
	}
	position := func(i int) int { return int(binary.LittleEndian.Uint32(d.headerTable[wordSize*i:])) }
	if position(0) != 0 || position(count) != d.ccpHdd-1 {
		return fmt.Errorf("%w: header story bounds", ErrUnsupportedLayout)
	}
	// Word can leave stale story offsets after deleting all header content.
	// If the entire header document is its final paragraph mark, no offset
	// can refer to a printable header or a note separator.
	if d.ccpHdd == 1 {
		if d.text[d.ccpText+d.ccpFtn] != '\r' {
			return fmt.Errorf("%w: invalid empty header document guard", ErrUnsupportedLayout)
		}
		return nil
	}
	var notes NoteStories
	for i := range count {
		start, end := position(i), position(i+1)
		if start < 0 || end < start || end >= d.ccpHdd {
			return fmt.Errorf("%w: header story range", ErrUnsupportedLayout)
		}
		if i < separatorStories {
			if err := d.readNoteDecoration(ctx, &notes, i, start, end); err != nil {
				return err
			}
			continue
		}
		section, slot := (i-separatorStories)/headerStoriesPerSection, (i-separatorStories)%headerStoriesPerSection
		page := &sections[section]
		page.FacingPages = d.facingPages
		if start == end {
			if section > 0 {
				page.Furniture[slot] = sections[section-1].Furniture[slot]
			}
			continue
		}
		blocks, err := d.headerBlocks(ctx, start, end)
		if err != nil {
			return err
		}
		page.Furniture[slot] = blocks
	}
	for i := range sections {
		sections[i].NoteStories = &notes
	}
	return nil
}

func (d *document) readWord6Headers(ctx context.Context, sections []Section) error {
	// The DOP flags select the note separators stored before the section
	// header and footer stories. Each section records only its own stories.
	var noteFlags byte
	if len(d.noteDop) >= 2 {
		noteFlags = d.noteDop[1] & 0x3F
	}
	count := bits.OnesCount8(noteFlags)
	for _, section := range sections {
		count += bits.OnesCount8(section.word6Headers & 0x3F)
	}
	position := func(i int) int64 {
		return int64(binary.LittleEndian.Uint32(d.headerTable[4*i:]))
	}
	if len(d.headerTable) != 4*(count+1) && len(d.headerTable) != 4*(count+2) {
		return fmt.Errorf("%w: Word 6 header story count", ErrUnsupportedLayout)
	}
	last := position(count)
	if position(0) != 0 || last != int64(d.ccpHdd-1) && last != int64(d.ccpHdd) {
		return fmt.Errorf("%w: Word 6 header story bounds", ErrUnsupportedLayout)
	}
	for index := range count {
		if position(index) > position(index+1) || position(index+1) > last {
			return fmt.Errorf("%w: Word 6 header story range", ErrUnsupportedLayout)
		}
	}
	var notes NoteStories
	index := 0
	for slot := range 2 * noteStoryCount {
		if noteFlags&(1<<slot) != 0 {
			if err := d.readNoteDecoration(ctx, &notes, slot, int(position(index)), int(position(index+1))); err != nil {
				return err
			}
			index++
		}
	}
	for i := range sections {
		page := &sections[i]
		page.NoteStories = &notes
		page.FacingPages = d.facingPages
		for slot := range headerStoriesPerSection {
			if page.word6Headers&(1<<slot) == 0 {
				if i > 0 {
					page.Furniture[slot] = sections[i-1].Furniture[slot]
				}
				continue
			}
			start, end := int(position(index)), int(position(index+1))
			index++
			if start == end {
				continue
			}
			blocks, err := d.headerBlocks(ctx, start, end)
			if err != nil {
				return err
			}
			page.Furniture[slot] = blocks
		}
	}
	return nil
}

func (d *document) readNoteDecoration(ctx context.Context, stories *NoteStories, slot, start, end int) error {
	if start == end || len(d.noteStories) == 0 {
		return nil
	}
	offset := d.ccpText + d.ccpFtn
	start, end = start+offset, end+offset
	if d.text[end-1] != '\r' {
		return fmt.Errorf("%w: invalid note separator story guard", ErrUnsupportedLayout)
	}
	end--
	decoration := &stories[slot/noteStoryCount][slot%noteStoryCount]
	decoration.Custom = true
	if start == end || end-start == 1 && d.text[start] == '\r' {
		return nil
	}
	if marker := d.text[start]; (marker == '\x03' || marker == '\x04') &&
		(end-start == 1 || end-start == 2 && d.text[start+1] == '\r') {
		decoration.Rule = marker
		return nil
	}
	for _, ch := range d.text[start:end] {
		if ch == '\x03' || ch == '\x04' {
			return fmt.Errorf("%w: mixed text and a Word note rule", ErrUnsupportedLayout)
		}
	}
	blocks, err := d.paragraphs(ctx, start, end, false, false)
	if err != nil {
		return fmt.Errorf("Word note separator or notice: %w", err)
	}
	decoration.Blocks = blocks
	return nil
}

func (d *document) headerBlocks(ctx context.Context, start, end int) ([]Block, error) {
	offset := d.ccpText + d.ccpFtn
	start, end = start+offset, end+offset
	if end-start < 2 || d.text[end-1] != '\r' || d.text[end-2] != '\r' {
		return nil, fmt.Errorf("%w: invalid header paragraph guard", ErrUnsupportedLayout)
	}
	// One empty paragraph explicitly clears an inherited story.
	if end-start == 2 {
		return nil, nil
	}
	blocks, err := d.paragraphs(ctx, start, end-1, true, false)
	if err != nil {
		return nil, fmt.Errorf("Word header or footer: %w", err)
	}
	return blocks, nil
}

func pageField(code []rune) (rune, error) {
	fields := strings.Fields(strings.ToUpper(string(code)))
	if len(fields) == 0 || fields[0] != "PAGE" && fields[0] != "NUMPAGES" {
		return 0, nil
	}
	var arabic bool
	for switches := fields[1:]; len(switches) > 0; switches = switches[2:] {
		if len(switches) < 2 || switches[0] != "\\*" || switches[1] != "MERGEFORMAT" && switches[1] != "ARABIC" {
			return 0, fmt.Errorf("%w: page numbering field switches", ErrUnsupportedLayout)
		}
		arabic = arabic || switches[1] == "ARABIC"
	}
	if fields[0] == "PAGE" {
		if arabic {
			return ArabicPageMarker, nil
		}
		return PageNumberMarker, nil
	}
	return PageCountMarker, nil
}
