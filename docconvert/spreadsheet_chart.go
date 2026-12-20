package docconvert

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacyxls"
	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/signintech/gopdf"
)

type chartRect struct{ x, y, w, h float64 }
type chartLabelBounds struct{ left, right float64 }

func drawingCells(a *sheetplot.ChartAnchor) cellRange {
	right, bottom := a.Right, a.Bottom
	if a.RightFraction == 0 {
		right--
	}
	if a.BottomFraction == 0 {
		bottom--
	}
	return cellRange{a.Left, a.Top, right, bottom}
}

func interpolateCell(boundaries []float64, index, fraction, denominator int) float64 {
	start := boundaries[index]
	if fraction == 0 {
		return start
	}
	return start + (boundaries[index+1]-start)*float64(fraction)/float64(denominator)
}

type sheetChartMargins struct {
	Left   float64 `xml:"left,attr"`
	Right  float64 `xml:"right,attr"`
	Top    float64 `xml:"top,attr"`
	Bottom float64 `xml:"bottom,attr"`
}

type sheetChartPage struct {
	Paper       *int               `xml:"paperSize,attr"`
	Orientation string             `xml:"orientation,attr"`
	Margins     *sheetChartMargins `xml:"-"`
}

func legacyChartPage(settings legacyxls.ChartPrintSettings) *sheetChartPage {
	page := &sheetChartPage{Paper: settings.Paper, Orientation: settings.Orientation}
	if _, _, err := spreadsheetPaper(page.Paper); err != nil {
		page.Paper = nil // Keep the default for printer-specific paper codes.
	}
	if page.Orientation == "" {
		page.Orientation = "landscape"
	}
	defaultMargin := margin / 72.0
	margins := &sheetChartMargins{Left: defaultMargin, Right: defaultMargin, Top: defaultMargin, Bottom: defaultMargin}
	for i, side := range []*float64{&margins.Left, &margins.Right, &margins.Top, &margins.Bottom} {
		if saved := settings.Margins[i]; saved != nil {
			*side = *saved
		}
	}
	page.Margins = margins
	return page
}

func (l *layout) standaloneChartWithPage(chart sheetplot.Chart, page *sheetChartPage) error {
	l.width, l.height = pageHeight, pageWidth
	l.left, l.right, l.top, l.bottom = margin, margin, margin, margin
	if page != nil {
		width, height, err := spreadsheetPaper(page.Paper)
		if err != nil {
			return err
		}
		if page.Orientation == "landscape" {
			width, height = height, width
		}
		l.width, l.height = width, height
		if margins := page.Margins; margins != nil {
			l.left, l.right, l.top, l.bottom = margins.Left*72, margins.Right*72, margins.Top*72, margins.Bottom*72
		}
	}
	if l.left < 0 || l.right < 0 || l.top < 0 || l.bottom < 0 ||
		!(l.left+l.right < l.width && l.top+l.bottom < l.height) {
		return ErrInvalidOfficeDocument
	}
	if err := l.page(); err != nil {
		return err
	}
	frame := chartRect{l.left, l.top, l.width - l.left - l.right, l.height - l.top - l.bottom}
	scale := 1.0
	if chart.Width > 0 && chart.Height > 0 {
		scale = min(frame.w/chart.Width, frame.h/chart.Height)
		w, h := chart.Width*scale, chart.Height*scale
		frame.x, frame.y = frame.x+(frame.w-w)/2, frame.y+(frame.h-h)/2
		frame.w, frame.h = w, h
	}
	return l.sheetChart(chart, frame, scale, chartLabelBounds{frame.x, frame.x + frame.w})
}

var sheetChartPalette = [][3]uint8{
	{68, 114, 196}, {237, 125, 49}, {112, 173, 71}, {165, 165, 165},
	{255, 192, 0}, {91, 155, 213}, {112, 48, 160}, {192, 80, 77},
}

