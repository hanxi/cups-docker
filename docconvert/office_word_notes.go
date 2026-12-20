package docconvert

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
)

const (
	wordNoteSize      = 9.0
	wordNoteSeparator = 9.0
	// The legacy page parser caps the height at 3,000 points.
	maxWordNoteLines = maxPages * 230
)

type wordNoteLayout struct {
	*layout
	pageNotes, continuation []wordNoteLine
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
	start int
}

type wordNoteLine struct {
	wordRunLine
	before, height, after float64
	align                 string
}

func (line wordNoteLine) advance() float64 {
	return line.before + line.height + line.after
}

func (n *wordNoteLayout) referenceText(block legacydoc.Block, size float64) (wordRunText, []wordNoteMarker, error) {
	if len(block.Text) > maxText {
		return wordRunText{}, nil, ErrOfficeTooLarge
	}
	var decorated wordRunBuilder
	markers := make([]wordNoteMarker, 0, len(block.Notes))
	atoms := make(map[int]int, len(block.Notes))
	at, run := 0, 0
	appendBody := func(stop int) error {
		if stop < at || stop > len(block.Text) {
			return ErrInvalidOfficeDocument
		}
		for at < stop {
			end, points := stop, size
			face := legacydoc.DefaultFont
			decorated.ignoreLineHeight = false
			decorated.foreground = color.NRGBA{}
			if len(block.FontSizes) != 0 {
				if run >= len(block.FontSizes) || block.FontSizes[run].End <= at {
					return ErrInvalidOfficeDocument
				}
				style := block.FontSizes[run]
				end = min(end, style.End)
				face = style.Face
				decorated.ignoreLineHeight = style.IgnoreLineHeight
				decorated.foreground = style.Foreground
				if style.Size != 0 {
					points = style.Size
				}
				if end == style.End {
					run++
				}
			}
			if err := n.appendWordParagraphText(&decorated, block.Text[at:end], points, face, block.DefaultTab > 0); err != nil {
				return err
			}
			at = end
		}
		return nil
	}
	for _, ref := range block.Notes {
		if err := appendBody(ref.Offset); err != nil {
			return wordRunText{}, nil, err
		}
		label := ref.Note.Symbol
		if label == "" {
			var err error
			label, err = wordPageNumber(ref.Note.Format, ref.Note.Number)
			if err != nil {
				return wordRunText{}, nil, err
			}
		}
		start := decorated.body.Len()
		if err := n.setFont(8); err != nil {
			return wordRunText{}, nil, err
		}
		marker := n.printableOfficeText(label)
		if marker == "" || strings.ContainsRune(marker, '\n') {
			return wordRunText{}, nil, fmt.Errorf("%w: invalid Word note marker", legacydoc.ErrUnsupportedLayout)
		}
		decorated.ignoreLineHeight = false
		decorated.foreground = color.NRGBA{}
		if err := decorated.append(marker, 8, 2.5, legacydoc.DefaultFont); err != nil {
			return wordRunText{}, nil, err
		}
		atoms[start] = decorated.body.Len()
		markers = append(markers, wordNoteMarker{wordNote{ref.Note, label}, start})
	}
	if err := appendBody(len(block.Text)); err != nil {
		return wordRunText{}, nil, err
	}
	text, err := n.positionWordParagraph(decorated.text(size), block)
	if err != nil {
		return wordRunText{}, nil, err
	}
	text.atoms = atoms
	return text, markers, nil
}

func (n *wordNoteLayout) paragraph(block legacydoc.Block) error {
	size, _ := wordBodyMetrics(block)
	text, markers, err := n.referenceText(block, size)
	if err != nil {
		return err
	}
	width := n.width - n.left - n.right
	lines, err := n.wordRunSpans(text, width)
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
		line, err := n.measureWordRunLine(text, span)
		if err != nil {
			return err
		}
		lineHeight := block.LineHeight(line.size, 1.45)
		if err := n.reserveLine(lineHeight, lineMarkers); err != nil {
			return err
		}
		if err := n.drawWordRunLine(line, n.left, n.y, width, lineHeight, block.Alignment); err != nil {
			return err
		}
		n.y += lineHeight
	}
	return nil
}

