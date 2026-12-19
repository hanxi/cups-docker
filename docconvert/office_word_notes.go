package docconvert

import (
	"fmt"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
)

const (
	wordNoteSize      = 9.0
	wordNoteLine      = wordNoteSize * 1.45
	wordNoteSeparator = 9.0
	// The legacy page parser caps the height at 3,000 points.
	maxWordNoteLines = maxPages * 230
)

type wordNoteLayout struct {
	*layout
	pageNotes, continuation []string
	beneathText             bool
	continuedPage           bool
	sectionNotes, endnotes  []wordNote
	decorations             [2][3]wordNoteDecoration
}

type wordNoteDecoration struct {
	height float64
	rule   rune
	story  []wordStoryBlock
}

func (n *wordNoteLayout) configure(stories *legacydoc.NoteStories) error {
	for kind := range n.decorations {
		for slot := range n.decorations[kind] {
			style := wordNoteDecoration{}
			if stories != nil && stories[kind][slot].Custom {
				source := stories[kind][slot]
				style.rule = source.Rule
				var err error
				style.story, style.height, err = n.measureWordStory(source.Blocks, 0, 0, 0)
				if err != nil {
					return err
				}
			} else if slot != legacydoc.NoteContinuationNotice {
				style.rule = '\x03'
				if slot == legacydoc.NoteContinuationSeparator {
					style.rule = '\x04'
				}
			}
			if style.rule != 0 {
				style.height = wordNoteSeparator
			}
			n.decorations[kind][slot] = style
		}
	}
	return nil
}

type wordNote struct {
	note  *legacydoc.Note
	label string
}

type wordNoteMarker struct {
	wordNote
	start, end int
}

func (n *wordNoteLayout) paragraph(block legacydoc.Block) error {
	const size = 11.0
	const lineHeight = size * 1.45
	if len(block.Text) > maxText {
		return ErrOfficeTooLarge
	}
	if err := n.setFont(size); err != nil {
		return err
	}
	var decorated strings.Builder
	markers := make([]wordNoteMarker, 0, len(block.Notes))
	atoms := make(map[int]int, len(block.Notes))
	previous := 0
	for _, ref := range block.Notes {
		label := ref.Note.Symbol
		if label == "" {
			var err error
			label, err = wordPageNumber(ref.Note.Format, ref.Note.Number)
			if err != nil {
				return err
			}
		}
		decorated.WriteString(n.printableOfficeText(block.Text[previous:ref.Offset]))
		start := decorated.Len()
		decorated.WriteString(n.printableOfficeText(label))
		end := decorated.Len()
		atoms[start] = end
		markers = append(markers, wordNoteMarker{wordNote{ref.Note, label}, start, end})
		previous = ref.Offset
	}
	decorated.WriteString(n.printableOfficeText(block.Text[previous:]))
	text := decorated.String()
	if len(text) > maxText {
		return ErrOfficeTooLarge
	}
	width := n.width - n.left - n.right
	lines, err := n.wrapOfficeLines(text, width, atoms)
	if err != nil {
		return err
	}
	for _, span := range lines {
		count := 0
		for count < len(markers) && markers[count].start < span.end {
			count++
		}
		lineMarkers := markers[:count]
		markers = markers[count:]
		if err := n.reserveLine(lineHeight, lineMarkers); err != nil {
			return err
		}
		if err := n.setFont(size); err != nil {
			return err
		}
		x := n.left
		if block.Alignment == "center" || block.Alignment == "right" {
			measured, err := n.pdf.MeasureTextWidth(text[span.start:span.end])
			if err != nil {
				return err
			}
			offset := max(0, width-measured)
			if block.Alignment == "center" {
				offset /= 2
			}
			x += offset
		}
		previous = span.start
		for _, marker := range lineMarkers {
			plain := text[previous:marker.start]
			if err := n.line(plain, x, n.y, lineHeight); err != nil {
				return err
			}
			advance, err := n.pdf.MeasureTextWidth(text[previous:marker.end])
			if err != nil {
				return err
			}
			plainWidth, err := n.pdf.MeasureTextWidth(plain)
			if err != nil {
				return err
			}
			if err := n.setFont(8); err != nil {
				return err
			}
			if err := n.line(text[marker.start:marker.end], x+plainWidth, n.y-2.5, lineHeight); err != nil {
				return err
			}
			if err := n.setFont(size); err != nil {
				return err
			}
			x += advance
			previous = marker.end
		}
		if err := n.line(text[previous:span.end], x, n.y, lineHeight); err != nil {
			return err
		}
		n.y += lineHeight
	}
	return nil
}