func (l *layout) sheetChart(chart sheetplot.Chart, frame chartRect, scale float64, labels chartLabelBounds) error {
	if frame.w < 75 || frame.h < 65 {
		return fmt.Errorf("%w: chart has insufficient printable space", sheetplot.ErrUnsupported)
	}
	if err := l.ctx.Err(); err != nil {
		return err
	}
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	l.pdf.ClipPolygon([]gopdf.Point{{X: frame.x, Y: frame.y}, {X: frame.x + frame.w, Y: frame.y},
		{X: frame.x + frame.w, Y: frame.y + frame.h}, {X: frame.x, Y: frame.y + frame.h}})
	l.pdf.SetFillColor(255, 255, 255)
	l.pdf.SetStrokeColor(165, 172, 180)
	l.pdf.SetLineWidth(.45)
	l.pdf.RectFromUpperLeftWithStyle(frame.x, frame.y, frame.w, frame.h, "DF")

	area := chartRect{frame.x + 6, frame.y + 5, frame.w - 12, frame.h - 10}
	if chart.Title != "" {
		if err := l.chartText(chart.Title, area.x, area.y, area.w, 12, "center"); err != nil {
			return err
		}
		area.y, area.h = area.y+17, area.h-17
	}
	var legend chartRect
	var legendColumns int
	if chart.Legend {
		legend, legendColumns = chartLegendFrame(chart, frame, &area, scale)
	}
	var err error
	switch {
	case chart.Circular():
		err = l.chartPie(chart, area)
	case chart.Kind == sheetplot.RadarChart:
		err = l.chartRadar(chart, area)
	default:
		err = l.chartCartesian(chart, area, labels)
	}
	if err != nil || !chart.Legend {
		return err
	}
	return l.chartLegend(chart, legend, legendColumns)
}

func (l *layout) chartText(text string, x, y, width, size float64, align string) error {
	if text == "" || width <= 0 {
		return nil
	}
	text = strings.Join(strings.Fields(text), " ")
	if err := l.setFont(size); err != nil {
		return err
	}
	w, err := l.pdf.MeasureTextWidth(text)
	if err != nil {
		return err
	}
	if w > width {
		size = max(4, size*width/w)
	}
	lines, err := l.lines(text, size, width)
	if err != nil {
		return err
	}
	if len(lines) > 1 {
		text = strings.TrimSpace(lines[0]) + "…"
	} else {
		text = lines[0]
	}
	w, err = l.pdf.MeasureTextWidth(text)
	if err != nil {
		return err
	}
	l.pdf.SetTextColor(45, 57, 69)
	if align == "center" {
		x += max(0, (width-w)/2)
	} else if align == "right" {
		x += max(0, width-w)
	}
	return l.line(text, x, y, size+2)
}

func chartSeriesColor(series sheetplot.ChartSeries, index int) [3]uint8 {
	if series.HasColor {
		return series.Color
	}
	return sheetChartPalette[index%len(sheetChartPalette)]
}

func chartLegendFrame(chart sheetplot.Chart, frame chartRect, plot *chartRect, scale float64) (chartRect, int) {
	n := len(chart.Series)
	if chart.Circular() && n > 0 {
		n = len(chart.Series[0].Values)
	}
	if p := chart.LegendPosition; p != nil && n != 0 {
		x, y := frame.x+p.X*frame.w, frame.y+p.Y*frame.h
		w, h := frame.x+frame.w-x, frame.y+frame.h-y
		columns, rows := n, 1
		if p.Vertical {
			columns, rows = 1, n
		}
		if p.Width > 0 {
			w = min(w, max(p.Width*scale, 10*float64(columns)))
		}
		if p.Height > 0 {
			h = min(h, max(p.Height*scale, 11*float64(rows)))
		}
		if w >= 10*float64(columns) && h >= 11*float64(rows) {
			// Reserve room for a legend along the plot's right or bottom edge.
			if p.X >= 2.0/3 && p.Y < 2.0/3 && x-plot.x >= 75 {
				plot.w = min(plot.w, x-plot.x-3)
			} else if p.Y >= 2.0/3 && y-plot.y >= 40 {
				plot.h = min(plot.h, y-plot.y-2)
			}
			return chartRect{x, y, w, min(h, 13*float64(rows))}, columns
		}
	}
	legend := chartRect{plot.x, plot.y + plot.h - 15, plot.w, 15}
	plot.h -= legend.h + 2
	return legend, n
}

