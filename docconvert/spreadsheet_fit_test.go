package docconvert

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/xuri/excelize/v2"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyXLSFitToPageOverridesManualBreaks(t *testing.T) {
	input := biffPrintTitlesFixture("overThenDown", false, false, true)
	pages := fitTestText(t, "xls", input)
	if len(pages) != 1 {
		t.Fatalf("fit-to-page produced %d pages, want one", len(pages))
	}
	for _, value := range []string{"ATOP", "CTOP", "DTOP", "VAL8", "RIGHT8"} {
		if !strings.Contains(pages[0], value) {
			t.Errorf("missing %q in fitted page", value)
		}
	}
}

func TestXLSXFitToPageHonorsHeightAndUnconstrainedHeight(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	const name = "Sheet1"
	on := true
	if err := book.SetSheetProps(name, &excelize.SheetPropsOptions{FitToPage: &on}); err != nil {
		t.Fatal(err)
	}
	for row := 1; row <= 100; row++ {
		if err := book.SetRowHeight(name, row, 18); err != nil {
			t.Fatal(err)
		}
		if err := book.SetCellValue(name, fmt.Sprintf("A%d", row), fmt.Sprintf("Row-%03d", row)); err != nil {
			t.Fatal(err)
		}
	}
	for _, sample := range []struct {
		name   string
		height int
		pages  int
	}{
		{"automatic height", 0, 3},
		{"two pages tall", 2, 2},
		{"one page tall", 1, 1},
	} {
		t.Run(sample.name, func(t *testing.T) {
			one := 1
			if err := book.SetPageLayout(name, &excelize.PageLayoutOptions{FitToWidth: &one, FitToHeight: &sample.height}); err != nil {
				t.Fatal(err)
			}
			input, err := book.WriteToBuffer()
			if err != nil {
				t.Fatal(err)
			}
			pages := fitTestText(t, "xlsx", input.Bytes())
			if len(pages) != sample.pages {
				t.Fatalf("got %d pages, want %d", len(pages), sample.pages)
			}
			if !strings.Contains(pages[0], "Row-001") || !strings.Contains(pages[len(pages)-1], "Row-100") {
				t.Error("fitted output clipped printed rows")
			}
		})
	}
}

func TestXLSXPrintScaleControlsHorizontalPagination(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	const sheet = "Sheet1"
	if err := book.SetColWidth(sheet, "A", "B", 60); err != nil {
		t.Fatal(err)
	}
	for col, value := range map[string]string{"A1": "Left column", "B1": "Right column"} {
		if err := book.SetCellValue(sheet, col, value); err != nil {
			t.Fatal(err)
		}
	}
	for _, sample := range []struct {
		scale *uint
		pages int
	}{{nil, 2}, {new(uint(50)), 1}} {
		if sample.scale != nil {
			if err := book.SetPageLayout(sheet, &excelize.PageLayoutOptions{AdjustTo: sample.scale}); err != nil {
				t.Fatal(err)
			}
		}
		input, err := book.WriteToBuffer()
		if err != nil {
			t.Fatal(err)
		}
		pages := fitTestText(t, "xlsx", input.Bytes())
		if len(pages) != sample.pages {
			t.Fatalf("got %d pages, want %d", len(pages), sample.pages)
		}
		if !strings.Contains(pages[0], "Left column") || !strings.Contains(pages[len(pages)-1], "Right column") {
			t.Fatalf("expected both columns in print order, got %q", pages)
		}
	}
}

func TestXLSXMergedCellAlignmentAcrossColumnPages(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	const sheet = "Sheet1"
	if err := book.SetColWidth(sheet, "A", "D", 33); err != nil {
		t.Fatal(err)
	}
	for i, alignment := range []string{"left", "center", "right"} {
		row := i + 1
		left, right := fmt.Sprintf("B%d", row), fmt.Sprintf("C%d", row)
		style, err := book.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{Horizontal: alignment}})
		if err != nil {
			t.Fatal(err)
		}
		if err := book.MergeCell(sheet, left, right); err != nil {
			t.Fatal(err)
		}
		if err := book.SetCellStr(sheet, left, alignment+" header"); err != nil {
			t.Fatal(err)
		}
		if err := book.SetCellStyle(sheet, left, right, style); err != nil {
			t.Fatal(err)
		}
	}
	for ref, text := range map[string]string{"A1": "First pane", "D1": "Second pane"} {
		if err := book.SetCellStr(sheet, ref, text); err != nil {
			t.Fatal(err)
		}
	}
	for _, manual := range []bool{false, true} {
		if manual {
			if err := book.InsertPageBreak(sheet, "C1"); err != nil {
				t.Fatal(err)
			}
		}
		input, err := book.WriteToBuffer()
		if err != nil {
			t.Fatal(err)
		}
		pages := fitTestText(t, "xlsx", input.Bytes())
		if len(pages) != 2 {
			t.Fatalf("manual break %t: got %d pages, want 2", manual, len(pages))
		}
		if !strings.Contains(pages[0], "left header") || strings.Contains(pages[0], "right header") ||
			!strings.Contains(pages[1], "right header") || strings.Contains(pages[1], "left header") {
			t.Fatalf("manual break %t: merged text lost its alignment: %q", manual, pages)
		}
	}
}

func fitTestText(t *testing.T, format string, input []byte) []string {
	t.Helper()
	ctx := t.Context()
	var output bytes.Buffer
	if _, err := NewOfficeConverter(goregular.TTF, "").Convert(ctx, bytes.NewReader(input), int64(len(input)), &output, format); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	pages := make([]string, document.NumPages())
	for i := range pages {
		page, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		text, err := page.Text(ctx)
		if err != nil {
			t.Fatal(err)
		}
		pages[i] = text.Text
	}
	return pages
}