func (n *wordNoteLayout) reserveLine(height float64, markers []wordNoteMarker) error {
	var notes []string
	var beneath bool
	for _, marker := range markers {
		switch {
		case marker.note.Endnote:
			n.endnotes = append(n.endnotes, marker.wordNote)
		case marker.note.SectionEnd:
			n.sectionNotes = append(n.sectionNotes, marker.wordNote)
		default:
			if len(notes) > 0 && marker.note.BeneathText != beneath {
				return fmt.Errorf("%w: mixed footnote positions on one line", legacydoc.ErrUnsupportedLayout)
			}
			beneath = marker.note.BeneathText
			lines, err := n.noteLines(marker.wordNote)
			if err != nil {
				return err
			}
			notes = append(notes, lines...)
			if len(notes) > maxWordNoteLines {
				return ErrOfficeTooLarge
			}
		}
	}
	if len(notes) == 0 {
		return n.ensureSpace(height)
	}
	n.skipWordPictures(height, false)
	// Finish any earlier continuation before starting the new note. The
	// reference line and at least the first line of its notes fit together.
	for len(n.continuation) > 0 || n.footnoteCapacity(height, len(notes)) == 0 {
		if len(n.pageNotes) == 0 && n.y == n.top {
			return fmt.Errorf("%w: no space for a footnote and its reference", legacydoc.ErrUnsupportedLayout)
		}
		if err := n.page(); err != nil {
			return err
		}
	}
	if len(n.pageNotes) != 0 && n.beneathText != beneath {
		return fmt.Errorf("%w: mixed footnote positions on one page", legacydoc.ErrUnsupportedLayout)
	}
	n.beneathText = beneath
	n.continuation = notes
	n.reserveFootnoteLines(n.footnoteCapacity(height, len(notes)))
	return nil
}

func (n *wordNoteLayout) footnoteSeparator() wordNoteDecoration {
	if n.continuedPage {
		return n.decorations[0][legacydoc.NoteContinuationSeparator]
	}
	return n.decorations[0][legacydoc.NoteSeparator]
}

func noteCapacity(space, noticeHeight float64, lineCount int) int {
	capacity := int(max(0, space) / wordNoteLine)
	if lineCount > capacity {
		capacity = int(max(0, space-noticeHeight) / wordNoteLine)
	}
	return min(capacity, lineCount)
}

func (n *wordNoteLayout) footnoteCapacity(bodyHeight float64, lineCount int) int {
	space := n.height - n.bottom - n.y - bodyHeight - n.pageNoteHeight
	if len(n.pageNotes) == 0 {
		space -= n.footnoteSeparator().height
	}
	return noteCapacity(space, n.decorations[0][legacydoc.NoteContinuationNotice].height, lineCount)
}

func (n *wordNoteLayout) reserveFootnoteLines(capacity int) {
	if len(n.pageNotes) == 0 {
		n.pageNoteHeight = n.footnoteSeparator().height
	}
	count := min(capacity, len(n.continuation))
	n.pageNotes = append(n.pageNotes, n.continuation[:count]...)
	n.continuation = n.continuation[count:]
	n.pageNoteHeight += float64(count) * wordNoteLine
	if len(n.continuation) > 0 {
		n.pageNoteHeight += n.decorations[0][legacydoc.NoteContinuationNotice].height
	}
}

func (n *wordNoteLayout) beginPage() error {
	if len(n.continuation) == 0 {
		return nil
	}
	n.continuedPage = true
	capacity := n.footnoteCapacity(0, len(n.continuation))
	if capacity == 0 {
		return fmt.Errorf("%w: no space for continued footnotes", legacydoc.ErrUnsupportedLayout)
	}
	n.reserveFootnoteLines(capacity)
	return nil
}

func (n *wordNoteLayout) drainContinuation() error {
	for len(n.continuation) != 0 {
		if err := n.page(); err != nil {
			return err
		}
	}
	return nil
}

func (n *wordNoteLayout) finishPages() error {
	if err := n.drainContinuation(); err != nil {
		return err
	}
	return n.flushPage()
}

