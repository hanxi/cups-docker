package legacyxls

import (
	"context"
	"encoding/binary"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestConvertRawBIFF2Workbook(t *testing.T) {
	record := func(id uint16, data []byte) []byte {
		b := make([]byte, 4+len(data))
		binary.LittleEndian.PutUint16(b, id)
		binary.LittleEndian.PutUint16(b[2:], uint16(len(data)))
		copy(b[4:], data)
		return b
	}
	data := record(0x0009, []byte{2, 0, 0x10, 0})
	data = append(data, record(0x0024, []byte{0, 1, 0x80, 0x12})...)
	data = append(data, record(0x0014, []byte{5, '&', 'L', 'B', '2', '!'})...)
	data = append(data, record(0x0004, []byte{0, 0, 0, 0, 0, 0, 0, 4, 't', 'e', 's', 't'})...)
	data = append(data, record(0x000a, nil)...)

	workbook, err := Convert(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	if widths := workbook.ColumnWidths["Sheet1"].Explicit; widths[1] != 0x1280 || widths[2] != 0x1280 {
		t.Fatalf("BIFF2 widths = %v", widths)
	}
	if scale := workbook.PrintScales["Sheet1"]; scale != 100 {
		t.Fatalf("BIFF2 print scale = %d", scale)
	}
	book, err := excelize.OpenReader(workbook.Cells)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	headerFooter, err := book.GetHeaderFooter("Sheet1")
	if err != nil || headerFooter == nil || headerFooter.OddHeader != "&LB2!" {
		t.Fatalf("BIFF2 header = %+v, error = %v", headerFooter, err)
	}
	value, err := book.GetCellValue("Sheet1", "A1")
	if err != nil || value != "test" {
		t.Fatalf("A1 = %q, error = %v", value, err)
	}
}
