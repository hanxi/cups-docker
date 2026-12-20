package legacyxls

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"unicode/utf16"

	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
)

const (
	maxChartSeries = 64
	maxChartPoints = 4096
)

type pendingChart struct {
	chart      sheetplot.Chart
	source     int
	series     []chartSourceSeries
	cache      map[chartCacheKey]chartDatum
	titles     [3]chartSource
	autoTitle  bool
	dateFormat uint16
	print      ChartPrintSettings
}

type chartCacheKey struct{ kind, series, row int }

type chartDatum struct {
	value sheetplot.ChartValue
	text  string
}

type chartSourceSeries struct {
	text        string
	sources     [4]chartSource
	points      int
	categories  int
	bubbleSizes int
	color       [3]uint8
	hasColor    bool
	fill        [3]uint8
	hasFill     bool
	markers     bool
	marker      *sheetplot.ChartMarker
}

type chartSource struct {
	reference          []byte
	linked             bool
	automatic          bool
	useOwnNumberFormat bool
}

func readBIFFChart(ctx context.Context, data []byte, offset *int, source int, standalone bool) (pendingChart, error) {
	bof, err := nextRecord(data, offset)
	if err != nil || bof.code != 0x0809 || len(bof.data) < 4 || le.Uint16(bof.data[2:]) != 0x0020 {
		return pendingChart{}, errors.New("invalid BIFF chart BOF")
	}
	result := pendingChart{source: source, cache: make(map[chartCacheKey]chartDatum)}
	depth, seriesDepth, axis, cacheKind := 0, -1, -1, 0
	legendDepth := -1
	axisDepth := -1
	seriesStyleDepth := -1
	legendVertical := false
	var categoryFlags uint16
	var blanks byte
	cacheRecords := 0
	var title string
	var titleSource chartSource
	var textFlags uint16
	seriesRecord := func() *chartSourceSeries {
		if seriesDepth < 0 {
			return nil
		}
		return &result.series[len(result.series)-1]
	}
	for {
		if err := ctx.Err(); err != nil {
			return pendingChart{}, err
		}
		rec, err := nextRecord(data, offset)
		if err != nil {
			return pendingChart{}, err
		}
		switch rec.code {
		case 0x000a:
			if depth != 0 || result.chart.Kind == "" || len(result.series) == 0 {
				return pendingChart{}, fmt.Errorf("%w: incomplete chart", ErrUnsupportedLayout)
			}
			if result.chart.DateAxis != nil {
				result.chart.DateAxis.Between = categoryFlags&1 != 0
			}
			if result.chart.Stacked && (result.chart.Kind == sheetplot.LineChart || result.chart.Kind == sheetplot.AreaChart) {
				result.chart.CategoriesOnTicks = categoryFlags&1 == 0
				switch blanks {
				case 1:
					result.chart.EmptyCells = "zero"
				case 2:
					result.chart.EmptyCells = "span"
				}
			}
			return result, nil
		case 0x00a1: // Setup for the chart sheet.
			if standalone {
				if len(rec.data) < 12 {
					return pendingChart{}, errors.New("invalid chart sheet page setup")
				}
				result.print.Paper, result.print.Orientation = savedPaperSetup(rec.data)
			}
		case 0x0026, 0x0027, 0x0028, 0x0029:
			if standalone {
				if len(rec.data) != 8 {
					return pendingChart{}, errors.New("invalid chart sheet print margin")
				}
				margin := math.Float64frombits(le.Uint64(rec.data))
				if !validPrintMargin(margin) {
					return pendingChart{}, errors.New("invalid chart sheet print margin")
				}
				result.print.Margins[rec.code-0x0026] = &margin
			}
		case 0x1033: // Begin
			depth++
		case 0x1034: // End
			depth--
			if depth < 0 {
				return pendingChart{}, errors.New("unbalanced BIFF chart records")
			}
			if depth == seriesDepth {
				seriesDepth = -1
			}
			if depth == seriesStyleDepth {
				seriesStyleDepth = -1
			}
			if depth == legendDepth {
				legendDepth = -1
			}
			if depth == axisDepth {
				axisDepth = -1
			}
		case 0x1002: // Chart: ideal aspect ratio of a standalone chart.
			if len(rec.data) < 16 {
				return pendingChart{}, errors.New("truncated BIFF chart geometry")
			}
			result.chart.Width = float64(int32(le.Uint32(rec.data[8:]))) / 65536
			result.chart.Height = float64(int32(le.Uint32(rec.data[12:]))) / 65536
		case 0x1003: // Series
			if len(rec.data) < 8 || seriesDepth >= 0 || len(result.series) >= maxChartSeries {
				return pendingChart{}, fmt.Errorf("%w: invalid or excessive chart series", ErrUnsupportedLayout)
			}
			categories, values := int(le.Uint16(rec.data[4:])), int(le.Uint16(rec.data[6:]))
			if values < 1 || max(values, categories) > maxChartPoints {
				return pendingChart{}, fmt.Errorf("%w: invalid chart point count", ErrUnsupportedLayout)
			}
			seriesDepth = depth
			series := chartSourceSeries{points: values, categories: categories}
			if len(rec.data) >= 12 {
				series.bubbleSizes = int(le.Uint16(rec.data[10:]))
			}
			result.series = append(result.series, series)
		case 0x1051: // BRAI
			id, src, err := readChartSource(rec.data)
			if err != nil {
				return pendingChart{}, err
			}
			if series := seriesRecord(); series != nil && id < len(series.sources) {
				series.sources[id] = src
			} else if series == nil && id == 0 {
				titleSource = src
			}
		case 0x100d: // SeriesText
			if len(rec.data) < 3 {
				return pendingChart{}, errors.New("truncated BIFF chart caption")
			}
			text, err := chartUnicode(rec.data[3:], int(rec.data[2]))
			if err != nil {
				return pendingChart{}, err
			}
			if series := seriesRecord(); series != nil {
				series.text = text
			} else {
				title = text
			}
		case 0x1025: // Text: start a new title/label collection.
			title, titleSource, textFlags = "", chartSource{}, 0
			if len(rec.data) >= 26 {
				textFlags = le.Uint16(rec.data[24:])
			}
		case 0x1027: // ObjectLink
			if len(rec.data) < 6 {
				return pendingChart{}, errors.New("truncated BIFF chart title link")
			}
			switch index := int(le.Uint16(rec.data)); index {
			case 1, 2, 3:
				text := [...]*string{&result.chart.Title, &result.chart.YTitle, &result.chart.XTitle}
				if textFlags&0x0040 != 0 { // fDeleted
					*text[index-1], result.titles[index-1] = "", chartSource{}
				} else {
					*text[index-1], result.titles[index-1] = title, titleSource
				}
				if index == 1 {
					result.autoTitle = textFlags&0x0050 == 0x0010 // fAutoText and !fDeleted
				}
			}
		case 0x100a, 0x1007: // AreaFormat or LineFormat.
			// The series style is part of the first DataFormat collection.
			flagsAt := 8
			if rec.code == 0x100a {
				flagsAt = 10
			}
			if series := seriesRecord(); series != nil && len(rec.data) >= flagsAt+2 &&
				le.Uint16(rec.data[flagsAt:])&1 == 0 {
				if rec.code == 0x100a && !series.hasFill && le.Uint16(rec.data[8:]) != 0 {
					copy(series.fill[:], rec.data[:3])
					series.hasFill = true
				}
				if !series.hasColor {
					copy(series.color[:], rec.data[:3])
					series.hasColor = true
				}
			}
		case 0x1006: // DataFormat. A point index of 0xffff formats the whole series.
			if seriesRecord() != nil && len(rec.data) >= 6 && le.Uint16(rec.data) == 0xffff {
				seriesStyleDepth = depth
			}
		case 0x1009: // MarkerFormat.
			if series := seriesRecord(); series != nil && seriesStyleDepth >= 0 && depth == seriesStyleDepth+1 && len(rec.data) >= 10 {
				series.markers = le.Uint16(rec.data[8:]) != 0
				series.marker = decodeChartMarker(rec.data)
			}
		case 0x101d: // Axis.
			if len(rec.data) >= 2 {
				axis = int(le.Uint16(rec.data))
				axisDepth = depth
			}
		case 0x104e: // IFmtRecord: label number format within the axis.
			if axis == 0 && axisDepth >= 0 && depth == axisDepth+1 && len(rec.data) == 2 {
				result.dateFormat = le.Uint16(rec.data)
			}
		case 0x089e: // CrtMlFrt: extended axis properties.
			if axis == 0 && axisDepth >= 0 && depth == axisDepth+1 && result.chart.DateAxis != nil {
				if format := readChartDateFormat(rec.data, data, offset); format != "" {
					result.chart.DateAxis.LabelFormat = format
				}
			} else if axisDepth >= 0 && depth == axisDepth+1 {
				var valueAxis *sheetplot.ChartAxis
				switch axis {
				case 0:
					valueAxis = &result.chart.XAxis
				case 1:
					valueAxis = &result.chart.YAxis
				}
				if valueAxis != nil && valueAxis.LogBase != 0 {
					applyChartLogExtension(valueAxis, readChartExtension(rec.data, data, offset))
				}
			}
		case 0x101f: // ValueRange.
			if len(rec.data) < 42 || axis < 0 || axis > 1 {
				return pendingChart{}, fmt.Errorf("%w: invalid chart axis", ErrUnsupportedLayout)
			}
			value, err := decodeChartAxis(rec.data)
			if err != nil {
				return pendingChart{}, err
			}
			if axis == 0 {
				result.chart.XAxis = value
			} else {
				result.chart.YAxis = value
			}
		case 0x1020: // CatSerRange.
			if axis == 0 && len(rec.data) >= 8 {
				categoryFlags = le.Uint16(rec.data[6:])
				result.chart.XAxis.Reverse = categoryFlags&4 != 0
			}
		case 0x1062: // AxcExt.
			if axis == 0 {
				result.chart.DateAxis = decodeChartDateAxis(rec.data)
			}
		case 0x1044: // ShtProps.
			if len(rec.data) >= 3 {
				blanks = rec.data[2]
			}
		case 0x1015: // Legend.
			result.chart.Legend = true
			if len(rec.data) >= 20 {
				legendDepth = depth
				legendVertical = le.Uint16(rec.data[18:])&0x10 != 0
			}
		case 0x104f: // Pos.
			if legendDepth >= 0 && depth == legendDepth+1 {
				result.chart.LegendPosition = decodeLegendPosition(rec.data, legendVertical)
			}
		case 0x1014: // ChartFormat, preceding the group's chart type.
			if len(rec.data) >= 18 {
				result.chart.Bubbles.VaryColors = le.Uint16(rec.data[16:])&1 != 0
			}
		case 0x1017, 0x1018, 0x1019, 0x101a, 0x101b, 0x103e, 0x1040:
			if err := readBIFFChartKind(&result.chart, rec); err != nil {
				return pendingChart{}, err
			}
		case 0x103a, 0x103f, 0x1061, 0x1063:
			// 3-D, surface, and pie-of-pie groups require
			// geometry outside the supported two-dimensional chart layout.
			return pendingChart{}, fmt.Errorf("%w: chart record 0x%04x", ErrUnsupportedLayout, rec.code)
		case 0x1065: // SIIndex: values, categories, or bubbles.
			if len(rec.data) != 2 {
				return pendingChart{}, errors.New("invalid BIFF chart cache index")
			}
			cacheKind = int(le.Uint16(rec.data))
		case 0x0203, 0x0204, 0x0201, 0x0205:
			if cacheKind == 1 || cacheKind == 2 || cacheKind == 3 && result.chart.Kind == sheetplot.BubbleChart {
				cacheRecords++
				if cacheRecords > maxCells {
					return pendingChart{}, fmt.Errorf("%w: excessive BIFF chart cache", ErrUnsupportedLayout)
				}
				if err := result.readCacheCell(cacheKind, rec); err != nil {
					return pendingChart{}, err
				}
			}
		case 0x0809:
			return pendingChart{}, fmt.Errorf("%w: nested BIFF chart", ErrUnsupportedLayout)
		}
	}
}

