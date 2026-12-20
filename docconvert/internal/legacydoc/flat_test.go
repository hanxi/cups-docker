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

func TestFlatWord2SectionPageGeometry(t *testing.T) {
	const body = "First\fSecond\r\n"
	const fc = 0x180
	le := binary.LittleEndian
	data := append(make([]byte, fc), body...)
	le.PutUint16(data, flatWord2Signature)
	le.PutUint16(data[2:], 45)
	le.PutUint32(data[fib6FcMin:], fc)
	le.PutUint32(data[fib6FcMac:], uint32(len(data)))
	le.PutUint32(data[fib6CcpText:], uint32(len(body)))
	first := uint32(len(data))
	props := []byte{137, 2}
	for _, item := range []struct {
		code  byte
		twips uint16
	}{{139, 10000}, {140, 14000}, {141, 720}, {142, 800}, {143, 1000}, {144, 1200}, {145, 180}} {
		props = binary.LittleEndian.AppendUint16(append(props, item.code), item.twips)
	}
	data = append(data, byte(len(props)))
	data = append(data, props...)
	second := uint32(len(data))
	data = append(data, 2, 117, 2) // A new page with default paper.
	le.PutUint32(data[0x7c:], uint32(len(data)))
	le.PutUint16(data[0x80:], 24)
	plc := make([]byte, 24)
	le.PutUint32(plc[4:], 6)
	le.PutUint32(plc[8:], uint32(len(body)+2))
	le.PutUint32(plc[14:], first)
	le.PutUint32(plc[20:], second)
	sections, err := Read(t.Context(), append(data, plc...))
	if err != nil {
		t.Fatal(err)
	}
	if len(sections) != 2 {
		t.Fatalf("got %d sections", len(sections))
	}
	a, b := sections[0], sections[1]
	if a.Width != 700 || a.Height != 500 || a.Left != 45 || a.Right != 40 || a.Top != 50 || a.Bottom != 60 {
		t.Fatalf("unexpected first-section geometry: %+v", a)
	}
	if b.Width != 612 || b.Height != 792 || b.Break != 2 || len(a.Blocks) != 1 ||
		a.Blocks[0].Text != "First" || len(b.Blocks) != 1 || b.Blocks[0].Text != "Second" {
		t.Fatalf("unexpected section split: %+v", sections)
	}
}

func TestFlatWord1PrintGeometryFromDocumentProperties(t *testing.T) {
	le := binary.LittleEndian
	data := make([]byte, flatWordHeaderSize+66)
	le.PutUint32(data[0x106:], flatWordHeaderSize)
	le.PutUint16(data[0x10a:], 66)
	for i, twips := range []uint16{6480, 13320, 360, 720, 400, 800, 180} {
		le.PutUint16(data[flatWordHeaderSize+10+2*i:], twips)
	}
	ranges, err := flatWordSections(data, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	p := ranges[0].page
	if p.Height != 324 || p.Width != 666 || p.Top != 18 || p.Left != 45 || p.Bottom != 20 || p.Right != 40 {
		t.Fatalf("unexpected Word 1 geometry: %+v", p)
	}
}
