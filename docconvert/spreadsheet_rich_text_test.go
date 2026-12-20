package docconvert

import (
	"archive/zip"
	"bytes"
	"math"
	"os"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/xuri/excelize/v2"
	"golang.org/x/image/font/gofont/goregular"
)

func TestXLSXRichTextPreservesSearchableRunsAndVectorDecoration(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SetColWidth("Sheet1", "A", "A", 28); err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellRichText("Sheet1", "A1", []excelize.RichTextRun{
		{Text: "Bold", Font: &excelize.Font{Bold: true, Size: 14, Color: "C00000", Underline: "single"}},
		{Text: " "},
		{Text: "Small", Font: &excelize.Font{Italic: true, Size: 8, Color: "0070C0"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellValue("Sheet1", "A2", "Plain"); err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellValue("Sheet1", "A4", "Cell color"); err != nil {
		t.Fatal(err)
	}
	style, err := book.NewStyle(&excelize.Style{Font: &excelize.Font{Color: "008000"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellStyle("Sheet1", "A4", "A4", style); err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellValue("Sheet1", "A5", "After color"); err != nil {
		t.Fatal(err)
	}
	buffer, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(buffer.Bytes()), int64(buffer.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]string)
	for _, entry := range archive.File {
		data, err := readFile(t.Context(), entry, maxText)
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name] = string(data)
	}
	const sheet = "xl/worksheets/sheet1.xml"
	const inline = `<row r="3"><c r="A3" t="inlineStr"><is><r><rPr><rFont val="Courier"/><sz val="12"/><color rgb="FF007000"/><strike/></rPr><t>Inline</t></r></is></c></row>`
	files[sheet] = strings.Replace(files[sheet], `<row r="4"`, inline+`<row r="4"`, 1)
	list := printLayoutTestList(t, officeTestArchive(t, files))
	want := map[string]struct {
		font string
		size float64
		rgb  [3]uint8
	}{
		"Bold":        {"DejaVuSans-Bold", 14, [3]uint8{192, 0, 0}},
		"Small":       {"DejaVuSans-Oblique", 8, [3]uint8{0, 112, 192}},
		"Plain":       {"", 0, [3]uint8{0, 0, 0}},
		"Inline":      {"DejaVuSansMono", 12, [3]uint8{0, 112, 0}},
		"Cell color":  {"", 0, [3]uint8{0, 128, 0}},
		"After color": {"", 0, [3]uint8{0, 0, 0}},
	}
	matchColor := func(p displaylist.Paint, rgb [3]uint8) bool {
		for i, channel := range rgb {
			if math.Abs(p.RGBA[i]*255-float64(channel)) > 1 {
				return false
			}
		}
		return true
	}
	var paths int
	baseline := make(map[string]float64)
	for _, item := range list.Items {
		switch run := item.(type) {
		case *displaylist.Path:
			if run.Stroke != nil && (matchColor(*run.Stroke, [3]uint8{192, 0, 0}) || matchColor(*run.Stroke, [3]uint8{0, 112, 0})) {
				paths++
			}
		case *displaylist.TextRun:
			var text strings.Builder
			for _, glyph := range run.Glyphs {
				text.WriteString(glyph.Text)
			}
			label := strings.TrimSpace(text.String())
			expect, ok := want[label]
			if !ok {
				continue
			}
			baseline[label] = run.Glyphs[0].Origin.Y
			if expect.font != "" && (run.Font == nil || !strings.HasSuffix(run.Font.BaseFont, expect.font) || math.Abs(run.Size-expect.size) > .1) {
				t.Errorf("%s font or size changed: %v %g", label, run.Font, run.Size)
			}
			if !matchColor(run.Fill, expect.rgb) {
				t.Errorf("%s color = %v, want %v", label, run.Fill.RGBA, expect.rgb)
			}
			delete(want, label)
		}
	}
	if len(want) != 0 || paths != 2 {
		t.Fatalf("missing text or vector decorations: %v, %d paths", want, paths)
	}
	if math.Abs(baseline["Bold"]-baseline["Small"]) > .01 {
		t.Errorf("mixed-size runs use different baselines: %v", baseline)
	}
}

func TestSpreadsheetOrdinaryCellFontColors(t *testing.T) {
	for _, fixture := range []struct{ path, format string }{
		{"testdata/legacy/SampleSS.xls", "xls"},
		{"testdata/office/SampleSS.xlsx", "xlsx"},
	} {
		t.Run(fixture.format, func(t *testing.T) {
			source, err := os.ReadFile(fixture.path)
			if err != nil {
				t.Fatal(err)
			}
			ctx := t.Context()
			var output bytes.Buffer
			if _, err := NewOfficeConverter(goregular.TTF, "").Convert(ctx, bytes.NewReader(source), int64(len(source)), &output, fixture.format); err != nil {
				t.Fatal(err)
			}
			doc, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer doc.Close()
			if doc.NumPages() != 2 {
				t.Fatalf("got %d pages, want 2", doc.NumPages())
			}
			want := map[string][4]float64{
				"Test spreadsheet":   {0, 0, 0, 1},
				"This one is red":    {1, 0, 0, 1},
				"Start of 2nd sheet": {0, 0, 0, 1},
			}
			for i := 0; i < doc.NumPages(); i++ {
				page, err := doc.Page(i)
				if err != nil {
					t.Fatal(err)
				}
				list, err := page.DisplayList(ctx)
				if err != nil {
					t.Fatal(err)
				}
				for _, item := range list.Items {
					run, ok := item.(*displaylist.TextRun)
					if !ok {
						continue
					}
					var text strings.Builder
					for _, glyph := range run.Glyphs {
						text.WriteString(glyph.Text)
					}
					label := strings.TrimSpace(text.String())
					if expected, ok := want[label]; ok {
						if run.Fill.RGBA != expected {
							t.Errorf("%q color = %v, want %v", label, run.Fill.RGBA, expected)
						}
						delete(want, label)
					}
				}
			}
			if len(want) != 0 {
				t.Fatalf("missing searchable text: %v", want)
			}
		})
	}
}
