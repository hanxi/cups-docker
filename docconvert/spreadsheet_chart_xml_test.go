package docconvert

import (
	"bytes"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/xuri/excelize/v2"
	"golang.org/x/image/font/gofont/goregular"
)

func TestXLSXEmbeddedAndStandaloneChartsPrintAsVectors(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	for name, value := range map[string]any{
		"A1": "Product", "A2": "First product", "A3": "Second product",
		"B1": "Revenue", "B2": 12, "B3": 24,
		"C1": "Cost", "C2": 3, "C3": 6,
		"D1": "Revenue and cost",
	} {
		if err := book.SetCellValue("Sheet1", name, value); err != nil {
			t.Fatal(err)
		}
	}
	column := &excelize.Chart{
		Type: excelize.Col, Title: excelize.ChartTitle{Formula: "Sheet1!$D$1"},
		Series: []excelize.ChartSeries{{Name: "Sheet1!$B$1", Categories: "Sheet1!$A$2:$A$3", Values: "Sheet1!$B$2:$B$3"}},
	}
	line := &excelize.Chart{
		Type:   excelize.Line,
		Series: []excelize.ChartSeries{{Name: "Sheet1!$C$1", Categories: "Sheet1!$A$2:$A$3", Values: "Sheet1!$C$2:$C$3"}},
	}
	if err := book.AddChart("Sheet1", "A5", column, line); err != nil {
		t.Fatal(err)
	}
	ring := &excelize.Chart{
		Type: excelize.Doughnut, HoleSize: 45,
		Series: column.Series, Title: excelize.ChartTitle{Paragraph: []excelize.RichTextRun{{Text: "Revenue breakdown"}}},
	}
	if err := book.AddChartSheet("Breakdown", ring); err != nil {
		t.Fatal(err)
	}
	const chartPart = "xl/chartsheets/sheet2.xml"
	raw, ok := book.Pkg.Load(chartPart)
	if !ok {
		t.Fatal("fixture is missing the chart sheet")
	}
	book.Pkg.Store(chartPart, []byte(strings.Replace(string(raw.([]byte)), "<drawing ", `<pageSetup paperSize="5" orientation="landscape"/><drawing `, 1)))
	input, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	var output bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.Convert(ctx, bytes.NewReader(input.Bytes()), int64(input.Len()), &output, "xlsx"); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if document.NumPages() != 2 {
		t.Fatalf("got %d pages, expected worksheet and chart sheet", document.NumPages())
	}
	for i, title := range []string{"Revenue and cost", "Revenue breakdown"} {
		page, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		width, height := page.Size()
		if i == 0 && width >= height {
			t.Errorf("worksheet should use portrait dimensions, got %g × %g", width, height)
		}
		if i == 1 && (width != 1008 || height != 612) {
			t.Errorf("chart sheet should use landscape Legal dimensions, got %g × %g", width, height)
		}
		text, err := page.Text(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(strings.Fields(text.Text), " "), title) {
			t.Errorf("page %d is missing the searchable chart title %q: %s", i+1, title, text.Text)
		}
		list, err := page.DisplayList(ctx)
		if err != nil {
			t.Fatal(err)
		}
		images, err := page.Images(ctx)
		if err != nil || len(images) != 0 || len(list.Items) < 3 {
			t.Errorf("page %d did not retain chart drawing paths: %v", i+1, err)
		}
	}
}

func TestXLSXSeriesUsesLiveValuesAndSparseCacheFallback(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	for address, value := range map[string]any{"A1": "North", "A2": "South", "B1": 12} {
		if err := book.SetCellValue("Sheet1", address, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.SetCellFormula("Sheet1", "B2", "A2*2"); err != nil {
		t.Fatal(err)
	}
	const chart = `
		<chartSpace><chart><plotArea><barChart><barDir val="col"/>
		<ser><cat><strRef><f>Sheet1!$A$1:$A$2</f></strRef></cat>
		<val><numRef><f>Sheet1!$B$1:$B$2</f><numCache><ptCount val="2"/>
		<pt idx="1"><v>35</v></pt><pt idx="0"><v>99</v></pt>
		</numCache></numRef></val></ser></barChart>
		<valAx><axPos val="l"/><majorUnit val="0.25"/></valAx></plotArea></chart></chartSpace>`
	budget := 100
	result, err := decodeDrawingChart(t.Context(), book, "Sheet1", []byte(chart), &budget)
	if err != nil {
		t.Fatal(err)
	}
	if result.YAxis.MajorUnit != .25 {
		t.Fatalf("chart lost its saved major unit: %+v", result.YAxis)
	}
	series := result.Series[0]
	if series.Categories[1] != "South" ||
		series.Values[0] != (sheetplot.ChartValue{Number: 12, Valid: true}) ||
		series.Values[1] != (sheetplot.ChartValue{Number: 35, Valid: true}) {
		t.Fatalf("chart value source selection changed: %+v", series)
	}
}
