package legacydoc

import (
	"context"
	"encoding/binary"
	"fmt"
	"sort"
	"unicode"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"
)

type NoteRef struct {
	Offset int // byte offset in the printable paragraph
	Note   *Note
}

type Note struct {
	Symbol      string
	Number      int64
	Format      byte
	Blocks      []Block
	BeneathText bool
	SectionEnd  bool
	Endnote     bool
}

type noteSettings struct {
	position, restart byte
	format            uint16
	offset            int
}

type noteStory struct {
	cp, start, end     int
	automatic, endnote bool
}

// MS-DOC PlcFtnRef/PlcEndRef: n+1 character positions followed by n
// two-byte FtnIdx values. Word 6/95 can omit the extra text-table sentinel
// used by Word 97 and later.
func (d *document) readNoteStory(table []byte, refField, textField, base, length int, endnote bool) error {
	read := func(field int, name string) ([]byte, error) {
		if field+8 > len(d.stream) {
			return nil, fmt.Errorf("%w: missing %s FIB field", extraction.ErrMalformedDocument, name)
		}
		return slice(table, int(binary.LittleEndian.Uint32(d.stream[field:])),
			int(binary.LittleEndian.Uint32(d.stream[field+4:])), name)
	}
	refs, err := read(refField, "note references")
	if err != nil {
		return err
	}
	stories, err := read(textField, "note stories")
	if err != nil {
		return err
	}
	n := (len(refs) - 4) / 6
	word6StoryTable := d.word6 && len(stories) == 4*(n+1)
	if n < 1 || len(refs) != 4+6*n || len(stories) != 4*(n+2) && !word6StoryTable || n > d.ccpText {
		return fmt.Errorf("%w: invalid Word note tables", extraction.ErrMalformedDocument)
	}
	position := func(data []byte, i int) uint32 { return binary.LittleEndian.Uint32(data[4*i:]) }
	last := position(stories, n)
	if position(stories, 0) != 0 || last != uint32(length-1) && !(word6StoryTable && last == uint32(length)) {
		return fmt.Errorf("%w: invalid Word note story bounds", extraction.ErrMalformedDocument)
	}
	for i := range n {
		cp, start, end := position(refs, i), position(stories, i), position(stories, i+1)
		if cp >= uint32(d.ccpText) || i > 0 && cp <= position(refs, i-1) || start >= end || end > last {
			return fmt.Errorf("%w: invalid Word note reference or story range", extraction.ErrMalformedDocument)
		}
		index := binary.LittleEndian.Uint16(refs[4*(n+1)+2*i:])
		d.noteStories = append(d.noteStories, noteStory{cp: int(cp), start: base + int(start), end: base + int(end), automatic: index != 0, endnote: endnote})
	}
	return nil
}

func (d *document) readNotes(ctx context.Context, sections []sectionRange) error {
	if len(d.noteStories) == 0 {
		return nil
	}
	sort.Slice(d.noteStories, func(i, j int) bool { return d.noteStories[i].cp < d.noteStories[j].cp })
	d.notes = make(map[int]*Note, len(d.noteStories))
	atDocumentEnd := true
	if len(d.noteDop) >= 55 {
		switch d.noteDop[54] & 3 {
		case 0:
			atDocumentEnd = false
		case 3:
		default:
			return fmt.Errorf("%w: endnote position", ErrUnsupportedLayout)
		}
	}
	for i := range sections {
		sections[i].page.FlushEndnotes = !atDocumentEnd && !sections[i].page.suppressEndnotes
	}
	sections[len(sections)-1].page.FlushEndnotes = true

	var index int
	var numbers [2]int
	lastSection := [2]int{-1, -1}
	for _, story := range d.noteStories {
		if err := ctx.Err(); err != nil {
			return err
		}
		for index+1 < len(sections) && story.cp >= sections[index].end {
			index++
		}
		if story.cp >= sections[index].end || index+1 < len(sections) && story.cp == sections[index].end-1 || d.notes[story.cp] != nil {
			return fmt.Errorf("%w: invalid Word note anchor", extraction.ErrMalformedDocument)
		}
		section := sections[index].page
		kind, settings := 0, section.footnote
		if story.endnote {
			kind, settings = 1, section.endnote
		}
		oldSettings := d.noteVersion <= 0xD9 && len(d.noteDop) >= 55
		if oldSettings {
			field := 2
			if story.endnote {
				field = 52
			} else {
				settings.position = d.noteDop[0] >> 5 & 3
			}
			opts := binary.LittleEndian.Uint16(d.noteDop[field:])
			settings.restart = byte(opts & 3)
			settings.offset = max(0, int(opts>>2)-1)
			if d.word6 && len(d.noteDop) >= 56 {
				formats := binary.LittleEndian.Uint16(d.noteDop[54:])
				settings.format = formats >> (2 + 4*kind) & 0xF
			} else if len(d.noteDop) >= 496 {
				settings.format = binary.LittleEndian.Uint16(d.noteDop[492+2*kind:])
			}
		}
		if !story.endnote && (settings.position > 2 || !oldSettings && settings.position == 0) {
			return fmt.Errorf("%w: footnote position", ErrUnsupportedLayout)
		}
		note := &Note{
			BeneathText: !story.endnote && settings.position == 2,
			SectionEnd:  !story.endnote && settings.position == 0,
			Endnote:     story.endnote,
		}
		mark := d.text[story.cp]
		if d.text[story.start] != mark || d.text[story.end-1] != '\r' {
			return fmt.Errorf("%w: Word note reference mark", ErrUnsupportedLayout)
		}
		if story.automatic {
			if mark != 0x02 || settings.restart > 1 || settings.format > 4 || settings.offset < 0 || settings.offset > 16382 {
				return fmt.Errorf("%w: Word note numbering", ErrUnsupportedLayout)
			}
			if settings.restart == 1 && lastSection[kind] != index {
				numbers[kind] = 0
			}
			numbers[kind]++
			lastSection[kind] = index
			number := numbers[kind]
			if settings.restart == 0 || oldSettings {
				number += settings.offset
			}
			note.Number, note.Format = int64(number), byte(settings.format)
		} else {
			if !unicode.IsGraphic(mark) || unicode.IsSpace(mark) || unicode.Is(unicode.Co, mark) {
				return fmt.Errorf("%w: custom Word note mark", ErrUnsupportedLayout)
			}
			note.Symbol = string(mark)
		}
		start := story.start + 1
		if d.text[start] == '\t' {
			start++
		}
		blocks, err := d.paragraphs(ctx, start, story.end, false, false)
		if err != nil {
			return err
		}
		for _, block := range blocks {
			if len(block.Cells) != 0 || !block.Image.Empty() || block.PageBreakBefore {
				return fmt.Errorf("%w: rich Word note content", ErrUnsupportedLayout)
			}
		}
		note.Blocks = blocks
		d.notes[story.cp] = note
	}
	return nil
}
