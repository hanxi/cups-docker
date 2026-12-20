package legacyxls

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/xuri/excelize/v2"
)

func TestBIFFValueAxisUsesSavedMajorUnit(t *testing.T) {
	data := make([]byte, 42)
	le.PutUint64(data[16:], math.Float64bits(.25))
	le.PutUint16(data[40:], 0x001b) // Automatic extent, minor unit and crossing.
	axis, err := decodeChartAxis(data)
	if err != nil || axis.MajorUnit != .25 {
		t.Fatalf("got axis %+v, error %v", axis, err)
	}
	le.PutUint16(data[40:], 0x001f) // The stored major unit is now ignored.
	axis, err = decodeChartAxis(data)
	if err != nil || axis.MajorUnit != 0 {
		t.Fatalf("got automatic axis %+v, error %v", axis, err)
	}
}

func TestBIFFDateAxisHonorsSavedOrAutomaticSettings(t *testing.T) {
	data := make([]byte, 18)
	le.PutUint16(data, 36526)
	le.PutUint16(data[2:], 36540)
	le.PutUint16(data[4:], 2)
	le.PutUint16(data[6:], uint16(sheetplot.DateMonths))
	le.PutUint16(data[16:], 0x0010)
	axis := decodeChartDateAxis(data)
	want := sheetplot.ChartDateAxis{
		Min: 36526, Max: 36540, FixedMin: true, FixedMax: true, Major: 2, MajorUnit: sheetplot.DateMonths,
	}
	if axis == nil || *axis != want {
		t.Fatalf("got axis %+v, want %+v", axis, want)
	}
	le.PutUint16(data[12:], uint16(sheetplot.DateYears))
	want.BaseUnit = sheetplot.DateYears
	if axis := decodeChartDateAxis(data); axis == nil || *axis != want {
		t.Fatalf("got explicit year base %+v, want %+v", axis, want)
	}
	le.PutUint16(data[16:], 0x00ff)
	if axis := decodeChartDateAxis(data); axis == nil || axis.FixedMin || axis.FixedMax || axis.Major != 0 || axis.BaseUnit != sheetplot.DateDays {
		t.Fatalf("automatic date axis used saved bounds or interval: %+v", axis)
	}
	le.PutUint16(data[16:], 0x00ef)
	if axis := decodeChartDateAxis(data); axis != nil {
		t.Fatalf("non-date axis parsed as date axis: %+v", axis)
	}
}

