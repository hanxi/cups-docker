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
	data := record(0x0009, []byte{2, 0, 0, 0})
	data = append(data, record(0x0004, []byte{0, 0, 0, 0, 0, 0, 0, 4, 't', 'e', 's', 't'})...)
	data = append(data, record(0x000a, nil)...)

	workbook, err := Convert(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(workbook.Cells)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	value, err := book.GetCellValue("Sheet1", "A1")
	if err != nil || value != "test" {
		t.Fatalf("A1 = %q, error = %v", value, err)
	}
}