func decodeChartMarker(data []byte) *sheetplot.ChartMarker {
	if len(data) < 20 {
		return nil
	}
	shape := le.Uint16(data[8:])
	if shape > uint16(sheetplot.MarkerPlus) {
		return nil
	}
	flags := le.Uint16(data[10:])
	size := le.Uint32(data[16:])
	if size < 40 || size > 1440 {
		size = 100 // Default marker size in twips.
	}
	return &sheetplot.ChartMarker{
		Shape: sheetplot.MarkerShape(shape), Size: float64(size) / 20,
		Stroke: [3]uint8(data[:3]), Fill: [3]uint8(data[4:7]),
		HideFill: flags&0x10 != 0, HideStroke: flags&0x20 != 0,
	}
}

func decodeChartDateAxis(data []byte) *sheetplot.ChartDateAxis {
	if len(data) < 18 {
		return nil
	}
	flags := le.Uint16(data[16:])
	if flags&0x10 == 0 {
		return nil
	}
	axis := &sheetplot.ChartDateAxis{
		Min: float64(le.Uint16(data)), Max: float64(le.Uint16(data[2:])),
		FixedMin: flags&1 == 0, FixedMax: flags&2 == 0,
	}
	if base := le.Uint16(data[12:]); flags&0x20 == 0 && base <= uint16(sheetplot.DateYears) {
		axis.BaseUnit = sheetplot.DateUnit(base)
	}
	if flags&4 == 0 {
		step, unit := le.Uint16(data[4:]), le.Uint16(data[6:])
		if step > 0 && unit <= uint16(sheetplot.DateYears) {
			axis.Major = int(step)
			axis.MajorUnit = sheetplot.DateUnit(unit)
		}
	}
	return axis
}

