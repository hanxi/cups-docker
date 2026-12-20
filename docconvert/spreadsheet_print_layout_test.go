package docconvert

import (
	"archive/zip"
	"bytes"
	"math"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/xuri/excelize/v2"
	"golang.org/x/image/font/gofont/goregular"
)

func TestXLSXPrintUsesSavedFontSizesAndRowHeights(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	const sheet = "Sheet1"
	defaultHeight := 17.0
	if err := book.SetSheetProps(sheet, &excelize.SheetPropsOptions{DefaultRowHeight: &defaultHeight}); err != nil {
		t.Fatal(err)
	}
	for cell, value := range map[string]string{"A1": "Default", "A2": "Custom", "A3": "Below"} {
		if err := book.SetCellValue(sheet, cell, value); err != nil {
			t.Fatal(err)
		}
	}
	style, err := book.NewStyle(&excelize.Style{
		Font: &excelize.Font{Size: 20}, Alignment: &excelize.Alignment{WrapText: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellStyle(sheet, "A2", "A2", style); err != nil {
		t.Fatal(err)
	}
	if err := book.SetColWidth(sheet, "A", "A", 30); err != nil {
		t.Fatal(err)
	}
	if err := book.SetRowHeight(sheet, 2, 18); err != nil {
		t.Fatal(err)
	}
	input, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	list := printLayoutTestList(t, input.Bytes())
	want := map[string][2]float64{"Default": {11, 17}, "Custom": {20, 18}, "Below": {11, 17}}
	for _, item := range list.Items {
		run, ok := item.(*displaylist.TextRun)
		if !ok {
			continue
		}
		var text strings.Builder
		for _, glyph := range run.Glyphs {
			text.WriteString(glyph.Text)
		}
		label := text.String()
		sizeAndHeight, ok := want[label]
		if !ok {
			continue
		}
		if math.Abs(run.Size-sizeAndHeight[0]) > .01 {
			t.Errorf("%s font size = %g, want %g", label, run.Size, sizeAndHeight[0])
		}
		if run.Clip < 0 || run.Clip >= len(list.Clips) {
			t.Fatalf("%s is missing its row clip", label)
		}
		bounds := list.Clips[run.Clip].Bounds
		if height := bounds.Y1 - bounds.Y0; math.Abs(height-sizeAndHeight[1]) > .01 {
			t.Errorf("%s row height = %g, want %g", label, height, sizeAndHeight[1])
		}
		delete(want, label)
	}
	if len(want) > 0 {
		t.Errorf("missing searchable cells: %v", want)
	}
}

func TestXLSXPrintWrapsOnlyStyledCellsAndAlignsNumbers(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	const spill = "Spill into next cell"
	const wrap = "Wrap inside own column"
	for cell, value := range map[string]any{"A1": spill, "A2": wrap, "C1": 123, "C2": "abc"} {
		if err := book.SetCellValue("Sheet1", cell, value); err != nil {
			t.Fatal(err)
		}
	}
	style, err := book.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{WrapText: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellStyle("Sheet1", "A2", "A2", style); err != nil {
		t.Fatal(err)
	}
	input, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	list := printLayoutTestList(t, input.Bytes())
	var unwrapped, wrapped bool
	var numericX, textX float64
	for _, item := range list.Items {
		run, ok := item.(*displaylist.TextRun)
		if !ok || len(run.Glyphs) == 0 {
			continue
		}
		var text strings.Builder
		for _, glyph := range run.Glyphs {
			text.WriteString(glyph.Text)
		}
		switch text.String() {
		case spill:
			if run.Clip < 0 || run.Clip >= len(list.Clips) {
				t.Fatal("spilled cell text must be clipped before the next occupied cell")
			}
			last := run.Glyphs[len(run.Glyphs)-1]
			if list.Clips[run.Clip].Bounds.X1 < last.Origin.X+last.Advance {
				t.Error("spilled cell text was clipped before reaching the empty neighbor")
			}
			unwrapped = true
		case "Wrap":
			wrapped = true
		case "123":
			numericX = run.Glyphs[0].Origin.X
		case "abc":
			textX = run.Glyphs[0].Origin.X
		}
	}
	if !unwrapped || !wrapped {
		t.Errorf("expected default spill and explicit wrap, got %t and %t", unwrapped, wrapped)
	}
	if textX == 0 || numericX <= textX+10 {
		t.Errorf("expected the default numeric alignment to be right of text, got %g vs %g", numericX, textX)
	}
}

func TestXLSXPrintLastColumnSpillsInAutomaticArea(t *testing.T) {
	const sheet = "Sheet1"
	const value = "Unwrapped text in the last column"
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SetCellValue(sheet, "B2", value); err != nil {
		t.Fatal(err)
	}
	assertFits := func(t *testing.T, wantFits bool) {
		t.Helper()
		input, err := book.WriteToBuffer()
		if err != nil {
			t.Fatal(err)
		}
		list := printLayoutTestList(t, input.Bytes())
		for _, item := range list.Items {
			run, ok := item.(*displaylist.TextRun)
			if !ok || len(run.Glyphs) != len(value) {
				continue
			}
			if run.Clip < 0 || run.Clip >= len(list.Clips) {
				t.Fatal("cell text has no print clip")
			}
			last := run.Glyphs[len(run.Glyphs)-1]
			fits := last.Origin.X+last.Advance <= list.Clips[run.Clip].Bounds.X1
			if fits != wantFits {
				t.Errorf("last glyph fits in print clip = %t, want %t", fits, wantFits)
			}
			return
		}
		t.Fatal("missing unwrapped cell text")
	}
	t.Run("automatic", func(t *testing.T) { assertFits(t, true) })
	t.Run("explicit", func(t *testing.T) {
		if err := book.SetDefinedName(&excelize.DefinedName{
			Name: "_xlnm.Print_Area", Scope: sheet, RefersTo: sheet + "!$A$1:$B$2",
		}); err != nil {
			t.Fatal(err)
		}
		assertFits(t, false)
	})
}

func TestXLSXPrintGridlinesRequireWorksheetPrintOptions(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SetCellValue("Sheet1", "A1", "Grid"); err != nil {
		t.Fatal(err)
	}
	input, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(input.Bytes()), int64(input.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]string)
	for _, part := range reader.File {
		data, err := readFile(t.Context(), part, maxText)
		if err != nil {
			t.Fatal(err)
		}
		files[part.Name] = string(data)
	}
	const part = "xl/worksheets/sheet1.xml"
	sheet := files[part]
	for _, sample := range []struct {
		name, options   string
		lines, headings bool
	}{
		{"default", "", false, false},
		{"explicit", `<printOptions gridLines="1"/>`, true, false},
		{"disabled", `<printOptions gridLines="1" gridLinesSet="0"/>`, false, false},
		{"headings without grid", `<printOptions headings="1"/>`, true, true},
		{"saved view", `<customSheetViews><customSheetView guid="{9bd97f9b-50a4-4ffa-94ad-422665887d2d}"><printOptions gridLines="1" headings="1"/></customSheetView></customSheetViews>`, false, false},
	} {
		t.Run(sample.name, func(t *testing.T) {
			files[part] = strings.Replace(sheet, "</sheetData>", "</sheetData>"+sample.options, 1)
			list := printLayoutTestList(t, officeTestArchive(t, files))
			found := false
			labels := make(map[string]bool)
			for _, item := range list.Items {
				switch item := item.(type) {
				case *displaylist.Path:
					found = true
				case *displaylist.TextRun:
					if len(item.Glyphs) == 1 {
						labels[item.Glyphs[0].Text] = true
					}
				}
			}
			if found != sample.lines {
				t.Errorf("vector paths present = %t, want %t", found, sample.lines)
			}
			if labels["A"] != sample.headings || labels["1"] != sample.headings {
				t.Errorf("unexpected heading labels: %v", labels)
			}
		})
	}
}

func printLayoutTestList(t *testing.T, input []byte) *displaylist.Page {
	t.Helper()
	ctx := t.Context()
	var output bytes.Buffer
	if _, err := NewOfficeConverter(goregular.TTF, "").Convert(ctx, bytes.NewReader(input), int64(len(input)), &output, "xlsx"); err != nil {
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
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return list
}
