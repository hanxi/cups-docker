package docconvert

import (
	"fmt"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
)

func (l *layout) renderWordColumns(section legacydoc.Section, balance bool) error {
	if len(l.wordPictureBands) != 0 || l.pageNoteHeight != 0 {
		return fmt.Errorf("%w: Word columns share a page with wrapped drawings or notes", legacydoc.ErrUnsupportedLayout)
	}
	if err := l.setFont(wordBodyFontSize); err != nil {
		return err
	}
	for _, block := range section.Blocks {
		if len(block.Cells) != 0 || !block.Image.Empty() || len(block.Floating) != 0 || len(block.Notes) != 0 {
			return fmt.Errorf("%w: non-text content in Word columns", legacydoc.ErrUnsupportedLayout)
		}
	}
	if balance {
		return l.balanceWordColumns(section)
	}
	top, column := l.y, 0
	startPage := func() error {
		if err := l.page(); err != nil {
			return err
		}
		top, column = l.y, 0
		return nil
	}
	advanceColumn := func() error {
		if column+1 == len(section.Columns) {
			return startPage()
		}
		column++
		l.y = top
		return nil
	}
	for _, block := range section.Blocks {
		switch {
		case block.ColumnBreak:
			if err := advanceColumn(); err != nil {
				return err
			}
			continue
		case block.PageBreakBefore && (l.y > l.top || column > 0):
			if err := startPage(); err != nil {
				return err
			}
		}
		if len(block.Text) > maxText {
			return ErrOfficeTooLarge
		}
		height := block.LineSpacing.Height(wordBodyFontSize, wordBodyLineHeight)
		for logicalLine := range strings.SplitSeq(l.printableOfficeText(block.Text), "\n") {
			for line := logicalLine; ; {
				if err := l.ctx.Err(); err != nil {
					return err
				}
				bottom := l.height - l.bottom
				if l.y+height > bottom {
					if top+height > bottom {
						if err := startPage(); err != nil {
							return err
						}
					} else if err := advanceColumn(); err != nil {
						return err
					}
					if l.y+height > l.height-l.bottom {
						return fmt.Errorf("%w: Word line spacing exceeds the column height", legacydoc.ErrUnsupportedLayout)
					}
				}
				region := section.Columns[column]
				remaining, err := l.drawWordTextFragments(line, block.Alignment, []wordTextSpan{{left: region.Left, right: region.Left + region.Width}}, false, height)
				if err != nil {
					return err
				}
				l.y += height
				if remaining == "" {
					break
				}
				line = remaining
			}
		}
		l.y += block.AfterSpacing
	}
	return nil
}

// The page with a continuous section break ends at the tallest balanced
// column. Earlier pages fill their columns to the normal page boundary.
func (l *layout) balanceWordColumns(section legacydoc.Section) error {
	unsupported := fmt.Errorf("%w: balancing Word columns before a continuous section break", legacydoc.ErrUnsupportedLayout)
	width := section.Columns[0].Width
	for _, column := range section.Columns[1:] {
		if column.Width != width {
			return unsupported
		}
	}
	type columnLine struct {
		text, align     string
		height, advance float64
	}
	var lines []columnLine
	for _, block := range section.Blocks {
		if block.ColumnBreak || block.PageBreakBefore {
			return unsupported
		}
		height := block.LineSpacing.Height(wordBodyFontSize, wordBodyLineHeight)
		wrapped, err := l.lines(block.Text, wordBodyFontSize, width)
		if err != nil {
			return err
		}
		for i, line := range wrapped {
			advance := height
			if i == len(wrapped)-1 {
				advance += block.AfterSpacing
			}
			lines = append(lines, columnLine{line, block.Alignment, height, advance})
		}
		if len(lines) > maxPages*120 {
			return ErrOfficeTooLarge
		}
	}
	fits := func(height float64) bool {
		count, used := 1, 0.0
		for _, line := range lines {
			if line.advance > height+.00001 {
				return false
			}
			if used+line.advance > height+.00001 {
				count++
				if count > len(section.Columns) {
					return false
				}
				used = 0
			}
			used += line.advance
		}
		return true
	}
	for len(lines) > 0 {
		top, end := l.y, l.y
		limit := l.height - l.bottom - top
		if fits(limit) {
			// Find the shortest height that holds all remaining lines in
			// reading order across the columns.
			for low := 0.0; limit-low > .01; {
				mid := (low + limit) / 2
				if fits(mid) {
					limit = mid
				} else {
					low = mid
				}
			}
		}
		first := len(lines)
		for _, region := range section.Columns {
			used := 0.0
			for len(lines) > 0 && used+lines[0].advance <= limit+.00001 {
				if err := l.ctx.Err(); err != nil {
					return err
				}
				line := lines[0]
				l.y = top + used
				if _, err := l.drawWordTextFragments(line.text, line.align, []wordTextSpan{{region.Left, region.Left + region.Width}}, false, line.height); err != nil {
					return err
				}
				lines = lines[1:]
				used += line.advance
				end = max(end, top+used)
			}
		}
		l.y = end
		if len(lines) > 0 {
			if len(lines) == first && top == l.top {
				return unsupported
			}
			if err := l.page(); err != nil {
				return err
			}
		}
	}
	return nil
}
