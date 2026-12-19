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
	reserve := func(height float64) (bool, error) {
		bottom := l.height - l.bottom
		if l.y+height <= bottom {
			return false, nil
		}
		var err error
		if top+height > bottom {
			err = startPage()
		} else {
			err = advanceColumn()
		}
		if err != nil {
			return false, err
		}
		if l.y+height > l.height-l.bottom {
			return false, fmt.Errorf("%w: Word line spacing exceeds the column height", legacydoc.ErrUnsupportedLayout)
		}
		return true, nil
	}
	for i, block := range section.Blocks {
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
		size, height := wordBodyMetrics(block)
		gap := wordSpaceBefore(section.Blocks, i)
		if l.y > top && (block.KeepLines || block.KeepWithNext) {
			pageHeight := l.height - l.top - l.bottom
			required, err := l.wordKeepHeight(section.Blocks, i, section.Columns[column].Width, pageHeight, false)
			if err != nil {
				return err
			}
			startsChain := block.KeepWithNext && (i == 0 || !section.Blocks[i-1].KeepWithNext)
			if required > 0 && l.y+gap+required > l.height-l.bottom && (required <= pageHeight || startsChain) {
				if column+1 == len(section.Columns) || top+required > l.height-l.bottom {
					err = startPage()
				} else {
					err = advanceColumn()
				}
				if err != nil {
					return err
				}
				gap = 0
			}
		}
		if gap > 0 {
			if l.y+gap+height <= l.height-l.bottom {
				l.y += gap
			} else if l.y > top {
				if err := advanceColumn(); err != nil {
					return err
				}
			}
		}
		if len(block.FontSizes) != 0 {
			if err := l.drawMixedWordColumns(block, func() legacydoc.Column { return section.Columns[column] }, reserve); err != nil {
				return err
			}
			l.y += block.AfterSpacing
			continue
		}
		if err := l.setFont(size); err != nil {
			return err
		}
		for logicalLine := range strings.SplitSeq(l.printableOfficeText(block.Text), "\n") {
			for line := logicalLine; ; {
				if err := l.ctx.Err(); err != nil {
					return err
				}
				if _, err := reserve(height); err != nil {
					return err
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

func (l *layout) drawMixedWordColumns(block legacydoc.Block, column func() legacydoc.Column, reserve func(float64) (bool, error)) error {
	text, err := l.prepareWordRuns(block, wordBodyFontSize, nil)
	if err != nil {
		return err
	}
	start := 0
	for logical := range strings.SplitSeq(text.text, "\n") {
		end := start + len(logical)
		for {
			if err := l.ctx.Err(); err != nil {
				return err
			}
			region := column()
			n, _, err := l.fitWordRuns(text, text.text[start:end], start, region.Width)
			if err != nil {
				return err
			}
			line, err := l.measureWordRunLine(text, officeLine{start, start + n})
			if err != nil {
				return err
			}
			height := block.LineHeight(line.size, 1.45)
			moved, err := reserve(height)
			if err != nil {
				return err
			}
			if moved {
				// The next column can have a different width.
				continue
			}
			if err := l.drawWordRunLine(line, region.Left, l.y, region.Width, height, block.Alignment); err != nil {
				return err
			}
			l.y += height
			start = end - len(strings.TrimLeft(text.text[start+n:end], " "))
			if start == end {
				break
			}
		}
		start++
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
		runs                  *wordRunLine
		text, align           string
		size, height, advance float64
		before                float64
	}
	var lines []columnLine
	for i, block := range section.Blocks {
		if block.ColumnBreak || block.PageBreakBefore {
			return unsupported
		}
		first := len(lines)
		if len(block.FontSizes) != 0 {
			text, err := l.prepareWordRuns(block, wordBodyFontSize, nil)
			if err != nil {
				return err
			}
			wrapped, err := l.wordRunLines(text, width)
			if err != nil {
				return err
			}
			for i := range wrapped {
				line := &wrapped[i]
				height := block.LineHeight(line.size, 1.45)
				lines = append(lines, columnLine{runs: line, align: block.Alignment, height: height, advance: height})
			}
		} else {
			size, height := wordBodyMetrics(block)
			wrapped, err := l.lines(block.Text, size, width)
			if err != nil {
				return err
			}
			for _, line := range wrapped {
				lines = append(lines, columnLine{text: line, align: block.Alignment, size: size, height: height, advance: height})
			}
		}
		if len(lines) > first {
			gap := wordSpaceBefore(section.Blocks, i)
			lines[first].before = gap
			lines[first].advance += gap
			lines[len(lines)-1].advance += block.AfterSpacing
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
				l.y = top + used + line.before
				if line.runs != nil {
					if err := l.drawWordRunLine(*line.runs, region.Left, l.y, region.Width, line.height, line.align); err != nil {
						return err
					}
				} else {
					if err := l.setFont(line.size); err != nil {
						return err
					}
					if _, err := l.drawWordTextFragments(line.text, line.align, []wordTextSpan{{region.Left, region.Left + region.Width}}, false, line.height); err != nil {
						return err
					}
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