func (l *layout) chartLegend(chart sheetplot.Chart, rect chartRect, columns int) error {
	if columns == 0 {
		return nil
	}
	n := len(chart.Series)
	if chart.Circular() {
		n = len(chart.Series[0].Values)
	}
	if rect.w/float64(columns) < 10 {
		return fmt.Errorf("%w: too many chart legend entries for the print area", sheetplot.ErrUnsupported)
	}
	columnWidth := rect.w / float64(columns)
	rowHeight := rect.h / float64((n+columns-1)/columns)
	for i := 0; i < n; i++ {
		x := rect.x + float64(i%columns)*columnWidth
		y := rect.y + float64(i/columns)*rowHeight
		color := sheetChartPalette[i%len(sheetChartPalette)]
		var text string
		if chart.Circular() {
			if i < len(chart.Series[0].Categories) {
				text = chart.Series[0].Categories[i]
			}
		} else {
			text, color = chart.Series[i].Name, chartSeriesColor(chart.Series[i], i)
		}
		l.pdf.SetFillColor(color[0], color[1], color[2])
		if chart.Kind == sheetplot.BubbleChart {
			drawSlideEllipse(&l.pdf, x, y+4, 5, 5, "F")
		} else if (chart.Kind == sheetplot.ScatterChart || chart.Kind == sheetplot.LineChart || chart.Kind == sheetplot.RadarChart) &&
			chart.Series[i].Marker != nil && chart.Series[i].Marker.Shape != sheetplot.MarkerNone {
			marker := *chart.Series[i].Marker
			marker.Size = min(marker.Size, 5)
			l.drawChartMarker(gopdf.Point{X: x + 2.5, Y: y + 6.5}, marker)
		} else {
			l.pdf.RectFromUpperLeftWithStyle(x, y+4, 5, 5, "F")
		}
		if err := l.chartText(text, x+7, y+1, columnWidth-9, 8, ""); err != nil {
			return err
		}
	}
	return nil
}

func (l *layout) chartPie(chart sheetplot.Chart, area chartRect) error {
	if chart.Kind == sheetplot.PieChart && len(chart.Series) != 1 || area.h < 20 {
		return fmt.Errorf("%w: unsupported circular chart layout", sheetplot.ErrUnsupported)
	}
	radius := min(area.w, area.h)/2 - 3
	center := gopdf.Point{X: area.x + area.w/2, Y: area.y + area.h/2}
	hole := radius * chart.HolePercent / 100
	ringWidth := (radius - hole) / float64(len(chart.Series))
	for ring, series := range chart.Series {
		inner := hole + float64(ring)*ringWidth
		outer := inner + ringWidth
		var total float64
		for _, value := range series.Values {
			if value.Valid {
				total += math.Abs(value.Number)
			}
		}
		if total == 0 {
			continue
		}
		start := (math.Mod(chart.FirstSlice, 360) - 90) * math.Pi / 180
		for i, value := range series.Values {
			if !value.Valid || value.Number == 0 {
				continue
			}
			angle := 2 * math.Pi * (math.Abs(value.Number) / total)
			color := sheetChartPalette[i%len(sheetChartPalette)]
			l.pdf.SetFillColor(color[0], color[1], color[2])
			l.pdf.Polygon(circularSector(center, inner, outer, start, angle), "F")
			start += angle
		}
	}
	return nil
}

