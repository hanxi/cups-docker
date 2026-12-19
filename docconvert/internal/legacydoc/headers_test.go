package legacydoc

import (
	"encoding/binary"
	"testing"
)

func TestHeaderStoriesInheritOrClearBySection(t *testing.T) {
	var d document
	sections := make([]Section, 2)
	text := []rune("Header\r\rPage \x13 PAGE \\* MERGEFORMAT \x14saved\x15 / \x13 NUMPAGES \x14cached\x15\r\r\r\r\r")
	// Six separator stories, six stories for each section, the final story end,
	// and the unused terminal entry.
	points := make([]int, 20)
	ends := map[int]int{7: len([]rune("Header\r\r")),
		9: len(text) - 3, 15: len(text) - 1}
	for i := 1; i < len(points); i++ {
		points[i] = points[i-1]
		if end, ok := ends[i-1]; ok {
			points[i] = end
		}
	}
	d.text = text
	d.ccpHdd = len(text)
	d.headerTable = make([]byte, len(points)*4)
	for i, point := range points {
		binary.LittleEndian.PutUint32(d.headerTable[i*4:], uint32(point))
	}
	if err := d.readHeaders(t.Context(), sections); err != nil {
		t.Fatal(err)
	}
	if header := sections[0].Furniture[OddHeader]; len(header) != 1 || header[0].Text != "Header" {
		t.Fatalf("unexpected first section header: %#v", header)
	}
	if header := sections[1].Furniture[OddHeader]; len(header) != 1 || header[0].Text != "Header" {
		t.Fatalf("linked header was not inherited: %#v", header)
	}
	if footer := sections[0].Furniture[OddFooter]; len(footer) != 1 || footer[0].Text != "Page \x02 / \x03" {
		t.Fatalf("unexpected dynamic footer: %#v", footer)
	}
	if footer := sections[1].Furniture[OddFooter]; len(footer) != 0 {
		t.Fatalf("empty paragraph should clear the inherited footer: %#v", footer)
	}
}
