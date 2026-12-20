package docconvert

import (
	"image/color"
	"sort"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
)

type wordRunText struct {
	text                                 string
	runs                                 []wordTextRun
	size                                 float64
	atoms                                map[int]int // indivisible note markers, indexed by start offset
	tabs                                 *wordStoryTabs
	leftIndent, firstIndent, rightIndent float64
	defaultBlack                         bool
}

type wordTextRun struct {
	end               int
	size, rise        float64
	face              legacydoc.FontFace
	foreground        color.NRGBA
	underline, strike bool
	ignoreLineHeight  bool
}

type wordRunBuilder struct {
	body              strings.Builder
	runs              []wordTextRun
	foreground        color.NRGBA
	underline, strike bool
	ignoreLineHeight  bool
}

func (b *wordRunBuilder) append(text string, size, rise float64, face legacydoc.FontFace) error {
	if len(text) > maxText-b.body.Len() {
		return ErrOfficeTooLarge
	}
	if text == "" {
		return nil
	}
	b.body.WriteString(text)
	if n := len(b.runs); n != 0 && b.runs[n-1].size == size && b.runs[n-1].rise == rise && b.runs[n-1].face == face && b.runs[n-1].foreground == b.foreground &&
		b.runs[n-1].underline == b.underline && b.runs[n-1].strike == b.strike &&
		b.runs[n-1].ignoreLineHeight == b.ignoreLineHeight {
		b.runs[n-1].end = b.body.Len()
	} else {
		b.runs = append(b.runs, wordTextRun{end: b.body.Len(), size: size, rise: rise, face: face, foreground: b.foreground,
			underline: b.underline, strike: b.strike, ignoreLineHeight: b.ignoreLineHeight})
	}
	return nil
}

func (b *wordRunBuilder) text(size float64) wordRunText {
	return wordRunText{text: b.body.String(), runs: b.runs, size: size}
}

func (text wordRunText) runAt(offset int) int {
	return sort.Search(len(text.runs), func(i int) bool { return text.runs[i].end > offset })
}

func (text wordRunText) paragraphIndent(start int) float64 {
	if start == 0 {
		return text.firstIndent
	}
	return text.leftIndent
}

func (l *layout) fitWordRuns(text wordRunText, line string, start int, width float64) (int, bool, error) {
	width -= text.rightIndent
	if text.tabs != nil && strings.ContainsRune(line, '\t') {
		// Tab fields are positioned using whole-fragment metrics. A field
		// aligned flush right can look too wide to the per-glyph wrap pass.
		resolved, err := l.measureWordTabbedRunLine(text, officeLine{start, start + len(line)})
		if err != nil {
			return 0, false, err
		}
		if resolved.width <= width+.001 {
			return len(line), false, nil
		}
	}
	const reference = 12
	indent := text.paragraphIndent(start)
	index := text.runAt(start)
	return fitOfficeLine(line, width-indent, start, text.atoms, func(offset int, fragment string, r rune, measured float64) (float64, error) {
		for offset >= text.runs[index].end {
			index++
		}
		if r == '\t' && text.tabs != nil {
			return text.tabs.advance(measured+indent, offset), nil
		}
		if err := l.setWordFont(text.runs[index].face, reference); err != nil {
			return 0, err
		}
		if r == 0 {
			advance, err := l.pdf.MeasureTextWidth(fragment)
			return advance * text.runs[index].size / reference, err
		}
		advance, err := l.officeGlyphWidth(r)
		return advance * text.runs[index].size / reference, err
	})
}

type wordRunFragment struct {
	text              string
	size, advance     float64
	rise              float64
	face              legacydoc.FontFace
	foreground        color.NRGBA
	underline, strike bool
}

type wordRunLine struct {
	fragments    []wordRunFragment
	width        float64
	size         float64
	rightIndent  float64
	defaultBlack bool
}

