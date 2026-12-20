package docconvert

import (
	"math"
	"time"

	"github.com/hanxi/cups-web/docconvert/internal/legacyxls/biff"
	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/xuri/excelize/v2"
)

const maxChartDate = 2958465 // Excel serial number for 9999-12-31 in the 1900 system.

type chartDateScale struct {
	chartScale
	settings sheetplot.ChartDateAxis
	labels   map[float64]string
	first    float64
}

func makeChartDateScale(chart sheetplot.Chart) *chartDateScale {
	axis := chart.DateAxis
	if axis == nil {
		return nil
	}
	low, high := math.Inf(1), math.Inf(-1)
	labels := make(map[float64]string)
	for _, series := range chart.Series {
		for i := range min(len(series.X), len(series.Values)) {
			date, ok := chartDateValue(series, i)
			if !ok {
				continue
			}
			position := chartDateCoordinate(date, *axis, true)
			low, high = min(low, math.Floor(position)), max(high, math.Ceil(position))
			day := math.Floor(date)
			if i < len(series.Categories) && labels[day] == "" {
				labels[day] = series.Categories[i]
			}
		}
	}
	if math.IsInf(low, 0) {
		return nil
	}
	if axis.FixedMin {
		low = axis.Min
	}
	if axis.FixedMax {
		high = axis.Max
	}
	if low > high {
		return nil
	}
	first := low
	if axis.Between || low == high {
		low, high = low-.5, high+.5
	}
	return &chartDateScale{
		chartScale: chartScale{min: low, max: high, reverse: chart.XAxis.Reverse},
		settings:   *axis,
		labels:     labels,
		first:      first,
	}
}

func chartDateValue(series sheetplot.ChartSeries, i int) (float64, bool) {
	if i >= len(series.X) {
		return 0, false
	}
	v := series.X[i]
	return v.Number, v.Valid && v.Number >= 0 && v.Number <= maxChartDate
}

func chartDateBaseYear(axis sheetplot.ChartDateAxis) int {
	if axis.Date1904 {
		return 1904
	}
	return 1900
}

func chartDateCoordinate(serial float64, axis sheetplot.ChartDateAxis, snap bool) float64 {
	if axis.BaseUnit == sheetplot.DateDays {
		return serial
	}
	date, err := excelize.ExcelDateToTime(serial, axis.Date1904)
	if err != nil {
		return 0
	}
	year := date.Year() - chartDateBaseYear(axis)
	// Serial zero in the 1900 system precedes January 1, 1900.
	if year < 0 {
		return 0
	}
	month := float64(date.Month() - 1)
	if !snap {
		days := time.Date(date.Year(), date.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
		month += float64(date.Day()-1) / float64(days)
	}
	if axis.BaseUnit == sheetplot.DateMonths {
		return float64(year*12) + month
	}
	if snap {
		return float64(year)
	}
	return float64(year) + month/12
}

func (s *chartDateScale) firstSerial() float64 {
	year := chartDateBaseYear(s.settings)
	switch s.settings.BaseUnit {
	case sheetplot.DateMonths:
		return chartExcelSerialDay(time.Date(year, 1+time.Month(s.first), 1, 0, 0, 0, 0, time.UTC), s.settings.Date1904)
	case sheetplot.DateYears:
		return chartExcelSerialDay(time.Date(year+int(s.first), 1, 1, 0, 0, 0, 0, time.UTC), s.settings.Date1904)
	default:
		return s.first
	}
}

func (s *chartDateScale) pointPosition(serial float64) float64 {
	return s.unit(chartDateCoordinate(serial, s.settings, true))
}

func (s *chartDateScale) tickPosition(serial float64) float64 {
	return s.unit(chartDateCoordinate(serial, s.settings, false))
}

type chartDateTick struct {
	serial float64
	label  string
}

func (s *chartDateScale) dateTicks(available float64) []chartDateTick {
	step, unit := s.settings.Major, s.settings.MajorUnit
	if step == 0 {
		step = max(1, int(math.Ceil((s.max-s.min)/max(1, math.Floor(available/19)))))
		unit = s.settings.BaseUnit
	}
	first := s.firstSerial()
	if first > maxChartDate {
		return nil
	}
	var start time.Time
	if unit != sheetplot.DateDays {
		var err error
		start, err = excelize.ExcelDateToTime(first, s.settings.Date1904)
		if err != nil {
			return nil
		}
	}
	var ticks []chartDateTick
	for i := range maxChartMajorTicks {
		serial := first + float64(i*step)
		if unit != sheetplot.DateDays && i > 0 {
			month := start.Month()
			year := start.Year()
			if unit == sheetplot.DateMonths {
				month += time.Month(i * step)
			} else {
				year += i * step
			}
			lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
			date := time.Date(year, month, min(start.Day(), lastDay), 0, 0, 0, 0, time.UTC)
			serial = chartExcelSerialDay(date, s.settings.Date1904)
		}
		if serial > maxChartDate || chartDateCoordinate(serial, s.settings, false) > s.max {
			break
		}
		label := s.labels[serial]
		if s.settings.LabelFormat != "" {
			label = biff.FormatNumber(serial, s.settings.LabelFormat, s.settings.Date1904)
		} else if label == "" {
			date, err := excelize.ExcelDateToTime(serial, s.settings.Date1904)
			if err != nil {
				break
			}
			switch min(s.settings.BaseUnit, unit) {
			case sheetplot.DateMonths:
				label = date.Format("2006-01")
			case sheetplot.DateYears:
				label = date.Format("2006")
			default:
				label = date.Format("2006-01-02")
			}
		}
		ticks = append(ticks, chartDateTick{serial: serial, label: label})
	}
	return ticks
}

func chartExcelSerialDay(date time.Time, date1904 bool) float64 {
	if date1904 {
		return float64((date.Unix() - time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC).Unix()) / 86400)
	}
	serial := (date.Unix() - time.Date(1899, 12, 31, 0, 0, 0, 0, time.UTC).Unix()) / 86400
	if serial >= 60 {
		serial++ // Excel counts 1900-02-29 as a day.
	}
	return float64(serial)
}

func (l *layout) drawChartDateTicks(scale *chartDateScale, plot, area chartRect, labelWidth float64, horizontal bool, labels chartLabelBounds) error {
	length := plot.w
	if horizontal {
		length = plot.h
	}
	ticks := scale.dateTicks(length)
	step := length
	for i := 1; i < len(ticks); i++ {
		step = min(step, length*math.Abs(scale.tickPosition(ticks[i].serial)-scale.tickPosition(ticks[i-1].serial)))
	}
	for _, tick := range ticks {
		position := scale.tickPosition(tick.serial)
		if horizontal {
			y := plot.y + position*plot.h
			l.pdf.Line(plot.x-2, y, plot.x, y)
			if err := l.chartText(tick.label, area.x, y-4, labelWidth-3, 7, "right"); err != nil {
				return err
			}
		} else {
			x, y := plot.x+position*plot.w, plot.y+plot.h
			l.pdf.Line(x, y, x, y+2)
			if x < labels.left || x >= labels.right {
				continue
			}
			// Intersect each label's slot with its print pane, retaining
			// room for the neighboring labels on that pane.
			left, right := max(labels.left, x-step/2), min(labels.right, x+step/2)
			if err := l.chartText(tick.label, left, y+2, right-left, 7, "center"); err != nil {
				return err
			}
		}
	}
	return nil
}