func circularSector(center gopdf.Point, inner, outer, start, sweep float64) []gopdf.Point {
	segments := max(2, int(math.Ceil(sweep*24)))
	path := make([]gopdf.Point, 0, segments*2+3)
	point := func(radius float64, step int) gopdf.Point {
		angle := start + sweep*float64(step)/float64(segments)
		return gopdf.Point{X: center.X + radius*math.Cos(angle), Y: center.Y + radius*math.Sin(angle)}
	}
	for i := 0; i <= segments; i++ {
		path = append(path, point(outer, i))
	}
	if inner == 0 {
		path = append(path, center)
	} else {
		for i := segments; i >= 0; i-- {
			path = append(path, point(inner, i))
		}
	}
	return append(path, path[0])
}

type chartScale struct {
	min, max, step float64
	reverse        bool
	logBase        float64
}

const maxChartMajorTicks = 512

func makeChartScale(axis sheetplot.ChartAxis, minValue, maxValue float64, autoIntervals int) (chartScale, error) {
	if axis.LogBase != 0 {
		return makeLogChartScale(axis, minValue, maxValue, autoIntervals)
	}
	if !(minValue < maxValue) {
		span := max(1, math.Abs(minValue)*.1)
		minValue, maxValue = minValue-span, maxValue+span
	}
	if axis.FixedMin {
		minValue = axis.Min
	}
	if axis.FixedMax {
		maxValue = axis.Max
	}
	if !(minValue < maxValue) {
		return chartScale{}, fmt.Errorf("%w: empty numeric chart axis", sheetplot.ErrUnsupported)
	}
	step := axis.MajorUnit
	if step == 0 {
		delta := (maxValue - minValue) / float64(autoIntervals)
		base := math.Pow(10, math.Floor(math.Log10(delta)))
		for _, factor := range []float64{1, 2, 2.5, 5, 10} {
			step = base * factor
			if step >= delta {
				break
			}
		}
	}
	if !(step > 0) || math.IsInf(step, 0) {
		return chartScale{}, fmt.Errorf("%w: invalid numeric chart axis", sheetplot.ErrUnsupported)
	}
	if !axis.FixedMin {
		minValue = math.Floor(minValue/step) * step
	}
	if !axis.FixedMax {
		maxValue = math.Ceil(maxValue/step) * step
	}
	ticks := (maxValue - minValue) / step
	if !(ticks >= 0 && ticks < maxChartMajorTicks) || minValue+step == minValue {
		return chartScale{}, fmt.Errorf("%w: chart major unit produces too many ticks", sheetplot.ErrUnsupported)
	}
	return chartScale{min: minValue, max: maxValue, step: step, reverse: axis.Reverse}, nil
}

func scatterChartScale(axis sheetplot.ChartAxis, low, high float64, expandToZero bool) (chartScale, error) {
	if axis.LogBase != 0 {
		return makeLogChartScale(axis, low, high, 8)
	}
	// Leave space around the outer markers. Keep zero as the natural
	// baseline for a Y series with a broad one-sided range.
	padding := (high - low) / 20
	switch {
	case expandToZero && low > 0 && low <= high*5/6:
		low = 0
	case expandToZero && high < 0 && high >= low*5/6:
		high = 0
	}
	if low < 0 {
		low -= padding
	} else {
		low = max(0, low-padding)
	}
	if high < 0 {
		high = min(0, high+padding)
	} else if high != 0 {
		high += padding
	}
	return makeChartScale(axis, low, high, 8)
}

func (s chartScale) unit(value float64) float64 {
	if s.logBase != 0 {
		value = math.Log10(value) / math.Log10(s.logBase)
	}
	normalized := (value - s.min) / (s.max - s.min)
	if s.reverse {
		return 1 - normalized
	}
	return normalized
}

func (s chartScale) ticks() []float64 {
	if s.logBase != 0 {
		return s.logTicks()
	}
	var ticks []float64
	for i := range maxChartMajorTicks {
		v := s.min + float64(i)*s.step
		if v > s.max+s.step*.00001 {
			break
		}
		ticks = append(ticks, v)
	}
	return ticks
}