func (l *layout) measureWordRunLine(text wordRunText, span officeLine) (wordRunLine, error) {
	if text.tabs != nil {
		return l.measureWordTabbedRunLine(text, span)
	}
	line := wordRunLine{rightIndent: text.rightIndent, defaultBlack: text.defaultBlack}
	line.indent(text.paragraphIndent(span.start))
	for start, index := span.start, text.runAt(span.start); start < span.end; index++ {
		run := text.runs[index]
		end := min(run.end, span.end)
		fragment := text.text[start:end]
		if err := l.setWordFont(run.face, run.size); err != nil {
			return line, err
		}
		advance, err := l.pdf.MeasureTextWidth(fragment)
		if err != nil {
			return line, err
		}
		line.fragments = append(line.fragments, wordRunFragment{text: fragment, size: run.size, advance: advance, rise: run.rise, face: run.face, foreground: run.foreground, underline: run.underline, strike: run.strike})
		line.width += advance
		if run.rise == 0 && !run.ignoreLineHeight {
			line.size = max(line.size, run.size)
		}
		start = end
	}
	if line.size == 0 {
		line.size = text.size
	}
	return line, nil
}

func (line *wordRunLine) indent(points float64) {
	if points != 0 {
		line.fragments = append(line.fragments, wordRunFragment{advance: points})
		line.width += points
	}
}

func (l *layout) wordRunSpans(text wordRunText, width float64) ([]officeLine, error) {
	return l.wordRunSpansWithFirstWidth(text, width, width)
}

func (l *layout) wordRunSpansWithFirstWidth(text wordRunText, width, firstWidth float64) ([]officeLine, error) {
	return wrapOfficeLineSpans(l.ctx, text.text, width, firstWidth, func(line string, available float64, start int) (int, int, error) {
		end, _, err := l.fitWordRuns(text, line, start, available)
		return end, end, err
	})
}

func (l *layout) wordRunLines(text wordRunText, width float64) ([]wordRunLine, error) {
	return l.wordRunLinesWithFirstWidth(text, width, width)
}

func (l *layout) wordRunLinesWithFirstWidth(text wordRunText, width, firstWidth float64) ([]wordRunLine, error) {
	spans, err := l.wordRunSpansWithFirstWidth(text, width, firstWidth)
	if err != nil {
		return nil, err
	}
	lines := make([]wordRunLine, 0, len(spans))
	for _, span := range spans {
		line, err := l.measureWordRunLine(text, span)
		if err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// Draw all sizes on one baseline. Uniform lines keep the ordinary Word
// text placement, including inside mixed-size paragraphs.
func (l *layout) drawWordRunLine(line wordRunLine, x, y, width, height float64, align string) error {
	if line.defaultBlack {
		defer l.pdf.SetTextColor(0, 0, 0)
	}
	width -= line.rightIndent
	switch align {
	case "center":
		x += max(0, width-line.width) / 2
	case "right":
		x += max(0, width-line.width)
	}
	for _, fragment := range line.fragments {
		if fragment.text == "" {
			x += fragment.advance
			continue
		}
		if err := l.setWordFont(fragment.face, fragment.size); err != nil {
			return err
		}
		if c := fragment.foreground; c.A != 0 {
			l.pdf.SetTextColor(c.R, c.G, c.B)
		} else if line.defaultBlack {
			l.pdf.SetTextColor(0, 0, 0)
		}
		if len(line.fragments) == 1 && fragment.rise == 0 && !fragment.underline && !fragment.strike {
			return l.line(fragment.text, x, y, height)
		}
		baseline := y + height*.8 - fragment.rise
		l.pdf.SetXY(x, baseline)
		if err := l.pdf.Text(fragment.text); err != nil {
			return err
		}
		if fragment.underline || fragment.strike {
			c := fragment.foreground
			l.pdf.SetStrokeColor(c.R, c.G, c.B)
			l.pdf.SetLineWidth(max(.3, fragment.size/20))
			if fragment.underline {
				bottom := baseline + fragment.size*.1
				l.pdf.Line(x, bottom, x+fragment.advance, bottom)
			}
			if fragment.strike {
				middle := baseline - fragment.size*.27
				l.pdf.Line(x, middle, x+fragment.advance, middle)
			}
		}
		x += fragment.advance
	}
	return nil
}
