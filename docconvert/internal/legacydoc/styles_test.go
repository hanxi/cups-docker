package legacydoc

import (
	"encoding/binary"
	"slices"
	"testing"
)

func TestWord6StyleReadsPaddedNamesAndInheritsPointSize(t *testing.T) {
	le := binary.LittleEndian
	table := []byte{4, 0, 2, 0, 8, 0}
	add := func(parent uint16, name string, para, chpx []byte) {
		entry := make([]byte, 8)
		le.PutUint16(entry[2:], parent<<4|wordParagraphStyle)
		entry[4] = 2
		entry = append(entry, byte(len(name)))
		entry = append(entry, name...)
		entry = append(entry, 0)
		if len(entry)%2 != 0 {
			entry = append(entry, 0)
		}
		entry = le.AppendUint16(entry, uint16(len(para)+2))
		entry = le.AppendUint16(entry, 0)
		entry = append(entry, para...)
		if len(entry)%2 != 0 {
			entry = append(entry, 0)
		}
		entry = le.AppendUint16(entry, uint16(len(chpx)))
		entry = append(entry, chpx...)
		table = le.AppendUint16(table, uint16(len(entry)))
		table = append(table, entry...)
	}
	add(0xfff, "Default", []byte{
		16, 0x68, 0x01, // right 360 twips
		17, 0xd0, 0x02, // left 720 twips
		19, 0x30, 0xfd, // first line -720 twips relative to left
		38, 0x09, 0x08, 40, 0x09, 0x08, 5, 1,
	}, []byte{93, 2, 0, 99, 24, 85, 1})
	add(0, "Body", []byte{16, 0, 0, 40, 0, 0}, []byte{85, 0x81})
	styles := readWordStyles(table, true)
	if len(styles) != 2 || styles[0].size != 24 || styles[0].emphasis != 1 ||
		styles[1].size != 24 || styles[1].font != 3 || styles[1].alignment != "center" || styles[1].emphasis != 0 {
		t.Fatalf("unexpected inherited Word 6 styles: %+v", styles)
	}
	rule := ParagraphRule{Width: .75, Gap: 1}
	if styles[0].topRule != rule || styles[0].bottomRule != rule ||
		styles[1].topRule != rule || styles[1].bottomRule != (ParagraphRule{}) || !styles[1].hasBottomRule {
		t.Fatalf("unexpected inherited and cleared rules: %+v, %+v", styles[0].paragraphRules, styles[1].paragraphRules)
	}
	if styles[0].rightIndent != 360 || styles[1].rightIndent != 0 || !styles[1].hasRightIndent ||
		styles[1].leftIndent != 720 || styles[1].firstLineIndent != -720 {
		t.Fatalf("unexpected inherited and cleared indents: %+v, %+v", styles[0].paragraphIndents, styles[1].paragraphIndents)
	}
}

