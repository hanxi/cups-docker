package docconvert

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/F31/go-pdf"
	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
	"github.com/xuri/excelize/v2"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyXLSPrintExcludesHiddenCells(t *testing.T) {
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
	bof(0x0005)
	record(0x0042, words(1200))
	offset := len(stream) + 4
	record(0x0085, append(make([]byte, 6), 6, 0, 'S', 'h', 'e', 'e', 't', '1'))
	record(0x000a, nil)
	le.PutUint32(stream[offset:], uint32(len(stream)))
	bof(0x0010)
	record(0x007d, words(1, 1, 9*256, 0, 1, 0))          // Hidden B.
	record(0x0208, words(1, 0, 3, 300, 0, 0, 0x0120, 0)) // Hidden row 2.
	label := func(row, column uint16, value string) {
		data := append(words(row, column, 0, uint16(len(value))), 0)
		record(0x0204, append(data, value...))
	}
	label(0, 0, "FIRST")
	label(0, 1, "SECRET")
	label(0, 2, "THIRD")
	label(1, 0, "HIDDEN")
	label(2, 0, "LAST")
	record(0x000a, nil)
	source := cfbtest.Build([]cfbtest.Entry{{Path: []string{"WORKBOOK"}, Data: stream}})
	var dest bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.Convert(t.Context(), bytes.NewReader(source), int64(len(source)), &dest, "xls"); err != nil {
		t.Fatal(err)
	}
	reader, err := pdf.Open(t.Context(), bytes.NewReader(dest.Bytes()), int64(dest.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if reader.NumPages() != 1 {
		t.Fatalf("expected one page, got %d", reader.NumPages())
	}
	page, err := reader.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	extracted, err := page.Text(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	printed := extracted.Text
	for _, value := range []string{"FIRST", "THIRD", "LAST"} {
		if !strings.Contains(printed, value) {
			t.Errorf("missing searchable text %q in %q", value, printed)
		}
	}
	for _, value := range []string{"SECRET", "HIDDEN"} {
		if strings.Contains(printed, value) {
			t.Errorf("hidden text %q appeared in %q", value, printed)
		}
	}
}

func TestOfficeConversionProducesPage(t *testing.T) {
	ctx := t.Context()
	docx := officeTestArchive(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"word/document.xml":   `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Word sample</w:t></w:r></w:p><w:sectPr/></w:body></w:document>`,
	})
	pptx := officeTestArchive(t, map[string]string{
		"[Content_Types].xml":             `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/></Types>`,
		"_rels/.rels":                     `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="r1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/></Relationships>`,
		"ppt/presentation.xml":            `<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:sldIdLst><p:sldId id="256" r:id="slide1"/></p:sldIdLst><p:sldSz cx="9144000" cy="6858000"/></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="slide1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/></Relationships>`,
		"ppt/slides/slide1.xml":           `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>Slide sample</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`,
	})
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SetCellValue("Sheet1", "A1", "Workbook sample"); err != nil {
		t.Fatal(err)
	}
	xlsx, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	fontPath := filepath.Join(t.TempDir(), "office.ttf")
	if err := os.WriteFile(fontPath, goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	converter := NewOfficeConverter(goregular.TTF, fontPath)
	for format, source := range map[string][]byte{"docx": docx, "xlsx": xlsx.Bytes(), "pptx": pptx} {
		t.Run(format, func(t *testing.T) {
			var dest bytes.Buffer
			if _, err := converter.Convert(ctx, bytes.NewReader(source), int64(len(source)), &dest, format); err != nil {
				t.Fatal(err)
			}
			reader, err := pdf.Open(ctx, bytes.NewReader(dest.Bytes()), int64(dest.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			if reader.NumPages() != 1 {
				t.Fatalf("expected one page, got %d", reader.NumPages())
			}
		})
	}
}

func officeTestArchive(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var result bytes.Buffer
	archive := zip.NewWriter(&result)
	for name, text := range entries {
		part, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, text); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return result.Bytes()
}
