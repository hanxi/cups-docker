package docconvert

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/xuri/excelize/v2"
	"golang.org/x/image/font/gofont/goregular"
)

func TestXLSXUsesPrinterPaperOnlyWhenWorksheetDoesNotChoosePaper(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SetCellValue("Sheet1", "A1", "Paper test"); err != nil {
		t.Fatal(err)
	}
	data, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]string)
	for _, entry := range reader.File {
		f, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name] = string(body)
	}
	const rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	files["xl/worksheets/_rels/sheet1.xml.rels"] = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Type="` +
		rel + `/printerSettings" Id="paper" Target="../printerSettings/office.bin"/></Relationships>`
	sheet := files["xl/worksheets/sheet1.xml"]
	for _, sample := range []struct {
		name, paperAttr string
		flag            uint32
		width, height   float64
	}{
		{"printer Letter", "", 2, 612, 792},
		{"explicit A3", ` paperSize="8"`, 2, 297 * 72.0 / 25.4, 420 * 72.0 / 25.4},
		{"uninitialized paper size", "", 0, pageWidth, pageHeight},
	} {
		t.Run(sample.name, func(t *testing.T) {
			data := make([]byte, 224)
			binary.LittleEndian.PutUint16(data[68:70], 220)
			binary.LittleEndian.PutUint16(data[70:72], 4)
			binary.LittleEndian.PutUint32(data[72:76], sample.flag)
			binary.LittleEndian.PutUint16(data[78:80], 1)
			files["xl/printerSettings/office.bin"] = string(data)
			files["xl/worksheets/sheet1.xml"] = strings.Replace(sheet, "</worksheet>", `<pageSetup xmlns:r="`+rel+`" r:id="paper"`+
				sample.paperAttr+`/></worksheet>`, 1)
			input := officeTestArchive(t, files)
			var output bytes.Buffer
			ctx := t.Context()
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
			width, height := page.Size()
			if delta := width - sample.width; delta < -.02 || delta > .02 {
				t.Errorf("page width %.3f, want %.3f", width, sample.width)
			}
			if delta := height - sample.height; delta < -.02 || delta > .02 {
				t.Errorf("page height %.3f, want %.3f", height, sample.height)
			}
		})
	}
}