func decodeLegendPosition(data []byte, vertical bool) *sheetplot.ChartLegendPosition {
	const (
		absoluteSize = 1
		ownerSize    = 2
		chartOrigin  = 5
		unitsPerSide = 4000.0 // SPRC
	)
	if len(data) < 20 || le.Uint16(data) != chartOrigin {
		return nil
	}
	x, y := int16(le.Uint16(data[4:])), int16(le.Uint16(data[8:]))
	if x < 0 || x >= unitsPerSide || y < 0 || y >= unitsPerSide {
		return nil
	}
	position := &sheetplot.ChartLegendPosition{X: float64(x) / unitsPerSide, Y: float64(y) / unitsPerSide, Vertical: vertical}
	switch le.Uint16(data[2:]) {
	case absoluteSize:
		position.Width = float64(max(0, int16(le.Uint16(data[12:]))))
		position.Height = float64(max(0, int16(le.Uint16(data[16:]))))
	case ownerSize:
	default:
		return nil
	}
	return position
}

func decodeChartAxis(data []byte) (sheetplot.ChartAxis, error) {
	flags := le.Uint16(data[40:])
	axis := sheetplot.ChartAxis{
		Min: math.Float64frombits(le.Uint64(data)), Max: math.Float64frombits(le.Uint64(data[8:])),
		FixedMin: flags&1 == 0, FixedMax: flags&2 == 0, Reverse: flags&0x40 != 0,
	}
	if axis.FixedMin && !validChartNumber(axis.Min) || axis.FixedMax && !validChartNumber(axis.Max) {
		return sheetplot.ChartAxis{}, fmt.Errorf("%w: unsupported chart axis scale", ErrUnsupportedLayout)
	}
	if flags&0x20 != 0 {
		axis.LogBase = 10
		// BIFF stores the base-10 logarithm of explicit bounds.
		if axis.FixedMin {
			axis.Min = math.Pow(10, axis.Min)
		}
		if axis.FixedMax {
			axis.Max = math.Pow(10, axis.Max)
		}
	}
	if flags&0x04 == 0 { // fAutoMajor
		axis.MajorUnit = math.Float64frombits(le.Uint64(data[16:]))
		if axis.MajorUnit < 0 || axis.MajorUnit == 0 && axis.LogBase == 0 || !validChartNumber(axis.MajorUnit) {
			return sheetplot.ChartAxis{}, fmt.Errorf("%w: invalid chart major unit", ErrUnsupportedLayout)
		}
	}
	return axis, nil
}

