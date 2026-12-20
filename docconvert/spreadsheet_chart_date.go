package docconvert

import (
	"math"
	"slices"
	"strings"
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

func (s *chartDateScale) dateTicks(maxIntervals int) []chartDateTick {
	step, unit := s.settings.Major, s.settings.MajorUnit
	if step == 0 {
		step = max(1, int(math.Ceil((s.max-s.min)/float64(max(1, maxIntervals)))))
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

const (
	chartDateLabelSize = 7.0
	chartDateMinSize   = 4.0
	chartDateLabelGap  = 2.0
)

type chartDateLabel struct {
	text           string
	center, extent float64
}

type chartDateLabelSlot struct {
	chartDateLabel
	start, end float64
}

// chartDateLabelSlots allocates space in axis order. The first pass selects
// complete labels at their minimum size. The second shares the spare space
// between adjacent labels so they can use larger type when room permits.
func chartDateLabelSlots(labels []chartDateLabel, first, last float64) []chartDateLabelSlot {
	var slots []chartDateLabelSlot
	for _, label := range labels {
		if label.center < first || label.center >= last || label.extent > last-first {
			continue
		}
		start := max(first, min(label.center-label.extent/2, last-label.extent))
		if n := len(slots); n != 0 && start < slots[n-1].end+chartDateLabelGap {
			continue
		}
		slots = append(slots, chartDateLabelSlot{label, start, start + label.extent})
	}
	start := first
	for i := range slots {
		end, next := last, last
		if i+1 < len(slots) {
			mid := (slots[i].end + slots[i+1].start) / 2
			end, next = mid-chartDateLabelGap/2, mid+chartDateLabelGap/2
		}
		slots[i].start, slots[i].end = start, end
		start = next
	}
	return slots
}

func (l *layout) chartDateLabels(scale *chartDateScale, ticks []chartDateTick, length float64, vertical bool) ([]chartDateLabel, float64, error) {
	if err := l.setFont(chartDateMinSize); err != nil {
		return nil, 0, err
	}
	var labels []chartDateLabel
	var widest float64
	for _, tick := range ticks {
		text := l.printableOfficeText(strings.Join(strings.Fields(tick.label), " "))
		if text == "" {
			continue
		}
		width, err := l.pdf.MeasureTextWidth(text)
		if err != nil {
			return nil, 0, err
		}
		widest = max(widest, width+.1)
		extent := width + .1
		if vertical {
			extent = chartDateLabelSize + 2
		}
		labels = append(labels, chartDateLabel{text, scale.tickPosition(tick.serial) * length, extent})
	}
	if scale.reverse {
		slices.Reverse(labels)
	}
	return labels, widest, nil
}

func (l *layout) planChartDateTicks(scale *chartDateScale, length float64, vertical bool) ([]chartDateTick, []chartDateLabel, float64, error) {
	ticks := scale.dateTicks(int(length / (chartDateLabelSize + chartDateLabelGap)))
	labels, widest, err := l.chartDateLabels(scale, ticks, length, vertical)
	if err != nil {
		return nil, nil, 0, err
	}
	required := widest
	if vertical {
		required = chartDateLabelSize + 2
	}
	if fit := int(length / (required + chartDateLabelGap)); scale.settings.Major == 0 && len(ticks) > fit+1 {
		ticks = scale.dateTicks(fit)
		labels, widest, err = l.chartDateLabels(scale, ticks, length, vertical)
	}
	return ticks, labels, widest, err
}

func (l *layout) printChartDateLabel(text string, x, y, width float64, rightAligned bool) error {
	size := chartDateLabelSize
	if err := l.setFont(size); err != nil {
		return err
	}
	advance, err := l.pdf.MeasureTextWidth(text)
	if err != nil {
		return err
	}
	if advance > width {
		size *= width / advance
		if size < chartDateMinSize {
			return nil
		}
		if err := l.setFont(size); err != nil {
			return err
		}
		advance, err = l.pdf.MeasureTextWidth(text)
		if err != nil {
			return err
		}
	}
	indent := max(0, width-advance)
	if rightAligned {
		x += indent
	} else {
		x += indent / 2
	}
	l.pdf.SetTextColor(45, 57, 69)
	return l.line(text, x, y, size+2)
}

func (l *layout) drawChartDateTicks(scale *chartDateScale, ticks []chartDateTick, dateLabels []chartDateLabel, plot, area chartRect, labelWidth float64, horizontal bool, labels chartLabelBounds) error {
	for _, tick := range ticks {
		position := scale.tickPosition(tick.serial)
		if horizontal {
			y := plot.y + position*plot.h
			l.pdf.Line(plot.x-2, y, plot.x, y)
		} else {
			x, y := plot.x+position*plot.w, plot.y+plot.h
			l.pdf.Line(x, y, x, y+2)
		}
	}
	if horizontal {
		if plot.x < labels.left || plot.x >= labels.right {
			return nil
		}
		x := max(area.x, labels.left)
		width := min(area.x+labelWidth-3, labels.right) - x
		for _, slot := range chartDateLabelSlots(dateLabels, -5, plot.h+5) {
			if err := l.printChartDateLabel(slot.text, x, plot.y+slot.center-4, width, true); err != nil {
				return err
			}
		}
		return nil
	}
	for _, slot := range chartDateLabelSlots(dateLabels, labels.left-plot.x, labels.right-plot.x) {
		width := min(slot.end-slot.start, slot.extent*chartDateLabelSize/chartDateMinSize)
		start := max(slot.start, min(slot.center-width/2, slot.end-width))
		if err := l.printChartDateLabel(slot.text, plot.x+start, plot.y+plot.h+2, width, false); err != nil {
			return err
		}
	}
	return nil
}