func chartTickLabel(value float64) string {
	if value == math.Trunc(value) && math.Abs(value) < 1e11 {
		return strconv.FormatFloat(value, 'f', 0, 64)
	}
	return strconv.FormatFloat(value, 'g', 5, 64)
}

type plotSeries struct {
	series       sheetplot.ChartSeries
	starts, ends []float64
}

func chartPlotValues(chart sheetplot.Chart, count int) ([]plotSeries, float64, float64) {
	plots := make([]plotSeries, len(chart.Series))
	positive, negative := make([]float64, count), make([]float64, count)
	totalsPositive, totalsNegative := make([]float64, count), make([]float64, count)
	stackedTrace := chart.Stacked && (chart.Kind == sheetplot.LineChart || chart.Kind == sheetplot.AreaChart)
	for i, series := range chart.Series {
		if stackedTrace {
			series.Values = stackedChartValues(series.Values, count, chart.EmptyCells)
		}
		plots[i] = plotSeries{series: series, starts: make([]float64, len(series.Values)), ends: make([]float64, len(series.Values))}
	}
	if chart.Percent {
		for _, plot := range plots {
			for i, value := range plot.series.Values {
				if !value.Valid {
					continue
				}
				if stackedTrace {
					totalsPositive[i] += math.Abs(value.Number)
				} else {
					totalsPositive[i] += max(0, value.Number)
					totalsNegative[i] += min(0, value.Number)
				}
			}
		}
	}
	minY, maxY := math.Inf(1), math.Inf(-1)
	if chart.YAxis.LogBase == 0 && (chart.Kind == sheetplot.ColumnChart || chart.Kind == sheetplot.BarChart || chart.Kind == sheetplot.AreaChart) {
		minY, maxY = 0, 0
	}
	if stackedTrace && chart.Percent && chart.YAxis.LogBase == 0 {
		minY, maxY = 0, 1
	}
	for i, plot := range plots {
		series := plot.series
		if chart.YAxis.LogBase == 0 && (series.Kind == sheetplot.ColumnChart || series.Kind == sheetplot.AreaChart) {
			minY, maxY = min(minY, 0), max(maxY, 0)
		}
		for j, value := range series.Values {
			if !value.Valid || !chart.YAxis.Accepts(value.Number) ||
				chart.XY() && chart.XAxis.LogBase != 0 && (j >= len(series.X) || !series.X[j].Valid || !chart.XAxis.Accepts(series.X[j].Number)) {
				continue
			}
			v := value.Number
			if chart.Percent {
				if stackedTrace {
					if total := totalsPositive[j]; total != 0 {
						v = math.Abs(v) / total
					}
				} else if v > 0 {
					v /= totalsPositive[j]
				} else if v < 0 {
					v /= -totalsNegative[j]
				}
			}
			var start float64
			if chart.Stacked || chart.Percent {
				if v < 0 && !stackedTrace {
					start = negative[j]
					negative[j] += v
				} else {
					start = positive[j]
					positive[j] += v
				}
			}
			end := start + v
			if stackedTrace && chart.Percent {
				start, end = min(start, 1), min(end, 1)
			}
			plots[i].starts[j], plots[i].ends[j] = start, end
			minY, maxY = min(minY, end), max(maxY, end)
		}
	}
	if math.IsInf(minY, 0) {
		minY, maxY = 0, 1
	}
	return plots, minY, maxY
}

