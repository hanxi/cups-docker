package docconvert

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/F31/go-pdf"
	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyXLSPrintsSearchablePageFurniture(t *testing.T) {
	le := binary.LittleEndian
	words := func(values ...uint16) []byte {
		var data []byte
		for _, value := range values {
			data = le.AppendUint16(data, value)
		}
		return data
	}
	wide := func(text string) []byte {
		units := utf16.Encode([]rune(text))
		return append(append(words(uint16(len(units))), 1), words(units...)...)
	}
	var stream []byte
	record := func(id uint16, data []byte) {
		stream = append(stream, words(id, uint16(len(data)))...)
		stream = append(stream, data...)
	}
	bof := func(kind uint16) { record(0x0809, words(0x0600, kind, 0, 0, 0, 0, 0, 0)) }
	bof(0x0005)
	offset := len(stream) + 4
	const label = "Ledger of historical invoices and figures"
	record(0x0085, append(append(make([]byte, 6), byte(len(label)), 0), label...))
	record(0x000a, nil)
	le.PutUint32(stream[offset:], uint32(len(stream)))
	bof(0x0010)
	record(0x0014, wide("&LRésumé && figures &F"))
	record(0x0015, wide("&R&P of &N+3"))
	setup := words(1, 100, 4, 0, 0, 0x0082, 600, 600)
	setup = le.AppendUint64(setup, math.Float64bits(0.25))
	setup = le.AppendUint64(setup, math.Float64bits(0.25))
	record(0x00a1, append(setup, 1, 0))
	variants := make([]byte, 38)
	le.PutUint16(variants, 0x089c)
	le.PutUint16(variants[28:], 1|2|8)
	for i, text := range []string{"&CSecond page", "&LPage &[PAGE]&R&P of &N", "&LFirst &A", "&R&P of &N"} {
		value := wide(text)
		le.PutUint16(variants[30+i*2:], le.Uint16(value))
		variants = append(variants, value...)
	}
	record(0x089c, variants)
	record(0x001b, words(2, 1, 1, 256, 2, 0, 255))
	for row, value := range []string{"Alpha", "Beta", "Gamma"} {
		record(0x0204, append(append(words(uint16(row), 0, 0, uint16(len(value))), 0), value...))
	}
	record(0x000a, nil)
	source := cfbtest.Build([]cfbtest.Entry{{Path: []string{"BOOK"}, Data: stream}})
	var output bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.ConvertNamed(t.Context(), bytes.NewReader(source), int64(len(source)), &output, "xls", `C:\uploads\historical & figures.xls`); err != nil {
		t.Fatal(err)
	}
	reader, err := pdf.Open(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	want := [3][]string{{"First " + label, "Alpha", "4 of 3"}, {"Second page", "Beta", "Page PAGE]", "5 of 3"}, {"Résumé & figures historical & figures.xls", "Gamma", "6 of 6"}}
	if reader.NumPages() != len(want) {
		t.Fatalf("PDF pages = %d, want %d", reader.NumPages(), len(want))
	}
	for i, pageText := range want {
		page, err := reader.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		content, err := page.Text(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range pageText {
			if !strings.Contains(content.Text, line) {
				t.Errorf("page %d missing %q in %q", i+1, line, content.Text)
			}
		}
	}
}

func TestLegacyXLSBandUnknownEscapesKeepFollowingText(t *testing.T) {
	sheet := sheetPagination{metadata: sheetPrintData{legacyBandFontSize: 10}}
	bands, err := sheet.bandText("&C&[TAB] &界text &&&", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	var center strings.Builder
	for _, run := range bands[1] {
		center.WriteString(run.text)
	}
	if got, want := center.String(), "TAB] text &"; got != want {
		t.Errorf("center header = %q, want %q", got, want)
	}
	for _, code := range []string{"&D", "&T", "&G", "&Z"} {
		if _, err := sheet.bandText(code, 1, 1); !errors.Is(err, ErrUnsupportedOffice) {
			t.Errorf("legacy header with %q returned %v, want ErrUnsupportedOffice", code, err)
		}
	}
	modern := sheetPagination{}
	if _, err := modern.bandText("&KABCDEFtitle", 1, 1); !errors.Is(err, ErrUnsupportedOffice) {
		t.Errorf("OOXML color command returned %v, want ErrUnsupportedOffice", err)
	}
}

func TestLegacyXLSFurnitureReservesRoomBeforePagination(t *testing.T) {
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
	bof := func(kind uint16) { record(0x0809, words(0x0600, kind, 0, 0, 0, 0, 0, 0)) }
	bof(0x0005)
	record(0x0031, words(200, 0, 0, 0, 0, 0, 0))
	record(0x00e0, make([]byte, 20))
	offset := len(stream) + 4
	record(0x0085, append(make([]byte, 6), 6, 0, 'S', 'h', 'e', 'e', 't', '1'))
	record(0x000a, nil)
	le.PutUint32(stream[offset:], uint32(len(stream)))
	bof(0x0010)
	record(0x0014, []byte{2, 0, 0, '&', 'P'})
	record(0x0015, []byte{2, 0, 0, '&', 'F'})
	record(0x0028, le.AppendUint64(nil, math.Float64bits(0.61)))
	record(0x0029, le.AppendUint64(nil, math.Float64bits(0.37)))
	setup := words(9, 100, 1, 0, 0, 2, 300, 300)
	setup = le.AppendUint64(setup, math.Float64bits(0.1))
	setup = le.AppendUint64(setup, math.Float64bits(0.1))
	record(0x00a1, append(setup, 1, 0))
	for row, label := range []string{"FIRST", "LAST"} {
		record(0x0208, words(uint16(row), 0, 1, 384*20, 0, 0, 0, 0))
		record(0x0204, append(append(words(uint16(row), 0, 0, uint16(len(label))), 0), label...))
	}
	record(0x000a, nil)

	source := cfbtest.Build([]cfbtest.Entry{{Path: []string{"Workbook"}, Data: stream}})
	const filename = "Ledger.xls"
	var output bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.ConvertNamed(t.Context(), bytes.NewReader(source), int64(len(source)), &output, "xls", filename); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if document.NumPages() != 2 {
		t.Fatalf("PDF pages = %d, want 2 with the header and footer reserved", document.NumPages())
	}
	for i, want := range []string{"FIRST", "LAST"} {
		page, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		text, err := page.Text(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(text.Text, want) || !strings.Contains(text.Text, filename) {
			t.Errorf("page %d text %q is missing %q or %q", i+1, text.Text, want, filename)
		}
	}
}
