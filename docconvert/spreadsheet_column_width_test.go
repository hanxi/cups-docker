package docconvert

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/F31/go-pdf"
	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
	"github.com/hanxi/cups-web/docconvert/internal/legacyxls"
	"github.com/xuri/excelize/v2"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyXLSColumnWidthsUseNormalStyleAndWorkbookDefaults(t *testing.T) {
	le := binary.LittleEndian
	words := func(values ...uint16) []byte {
		var data []byte
		for _, value := range values {
			data = le.AppendUint16(data, value)
		}
		return data
	}
	for _, tc := range []struct {
		name     string
		standard bool
	}{
		{name: "default character count"},
		{name: "standard overrides character count", standard: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var data []byte
			record := func(kind uint16, body []byte) {
				data = append(data, words(kind, uint16(len(body)))...)
				data = append(data, body...)
			}
			bof := func(kind uint16) { record(0x0809, words(0x0600, kind, 0, 0, 0, 0, 0, 0)) }

			bof(5)
			for _, size := range []uint16{200, 220, 220, 220, 280} {
				record(0x0031, words(size, 0, 0))
			}
			// Font 5 refers to the fifth FONT record because ID 4 is reserved.
			record(0x00e0, append(words(5, 0), make([]byte, 16)...))
			record(0x0293, words(0x8000, 0xff00))
			offset := len(data) + 4
			record(0x0085, append(make([]byte, 6), 5, 0, 'W', 'i', 'd', 't', 'h'))
			record(0x000a, nil)
			le.PutUint32(data[offset:], uint32(len(data)))
			bof(0x10)
			if tc.standard {
				record(0x0099, words(10*256+128))
			}
			record(0x0055, words(8))
			record(0x007d, words(0, 0, 12*256+64, 0, 0, 0))
			record(0x007d, words(1, 1, 12*256, 0, 1, 0))
			record(0x007d, words(2, 2, 0, 0, 0, 0))
			record(0x000a, nil)
			source := cfbtest.Build([]cfbtest.Entry{{Path: []string{"Workbook"}, Data: data}})
			workbook, err := legacyxls.Convert(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}
			if workbook.NormalFontSize != 14 || workbook.BandFontSize != 10 {
				t.Fatalf("unexpected Normal and header/footer font sizes: %g, %g", workbook.NormalFontSize, workbook.BandFontSize)
			}
			book, err := excelize.OpenReader(bytes.NewReader(workbook.Cells.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			defer book.Close()
			sheet := workbook.Order[0]
			metrics := sheetColumnMetrics{legacy: workbook.ColumnWidths[sheet], digitWidth: 6}
			defaultWidth := 8*6 + 3.75
			if tc.standard {
				defaultWidth = 10.5 * 6
			}
			for i, want := range []float64{12.25 * 6, 0, 0, defaultWidth} {
				width, err := metrics.points(book, sheet, i+1)
				if err != nil || math.Abs(width-want) > .001 {
					t.Fatalf("column %d width = %g, want %g, error %v", i+1, width, want, err)
				}
			}
			layout, err := NewOfficeConverter(goregular.TTF, "").newLayout(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			layout.width, layout.left, layout.right = 146, 10, 10
			budget := maxCells
			panes, _, err := layout.sheetPanes(book, sheet, sheetPrintData{printScale: 100, columnMetrics: metrics}, cellRange{1, 1, 4, 1}, sheetBand{}, false, &budget)
			if err != nil {
				t.Fatal(err)
			}
			wantPanes := 1
			if tc.standard {
				wantPanes = 2
			}
			if len(panes) != wantPanes {
				t.Fatalf("print panes = %+v, want %d", panes, wantPanes)
			}
		})
	}
}

func TestLegacyXLSDefaultPrintGeometryUsesNormalFontMetrics(t *testing.T) {
	le := binary.LittleEndian
	words := func(values ...uint16) []byte {
		var data []byte
		for _, value := range values {
			data = le.AppendUint16(data, value)
		}
		return data
	}
	for _, tc := range []struct {
		name   string
		margin float64
		want   [][]string
	}{
		{name: "default margins", want: [][]string{{"FIRST"}, {"TENTH"}}},
		{name: "saved narrow margins", margin: .5, want: [][]string{{"FIRST", "TENTH"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stream []byte
			record := func(kind uint16, body []byte) {
				stream = append(stream, words(kind, uint16(len(body)))...)
				stream = append(stream, body...)
			}
			bof := func(kind uint16) { record(0x0809, words(0x0600, kind, 0, 0, 0, 0, 0, 0)) }
			bof(5)
			firstFont := append(words(240), make([]byte, 12)...)
			record(0x0031, append(firstFont, 11, 0, 'U', 'n', 'k', 'n', 'o', 'w', 'n', 'F', 'o', 'n', 't'))
			normalFont := append(words(200), make([]byte, 12)...)
			normalFont = append(normalFont, 5, 1)
			record(0x0031, append(normalFont, words('A', 'r', 'i', 'a', 'l')...))
			record(0x00e0, append(words(1, 0), make([]byte, 16)...))
			record(0x0293, words(0x8000, 0xff00))
			offset := len(stream) + 4
			record(0x0085, append(append(make([]byte, 6), 6, 0), "Sheet1"...))
			record(0x000a, nil)
			le.PutUint32(stream[offset:], uint32(len(stream)))
			bof(0x10)
			record(0x0055, words(8))
			record(0x00a1, words(9, 100, 1, 0, 0, 2))
			if tc.margin != 0 {
				record(0x0026, le.AppendUint64(nil, math.Float64bits(tc.margin)))
				record(0x0027, le.AppendUint64(nil, math.Float64bits(tc.margin)))
			}
			record(0x0204, append(append(words(0, 0, 0, 5), 0), "FIRST"...))
			record(0x0204, append(append(words(0, 9, 0, 5), 0), "TENTH"...))
			record(0x000a, nil)

			workbook := cfbtest.Build([]cfbtest.Entry{{Path: []string{"Workbook"}, Data: stream}})
			var output bytes.Buffer
			converter := NewOfficeConverter(goregular.TTF, "")
			if _, err := converter.Convert(t.Context(), bytes.NewReader(workbook), int64(len(workbook)), &output, "xls"); err != nil {
				t.Fatal(err)
			}
			doc, err := pdf.Open(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer doc.Close()
			if doc.NumPages() != len(tc.want) {
				t.Fatalf("PDF has %d pages, want %d", doc.NumPages(), len(tc.want))
			}
			for i, want := range tc.want {
				page, err := doc.Page(i)
				if err != nil {
					t.Fatal(err)
				}
				content, err := page.Text(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				for _, word := range want {
					if !strings.Contains(content.Text, word) {
						t.Errorf("page %d text %q is missing %q", i+1, content.Text, word)
					}
				}
			}
		})
	}
}
