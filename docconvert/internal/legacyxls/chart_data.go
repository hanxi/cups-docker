package legacyxls

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"

	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/xuri/excelize/v2"
)

type chartData struct {
	sink                 *sink
	sheets               map[int]worksheet
	catalog              workbookCatalog
	raw                  map[int]map[int]sheetplot.ChartValue
	budget               int
	chartPointsRemaining int
}

type chartRange struct {
	sheet             int
	firstRow, lastRow int
	firstCol, lastCol int
}

func (s *sink) finishCharts(catalog workbookCatalog) (*Workbook, error) {
	if len(catalog.sheets)+len(catalog.chartSheets) == 0 {
		return nil, errors.New("workbook has no printable sheets")
	}
	rendered := &Workbook{Charts: make(map[string][]sheetplot.Chart), ChartSheets: make(map[string]ChartPrintSettings),
		PrintGrids: s.printGrids, SheetLabels: make(map[string]string)}
	data := &chartData{sink: s, sheets: make(map[int]worksheet), catalog: catalog, raw: make(map[int]map[int]sheetplot.ChartValue), budget: maxCells, chartPointsRemaining: maxCells}
	for _, sheet := range catalog.sheets {
		data.sheets[sheet.index] = sheet
	}
	for _, sheet := range catalog.chartSheets {
		offset := sheet.offset
		pending, err := readBIFFChart(s.ctx, s.workbookData, &offset, sheet.index, true)
		if err != nil {
			return nil, fmt.Errorf("chart sheet %q: %w", sheet.label, err)
		}
		chart, err := data.resolve(pending)
		if err != nil {
			return nil, fmt.Errorf("chart sheet %q: %w", sheet.label, err)
		}
		rendered.Charts[sheet.name] = []sheetplot.Chart{chart}
		rendered.ChartSheets[sheet.name] = pending.print
	}
	order := append(append([]worksheet(nil), catalog.sheets...), catalog.chartSheets...)
	sort.Slice(order, func(i, j int) bool { return order[i].index < order[j].index })
	for _, sheet := range order {
		if sheet.hidden {
			continue
		}
		rendered.Order = append(rendered.Order, sheet.name)
		rendered.SheetLabels[sheet.name] = sheet.label
		for _, pending := range s.charts[sheet.index] {
			chart, err := data.resolve(pending)
			if err != nil {
				return nil, fmt.Errorf("worksheet %q: %w", sheet.label, err)
			}
			rendered.Charts[sheet.name] = append(rendered.Charts[sheet.name], chart)
		}
	}
	if len(rendered.Order) == 0 {
		return nil, errors.New("workbook has no visible sheets")
	}
	return rendered, nil
}