func (l *layout) chartCartesian(chart sheetplot.Chart, area chartRect, labels chartLabelBounds) error {
	var count int
	var categories []string
	for _, series := range chart.Series {
		count = max(count, len(series.Values))
		if len(categories) == 0 {
			categories = series.Categories
		}
	}
	if count == 0 {
		return nil
	}
	plots, minY, maxY := chartPlotValues(chart, count)
	scatter := chart.XY()
	bubbles := chart.Kind == sheetplot.BubbleChart
	var maxBubble float64
	var bubbleBounds chartRect
	if bubbles {
		bubbleBounds, maxBubble = chartBubbleBounds(chart)
	}
	var scaleY chartScale
	var err error
	switch {
	case bubbles && maxBubble > 0:
		scaleY, err = bubbleChartScale(chart.YAxis, bubbleBounds.y, bubbleBounds.y+bubbleBounds.h, chart.Bubbles.Scale)
	case scatter:
		scaleY, err = scatterChartScale(chart.YAxis, minY, maxY, true)
	default:
		scaleY, err = makeChartScale(chart.YAxis, minY, maxY, 5)
	}
	if err != nil {
		return err
	}
	horizontal := chart.Kind == sheetplot.BarChart
	scaleX := chartScale{max: float64(count), step: 1}
	dates := makeChartDateScale(chart)
	switch {
	case bubbles && maxBubble > 0:
		scaleX, err = bubbleChartScale(chart.XAxis, bubbleBounds.x, bubbleBounds.x+bubbleBounds.w, chart.Bubbles.Scale)
	case bubbles:
		scaleX, err = scatterChartScale(chart.XAxis, 0, 1, false)
	case scatter:
		minX, maxX := math.Inf(1), math.Inf(-1)
		for _, series := range chart.Series {
			for i, point := range series.X {
				yVisible := chart.YAxis.LogBase == 0 || i < len(series.Values) && series.Values[i].Valid && chart.YAxis.Accepts(series.Values[i].Number)
				if point.Valid && chart.XAxis.Accepts(point.Number) && yVisible {
					minX, maxX = min(minX, point.Number), max(maxX, point.Number)
				}
			}
		}
		if math.IsInf(minX, 0) {
			minX, maxX = 0, 1
		}
		scaleX, err = scatterChartScale(chart.XAxis, minX, maxX, false)
	}
	if err != nil {
		return err
	}
	if chart.YTitle != "" {
		if err := l.chartText(chart.YTitle, area.x, area.y, area.w, 8, ""); err != nil {
			return err
		}
		area.y, area.h = area.y+12, area.h-12
	}
	if chart.XTitle != "" {
		if err := l.chartText(chart.XTitle, area.x, area.y+area.h-10, area.w, 8, "center"); err != nil {
			return err
		}
		area.h -= 12
	}
	labelWidth := min(42, area.w*.26)
	var dateTicks []chartDateTick
	var dateLabels []chartDateLabel
	if dates != nil && horizontal {
		var widest float64
		dateTicks, dateLabels, widest, err = l.planChartDateTicks(dates, area.h-15, true)
		if err != nil {
			return err
		}
		// Leave space for full date labels to the left of horizontal bars.
		labelWidth = max(labelWidth, min(widest+3, area.w-24))
	}
	plot := chartRect{area.x + labelWidth, area.y + 2, area.w - labelWidth - 3, area.h - 15}
	if plot.w < 20 || plot.h < 16 {
		return fmt.Errorf("%w: chart plot area is too small", sheetplot.ErrUnsupported)
	}
	l.pdf.SetStrokeColor(220, 225, 230)
	l.pdf.SetLineWidth(.35)
	for _, tick := range scaleY.ticks() {
		number := chartTickLabel(tick)
		if chart.Percent {
			number = chartTickLabel(tick*100) + "%"
		}
		if horizontal {
			x := plot.x + scaleY.unit(tick)*plot.w
			l.pdf.Line(x, plot.y, x, plot.y+plot.h)
			if err := l.chartText(number, x-15, plot.y+plot.h+2, 30, 7, "center"); err != nil {
				return err
			}
		} else {
			y := plot.y + (1-scaleY.unit(tick))*plot.h
			l.pdf.Line(plot.x, y, plot.x+plot.w, y)
			if err := l.chartText(number, area.x, y-4, labelWidth-3, 7, "right"); err != nil {
				return err
			}
		}
	}
	if scatter {
		for _, tick := range scaleX.ticks() {
			x := plot.x + scaleX.unit(tick)*plot.w
			if err := l.chartText(chartTickLabel(tick), x-15, plot.y+plot.h+2, 30, 7, "center"); err != nil {
				return err
			}
		}
	} else if dates != nil {
		if !horizontal {
			dateTicks, dateLabels, _, err = l.planChartDateTicks(dates, plot.w, false)
			if err != nil {
				return err
			}
		}
		if err := l.drawChartDateTicks(dates, dateTicks, dateLabels, plot, area, labelWidth, horizontal, labels); err != nil {
			return err
		}
	} else {
		labelLength := plot.w
		if horizontal {
			labelLength = plot.h
		}
		skipBy := max(1, int(math.Ceil(float64(count)*22/labelLength)))
		for i := 0; i < count; i += skipBy {
			label := strconv.Itoa(i + 1)
			if i < len(categories) {
				label = categories[i]
			}
			position := chartCategoryPosition(chart, i, count)
			if horizontal {
				y := plot.y + position*plot.h
				if err := l.chartText(label, area.x, y-4, labelWidth-3, 7, "right"); err != nil {
					return err
				}
			} else {
				x := plot.x + position*plot.w
				w := plot.w * float64(skipBy) / float64(count)
				left := x - w/2
				if chart.CategoriesOnTicks {
					left = max(area.x, min(left, area.x+area.w-w))
				}
				if err := l.chartText(label, left, plot.y+plot.h+2, w, 7, "center"); err != nil {
					return err
				}
			}
		}
	}
	l.pdf.SetStrokeColor(95, 104, 113)
	l.pdf.RectFromUpperLeft(plot.x, plot.y, plot.w, plot.h)
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	l.pdf.ClipPolygon([]gopdf.Point{{X: plot.x, Y: plot.y}, {X: plot.x + plot.w, Y: plot.y},
		{X: plot.x + plot.w, Y: plot.y + plot.h}, {X: plot.x, Y: plot.y + plot.h}})
	if bubbles {
		return l.drawChartBubbles(chart, plot, scaleX, scaleY, maxBubble)
	}
	barCount := 0
	for _, series := range plots {
		kind := chart.Kind
		if chart.Kind == sheetplot.ComboChart {
			kind = series.series.Kind
		}
		if kind == sheetplot.BarChart || kind == sheetplot.ColumnChart {
			barCount++
		}
	}
	barIndex := 0
	for i, series := range plots {
		color := chartSeriesColor(series.series, i)
		l.pdf.SetStrokeColor(color[0], color[1], color[2])
		l.pdf.SetFillColor(color[0], color[1], color[2])
		l.pdf.SetLineWidth(1)
		group := chart
		if chart.Kind == sheetplot.ComboChart {
			group.Kind = series.series.Kind
		}
		if group.Kind == sheetplot.BarChart || group.Kind == sheetplot.ColumnChart {
			l.chartBars(group, plot, scaleY, dates, series, count, barIndex, barCount)
			barIndex++
		} else {
			l.chartLine(group, plot, scaleX, scaleY, dates, series, count)
		}
	}

	return nil
}

