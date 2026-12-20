package docconvert

import (
	"bytes"
	"image/png"
	"os"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"golang.org/x/image/font/gofont/goregular"
)

func TestBIFFChartLegendPrintsOnItsSavedPage(t *testing.T) {
	ctx := t.Context()
	source, err := os.ReadFile("testdata/legacy/SimpleChart.xls")
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.ConvertNamed(ctx, bytes.NewReader(source), int64(len(source)), &output, "xls", "SimpleChart.xls"); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	page, err := document.Page(1)
	if err != nil {
		t.Fatal(err)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range list.Items {
		run, ok := item.(*displaylist.TextRun)
		if !ok || run.Clip < 0 || run.Clip >= len(list.Clips) {
			continue
		}
		var label strings.Builder
		for _, glyph := range run.Glyphs {
			label.WriteString(glyph.Text)
		}
		if label.String() == "Series 1" {
			clip := list.Clips[run.Clip].Bounds
			first, last := run.Glyphs[0], run.Glyphs[len(run.Glyphs)-1]
			if first.Origin.X >= clip.X0 && last.Origin.X+last.Advance <= clip.X1 {
				return
			}
		}
	}
	t.Fatal("series label is missing or horizontally clipped on the second print page")
}

func TestScatterChartNumericAxisTicks(t *testing.T) {
	for _, test := range []struct {
		name        string
		dataMin     float64
		dataMax     float64
		zero        bool
		axis        sheetplot.ChartAxis
		first, last string
		count       int
	}{
		{name: "automatic X", dataMax: 1, first: "0", last: "1.2", count: 7},
		{name: "automatic Y", dataMin: .5, dataMax: 1.5, zero: true, first: "0", last: "1.6", count: 9},
		{name: "negative Y", dataMin: -1.5, dataMax: -.5, zero: true, first: "-1.6", last: "0", count: 9},
		{name: "explicit", dataMax: 1, axis: sheetplot.ChartAxis{Max: 2, FixedMin: true, FixedMax: true, MajorUnit: .2},
			first: "0", last: "2", count: 11},
	} {
		t.Run(test.name, func(t *testing.T) {
			scale, err := scatterChartScale(test.axis, test.dataMin, test.dataMax, test.zero)
			if err != nil {
				t.Fatal(err)
			}
			ticks := scale.ticks()
			if len(ticks) != test.count || chartTickLabel(ticks[0]) != test.first ||
				chartTickLabel(ticks[len(ticks)-1]) != test.last {
				t.Fatalf("got ticks %v, want %d from %s to %s", ticks, test.count, test.first, test.last)
			}
		})
	}
}

func TestSpreadsheetEmbeddedChartKeepsVectorPathsAndLabels(t *testing.T) {
	ctx := t.Context()
	converter := NewOfficeConverter(goregular.TTF, "")
	layout, err := converter.newLayout(ctx, map[OfficeWarning]bool{})
	if err != nil {
		t.Fatal(err)
	}
	chart := sheetplot.Chart{Kind: sheetplot.PieChart, Title: "Fruit sales", Legend: true,
		Series: []sheetplot.ChartSeries{{Categories: []string{"Apple", "Pear"}, Values: []sheetplot.ChartValue{
			{Number: 20, Valid: true}, {Number: 30, Valid: true},
		}}}}
	if err := layout.standaloneChartWithPage(chart, nil); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := layout.write(&output); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	text, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"Fruit sales", "Apple", "Pear"} {
		if !strings.Contains(text.Text, label) {
			t.Errorf("searchable PDF text misses %q", label)
		}
	}
	images, err := page.Images(ctx)
	if err != nil || len(images) != 0 {
		t.Fatalf("chart should be drawn with vector paths, images=%d error=%v", len(images), err)
	}

	var preview bytes.Buffer
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), &preview, 1, 72); err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(&preview)
	if err != nil {
		t.Fatal(err)
	}
	// A point near the bottom-left of the circle's bounding box must remain
	// white. An unclosed sector can flood its bounding box in the Go preview.
	r, g, b, _ := image.At(225, 490).RGBA()
	if r != 0xffff || g != 0xffff || b != 0xffff {
		t.Fatalf("pie sector spilled outside its circle: RGB %#x %#x %#x", r, g, b)
	}
}
