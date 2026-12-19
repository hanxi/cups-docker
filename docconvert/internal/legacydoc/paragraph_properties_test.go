package legacydoc

import (
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"
)

func TestLinkedWordParagraphPropertiesKeepTableGeometry(t *testing.T) {
	le := binary.LittleEndian
	// The Data stream starts with the row definition and then a property
	// array with alignment followed by a link to the row definition.
	row := []byte{0x16, 0x24, 1, 0x17, 0x24, 1, 0x49, 0x66, 1, 0, 0, 0}
	row = le.AppendUint16(row, sprmTDefTable)
	row = append(row, 6, 0, 1, 0, 0, 0x80, 0x0c) // One cell with edges at 0 and 3200 twips.
	data := append(le.AppendUint16(nil, uint16(len(row))), row...)
	offset := uint32(len(data))
	continuation := []byte{0x61, 0x24, 2, 0x6b, 0x64, 0, 0, 0, 0, 0x61, 0x24, 1}
	data = append(le.AppendUint16(data, uint16(len(continuation))), continuation...)
	props, err := scanParaSprms(le.AppendUint32([]byte{0x46, 0x66}, offset), data)
	if err != nil {
		t.Fatal(err)
	}
	if !props.inTable || !props.rowEnd || props.tableDepth != 1 || props.alignment != "right" || !slices.Equal(props.cellEdges, []int{0, 3200}) {
		t.Fatalf("expected row geometry and preceding alignment, got %+v", props)
	}
}

func TestWord6ParagraphPropertiesKeepTableGeometryAfterFixedOperands(t *testing.T) {
	// Word 6 stores one-byte opcodes. Fixed-size table properties before
	// sprmTDefTable must not be mistaken for variable-length operands.
	grpprl := []byte{
		24, 1, // sprmPFInTable
		25, 1, // sprmPTtp
		182, 0, 0, // sprmTJc
		189, 30, 0, // sprmTDyaRowHeight
		190, 6, 0, 1, 0, 0, 0x80, 0x0c, // one cell, 0..3200 twips
	}
	props, err := scanWord6ParaSprms(grpprl)
	if err != nil {
		t.Fatal(err)
	}
	if !props.inTable || !props.rowEnd || !slices.Equal(props.cellEdges, []int{0, 3200}) {
		t.Fatalf("expected Word 6 table geometry, got %+v", props)
	}
}

func TestWordParagraphPropertiesReportInvalidLinks(t *testing.T) {
	link := []byte{0x46, 0x66, 0, 0, 0, 0}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"missing Data stream", nil},
		{"property array truncated", []byte{10, 0, 0}},
		{"nonterminating link", []byte{10, 0, 0x6b, 0x64, 0, 0, 0, 0, 0x61, 0x24, 1, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := scanParaSprms(link, tc.data); !errors.Is(err, extraction.ErrMalformedDocument) {
				t.Fatalf("expected a malformed document error, got %v", err)
			}
		})
	}
}

func TestWordTableCellOperationsKeepFollowingBoundaries(t *testing.T) {
	props, err := scanParaSprms([]byte{
		0x01, 0x96, 50, 0, // Horizontal origin before the half gap.
		0x21, 0x76, 0, 3, 100, 0, // Three 100-twip cells.
		0x21, 0x76, 1, 1, 80, 0, // Insert an 80-twip cell before the second cell.
		0x23, 0x76, 0, 2, 120, 0, // Reset the first two widths to 120 twips.
		0x22, 0x56, 2, 3, // Remove the third cell.
		0x02, 0x96, 10, 0, // Apply the half gap to the inserted cells' origin.
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(props.cellEdges, []int{40, 160, 280, 380}) {
		t.Fatalf("table cell boundaries = %v", props.cellEdges)
	}
}