func TestBIFFChartUsesReferencedNumericValuesAndDisplayedLabels(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	for cell, text := range map[string]string{"A1": "January", "A2": "February", "B1": "20%", "B2": "30%", "B3": "Retail"} {
		if err := book.SetCellStr("Sheet1", cell, text); err != nil {
			t.Fatal(err)
		}
	}
	var stream bytes.Buffer
	biff := func(code uint16, data []byte) {
		_ = binary.Write(&stream, binary.LittleEndian, code)
		_ = binary.Write(&stream, binary.LittleEndian, uint16(len(data)))
		stream.Write(data)
	}
	biff(0x0809, []byte{0, 6, 0x10, 0})
	for i, v := range []float64{.2, .3} {
		cell := make([]byte, 14)
		le.PutUint16(cell, uint16(i))
		le.PutUint16(cell[2:], 1)
		le.PutUint64(cell[6:], math.Float64bits(v))
		biff(0x0203, cell)
	}
	biff(0x000a, nil)
	start := stream.Len()
	biff(0x0809, []byte{0, 6, 0x20, 0})
	setup := make([]byte, 34)
	le.PutUint16(setup, 1)      // Letter paper.
	le.PutUint16(setup[10:], 2) // Portrait.
	biff(0x00a1, setup)
	biff(0x0026, le.AppendUint64(nil, math.Float64bits(.7)))
	biff(0x1033, nil)
	biff(0x1003, []byte{1, 0, 1, 0, 2, 0, 2, 0})
	biff(0x1033, nil)
	biff(0x1051, []byte{0, 2, 0, 0, 0, 0, 7, 0, 0x3a, 0, 0, 2, 0, 1, 0})
	biff(0x1051, []byte{1, 2, 0, 0, 0, 0, 11, 0, 0x3b, 0, 0, 0, 0, 1, 0, 1, 0, 1, 0})
	biff(0x1051, []byte{2, 2, 0, 0, 0, 0, 11, 0, 0x3b, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0})
	biff(0x1034, nil)
	biff(0x1017, []byte{0, 0, 150, 0, 0, 0})
	biff(0x101d, []byte{0, 0}) // Category axis.
	biff(0x1033, nil)
	date := make([]byte, 18)
	le.PutUint16(date[16:], 0x00ff)
	biff(0x1062, date)
	biff(0x104e, le.AppendUint16(nil, 164))
	biff(0x1034, nil)
	legend := make([]byte, 20)
	le.PutUint16(legend[18:], 0x001f) // Automatic position, single column.
	biff(0x1015, legend)
	biff(0x1033, nil)
	position := make([]byte, 20)
	le.PutUint16(position, 5)     // Chart-relative origin.
	le.PutUint16(position[2:], 2) // Automatic size.
	le.PutUint16(position[4:], 3200)
	le.PutUint16(position[8:], 1500)
	biff(0x104f, position)
	biff(0x1034, nil)
	label := make([]byte, 32)
	le.PutUint16(label[24:], 0x0010) // Automatic label linked to the chart title.
	biff(0x1025, label)
	biff(0x1051, []byte{0, 1, 0, 0, 0, 0, 0, 0})
	biff(0x1027, []byte{1, 0, 0, 0, 0, 0})
	biff(0x1034, nil)
	biff(0x000a, nil)
	pending, err := readBIFFChart(t.Context(), stream.Bytes(), &start, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	if p := pending.print; p.Paper == nil || *p.Paper != 1 || p.Orientation != "portrait" ||
		p.Margins[0] == nil || *p.Margins[0] != .7 || p.Margins[1] != nil {
		t.Fatalf("chart lost page setup: %+v", p)
	}
	source := chartData{
		sink:    &sink{ctx: t.Context(), book: book, workbookData: stream.Bytes(), numberFormats: map[uint16]string{164: "dd mmm yyyy"}},
		sheets:  map[int]worksheet{0: {name: "Sheet1"}},
		catalog: workbookCatalog{references: []sheetReference{{book: 0, first: 0, last: 0}}, localBooks: []bool{true}},
		raw:     make(map[int]map[int]sheetplot.ChartValue), budget: maxCells, chartPointsRemaining: maxCells,
	}
	chart, err := source.resolve(pending)
	if err != nil {
		t.Fatal(err)
	}
	if chart.Kind != sheetplot.ColumnChart || len(chart.Series) != 1 || chart.Title != "Retail" {
		t.Fatalf("unexpected chart: %#v", chart)
	}
	wantLegend := sheetplot.ChartLegendPosition{X: .8, Y: .375, Vertical: true}
	if !chart.Legend || chart.LegendPosition == nil || *chart.LegendPosition != wantLegend {
		t.Fatalf("chart lost legend position: %+v", chart.LegendPosition)
	}
	if chart.DateAxis == nil || chart.DateAxis.LabelFormat != "dd mmm yyyy" {
		t.Fatalf("chart lost saved date label format: %+v", chart.DateAxis)
	}
	series := chart.Series[0]
	if series.Name != "Retail" || series.Categories[0] != "January" || series.Categories[1] != "February" ||
		series.Values[0] != (sheetplot.ChartValue{.2, true}) || series.Values[1] != (sheetplot.ChartValue{.3, true}) {
		t.Fatalf("chart lost numeric or formatted source data: %#v", series)
	}
}
