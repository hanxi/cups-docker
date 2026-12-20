package docconvert

import (
	"math"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
)

type wordTabField struct {
	width, decimal float64
}

type wordStoryTabs struct {
	stops    []legacydoc.TabStop
	interval float64
	fields   map[int]wordTabField
}

func (l *layout) measureWordTabs(text wordRunText, stops []legacydoc.TabStop, interval float64) (*wordStoryTabs, error) {
	if !strings.ContainsRune(text.text, '\t') {
		return nil, nil
	}
	tabs := &wordStoryTabs{stops: stops, interval: interval, fields: make(map[int]wordTabField)}
	for cursor := 0; cursor < len(text.text); {
		if err := l.ctx.Err(); err != nil {
			return nil, err
		}
		tab := strings.IndexByte(text.text[cursor:], '\t')
		if tab < 0 {
			break
		}
		tab += cursor
		start, end := tab+1, len(text.text)
		if n := strings.IndexAny(text.text[start:], "\t\n"); n >= 0 {
			end = start + n
		}
		if len(tabs.fields) >= maxPages*120 {
			return nil, ErrOfficeTooLarge
		}
		line, err := l.measureWordRunLine(text, officeLine{start, end})
		if err != nil {
			return nil, err
		}
		field := wordTabField{width: line.width, decimal: line.width}
		if decimal := strings.IndexByte(text.text[start:end], '.'); decimal >= 0 {
			prefix, err := l.measureWordRunLine(text, officeLine{start, start + decimal})
			if err != nil {
				return nil, err
			}
			field.decimal = prefix.width
		}
		tabs.fields[tab] = field
		cursor = end
	}
	return tabs, nil
}

func (tabs *wordStoryTabs) advance(x float64, offset int) float64 {
	field := tabs.fields[offset]
	for _, stop := range tabs.stops {
		target := float64(stop.Position) / 20
		switch stop.Alignment {
		case legacydoc.TabCenter:
			target -= field.width / 2
		case legacydoc.TabRight:
			target -= field.width
		case legacydoc.TabDecimal:
			target -= field.decimal
		}
		if target > x+.001 {
			return target - x
		}
	}
	last := x
	if n := len(tabs.stops); n > 0 {
		last = max(last, float64(tabs.stops[n-1].Position)/20)
	}
	return (math.Floor((last+.001)/tabs.interval)+1)*tabs.interval - x
}

func (l *layout) measureWordTabbedRunLine(text wordRunText, span officeLine) (wordRunLine, error) {
	tabs := text.tabs
	text.tabs = nil
	defaultSize := text.size
	text.size = 0
	result := wordRunLine{rightIndent: text.rightIndent, defaultBlack: text.defaultBlack}
	result.indent(text.paragraphIndent(span.start))
	text.leftIndent, text.firstIndent, text.rightIndent = 0, 0, 0
	for start := span.start; start < span.end; {
		end := span.end
		if tab := strings.IndexByte(text.text[start:end], '\t'); tab >= 0 {
			end = start + tab
		}
		if end > start {
			part, err := l.measureWordRunLine(text, officeLine{start, end})
			if err != nil {
				return wordRunLine{}, err
			}
			result.fragments = append(result.fragments, part.fragments...)
			result.width += part.width
			result.size = max(result.size, part.size)
		}
		if end < span.end {
			advance := tabs.advance(result.width, end)
			result.fragments = append(result.fragments, wordRunFragment{advance: advance})
			result.width += advance
			end++
		}
		start = end
	}
	if result.size == 0 {
		result.size = defaultSize
	}
	return result, nil
}
