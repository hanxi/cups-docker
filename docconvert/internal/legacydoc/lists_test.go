package legacydoc

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestWordListReferenceWithoutListTables(t *testing.T) {
	var doc document
	label, _, err := doc.listMarker(listProperties{index: 49})
	if label != "" || err != nil {
		t.Fatalf("expected unnumbered text from a stale list reference, got %q, %v", label, err)
	}
}

func TestWordListLevelsAndRestartOverride(t *testing.T) {
	le := binary.LittleEndian
	const listID = 81
	definitions := make([]byte, 30)
	le.PutUint16(definitions, 1)
	le.PutUint32(definitions[2:], listID)
	makeLevel := func(start uint32, format byte, offsets []byte, pattern ...uint16) []byte {
		level := make([]byte, 28)
		le.PutUint32(level, start)
		level[4] = format
		copy(level[6:15], offsets)
		level = le.AppendUint16(level, uint16(len(pattern)))
		for _, char := range pattern {
			level = le.AppendUint16(level, char)
		}
		return level
	}
	definitions = append(definitions, makeLevel(1, 0, []byte{1}, 0, '.')...)
	definitions = append(definitions, makeLevel(1, 4, []byte{1, 3}, 0, '.', 1, ')')...)
	for range wordListLevels - 2 {
		definitions = append(definitions, makeLevel(1, 0xff, nil)...)
	}
	overrides := make([]byte, 4+2*16+2*4+8)
	le.PutUint32(overrides, 2)
	le.PutUint32(overrides[4:], listID)
	le.PutUint32(overrides[20:], listID)
	overrides[32] = 1 // One LFOLVL for the second list override.
	le.PutUint32(overrides[44:], 5)
	overrides[48] = 0x10 // Restart level zero at five.
	lists, err := parseWordLists(definitions, overrides, 30)
	if err != nil {
		t.Fatal(err)
	}
	d := document{lists: lists}
	for _, tc := range []struct {
		index, level int
		want         string
	}{
		{1, 0, "1."},
		{1, 1, "1.a)"},
		{1, 1, "1.b)"},
		{1, 0, "2."},
		{1, 1, "2.a)"},
		{2, 0, "5."},
		{2, 1, "5.a)"},
		{2, 0, "6."},
	} {
		got, _, err := d.listMarker(listProperties{index: tc.index, level: tc.level})
		if err != nil || got != tc.want {
			t.Fatalf("list %d level %d = %q, %v; want %q", tc.index, tc.level, got, err, tc.want)
		}
	}
	if _, err := parseWordLists(definitions, overrides[:len(overrides)-1], 30); !errors.Is(err, ErrUnsupportedLayout) {
		t.Fatalf("expected truncated override to fail, got %v", err)
	}
}
