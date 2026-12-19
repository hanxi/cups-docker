package legacydoc

import (
	"encoding/binary"
	"slices"
	"testing"
)

func TestWordStyleSpacingInheritsSettingsIndependently(t *testing.T) {
	le := binary.LittleEndian
	table := []byte{4, 0, 4, 0, 10, 0}
	addStyle := func(parent uint16, sprms []byte) {
		body := make([]byte, 14) // StdfBase followed by an empty UTF-16 name.
		le.PutUint16(body[2:], parent<<4|1)
		body = le.AppendUint16(body, uint16(2+len(sprms)))
		body = le.AppendUint16(body, 0) // istd in the paragraph UPX
		body = append(body, sprms...)
		table = le.AppendUint16(table, uint16(len(body)))
		table = append(table, body...)
	}
	addStyle(0xfff, []byte{0x14, 0xa4, 200, 0, 0x12, 0x64, 0x14, 1, 1, 0})
	addStyle(0, nil)
	addStyle(1, []byte{0x14, 0xa4, 0, 0})
	addStyle(2, []byte{0x12, 0x64, 0x70, 0xfe, 0, 0}) // Exactly 20 pt.
	relative := LineSpacing{Amount: 276, Multiple: true, Set: true}
	exact := LineSpacing{Amount: -400, Set: true}
	want := []paragraphSpacing{
		{after: 200, hasAfter: true, line: relative}, {after: 200, hasAfter: true, line: relative},
		{hasAfter: true, line: relative}, {hasAfter: true, line: exact},
	}
	if got := wordStyleSpacing(table); !slices.Equal(got, want) {
		t.Errorf("style spacing = %v, want %v", got, want)
	}
}
