package legacydoc

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestDeletedHeaderStoriesCanLeaveStaleOffsets(t *testing.T) {
	for _, tc := range []struct {
		name, header string
		wantError    bool
	}{
		{"only the final paragraph mark", "\r", false},
		{"missing final paragraph mark", "X", true},
		{"live header text", "Header\r\r\r", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const body = "Body\r"
			const footnotes = "Footnote\r"
			// These are the stale positions in the Word 97 regression fixture.
			// The story limit still agrees with the declared header length.
			positions := []uint32{0, 0, 0, 0, 0, 0, 0, 4, 0xffffffff, 0xffffffff, 0xffffffff, 0xffffffff, uint32(len(tc.header) - 1), 3}
			table := make([]byte, 0, 4*len(positions))
			for _, offset := range positions {
				table = binary.LittleEndian.AppendUint32(table, offset)
			}
			d := document{
				text: []rune(body + footnotes + tc.header), ccpText: len(body), ccpFtn: len(footnotes),
				ccpHdd: len(tc.header), headerTable: table,
			}
			sections := make([]Section, 1)
			err := d.readHeaders(t.Context(), sections)
			if tc.wantError {
				if !errors.Is(err, ErrUnsupportedLayout) {
					t.Fatalf("expected unsupported header layout, got %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFilenameFieldUsesOnlyTheNamedDocumentBase(t *testing.T) {
	d := document{
		filename: printableFileBase("C:\\private\\Renamed\t\x02 document.doc"),
		text:     []rune("Field: \x13 FILENAME \\* MERGEFORMAT \x14Old name.doc\x15 / \x13 FILENAME \\p \x14C:\\Original folder\\Old name.doc\x15\r"),
	}
	blocks, err := d.paragraphs(t.Context(), 0, len(d.text), true, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Field: Renamed document.doc / C:\\Original folder\\Old name.doc"; len(blocks) != 1 || blocks[0].Text != want {
		t.Fatalf("field text = %+v, want %q", blocks, want)
	}
	d.filename = ""
	blocks, err = d.paragraphs(t.Context(), 0, len(d.text), true, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Field: Old name.doc / C:\\Original folder\\Old name.doc"; len(blocks) != 1 || blocks[0].Text != want {
		t.Fatalf("unnamed field text = %+v, want %q", blocks, want)
	}
}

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
