package docconvert

import (
	"math"
	"sort"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
)

type slideTabs struct {
	stops         []legacyppt.TextTabStop
	interval      float64
	scale         float64
	fields        map[int]slideTabField
	wrapPastRuler bool
}

type slideTabField struct {
	width   float64
	decimal float64
}

func (l *layout) legacySlideTabs(p legacyppt.TextParagraph, body string, runs []legacyppt.TextRun, scale float64) (*slideTabs, error) {
	if !strings.ContainsRune(body, '\t') {
		return nil, nil
	}
	interval := p.DefaultTab
	if interval <= 0 {
		interval = 72
	}
	tabs := &slideTabs{stops: p.TabStops, interval: interval * scale, scale: scale, wrapPastRuler: p.WrapTabsPastRuler}
	needsFields := tabs.wrapPastRuler
	for _, stop := range tabs.stops {
		if stop.Kind != legacyppt.TabLeft {
			needsFields = true
			break
		}
	}
	if !needsFields {
		return tabs, nil
	}
	tabs.fields = make(map[int]slideTabField)

	// Right, center and decimal stops depend on the width of the following
	// field. PowerPoint 2.0 also uses that width to wrap beyond the ruler.
	size := legacySlideFontSize(p.FontSize, scale)
	for cursor := 0; cursor < len(body); {
		if err := l.ctx.Err(); err != nil {
			return nil, err
		}
		tab := strings.IndexByte(body[cursor:], '\t')
		if tab < 0 {
			break
		}
		tab += cursor
		start, end := tab+1, len(body)
		if n := strings.IndexAny(body[start:], "\t\n"); n >= 0 {
			end = start + n
		}
		if len(tabs.fields) >= maxPages*120 {
			return nil, ErrOfficeTooLarge
		}
		_, width, _, err := l.measureSlideTextRuns(body, runs, officeLine{start, end}, size, p.Color, nil, nil, 0)
		if err != nil {
			return nil, err
		}
		field := slideTabField{width: width, decimal: width}
		if separator := strings.IndexByte(body[start:end], '.'); separator >= 0 {
			_, field.decimal, _, err = l.measureSlideTextRuns(body, runs, officeLine{start, start + separator}, size, p.Color, nil, nil, 0)
			if err != nil {
				return nil, err
			}
		}
		tabs.fields[tab] = field
		cursor = end
	}
	return tabs, nil
}

func (t *slideTabs) advance(x float64, tab int) (advance float64, explicit bool) {
	field := t.fields[tab]
	start := sort.Search(len(t.stops), func(i int) bool { return t.stops[i].Position*t.scale > x+.001 })
	for _, stop := range t.stops[start:] {
		target := stop.Position * t.scale
		switch stop.Kind {
		case legacyppt.TabCenter:
			target -= field.width / 2
		case legacyppt.TabRight:
			target -= field.width
		case legacyppt.TabDecimal:
			target -= field.decimal
		}
		if target > x+.001 {
			return target - x, true
		}
	}
	last := x
	if n := len(t.stops); n > 0 {
		last = max(last, t.stops[n-1].Position*t.scale)
	}
	return (math.Floor((last+.001)/t.interval)+1)*t.interval - x, false
}