func (n *wordNoteLayout) reserveLine(height float64, markers []wordNoteMarker) error {
	var notes []wordNoteLine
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
	for len(n.continuation) > 0 || n.footnoteCapacity(height, notes) == 0 {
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
	n.reserveFootnoteLines(n.footnoteCapacity(height, notes))
	return nil
}

func (n *wordNoteLayout) footnoteSeparator() wordNoteDecoration {
	if n.continuedPage {
		return n.decorations[0][legacydoc.NoteContinuationSeparator]
	}
	return n.decorations[0][legacydoc.NoteSeparator]
}

func noteCapacity(space, noticeHeight float64, lines []wordNoteLine) int {
	var used float64
	for i, line := range lines {
		advance := line.advance()
		if used+advance > space+.001 {
			// This page needs a continuation notice. Release enough lines
			// to fit it alongside the portion of the note that stays here.
			for i > 0 && used+noticeHeight > space+.001 {
				i--
				used -= lines[i].advance()
			}
			return i
		}
		used += advance
	}
	return len(lines)
}

func (n *wordNoteLayout) footnoteCapacity(bodyHeight float64, lines []wordNoteLine) int {
	space := n.height - n.bottom - n.y - bodyHeight - n.pageNoteHeight
	if len(n.pageNotes) == 0 {
		space -= n.footnoteSeparator().height
	}
	return noteCapacity(space, n.decorations[0][legacydoc.NoteContinuationNotice].height, lines)
}

func (n *wordNoteLayout) reserveFootnoteLines(capacity int) {
	if len(n.pageNotes) == 0 {
		n.pageNoteHeight = n.footnoteSeparator().height
	}
	count := min(capacity, len(n.continuation))
	for _, line := range n.continuation[:count] {
		n.pageNoteHeight += line.advance()
	}
	n.pageNotes = append(n.pageNotes, n.continuation[:count]...)
	n.continuation = n.continuation[count:]
	if len(n.continuation) > 0 {
		n.pageNoteHeight += n.decorations[0][legacydoc.NoteContinuationNotice].height
	}
}

func (n *wordNoteLayout) beginPage() error {
	if len(n.continuation) == 0 {
		return nil
	}
	n.continuedPage = true
	capacity := n.footnoteCapacity(0, n.continuation)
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

func (n *wordNoteLayout) noteLines(note wordNote) ([]wordNoteLine, error) {
	var lines []wordNoteLine
	blocks := note.note.Blocks
	if len(blocks) == 0 {
		blocks = []legacydoc.Block{{}}
	}
	for idx, block := range blocks {
		size := block.FontSize
		if size == 0 {
			size = wordNoteSize
		}
		if idx == 0 {
			prefix := note.label + "  "
			block.Text = prefix + block.Text
			if len(block.FontSizes) != 0 {
				runs := []legacydoc.FontSizeRun{{End: len(prefix), Size: size}}
				for _, run := range block.FontSizes {
					run.End += len(prefix)
					runs = append(runs, run)
				}
				block.FontSizes = runs
			}
		}
		text, err := n.prepareWordRuns(block, size, nil)
		if err != nil {
			return nil, err
		}
		wrapped, err := n.wordRunLines(text, n.width-n.left-n.right)
		if err != nil {
			return nil, err
		}
		for i, line := range wrapped {
			item := wordNoteLine{wordRunLine: line, height: block.LineHeight(line.size, 1.45), align: block.Alignment}
			if i == 0 {
				item.before = wordSpaceBefore(blocks, idx)
			}
			if i == len(wrapped)-1 {
				item.after = block.AfterSpacing
			}
			lines = append(lines, item)
		}
		if len(lines) > maxWordNoteLines {
			return nil, ErrOfficeTooLarge
		}
	}
	return lines, nil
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
	for _, line := range n.pageNotes {
		if err := n.drawWordRunLine(line.wordRunLine, n.left, y+line.before, n.width-n.left-n.right, line.height, line.align); err != nil {
			return err
		}
		y += line.advance()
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
	var lines []wordNoteLine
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
		count := noteCapacity(space, notice.height, lines)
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
		for _, line := range lines[:count] {
			if err := n.drawWordRunLine(line.wordRunLine, n.left, n.y+line.before, n.width-n.left-n.right, line.height, line.align); err != nil {
				return err
			}
			n.y += line.advance()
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
