package docconvert

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/F31/go-pdf"
	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
	"github.com/xuri/excelize/v2"
	"golang.org/x/image/font/gofont/goregular"
)

func TestSheetPrintTitlesAcrossPages(t *testing.T) {
	for _, format := range []string{"xls", "xlsx"} {
		t.Run(format, func(t *testing.T) {
			input := sheetTitlesFixture(t, format, "")
			checkTitlePages(t, input, format, [][]string{{"ID3", "VAL3"}, {"ID6", "VAL6"}}, []string{"ATOP", "CTOP"})
		})
	}
}

func TestSheetPrintAreasFollowSavedOrderAndContinuePageNumbers(t *testing.T) {
	for _, format := range []string{"xls", "xlsx"} {
		t.Run(format, func(t *testing.T) {
			var input []byte
			if format == "xls" {
				input = biffPrintTitlesFixture("", false, false, false,
					cellRange{left: 3, top: 7, right: 4, bottom: 8},
					cellRange{left: 3, top: 3, right: 4, bottom: 4},
					cellRange{left: 3, top: 6, right: 3, bottom: 6})
			} else {
				input = sheetTitlesFixture(t, format, "", "$C$7:$D$8", "$C$3:$D$4", "$C$6")
			}
			pages := checkTitlePages(t, input, format, [][]string{
				{"ID7", "VAL7", "VAL8", "1/3"}, {"ID3", "VAL3", "VAL4", "2/3"}, {"ID6", "VAL6", "3/3"},
			}, []string{"ATOP", "CTOP"})
			for i, page := range pages {
				for _, unwanted := range []string{"VAL5", "UNPRINTED"} {
					if strings.Contains(page, unwanted) {
						t.Errorf("page %d contains %q outside the print areas: %q", i+1, unwanted, page)
					}
				}
			}
		})
	}
}

func TestSheetColumnBreaksPreservePageOrderAndPrintTitles(t *testing.T) {
	for _, format := range []string{"xls", "xlsx"} {
		for _, order := range []string{"downThenOver", "overThenDown"} {
			t.Run(format+"/"+order, func(t *testing.T) {
				input := sheetTitlesFixture(t, format, order)
				want := [][]string{
					{"ID3", "CTOP", "VAL3"},
					{"ID6", "CTOP", "VAL6"},
					{"ID3", "DTOP", "RIGHT3"},
					{"ID6", "DTOP", "RIGHT6"},
				}
				if order == "overThenDown" {
					want[1], want[2] = want[2], want[1]
				}
				checkTitlePages(t, input, format, want, []string{"ATOP"}, "ID4", "ID7")
			})
		}
	}
}

func TestFixedPrintScaleReservesTitleWidthAtAutomaticColumnBreaks(t *testing.T) {
	width := func(col int) (float64, error) {
		widths := []float64{40, 25, 50, 50, 40, 30}
		return widths[col-1], nil
	}
	ends, err := scaledColumnEnds(2, []int{5, 6}, sheetBand{1, 1}, 120, width)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{3, 4, 5, 6}; !slices.Equal(ends, want) {
		t.Fatalf("column breaks %v, want %v", ends, want)
	}
}

func TestLegacySheetFixedScaleUsesStoredRowHeights(t *testing.T) {
	le := binary.LittleEndian
	var stream []byte
	record := func(id uint16, data []byte) {
		stream = le.AppendUint16(stream, id)
		stream = le.AppendUint16(stream, uint16(len(data)))
		stream = append(stream, data...)
	}
	bof := func(kind uint16) {
		data := make([]byte, 16)
		le.PutUint16(data, 0x0600)
		le.PutUint16(data[2:], kind)
		record(0x0809, data)
	}
	bof(5)
	record(0x00e0, make([]byte, 20)) // General alignment without automatic wrapping.
	offset := len(stream) + 4
	record(0x0085, append(make([]byte, 6), 6, 0, 'S', 'h', 'e', 'e', 't', '1'))
	record(0x000a, nil)
	le.PutUint32(stream[offset:], uint32(len(stream)))
	bof(0x0010)
	setup := make([]byte, 34)
	le.PutUint16(setup, 9) // A4
	le.PutUint16(setup[2:], 100)
	le.PutUint16(setup[10:], 2) // Portrait
	record(0x00a1, setup)
	record(0x0225, []byte{0, 0, 255, 0}) // 12.75 points.
	record(0x001b, []byte{1, 0, 44, 0, 0, 0, 255, 0})
	for i := range 45 {
		for column, value := range []string{fmt.Sprintf("ROW%02d", i+1), strings.Repeat("Unwrapped detail ", 5)} {
			data := make([]byte, 9)
			le.PutUint16(data, uint16(i))
			le.PutUint16(data[2:], uint16(column))
			le.PutUint16(data[6:], uint16(len(value)))
			record(0x0204, append(data, value...))
		}
	}
	record(0x000a, nil)
	input := cfbtest.Build([]cfbtest.Entry{{Path: []string{"Workbook"}, Data: stream}})
	checkTitlePages(t, input, "xls", [][]string{{"ROW01", "ROW44"}, {"ROW45"}}, nil)
}

