package legacydoc

import (
	"encoding/binary"
	"slices"
	"testing"
)

func TestNestedWordTable(t *testing.T) {
	outer := []byte{0x16, 0x24, 1}
	inner := []byte{0x16, 0x24, 1, 0x49, 0x66, 1, 0, 0, 0, 0x4a, 0x66, 1, 0, 0, 0}
	innerCell := []byte{0x4b, 0x24, 1}
	// TDefTable with two columns and edges 0, 720, 1440 twips.
	edges := []byte{0x08, 0xd6, 8, 0, 2, 0, 0, 0xd0, 2, 0xa0, 5}
	paragraphs := []struct {
		text  string
		sprms []byte
	}{
		{"Before\r", outer},
		{"First\r", slices.Concat(inner, innerCell)},
		{"Second\r", slices.Concat(inner, innerCell)},
		{"\r", slices.Concat(inner, []byte{0x4c, 0x24, 1}, edges)},
		{"After\x07", outer},
		{"Beside\x07", outer},
		{"\x07", append([]byte{0x16, 0x24, 1, 0x17, 0x24, 1}, edges...)},
		{"Outside\r", nil},
	}
	properties := make([]byte, fkpSize)
	d := document{stream: properties, btePn: []uint32{0}}
	pos := 2 * 100
	const firstFC = fkpSize
	for i, paragraph := range paragraphs {
		fc := firstFC + len(d.text)
		binary.LittleEndian.PutUint32(properties[4*i:], uint32(fc))
		d.text = append(d.text, []rune(paragraph.text)...)
		if len(paragraph.sprms) == 0 {
			continue
		}
		properties[4*(len(paragraphs)+1)+13*i] = byte(pos / 2)
		// Use the extended PAPX length, in words, including the two-byte style.
		length := (2 + len(paragraph.sprms) + 1) / 2
		properties[pos+1] = byte(length)
		copy(properties[pos+4:], paragraph.sprms)
		pos += 2 + 2*length
	}
	endFC := uint32(firstFC + len(d.text))
	binary.LittleEndian.PutUint32(properties[4*len(paragraphs):], endFC)
	properties[fkpSize-1] = byte(len(paragraphs))
	d.pieces = []piece{{cpEnd: len(d.text), fc: firstFC, compressed: true}}
	d.bteFc = []uint32{firstFC, endFC}

	blocks, err := d.paragraphs(t.Context(), 0, len(d.text), false, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 2 || len(blocks[0].Cells) != 2 || blocks[1].Text != "Outside" {
		t.Fatalf("unexpected document blocks: %+v", blocks)
	}
	left, right := blocks[0].Cells[0], blocks[0].Cells[1]
	if len(left) != 3 || left[0].Text != "Before" || left[2].Text != "After" ||
		len(right) != 1 || right[0].Text != "Beside" {
		t.Fatalf("unexpected outer row: %+v", blocks[0].Cells)
	}
	nested := left[1].Cells
	if len(nested) != 2 || len(nested[0]) != 1 || len(nested[1]) != 1 ||
		nested[0][0].Text != "First" || nested[1][0].Text != "Second" {
		t.Fatalf("unexpected inner row: %+v", nested)
	}
}
