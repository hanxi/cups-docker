package docconvert

import "github.com/hanxi/cups-web/docconvert/internal/legacydoc"

func (l *layout) measureWordBodyLines(block legacydoc.Block, width float64) ([]wordRunLine, []float64, error) {
	size, _ := wordBodyMetrics(block)
	if len(block.FontSizes) != 0 {
		size = wordBodyFontSize
	}
	text, err := l.prepareWordRuns(block, size, nil)
	if err != nil {
		return nil, nil, err
	}
	lines, err := l.wordRunLines(text, width)
	if err != nil {
		return nil, nil, err
	}
	heights := make([]float64, len(lines))
	for i, line := range lines {
		heights[i] = block.LineHeight(line.size, 1.45)
	}
	return lines, heights, nil
}

func (l *layout) drawWordParagraphWithWidowControl(block legacydoc.Block, pageHasBody bool) error {
	width := l.width - l.left - l.right
	lines, heights, err := l.measureWordBodyLines(block, width)
	if err != nil {
		return err
	}
	initialPage := l.pdf.GetNumberOfPages()
	for len(lines) != 0 {
		if err := l.ensurePageSpace(heights[0]); err != nil {
			return err
		}
		room := l.height - l.bottom - l.y - l.pageNoteHeight
		freshRoom := l.height - l.bottom - l.top
		canMove := pageHasBody && initialPage == l.pdf.GetNumberOfPages()
		fit := wordParagraphPageLines(heights, room, freshRoom, canMove)
		if fit == 0 {
			if err := l.page(); err != nil {
				return err
			}
			continue
		}
		for i, line := range lines[:fit] {
			if err := l.drawWordRunLine(line, l.left, l.y, width, heights[i], block.Alignment); err != nil {
				return err
			}
			l.y += heights[i]
		}
		lines, heights = lines[fit:], heights[fit:]
		if len(lines) != 0 {
			if err := l.page(); err != nil {
				return err
			}
		}
	}
	return nil
}

// Prefer at least two lines on both sides of a page break when the page can
// hold them. A three-line paragraph that would split 2/1 moves as a unit.
func wordParagraphPageLines(heights []float64, room, freshRoom float64, canMove bool) int {
	fit := 0
	for fit < len(heights) && heights[fit] <= room+1e-8 {
		room -= heights[fit]
		fit++
	}
	if fit == 0 || fit == len(heights) {
		return fit
	}
	if fit == 1 && canMove && heights[0]+heights[1] <= freshRoom {
		return 0
	}
	if fit+1 == len(heights) {
		if fit > 2 && heights[fit-1]+heights[fit] <= freshRoom {
			return fit - 1
		}
		if fit == 2 && canMove && heights[0]+heights[1]+heights[2] <= freshRoom {
			return 0
		}
	}
	return fit
}
