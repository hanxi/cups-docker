package docconvert

import (
	"math"
	"strconv"

	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/signintech/gopdf"
)

func (l *layout) chartRadar(chart sheetplot.Chart, area chartRect) error {
	count := 0
	var categories []string
	low, high := 0.0, 0.0
	if chart.YAxis.LogBase != 0 {
		low = math.Inf(1)
	}
	for _, series := range chart.Series {
		count = max(count, len(series.Values))
		if len(series.Categories) > len(categories) {
			categories = series.Categories
		}
		for _, value := range series.Values {
			if value.Valid && chart.YAxis.Accepts(value.Number) {
				low, high = min(low, value.Number), max(high, value.Number)
			}
		}
	}
	count = max(count, len(categories))
	sideLabels := min(54, area.w*.22)
	radius := min(area.w/2-sideLabels, area.h/2-14)
	if chart.HideRadarLabels {
		radius = min(area.w/2-8, area.h/2-8)
	}
	if count == 0 || radius < 8 {
		return nil
	}
	if low == 0 && high == 0 {
		high = 1
	}
	scale, err := makeChartScale(chart.YAxis, low, high, 5)
	if err != nil {
		return err
	}
	center := gopdf.Point{X: area.x + area.w/2, Y: area.y + area.h/2}
	spokes := make([]gopdf.Point, count)
	direction := 1.0
	if chart.XAxis.Reverse {
		direction = -1
	}
	for i := range spokes {
		sin, cos := math.Sincos(direction * 2 * math.Pi * float64(i) / float64(count))
		spokes[i] = gopdf.Point{X: sin, Y: -cos}
	}
	point := func(i int, distance float64) gopdf.Point {
		return gopdf.Point{X: center.X + spokes[i].X*distance, Y: center.Y + spokes[i].Y*distance}
	}

	l.pdf.SetStrokeColor(202, 209, 217)
	l.pdf.SetLineWidth(.45)
	for i := range spokes {
		end := point(i, radius)
		l.pdf.Line(center.X, center.Y, end.X, end.Y)
	}
	ticks := scale.ticks()
	ring := make([]gopdf.Point, count+1)
	// Keep the major intervals, but skip rings that would overlap at print size.
	ringStep := max(1, int(math.Ceil(float64(len(ticks)-1)*8/radius)))
	for i := 0; i < len(ticks); i += ringStep {
		distance := radius * scale.unit(ticks[i])
		if count < 3 || distance <= 0 {
			continue
		}
		for j := range count {
			ring[j] = point(j, distance)
		}
		ring[count] = ring[0]
		l.pdf.Polygon(ring, "D")
	}
	for i, series := range chart.Series {
		if err := l.ctx.Err(); err != nil {
			return err
		}
		var points []gopdf.Point
		var indices []int
		for j := range count {
			if j < len(series.Values) && series.Values[j].Valid && chart.YAxis.Accepts(series.Values[j].Number) {
				points = append(points, point(j, radius*max(0, min(1, scale.unit(series.Values[j].Number)))))
				indices = append(indices, j)
			} else if chart.EmptyCells == "zero" && chart.YAxis.LogBase == 0 {
				points = append(points, point(j, radius*max(0, min(1, scale.unit(0)))))
				indices = append(indices, j)
			}
		}
		if err := l.drawRadarSeries(chart, series, i, count, points, indices); err != nil {
			return err
		}
	}
	labelStep := max(1, int(math.Ceil(float64(len(ticks)-1)*14/radius)))
	for i := 0; i < len(ticks); i += labelStep {
		y := center.Y - radius*scale.unit(ticks[i]) - 4
		if err := l.chartText(chartTickLabel(ticks[i]), center.X+3, y, sideLabels, 6, "left"); err != nil {
			return err
		}
	}
	if chart.HideRadarLabels {
		return nil
	}
	categoryStep := max(1, int(math.Ceil(float64(count)*34/(2*math.Pi*radius))))
	for i := 0; i < count; i += categoryStep {
		label := strconv.Itoa(i + 1)
		if i < len(categories) {
			label = categories[i]
		}
		end := point(i, radius+7)
		x, y := end.X-sideLabels/2, end.Y-5
		x = max(area.x, min(x, area.x+area.w-sideLabels))
		if err := l.chartText(label, x, y, sideLabels, 7, "center"); err != nil {
			return err
		}
	}
	return nil
}

func (l *layout) drawRadarSeries(chart sheetplot.Chart, series sheetplot.ChartSeries, seriesIndex, count int, points []gopdf.Point, indices []int) error {
	if len(points) == 0 {
		return nil
	}
	color := chartSeriesColor(series, seriesIndex)
	l.pdf.SetStrokeColor(color[0], color[1], color[2])
	l.pdf.SetFillColor(color[0], color[1], color[2])
	l.pdf.SetLineWidth(1)
	span := chart.EmptyCells == "span"
	if chart.FillRadar && len(points) >= 3 && (len(points) == count || span) {
		l.pdf.SaveGraphicsState()
		err := l.pdf.SetTransparency(gopdf.Transparency{Alpha: .45, BlendModeType: gopdf.NormalBlendMode})
		if err == nil {
			l.pdf.Polygon(append(points, points[0]), "F")
			l.pdf.ClearTransparency()
		}
		l.pdf.RestoreGraphicsState()
		if err != nil {
			return err
		}
	}
	for i, current := range points {
		previous := (i + len(points) - 1) % len(points)
		connect := len(points) > 1 && (span || (indices[previous]+1)%count == indices[i])
		if i == 0 && len(points) == 2 && (span || indices[1] == indices[0]+1) {
			connect = false // The second vertex draws the same segment.
		}
		if connect {
			start := points[previous]
			l.pdf.Line(start.X, start.Y, current.X, current.Y)
		}
		if series.Marker != nil {
			l.drawChartMarker(current, *series.Marker)
		} else if series.Markers || len(points) == 1 {
			l.pdf.RectFromUpperLeftWithStyle(current.X-1.5, current.Y-1.5, 3, 3, "F")
		}
	}
	return nil
}