func (n *wordNoteLayout) noteLines(note wordNote) ([]string, error) {
	var text strings.Builder
	text.WriteString(note.label)
	for idx, block := range note.note.Blocks {
		if idx == 0 {
			text.WriteString("  ")
		} else {
			text.WriteByte('\n')
		}
		text.WriteString(block.Text)
	}
	return n.lines(text.String(), wordNoteSize, n.width-n.left-n.right)
}

func (n *wordNoteLayout) drawNoteDecoration(style wordNoteDecoration, y float64) error {
	if style.rule == 0 {
		return n.drawWordStory(style.story, y)
	}
	width := n.width - n.left - n.right
	if style.rule == '\x03' {
		width = min(72, width)
	}
	n.pdf.SaveGraphicsState()
	n.pdf.SetLineWidth(0.5)
	n.pdf.Line(n.left, y+3, n.left+width, y+3)
	n.pdf.RestoreGraphicsState()
	return nil
}

func (n *wordNoteLayout) flushPage() error {
	if len(n.pageNotes) == 0 {
		return nil
	}
	y := n.y
	if !n.beneathText {
		y = n.height - n.bottom - n.pageNoteHeight
	}
	for _, band := range n.wordPictureBands {
		if y < band.bottom && y+n.pageNoteHeight > band.top {
			return fmt.Errorf("%w: Word floating picture overlaps the footnote area", legacydoc.ErrUnsupportedLayout)
		}
	}
	separator := n.footnoteSeparator()
	if err := n.drawNoteDecoration(separator, y); err != nil {
		return err
	}
	y += separator.height
	if err := n.setFont(wordNoteSize); err != nil {
		return err
	}
	for _, line := range n.pageNotes {
		if err := n.line(line, n.left, y, wordNoteLine); err != nil {
			return err
		}
		y += wordNoteLine
	}
	if len(n.continuation) > 0 {
		if err := n.drawNoteDecoration(n.decorations[0][legacydoc.NoteContinuationNotice], y); err != nil {
			return err
		}
	}
	n.pageNotes = nil
	n.continuedPage = false
	n.pageNoteHeight = 0
	return nil
}

func (n *wordNoteLayout) flushSection(includeEndnotes bool) error {
	if len(n.sectionNotes) == 0 && (!includeEndnotes || len(n.endnotes) == 0) {
		return nil
	}
	if err := n.drainContinuation(); err != nil {
		return err
	}
	// Beneath-text footnotes already attached to this page precede section notes.
	if len(n.pageNotes) != 0 && n.beneathText {
		y := n.y + n.pageNoteHeight
		if err := n.flushPage(); err != nil {
			return err
		}
		n.y = y
	}
	if err := n.drawDeferredNotes(n.sectionNotes, n.decorations[0]); err != nil {
		return err
	}
	n.sectionNotes = nil
	if includeEndnotes {
		if err := n.drawDeferredNotes(n.endnotes, n.decorations[1]); err != nil {
			return err
		}
		n.endnotes = nil
	}
	return nil
}

func (n *wordNoteLayout) drawDeferredNotes(pending []wordNote, style [3]wordNoteDecoration) error {
	var lines []string
	for _, note := range pending {
		noteLines, err := n.noteLines(note)
		if err != nil {
			return err
		}
		lines = append(lines, noteLines...)
		if len(lines) > maxWordNoteLines {
			return ErrOfficeTooLarge
		}
	}
	separator := style[legacydoc.NoteSeparator]
	notice := style[legacydoc.NoteContinuationNotice]
	for len(lines) > 0 {
		space := n.height - n.bottom - n.y - n.pageNoteHeight - separator.height
		count := noteCapacity(space, notice.height, len(lines))
		if count == 0 {
			if n.y == n.top && n.pageNoteHeight == 0 {
				return fmt.Errorf("%w: no space for a note and its decorations", legacydoc.ErrUnsupportedLayout)
			}
			if err := n.page(); err != nil {
				return err
			}
			continue
		}
		if err := n.drawNoteDecoration(separator, n.y); err != nil {
			return err
		}
		n.y += separator.height
		if err := n.setFont(wordNoteSize); err != nil {
			return err
		}
		for _, line := range lines[:count] {
			if err := n.line(line, n.left, n.y, wordNoteLine); err != nil {
				return err
			}
			n.y += wordNoteLine
		}
		lines = lines[count:]
		if len(lines) > 0 {
			if err := n.drawNoteDecoration(notice, n.y); err != nil {
				return err
			}
			if err := n.page(); err != nil {
				return err
			}
			separator = style[legacydoc.NoteContinuationSeparator]
		}
	}
	return nil
}