func (d *chartData) resolve(pending pendingChart) (sheetplot.Chart, error) {
	result := pending.chart
	if result.DateAxis != nil {
		if result.Circular() || result.XY() || result.Kind == sheetplot.RadarChart {
			result.DateAxis = nil
		} else {
			axis := *result.DateAxis
			axis.Date1904 = d.catalog.date1904
			if len(pending.series) != 0 && pending.series[0].sources[2].useOwnNumberFormat {
				axis.LabelFormat = ""
			}
			if axis.LabelFormat == "" && pending.dateFormat != 0 {
				axis.LabelFormat = d.sink.numberFormats.Code(pending.dateFormat)
			}
			result.DateAxis = &axis
		}
	}
	titles := [...]*string{&result.Title, &result.YTitle, &result.XTitle}
	for i, source := range pending.titles {
		if !source.linked {
			continue
		}
		if values, err := d.readSource(pending.source, source, 1); err == nil && len(values) == 1 && values[0].text != "" {
			*titles[i] = values[0].text
		} else if *titles[i] == "" {
			return sheetplot.Chart{}, fmt.Errorf("%w: unresolved linked chart title", ErrUnsupportedLayout)
		}
	}
	for i, series := range pending.series {
		count := max(series.categories, series.points)
		d.chartPointsRemaining -= series.points + count
		if d.chartPointsRemaining < 0 {
			return sheetplot.Chart{}, fmt.Errorf("%w: workbook exceeds the chart data budget", ErrUnsupportedLayout)
		}
		item := sheetplot.ChartSeries{Name: series.text, Color: series.color, HasColor: series.hasColor, Markers: series.markers, Marker: series.marker}
		if result.Kind == sheetplot.AreaChart && series.hasFill {
			item.Color, item.HasColor = series.fill, true
		}
		if series.sources[0].linked {
			if values, err := d.readSource(pending.source, series.sources[0], 1); err == nil && len(values) == 1 && values[0].text != "" {
				item.Name = values[0].text
			} else if item.Name == "" {
				return sheetplot.Chart{}, fmt.Errorf("%w: unresolved linked series name", ErrUnsupportedLayout)
			}
		}
		if item.Name == "" {
			item.Name = fmt.Sprintf("Series %d", i+1)
		}
		values, err := d.seriesData(pending, series.sources[1], 1, i, series.points)
		if err != nil {
			return sheetplot.Chart{}, err
		}
		item.Values = make([]sheetplot.ChartValue, len(values))
		for j, point := range values {
			item.Values[j] = point.value
		}
		categories, err := d.seriesData(pending, series.sources[2], 2, i, count)
		if err != nil {
			return sheetplot.Chart{}, err
		}
		if result.XY() {
			item.X = make([]sheetplot.ChartValue, len(categories))
			for j, point := range categories {
				item.X[j] = point.value
				if !series.sources[2].linked && !item.X[j].Valid {
					item.X[j] = sheetplot.ChartValue{Number: float64(j + 1), Valid: true}
				}
			}
		} else {
			item.Categories = make([]string, len(categories))
			if result.DateAxis != nil {
				item.X = make([]sheetplot.ChartValue, len(categories))
			}
			for j, point := range categories {
				item.Categories[j] = point.text
				if result.DateAxis != nil {
					item.X[j] = point.value
				}
				if !series.sources[2].linked && item.Categories[j] == "" {
					item.Categories[j] = strconv.Itoa(j + 1)
				}
			}
		}
		if result.Kind == sheetplot.BubbleChart {
			sizeCount := series.bubbleSizes
			if sizeCount == 0 {
				sizeCount = series.points
			}
			d.chartPointsRemaining -= sizeCount
			if sizeCount > maxChartPoints || d.chartPointsRemaining < 0 {
				return sheetplot.Chart{}, fmt.Errorf("%w: excessive BIFF bubble size values", ErrUnsupportedLayout)
			}
			sizes, err := d.seriesData(pending, series.sources[3], 3, i, sizeCount)
			if err != nil {
				return sheetplot.Chart{}, err
			}
			item.BubbleSizes = make([]sheetplot.ChartValue, len(sizes))
			for j, size := range sizes {
				item.BubbleSizes[j] = size.value
			}
		}
		result.Series = append(result.Series, item)
	}
	if pending.autoTitle && result.Title == "" && len(result.Series) == 1 {
		result.Title = result.Series[0].Name
	}
	return result, nil
}

func (d *chartData) seriesData(chart pendingChart, source chartSource, kind, series, n int) ([]chartDatum, error) {
	data := make([]chartDatum, n)
	if source.linked {
		values, err := d.readSource(chart.source, source, n)
		if err == nil {
			copy(data, values)
			return data, nil
		}
	}
	var cached bool
	for i := range n {
		if value, exists := chart.cache[chartCacheKey{kind, series, i}]; exists {
			data[i], cached = value, true
		}
	}
	if !cached && kind == 3 && source.automatic {
		for i := range data {
			data[i].value = sheetplot.ChartValue{Number: 1, Valid: true}
		}
		return data, nil
	}
	if !cached && (source.linked || kind == 1 || kind == 3) {
		return nil, fmt.Errorf("%w: chart series %d has no readable data for source %d", ErrUnsupportedLayout, series+1, kind)
	}
	return data, nil
}

func (d *chartData) readSource(owner int, source chartSource, maxCount int) ([]chartDatum, error) {
	ref, err := d.parseReference(owner, source.reference)
	if err != nil {
		return nil, err
	}
	if ref.firstCol != ref.lastCol && ref.firstRow != ref.lastRow ||
		(ref.lastRow-ref.firstRow+1)*(ref.lastCol-ref.firstCol+1) > maxCount {
		return nil, fmt.Errorf("%w: chart source is not a bounded vector", ErrUnsupportedLayout)
	}
	sheet, ok := d.sheets[ref.sheet]
	if !ok {
		return nil, fmt.Errorf("%w: chart source worksheet missing", ErrUnsupportedLayout)
	}
	if d.raw[ref.sheet] == nil {
		numeric, err := d.rawCells(sheet.offset)
		if err != nil {
			return nil, err
		}
		d.raw[ref.sheet] = numeric
	}
	var points []chartDatum
	for row := ref.firstRow; row <= ref.lastRow; row++ {
		for col := ref.firstCol; col <= ref.lastCol; col++ {
			cell, err := excelize.CoordinatesToCellName(col+1, row+1)
			if err != nil {
				return nil, err
			}
			text, err := d.sink.book.GetCellValue(sheet.name, cell)
			if err != nil {
				return nil, err
			}
			number := d.raw[ref.sheet][row*256+col]
			// Numeric-looking worksheet text is not a numeric series value.
			points = append(points, chartDatum{text: text, value: number})
		}
	}
	return points, nil
}

