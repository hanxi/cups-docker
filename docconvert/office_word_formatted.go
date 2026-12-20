package docconvert

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
)

func (l *layout) prepareWordRuns(block legacydoc.Block, size float64, replace func(string) (string, error)) (wordRunText, error) {
	if len(block.Text) > maxText {
		return wordRunText{}, ErrOfficeTooLarge
	}
	var body wordRunBuilder
	start := 0
	if len(block.FontSizes) == 0 && block.Text != "" {
		block.FontSizes = []legacydoc.FontSizeRun{{End: len(block.Text), Size: block.FontSize}}
	}
	for _, run := range block.FontSizes {
		if run.End <= start || run.End > len(block.Text) {
			return wordRunText{}, ErrInvalidOfficeDocument
		}
		text := block.Text[start:run.End]
		start = run.End
		if replace != nil {
			var err error
			text, err = replace(text)
			if err != nil {
				return wordRunText{}, err
			}
		}
		if run.Size == 0 {
			run.Size = size
		}
		body.ignoreLineHeight = run.IgnoreLineHeight
		body.foreground = run.Foreground
		if err := l.appendWordParagraphText(&body, text, run.Size, run.Face, block.DefaultTab > 0); err != nil {
			return wordRunText{}, err
		}
	}
	if start != len(block.Text) {
		return wordRunText{}, ErrInvalidOfficeDocument
	}
	return l.positionWordParagraph(body.text(size), block)
}

func (l *layout) appendWordParagraphText(body *wordRunBuilder, text string, size float64, face legacydoc.FontFace, preserveTabs bool) error {
	if preserveTabs {
		for before, after, found := strings.Cut(text, "\t"); found; before, after, found = strings.Cut(text, "\t") {
			if err := l.appendWordText(body, before, size, face); err != nil {
				return err
			}
			if err := body.append("\t", size, 0, face); err != nil {
				return err
			}
			text = after
		}
	}
	return l.appendWordText(body, text, size, face)
}

func (l *layout) positionWordParagraph(text wordRunText, block legacydoc.Block) (wordRunText, error) {
	text.defaultBlack = true
	if block.DefaultTab > 0 {
		tabs, err := l.measureWordTabs(text, block.Tabs, block.DefaultTab)
		if err != nil {
			return wordRunText{}, err
		}
		text.tabs = tabs
	}
	text.leftIndent, text.firstIndent, text.rightIndent = block.LeftIndent, block.FirstIndent, block.RightIndent
	return text, nil
}

type placedWordRunLine struct {
	wordRunLine
	region wordTextSpan
}

func (l *layout) fitMixedWordRow(text wordRunText, start, end int, regions []wordTextSpan, constrained bool) ([]placedWordRunLine, int, float64, error) {
	var lines []placedWordRunLine
	size := 0.0
	for _, region := range regions {
		if start == end {
			break
		}
		width := region.right - region.left
		n, forced, err := l.fitWordRuns(text, text.text[start:end], start, width)
		if err != nil {
			return nil, start, 0, err
		}
		split := start + n
		if constrained && forced && split < end {
			prev, _ := utf8.DecodeLastRuneInString(text.text[start:split])
			next, _ := utf8.DecodeRuneInString(text.text[split:end])
			if wordWrapLetter(prev) && wordWrapLetter(next) {
				continue
			}
		}
		line, err := l.measureWordRunLine(text, officeLine{start, split})
		if err != nil {
			return nil, start, 0, err
		}
		if constrained && line.width+line.rightIndent > width+.001 {
			continue
		}
		lines = append(lines, placedWordRunLine{line, region})
		size = max(size, line.size)
		start = end - len(strings.TrimLeft(text.text[split:end], " "))
	}
	if size == 0 {
		size = text.size
	}
	return lines, start, size, nil
}

func (l *layout) drawMixedWordParagraph(block legacydoc.Block) error {
	text, err := l.prepareWordRuns(block, wordBodyFontSize, nil)
	if err != nil {
		return err
	}
	offset := 0
	for logical := range strings.SplitSeq(text.text, "\n") {
		end := offset + len(logical)
		for {
			height := block.LineHeight(1, 1.45)
			for {
				if err := l.ensurePageSpace(height); err != nil {
					return err
				}
				regions, next := l.wordTextSpans(height)
				lines, consumed, maxSize, err := l.fitMixedWordRow(text, offset, end, regions, !math.IsInf(next, 1))
				if err != nil {
					return err
				}
				if consumed == offset && (offset < end || len(regions) == 0) {
					if math.IsInf(next, 1) {
						return legacydoc.ErrUnsupportedLayout
					}
					l.y = next
					continue
				}
				lineHeight := block.LineHeight(maxSize, 1.45)
				if lineHeight > height+.001 {
					height = lineHeight
					continue
				}
				for _, line := range lines {
					region := line.region
					if err := l.drawWordRunLine(line.wordRunLine, region.left, l.y, region.right-region.left, lineHeight, block.Alignment); err != nil {
						return err
					}
				}
				l.y += lineHeight
				offset = consumed
				break
			}
			if offset == end {
				break
			}
		}
		offset++
	}
	return nil
}
