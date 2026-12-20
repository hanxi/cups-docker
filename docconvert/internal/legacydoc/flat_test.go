package legacydoc

import (
	"encoding/binary"
	"testing"
)

func TestFlatWordBodyAndPageBreak(t *testing.T) {
	const body = "Caf\xe9\r\nSecond\fNext page\r\n"
	for _, format := range []struct {
		name           string
		magic, version uint16
	}{{"Word 1", flatWord1Signature, 33}, {"Word 2", flatWord2Signature, 45}} {
		t.Run(format.name, func(t *testing.T) {
			data := make([]byte, 0x180)
			le := binary.LittleEndian
			le.PutUint16(data, format.magic)
			le.PutUint16(data[2:], format.version)
			le.PutUint32(data[fib6FcMin:], 0x180)
			le.PutUint32(data[fib6FcMac:], 0x180+uint32(len(body)))
			le.PutUint32(data[fib6CcpText:], uint32(len(body)))
			pages, err := Read(t.Context(), append(data, body...))
			if err != nil {
				t.Fatal(err)
			}
			if len(pages) != 1 || len(pages[0].Blocks) != 3 {
				t.Fatalf("unexpected sections: %+v", pages)
			}
			blocks := pages[0].Blocks
			if blocks[0].Text != "Café" || blocks[1].Text != "Second" || blocks[2].Text != "Next page" || !blocks[2].PageBreakBefore {
				t.Fatalf("unexpected paragraphs: %+v", blocks)
			}
		})
	}
}

func TestFlatWordFastSavePieceOrder(t *testing.T) {
	const first, second = "First ", "second\r\n"
	const fc = 0x180
	data := append(make([]byte, fc), second+first...)
	le := binary.LittleEndian
	le.PutUint16(data, flatWord2Signature)
	le.PutUint16(data[2:], 45)
	le.PutUint16(data[fibFlags:], flagComplex)
	le.PutUint32(data[fib6FcMin:], fc)
	le.PutUint32(data[fib6FcMac:], uint32(len(data)))
	le.PutUint32(data[fib6CcpText:], uint32(len(first)+len(second)))
	pieces := make([]byte, 28)
	le.PutUint32(pieces[4:], uint32(len(first)))
	le.PutUint32(pieces[8:], uint32(len(first)+len(second)))
	le.PutUint32(pieces[14:], fc+uint32(len(second)))
	le.PutUint32(pieces[22:], fc)
	le.PutUint32(data[0x11e:], uint32(len(data)))
	le.PutUint16(data[0x122:], uint16(3+len(pieces)))
	data = append(data, 2, byte(len(pieces)), 0)
	data = append(data, pieces...)
	pages, err := Read(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || len(pages[0].Blocks) != 1 || pages[0].Blocks[0].Text != "First second" {
		t.Fatalf("unexpected sections: %+v", pages)
	}
}