func TestLegacyWideColumnStartsOwnCenteredPrintPage(t *testing.T) {
	le := binary.LittleEndian
	var stream []byte
	record := func(kind uint16, data []byte) {
		stream = le.AppendUint16(stream, kind)
		stream = le.AppendUint16(stream, uint16(len(data)))
		stream = append(stream, data...)
	}
	bof := func(kind uint16) {
		data := make([]byte, 16)
		le.PutUint16(data, 0x0600)
		le.PutUint16(data[2:], kind)
		record(0x0809, data)
	}
	bof(5)
	center := make([]byte, 20)
	center[6] = 2 // Center the printable cell text.
	record(0x00e0, center)
	offset := len(stream) + 4
	record(0x0085, append(make([]byte, 6), 6, 0, 'S', 'h', 'e', 'e', 't', '1'))
	record(0x000a, nil)
	le.PutUint32(stream[offset:], uint32(len(stream)))
	bof(0x0010)
	setup := make([]byte, 12)
	le.PutUint16(setup, 9)
	le.PutUint16(setup[2:], 100)
	le.PutUint16(setup[10:], 2)
	record(0x00a1, setup)
	record(0x0083, []byte{1, 0})
	record(0x0084, []byte{1, 0})
	columns := []string{"Before", "Wide", "After"}
	for i, width := range []uint16{11, 150, 13} {
		data := make([]byte, 12)
		le.PutUint16(data, uint16(i))
		le.PutUint16(data[2:], uint16(i))
		le.PutUint16(data[4:], width*256)
		record(0x007d, data)

		label := make([]byte, 9)
		le.PutUint16(label[2:], uint16(i))
		le.PutUint16(label[6:], uint16(len(columns[i])))
		record(0x0204, append(label, columns[i]...))
	}
	record(0x000a, nil)
	input := cfbtest.Build([]cfbtest.Entry{{Path: []string{"Workbook"}, Data: stream}})
	var output bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.Convert(t.Context(), bytes.NewReader(input), int64(len(input)), &output, "xls"); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if document.NumPages() != len(columns) {
		t.Fatalf("PDF pages = %d, want %d", document.NumPages(), len(columns))
	}
	for i, want := range columns {
		page, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		text, err := page.Text(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(text.Text) != want || len(text.Words) != 1 {
			t.Fatalf("page %d text = %q, want %q", i+1, text.Text, want)
		}
		bounds := text.Words[0].Bounds
		x, y := (bounds.X0+bounds.X1)/2, (bounds.Y0+bounds.Y1)/2
		if math.Abs(x-595.28/2) > 3 || math.Abs(y-841.89/2) > 15 {
			t.Errorf("page %d label %q at (%v,%v), want page center", i+1, want, x, y)
		}
	}
}

func TestSheetRowBreakAppliesOnlyToItsColumnPane(t *testing.T) {
	for _, format := range []string{"xls", "xlsx"} {
		for _, order := range []string{"downThenOver", "overThenDown"} {
			t.Run(format+"/"+order, func(t *testing.T) {
				var input []byte
				if format == "xls" {
					input = biffPrintTitlesFixture(order, true, false, false)
				} else {
					input = scopedXLSXRowBreak(t, sheetTitlesFixture(t, format, order))
				}
				want := [][]string{
					{"ID3", "CTOP", "VAL3"},
					{"ID6", "CTOP", "VAL6"},
					{"ID3", "ID6", "DTOP", "RIGHT3", "RIGHT6"},
				}
				absent := []string{"VAL6", "VAL3", "VAL3"}
				if order == "overThenDown" {
					want[1], want[2] = want[2], want[1]
				}
				for i, content := range checkTitlePages(t, input, format, want, []string{"ATOP"}) {
					if strings.Contains(content, absent[i]) {
						t.Errorf("page %d contains %q after applying the scoped break", i+1, absent[i])
					}
				}
			})
		}
	}
}

func scopedXLSXRowBreak(t *testing.T, input []byte) []byte {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
	if err != nil {
		t.Fatal(err)
	}
	entries := make(map[string]string)
	for _, part := range archive.File {
		data, err := readFile(t.Context(), part, maxText)
		if err != nil {
			t.Fatal(err)
		}
		entries[part.Name] = string(data)
	}
	const sheet = "xl/worksheets/sheet1.xml"
	const fullBreak = `<brk id="5" max="16383" man="true"></brk>`
	if !strings.Contains(entries[sheet], fullBreak) {
		t.Fatal("fixture is missing its full-width page break")
	}
	entries[sheet] = strings.Replace(entries[sheet], fullBreak, `<brk id="5" min="2" max="2" man="true"></brk>`, 1)
	return officeTestArchive(t, entries)
}

func sheetTitlesFixture(t *testing.T, format, order string, areas ...string) []byte {
	t.Helper()
	if format == "xls" {
		return biffPrintTitlesFixture(order, false, false, false)
	}
	book := excelize.NewFile()
	defer book.Close()
	sheet := "Sales, O'Neil!"
	if err := book.SetSheetName("Sheet1", sheet); err != nil {
		t.Fatal(err)
	}
	const prefix = "'Sales, O''Neil!'!"
	if len(areas) == 0 {
		areas = []string{"$C$3:$D$8"}
	} else if err := book.SetHeaderFooter(sheet, &excelize.HeaderFooterOptions{OddHeader: "&R&P/&N"}); err != nil {
		t.Fatal(err)
	}
	for name, address := range map[string]string{
		"_xlnm.Print_Area":   prefix + strings.Join(areas, ","+prefix),
		"_xlnm.Print_Titles": prefix + "$1:$1," + prefix + "$A:$A",
	} {
		if err := book.SetDefinedName(&excelize.DefinedName{Name: name, Scope: sheet, RefersTo: address}); err != nil {
			t.Fatal(err)
		}
	}
	for cell, value := range titleTestCells(order != "") {
		if err := book.SetCellStr(sheet, cell, value); err != nil {
			t.Fatal(err)
		}
	}
	if order == "" {
		if err := book.MergeCell(sheet, "C1", "D1"); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := book.InsertPageBreak(sheet, "D1"); err != nil {
			t.Fatal(err)
		}
		if err := book.SetPageLayout(sheet, &excelize.PageLayoutOptions{PageOrder: &order}); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.InsertPageBreak(sheet, "A6"); err != nil {
		t.Fatal(err)
	}
	buf, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSheetPrintTitlesAcrossAutomaticBreaks(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SetDefinedName(&excelize.DefinedName{Name: "_xlnm.Print_Titles", Scope: "Sheet1", RefersTo: "Sheet1!$1:$1"}); err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellStr("Sheet1", "A1", "REPEAT"); err != nil {
		t.Fatal(err)
	}
	for row := 2; row <= 3; row++ {
		if err := book.SetCellStr("Sheet1", fmt.Sprintf("A%d", row), fmt.Sprintf("BODY%d", row)); err != nil {
			t.Fatal(err)
		}
		if err := book.SetRowHeight("Sheet1", row, 400); err != nil {
			t.Fatal(err)
		}
	}
	buf, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	checkTitlePages(t, buf.Bytes(), "xlsx", [][]string{{"BODY2"}, {"BODY3"}}, []string{"REPEAT"})
}

func titleTestCells(split bool) map[string]string {
	values := map[string]string{"A1": "ATOP", "B1": "UNPRINTED", "C1": "CTOP", "C2": "UNPRINTED"}
	for row := 3; row <= 8; row++ {
		values[fmt.Sprintf("A%d", row)] = fmt.Sprintf("ID%d", row)
		values[fmt.Sprintf("B%d", row)] = "UNPRINTED"
		values[fmt.Sprintf("C%d", row)] = fmt.Sprintf("VAL%d", row)
		if split {
			values[fmt.Sprintf("D%d", row)] = fmt.Sprintf("RIGHT%d", row)
		}
	}
	if split {
		values["D1"] = "DTOP"
		values["C3"] = "VAL3" + strings.Repeat(" wrap", 9)
	}
	return values
}

func biffPrintTitlesFixture(order string, scopedBreak, headings, fit bool, areas ...cellRange) []byte {
	le := binary.LittleEndian
	words := func(values ...uint16) []byte {
		var data []byte
		for _, value := range values {
			data = le.AppendUint16(data, value)
		}
		return data
	}
	var stream []byte
	record := func(id uint16, data []byte) {
		stream = append(stream, words(id, uint16(len(data)))...)
		stream = append(stream, data...)
	}
	bof := func(kind uint16) {
		record(0x0809, words(0x0600, kind, 0, 0, 0, 0, 0, 0))
	}
	area := func(rowFrom, rowTo, colFrom, colTo uint16) []byte {
		return append([]byte{0x3b}, words(0, rowFrom, rowTo, colFrom, colTo)...)
	}
	define := func(kind byte, formula []byte) {
		data := make([]byte, 16)
		data[0], data[3], data[15] = 0x20, 1, kind
		le.PutUint16(data[4:], uint16(len(formula)))
		le.PutUint16(data[8:], 1)
		record(0x0018, append(data, formula...))
	}
	bof(0x0005)
	record(0x0042, words(1200))
	offset := len(stream) + 4
	record(0x0085, append(make([]byte, 6), 6, 0, 'S', 'h', 'e', 'e', 't', '1'))
	record(0x01ae, words(1, 0x0401))
	record(0x0017, words(1, 0, 0, 0))
	if len(areas) == 0 {
		define(0x06, area(2, 7, 2, 3))
	} else {
		var formula []byte
		for i, r := range areas {
			if r.left == r.right && r.top == r.bottom {
				formula = append(formula, 0x3a) // PtgRef3d.
				formula = append(formula, words(0, uint16(r.top-1), uint16(r.left-1))...)
			} else {
				formula = append(formula, area(uint16(r.top-1), uint16(r.bottom-1), uint16(r.left-1), uint16(r.right-1))...)
			}
			if i > 0 {
				formula = append(formula, 0x10) // PtgUnion.
			}
		}
		define(0x06, append(append([]byte{0x29}, words(uint16(len(formula)))...), formula...))
	}
	titles := append([]byte{0x29, 23, 0}, area(0, 65535, 0, 0)...)
	titles = append(titles, area(0, 0, 0, 255)...)
	define(0x07, append(titles, 0x10))
	record(0x000a, nil)
	le.PutUint32(stream[offset:], uint32(len(stream)))

	bof(0x0010)
	if len(areas) > 0 {
		record(0x0014, append(words(7), '\x00', '&', 'R', '&', 'P', '/', '&', 'N'))
	}
	if fit {
		record(0x0081, words(0x0100))
	}
	if headings {
		record(0x002a, words(1))
		record(0x0208, words(3, 0, 4, 300, 0, 0, 0x0120, 0)) // Hide row four.
	}
	if scopedBreak {
		record(0x001b, words(1, 5, 2, 2)) // Row six starts a new page in column C.
	} else {
		record(0x001b, words(1, 5, 0, 255))
	}
	if order == "" {
		record(0x00e5, words(1, 0, 0, 2, 3))
	} else {
		record(0x001a, words(1, 3, 2, 7)) // The break spans the defined print area, rows 3–8.
		flags := uint16(2)
		if order == "overThenDown" {
			flags |= 1
		}
		record(0x00a1, words(9, 100, 1, 1, 1, flags))
	}
	values := titleTestCells(order != "")
	for row := 1; row <= 8; row++ {
		for col := 1; col <= 4; col++ {
			cell, _ := excelize.CoordinatesToCellName(col, row)
			if value, ok := values[cell]; ok {
				data := append(words(uint16(row-1), uint16(col-1), 0, uint16(len(value))), 0)
				record(0x0204, append(data, value...))
			}
		}
	}
	record(0x000a, nil)
	return cfbtest.Build([]cfbtest.Entry{{Path: []string{"Workbook"}, Data: stream}})
}

func checkTitlePages(t *testing.T, input []byte, format string, firstRows [][]string, titles []string, alignedRows ...string) []string {
	t.Helper()
	var dest bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.Convert(t.Context(), bytes.NewReader(input), int64(len(input)), &dest, format); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(t.Context(), bytes.NewReader(dest.Bytes()), int64(dest.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if got := document.NumPages(); got != len(firstRows) {
		t.Fatalf("got %d pages, want %d", got, len(firstRows))
	}
	positions := make(map[string][]float64)
	var contents []string
	for i, firstRow := range firstRows {
		page, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		extracted, err := page.Text(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		printed := extracted.Text
		contents = append(contents, printed)
		for _, line := range extracted.Lines {
			for _, word := range line.Words {
				if slices.Contains(alignedRows, word.Text) {
					positions[word.Text] = append(positions[word.Text], line.Y)
				}
			}
		}
		for _, title := range titles {
			if strings.Count(printed, title) != 1 || strings.Index(printed, title) > strings.Index(printed, firstRow[0]) {
				t.Errorf("page %d: %q should appear once before %q in %q", i+1, title, firstRow, printed)
			}
		}
		for _, value := range firstRow {
			if !strings.Contains(printed, value) {
				t.Errorf("page %d missing %q in %q", i+1, value, printed)
			}
		}
		if strings.Contains(printed, "CTOP") && strings.Contains(printed, "DTOP") {
			t.Errorf("page %d contains cells from both column groups: %q", i+1, printed)
		}
		if strings.Contains(printed, "UNPRINTED") {
			t.Errorf("page %d: unexpected data %q", i+1, printed)
		}
	}
	for _, value := range alignedRows {
		got := positions[value]
		if len(got) != 2 || math.Abs(got[0]-got[1]) > .05 {
			t.Errorf("repeated column cell %q should align across column bands, got %v", value, got)
		}
	}
	return contents
}