func readBIFFChartKind(chart *sheetplot.Chart, rec record) error {
	if chart.Kind != "" {
		return fmt.Errorf("%w: combined chart groups", ErrUnsupportedLayout)
	}
	if len(rec.data) < 2 {
		return errors.New("truncated BIFF chart type")
	}
	switch rec.code {
	case 0x1017:
		if len(rec.data) < 6 {
			return errors.New("truncated BIFF bar chart")
		}
		flags := le.Uint16(rec.data[4:])
		chart.Kind = sheetplot.ColumnChart
		if flags&1 != 0 {
			chart.Kind = sheetplot.BarChart
		}
		chart.Stacked, chart.Percent = flags&2 != 0, flags&4 != 0
	case 0x1018, 0x101a:
		flags := le.Uint16(rec.data)
		chart.Kind = sheetplot.LineChart
		if rec.code == 0x101a {
			chart.Kind = sheetplot.AreaChart
		}
		chart.Stacked, chart.Percent = flags&1 != 0, flags&2 != 0
	case 0x1019:
		if len(rec.data) < 6 {
			return errors.New("truncated BIFF pie chart")
		}
		chart.Kind = sheetplot.PieChart
		chart.FirstSlice = float64(le.Uint16(rec.data))
		if p := le.Uint16(rec.data[2:]); p > 0 {
			if p > 90 {
				return fmt.Errorf("%w: invalid doughnut hole size", ErrUnsupportedLayout)
			}
			chart.Kind = sheetplot.DoughnutChart
			chart.HolePercent = float64(p)
		}
	case 0x101b:
		if len(rec.data) < 6 {
			return errors.New("truncated BIFF scatter chart")
		}
		chart.Kind = sheetplot.ScatterChart
		if flags := le.Uint16(rec.data[4:]); flags&1 != 0 {
			scale, sizeRepresents := le.Uint16(rec.data), le.Uint16(rec.data[2:])
			if scale > 300 || sizeRepresents < 1 || sizeRepresents > 2 {
				return errors.New("invalid BIFF bubble sizing")
			}
			chart.Kind = sheetplot.BubbleChart
			chart.Bubbles.Scale = float64(scale)
			chart.Bubbles.SizeIsWidth = sizeRepresents == 2
			chart.Bubbles.ShowNegative = flags&2 != 0
		}
	case 0x103e, 0x1040:
		// Calc writes the flags alone and omits the reserved trailing word.
		if len(rec.data) != 2 && len(rec.data) != 4 {
			return errors.New("invalid BIFF radar chart")
		}
		chart.Kind = sheetplot.RadarChart
		chart.FillRadar = rec.code == 0x1040
		chart.HideRadarLabels = le.Uint16(rec.data)&1 == 0
	}
	return nil
}