func TestWordStyleTabsMergeWithParagraphOverrides(t *testing.T) {
	le := binary.LittleEndian
	table := []byte{4, 0, 2, 0, 10, 0}
	addStyle := func(parent uint16, sprms []byte) {
		body := make([]byte, 14)
		le.PutUint16(body[2:], parent<<4|1)
		body = le.AppendUint16(body, uint16(2+len(sprms)))
		body = le.AppendUint16(body, 0)
		body = append(body, sprms...)
		table = le.AppendUint16(table, uint16(len(body)))
		table = append(table, body...)
	}
	// Add center at 216 pt and right at 432 pt, then clear the center
	// stop and add a decimal stop at 160 pt in the derived style.
	addStyle(0xfff, []byte{0x0d, 0xc6, 8, 0, 2, 0xe0, 0x10, 0xc0, 0x21, 1, 2})
	addStyle(0, []byte{0x0d, 0xc6, 7, 1, 0xe0, 0x10, 1, 0x80, 0x0c, 3})
	styles := wordStyles(table)
	want := []TabStop{{3200, TabDecimal}, {8640, TabRight}}
	if len(styles) != 2 || !slices.Equal(styles[1].tabs, want) {
		t.Fatalf("derived style tab stops = %+v, want %+v", styles, want)
	}
	// A PChgTabs with extended sizing clears a range of positions and
	// is followed by a normal justification operand in the same PAPX.
	direct, err := scanParaSprms([]byte{0x15, 0xc6, 255, 1, 0x81, 0x0c, 2, 0, 1, 0xa0, 0x0f, 0, 0x03, 0x24, 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := applyTabChanges(styles[1].tabs, direct.tabChanges), []TabStop{{4000, TabLeft}, {8640, TabRight}}; !slices.Equal(got, want) || direct.alignment != "center" {
		t.Fatalf("direct tabs = %+v, want %+v, alignment %q", got, want, direct.alignment)
	}
	if !slices.Equal(styles[1].tabs, want) {
		t.Fatal("direct formatting changed the inherited style")
	}
}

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
	addStyle(0xfff, []byte{0x13, 0xa4, 240, 0, 0x14, 0xa4, 200, 0, 0x12, 0x64, 0x14, 1, 1, 0,
		0x05, 0x24, 1, 0x06, 0x24, 1, 0x07, 0x24, 1})
	addStyle(0, nil)
	addStyle(1, []byte{0x14, 0xa4, 0, 0, 0x05, 0x24, 0, 0x07, 0x24, 0})
	addStyle(2, []byte{0x13, 0xa4, 0, 0, 0x12, 0x64, 0x70, 0xfe, 0, 0}) // Exactly 20 pt.
	relative := LineSpacing{Amount: 276, Multiple: true, Set: true}
	exact := LineSpacing{Amount: -400, Set: true}
	want := []paragraphSpacing{
		{before: 240, after: 200, hasBefore: true, hasAfter: true, line: relative},
		{before: 240, after: 200, hasBefore: true, hasAfter: true, line: relative},
		{before: 240, hasBefore: true, hasAfter: true, line: relative},
		{hasBefore: true, hasAfter: true, line: exact},
	}
	var got []paragraphSpacing
	var pagination []uint8
	for _, style := range wordStyles(table) {
		got = append(got, style.spacing)
		pagination = append(pagination, style.pagination.value)
	}
	if !slices.Equal(got, want) {
		t.Errorf("style spacing = %v, want %v", got, want)
	}
	all := keepParagraphLines | keepWithFollowingParagraph | startParagraphOnNewPage
	if want := []uint8{all, all, keepWithFollowingParagraph, keepWithFollowingParagraph}; !slices.Equal(pagination, want) {
		t.Errorf("style pagination = %v, want %v", pagination, want)
	}
}

func TestWordStyleFontSizesAndDirectFormatting(t *testing.T) {
	le := binary.LittleEndian
	table := []byte{4, 0, 3, 0, 10, 0}
	add := func(parent, kind, size uint16) {
		body := make([]byte, 14)
		le.PutUint16(body[2:], parent<<4|kind)
		body[4] = 1
		if kind == wordParagraphStyle {
			body[4] = 2
			// Odd-sized paragraph UPX, with one byte of padding.
			body = append(body, 5, 0, 0, 0, 3, 0x24, 1, 0)
		}
		if size != 0 {
			body = append(body, 4, 0, 0x43, 0x4a)
			body = le.AppendUint16(body, size)
		} else {
			body = append(body, 0, 0)
		}
		table = le.AppendUint16(table, uint16(len(body)))
		table = append(table, body...)
	}
	add(0xfff, wordParagraphStyle, 28)
	add(0, wordParagraphStyle, 0)
	add(0xfff, wordCharacterStyle, 36)
	styles := wordStyles(table)
	if len(styles) != 3 || styles[0].size != 28 || styles[1].size != 28 || styles[2].size != 36 {
		t.Fatalf("unexpected inherited style sizes: %+v", styles)
	}
	characterStyle := []byte{0x30, 0x4a, 2, 0}
	for _, test := range []struct {
		suffix []byte
		want   uint16
	}{
		{nil, 36},
		{[]byte{0x43, 0x4a, 32, 0}, 32},
		{[]byte{0x33, 0x2a, 0}, 28},
		{[]byte{0x43, 0x4a, 1, 0}, 36},
	} {
		if got := scanWordFontSize(append(slices.Clone(characterStyle), test.suffix...), styles, styles[1].size); got != test.want {
			t.Errorf("font size after %x = %d, want %d", test.suffix, got, test.want)
		}
	}
}