func (l *layout) chartBars(chart sheetplot.Chart, plot chartRect, axis chartScale, dates *chartDateScale, series plotSeries, count, index, countSeries int) {
	horizontal := chart.Kind == sheetplot.BarChart
	length := plot.w
	if horizontal {
		length = plot.h
	}
	thickness := length / float64(count)
	if dates != nil {
		thickness = min(length, length/(dates.max-dates.min))
	}
	band := thickness * .72
	size, offset := band, (thickness-band)/2
	if !chart.Stacked && !chart.Percent {
		size = band / float64(countSeries)
		offset += float64(index) * size
	}
	for i, v := range series.series.Values {
		if !v.Valid || !chart.YAxis.Accepts(series.ends[i]) {
			continue
		}
		from, to := axis.baseline(), axis.unit(series.ends[i])
		if chart.YAxis.Accepts(series.starts[i]) {
			from = axis.unit(series.starts[i])
		}
		low, span := min(from, to), math.Abs(to-from)
		position := float64(i)*thickness + offset
		if chart.XAxis.Reverse {
			position = float64(count-i-1)*thickness + offset
		}
		if dates != nil {
			date, ok := chartDateValue(series.series, i)
			if !ok {
				continue
			}
			position = dates.pointPosition(date)*length - thickness/2 + offset
		}
		if horizontal {
			l.pdf.RectFromUpperLeftWithStyle(plot.x+low*plot.w, plot.y+position, span*plot.w, size, "F")
		} else {
			l.pdf.RectFromUpperLeftWithStyle(plot.x+position, plot.y+(1-low-span)*plot.h, size, span*plot.h, "F")
		}
	}
}