func readChartSource(data []byte) (int, chartSource, error) {
	if len(data) < 8 {
		return 0, chartSource{}, errors.New("truncated BIFF chart source")
	}
	size := int(le.Uint16(data[6:]))
	if size > len(data)-8 || data[1] > 2 {
		return 0, chartSource{}, errors.New("invalid BIFF chart source")
	}
	return int(data[0]), chartSource{
		reference: data[8 : 8+size], linked: data[1] == 2, automatic: data[1] == 0, useOwnNumberFormat: le.Uint16(data[2:])&1 != 0,
	}, nil
}

func chartUnicode(data []byte, count int) (string, error) {
	if len(data) == 0 || count < 0 || data[0]&^byte(1) != 0 {
		return "", errors.New("invalid BIFF chart string")
	}
	w := 1 + int(data[0])
	if count*w > len(data)-1 {
		return "", errors.New("truncated BIFF chart string")
	}
	units := make([]uint16, count)
	for i := range units {
		if w == 1 {
			units[i] = uint16(data[1+i])
		} else {
			units[i] = le.Uint16(data[1+2*i:])
		}
	}
	return string(utf16.Decode(units)), nil
}

func (chart *pendingChart) readCacheCell(kind int, r record) error {
	if len(r.data) < 6 {
		return errors.New("truncated BIFF chart data cache")
	}
	key := chartCacheKey{kind: kind, row: int(le.Uint16(r.data)), series: int(le.Uint16(r.data[2:]))}
	if key.row >= maxChartPoints || key.series >= maxChartSeries {
		return fmt.Errorf("%w: BIFF chart cache index out of bounds", ErrUnsupportedLayout)
	}
	var datum chartDatum
	switch r.code {
	case 0x0203:
		if len(r.data) < 14 {
			return errors.New("truncated BIFF chart cache value")
		}
		number := math.Float64frombits(le.Uint64(r.data[6:]))
		if validChartNumber(number) {
			datum.value = sheetplot.ChartValue{Number: number, Valid: true}
			datum.text = strconv.FormatFloat(number, 'g', -1, 64)
		}
	case 0x0204:
		if len(r.data) < 8 {
			return errors.New("truncated BIFF chart cache label")
		}
		text, err := chartUnicode(r.data[8:], int(le.Uint16(r.data[6:])))
		if err != nil {
			return err
		}
		datum.text = text
	}
	chart.cache[key] = datum
	return nil
}

func validChartNumber(number float64) bool {
	return !math.IsNaN(number) && !math.IsInf(number, 0) && math.Abs(number) <= 1e100
}
