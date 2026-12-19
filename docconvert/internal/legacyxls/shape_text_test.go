package legacyxls

import "testing"

func TestDrawingTextKeepsUnicodeAndFontRunsAcrossContinuations(t *testing.T) {
	txo := make([]byte, 18)
	le.PutUint16(txo, 0x224)
	le.PutUint16(txo[10:], 4) // a, a surrogate pair, and b.
	le.PutUint16(txo[12:], 24)
	var data []byte
	add := func(body []byte) {
		data = le.AppendUint16(data, 0x3c)
		data = append(le.AppendUint16(data, uint16(len(body))), body...)
	}
	add([]byte{0, 'a'})
	add([]byte{1, 0x3d, 0xd8})
	add([]byte{1, 0x00, 0xde, 'b', 0})
	add([]byte{0, 0, 0, 0, 0, 0, 0, 0, 3, 0, 5, 0})
	add([]byte{0, 0, 0, 0, 4, 0, 0, 0, 0, 0, 0, 0})
	pos := 0
	text, err := readDrawingText(data, &pos, txo, true)
	if err != nil {
		t.Fatal(err)
	}
	fonts := []drawingFont{{size: 9, color: 8}, {}, {}, {}, {size: 14, color: 9}}
	result, err := text.printable(fonts, []uint32{0xabcdef}, ShapeText{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "a😀b" || result.Horizontal != 2 || result.Vertical != 2 || len(result.Runs) != 2 ||
		result.Runs[0] != (ShapeTextRun{End: len("a😀"), Size: 9, Color: 0xabcdef}) ||
		result.Runs[1] != (ShapeTextRun{End: len("a😀b"), Size: 14, Color: 0xffffff}) {
		t.Fatalf("unexpected drawing text: %+v", result)
	}
}