func (l *layout) chartLine(chart sheetplot.Chart, plot chartRect, axisX, axisY chartScale, dates *chartDateScale, series plotSeries, count int) {
	kind := chart.Kind
	var run []gopdf.Point
	var bases []gopdf.Point
	flush := func() {
		if kind == sheetplot.AreaChart && len(run) > 1 {
			if chart.Stacked {
				for i := len(bases) - 1; i >= 0; i-- {
					run = append(run, bases[i])
				}
				l.pdf.Polygon(append(run, run[0]), "F")
			} else {
				base := plot.y + (1-axisY.baseline())*plot.h
				shape := append(run, gopdf.Point{X: run[len(run)-1].X, Y: base}, gopdf.Point{X: run[0].X, Y: base}, run[0])
				l.pdf.Polygon(shape, "F")
			}
		}
		run = run[:0]
		bases = bases[:0]
	}
	for i, value := range series.series.Values {
		if !value.Valid || !chart.YAxis.Accepts(series.ends[i]) {
			if chart.EmptyCells != "span" {
				flush()
			}
			continue
		}
		x := chartCategoryPosition(chart, i, count)
		if dates != nil {
			date, ok := chartDateValue(series.series, i)
			if !ok {
				if chart.EmptyCells != "span" {
					flush()
				}
				continue
			}
			x = dates.pointPosition(date)
		} else if kind == sheetplot.ScatterChart {
			if i >= len(series.series.X) || !series.series.X[i].Valid || !chart.XAxis.Accepts(series.series.X[i].Number) {
				if chart.EmptyCells != "span" {
					flush()
				}
				continue
			}
			x = axisX.unit(series.series.X[i].Number)
		}
		point := gopdf.Point{X: plot.x + x*plot.w, Y: plot.y + (1-axisY.unit(series.ends[i]))*plot.h}
		if (kind == sheetplot.LineChart || chart.LinkScatterPoints) && len(run) != 0 {
			last := run[len(run)-1]
			l.pdf.Line(last.X, last.Y, point.X, point.Y)
		}
		switch kind {
		case sheetplot.ScatterChart:
			if series.series.Marker != nil {
				l.drawChartMarker(point, *series.series.Marker)
			} else if !chart.HideScatterMarkers {
				l.pdf.RectFromUpperLeftWithStyle(point.X-2, point.Y-2, 4, 4, "F")
			}
			if !chart.LinkScatterPoints {
				continue
			}
		case sheetplot.LineChart:
			if series.series.Marker != nil {
				l.drawChartMarker(point, *series.series.Marker)
			} else {
				l.pdf.RectFromUpperLeftWithStyle(point.X-1, point.Y-1, 2, 2, "F")
			}
		}
		run = append(run, point)
		if kind == sheetplot.AreaChart && chart.Stacked {
			base := axisY.baseline()
			if chart.YAxis.Accepts(series.starts[i]) {
				base = axisY.unit(series.starts[i])
			}
			bases = append(bases, gopdf.Point{X: point.X, Y: plot.y + (1-base)*plot.h})
		}
	}
	flush()
}

func chartCategoryPosition(chart sheetplot.Chart, index, count int) float64 {
	position := (float64(index) + .5) / float64(count)
	if chart.CategoriesOnTicks && count > 1 {
		position = float64(index) / float64(count-1)
	}
	if chart.XAxis.Reverse {
		return 1 - position
	}
	return position
}
