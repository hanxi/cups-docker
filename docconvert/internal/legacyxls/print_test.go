package legacyxls

import (
	"errors"
	"slices"
	"testing"
)

func TestEarlyPrintNamesKeepLocalPrintAreaAndTitles(t *testing.T) {
	record := func(name string, flags uint16, formula []byte) []byte {
		data := le.AppendUint16(nil, flags)
		data = append(data, 0, byte(len(name)))
		data = le.AppendUint16(data, uint16(len(formula)))
		data = append(data, name...)
		data = append(data, formula...)
		out := le.AppendUint16(nil, 0x0218)
		out = le.AppendUint16(out, uint16(len(data)))
		return append(out, data...)
	}
	data := record("Print_Area_MI", 0, []byte{0x2d, 1, 0, 8, 0, 2, 4})
	data = append(data, record("\x07", 0x20, []byte{0x2d, 1, 0, 2, 0, 0, 255})...)
	data = append(data, 0x0a, 0, 0, 0)
	var sheet worksheet
	if err := readEarlyPrintNames(t.Context(), data, &sheet); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sheet.printAreas, []string{"$C$2:$E$9"}) || sheet.rowTitles != "$2:$3" {
		t.Fatalf("area = %v, row titles = %q", sheet.printAreas, sheet.rowTitles)
	}
}

func TestBIFF5PrintNamesKeepRangesAndTitlesOnTheirOwnSheet(t *testing.T) {
	sheets := []worksheet{{index: 0}, {index: 1}}
	names := [][]byte{
		biff5PrintName(6, 2, biff5PrintAreaToken(1, 3, 4, 2, 2), biff5PrintAreaToken(1, 6, 7, 1, 1)),
		biff5PrintName(7, 2, biff5PrintAreaToken(1, 0, 0, 0, 255), biff5PrintAreaToken(1, 0, 16383, 1, 1)),
		biff5PrintName(6, 1, biff5PrintAreaToken(0, 1, 2, 0, 1)),
	}
	if err := applyPrintNames(sheets, names, printReferences{}); err != nil {
		t.Fatal(err)
	}
	if got := sheets[0].printAreas; !slices.Equal(got, []string{"$A$2:$B$3"}) {
		t.Errorf("first sheet areas = %v", got)
	}
	second := sheets[1]
	if !slices.Equal(second.printAreas, []string{"$C$4:$C$5", "$B$7:$B$8"}) || second.rowTitles != "$1:$1" || second.colTitles != "$B:$B" {
		t.Errorf("second sheet areas %v, row titles %q, column titles %q", second.printAreas, second.rowTitles, second.colTitles)
	}
}

func TestBIFF5PrintNamesRejectReferencesWithoutAnAbsoluteLocalArea(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(token []byte)
	}{
		{"external", func(token []byte) { le.PutUint16(token[1:], 1) }},
		{"multiple sheets", func(token []byte) { le.PutUint16(token[13:], 1) }},
		{"relative", func(token []byte) { token[16] |= 0x80 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			token := biff5PrintAreaToken(0, 1, 2, 0, 1)
			test.change(token)
			name := biff5PrintName(6, 1, token)
			if err := applyPrintNames([]worksheet{{index: 0}}, [][]byte{name}, printReferences{}); !errors.Is(err, ErrUnsupportedLayout) {
				t.Errorf("expected unsupported layout, got %v", err)
			}
		})
	}
}

func biff5PrintAreaToken(sheet, rowFrom, rowTo uint16, colFrom, colTo byte) []byte {
	area := make([]byte, 21)
	area[0] = 0x3b
	le.PutUint16(area[1:], 0xffff)
	le.PutUint16(area[11:], sheet)
	le.PutUint16(area[13:], sheet)
	le.PutUint16(area[15:], rowFrom)
	le.PutUint16(area[17:], rowTo)
	area[19], area[20] = colFrom, colTo
	return area
}

func biff5PrintName(kind byte, scope uint16, ranges ...[]byte) []byte {
	var formula []byte
	for i, area := range ranges {
		formula = append(formula, area...)
		if i > 0 {
			formula = append(formula, 0x10)
		}
	}
	if len(ranges) > 1 {
		prefix := le.AppendUint16([]byte{0x29}, uint16(len(formula)))
		formula = append(prefix, formula...)
	}
	name := make([]byte, 15)
	name[0], name[3], name[14] = 0x20, 1, kind
	le.PutUint16(name[4:], uint16(len(formula)))
	le.PutUint16(name[8:], scope)
	return append(name, formula...)
}