func (d *chartData) parseReference(owner int, formula []byte) (chartRange, error) {
	result := chartRange{sheet: owner}
	if len(formula) == 0 {
		return result, errors.New("empty BIFF chart formula")
	}
	token := formula[0] & 0x1f
	args := formula[1:]
	if token == 0x1a || token == 0x1b {
		if len(args) < 2 {
			return result, errors.New("truncated BIFF chart reference")
		}
		id := int(le.Uint16(args))
		if id >= len(d.catalog.references) {
			return result, fmt.Errorf("%w: missing chart worksheet reference", ErrUnsupportedLayout)
		}
		ref := d.catalog.references[id]
		if ref.book >= len(d.catalog.localBooks) || !d.catalog.localBooks[ref.book] || ref.first != ref.last {
			return result, fmt.Errorf("%w: invalid or external chart reference", ErrUnsupportedLayout)
		}
		result.sheet = ref.first
		args = args[2:]
	}
	switch token {
	case 0x04, 0x1a: // PtgRef/PtgRef3d
		if len(args) != 4 {
			return result, errors.New("invalid BIFF chart reference")
		}
		result.firstRow, result.lastRow = int(le.Uint16(args)), int(le.Uint16(args))
		result.firstCol, result.lastCol = int(le.Uint16(args[2:])), int(le.Uint16(args[2:]))
	case 0x05, 0x1b: // PtgArea/PtgArea3d
		if len(args) != 8 {
			return result, errors.New("invalid BIFF chart cell range")
		}
		result.firstRow, result.lastRow = int(le.Uint16(args)), int(le.Uint16(args[2:]))
		result.firstCol, result.lastCol = int(le.Uint16(args[4:])), int(le.Uint16(args[6:]))
	default:
		return result, fmt.Errorf("%w: BIFF chart formula type 0x%02x", ErrUnsupportedLayout, token)
	}
	if result.firstRow > result.lastRow || result.firstCol > result.lastCol || result.lastCol >= 256 {
		return result, fmt.Errorf("%w: relative or invalid chart coordinates", ErrUnsupportedLayout)
	}
	return result, nil
}

func (d *chartData) rawCells(offset int) (map[int]sheetplot.ChartValue, error) {
	values := make(map[int]sheetplot.ChartValue)
	depth := 0
	for {
		if err := d.sink.ctx.Err(); err != nil {
			return nil, err
		}
		rec, err := nextRecord(d.sink.workbookData, &offset)
		if err != nil {
			return nil, err
		}
		if rec.code == 0x0809 {
			depth++
		} else if rec.code == 0x000a {
			depth--
			if depth == 0 {
				return values, nil
			}
		}
		if depth != 1 || len(rec.data) < 6 {
			continue
		}
		row, col := int(le.Uint16(rec.data)), int(le.Uint16(rec.data[2:]))
		if col >= 256 {
			continue
		}
		var number float64
		switch rec.code {
		case 0x0203: // NUMBER
			if len(rec.data) < 14 {
				return nil, errors.New("truncated BIFF numeric cell")
			}
			number = math.Float64frombits(le.Uint64(rec.data[6:]))
		case 0x0006: // FORMULA cached numeric result
			if len(rec.data) < 14 {
				return nil, errors.New("truncated BIFF formula result")
			}
			if le.Uint16(rec.data[12:]) == 0xffff {
				continue
			}
			number = math.Float64frombits(le.Uint64(rec.data[6:]))
		case 0x027e: // RK
			if len(rec.data) < 10 {
				return nil, errors.New("truncated BIFF RK cell")
			}
			number = chartRK(le.Uint32(rec.data[6:]))
		case 0x00bd: // MULRK
			last := int(le.Uint16(rec.data[len(rec.data)-2:]))
			if last < col || last >= 256 || len(rec.data) != 6+6*(last-col+1) {
				return nil, errors.New("invalid BIFF MULRK range")
			}
			for i := col; i <= last; i++ {
				v := chartRK(le.Uint32(rec.data[6+6*(i-col):]))
				d.setChartCell(values, row, i, v)
			}
			if d.budget < 0 {
				return nil, ErrUnsupportedLayout
			}
			continue
		default:
			continue
		}
		d.setChartCell(values, row, col, number)
		if d.budget < 0 {
			return nil, ErrUnsupportedLayout
		}
	}
}

func (d *chartData) setChartCell(store map[int]sheetplot.ChartValue, row, col int, value float64) {
	if validChartNumber(value) {
		store[row*256+col] = sheetplot.ChartValue{Number: value, Valid: true}
		d.budget--
	}
}

func chartRK(raw uint32) float64 {
	number := float64(int32(raw) >> 2)
	if raw&2 == 0 {
		number = math.Float64frombits(uint64(raw&^3) << 32)
	}
	if raw&1 != 0 {
		number /= 100
	}
	return number
}
