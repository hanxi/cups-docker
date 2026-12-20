package biff

import (
	"context"
	"encoding/binary"
	"math"
	"testing"
)

type oldTestSink struct {
	sheets  []string
	cells   []string
	formats []CellFormat
}

func (s *oldTestSink) Sheet(n string) error { s.sheets = append(s.sheets, n); return nil }
func (s *oldTestSink) Cell(r, c int, v string, format CellFormat) error {
	s.cells = append(s.cells, v)
	s.formats = append(s.formats, format)
	return nil
}

func TestReadOldPreservesOnlyCenterAcrossBlankCells(t *testing.T) {
	stream := oldRec(0x0409, []byte{0, 0, 0x10, 0})
	stream = append(stream, oldRec(0x0443, make([]byte, 12))...)
	xf := make([]byte, 12)
	xf[4], xf[5] = byte(AlignCenterAcross), 0x10
	stream = append(stream, oldRec(0x0443, xf)...)
	stream = append(stream, oldRec(0x0204, []byte{0, 0, 0, 0, 1, 0, 4, 0, 'H', 'e', 'a', 'd'})...)
	stream = append(stream, oldRec(0x0201, []byte{0, 0, 1, 0, 1, 0})...)
	stream = append(stream, oldRec(0x0201, []byte{0, 0, 2, 0, 0, 0})...)
	stream = append(stream, oldRec(0x000a, nil)...)
	sink := new(oldTestSink)
	if _, err := ReadOld(t.Context(), stream, sink); err != nil {
		t.Fatal(err)
	}
	if len(sink.cells) != 2 || sink.cells[0] != "Head" || sink.cells[1] != "" ||
		sink.formats[0].Horizontal != AlignCenterAcross || sink.formats[1].Horizontal != AlignCenterAcross {
		t.Fatalf("expected the heading and its formatted blank cell, got %q (%+v)", sink.cells, sink.formats)
	}
}

func oldRec(id uint16, data []byte) []byte {
	b := make([]byte, 4+len(data))
	binary.LittleEndian.PutUint16(b, id)
	binary.LittleEndian.PutUint16(b[2:], uint16(len(data)))
	copy(b[4:], data)
	return b
}
func TestReadOldBIFF2(t *testing.T) {
	stream := oldRec(0x0009, []byte{2, 0, 0, 0})
	stream = append(stream, oldRec(0x0002, []byte{0, 0, 0, 0, 0, 0, 0, 42, 0})...)
	stream = append(stream, oldRec(0x0004, []byte{0, 0, 1, 0, 0, 0, 0, 3, 'o', 'l', 'd'})...)
	stream = append(stream, oldRec(0x000a, nil)...)
	s := new(oldTestSink)
	matched, err := ReadOld(context.Background(), stream, s)
	if err != nil || !matched {
		t.Fatalf("ReadOld matched=%v err=%v", matched, err)
	}
	if len(s.sheets) != 1 || len(s.cells) != 2 || s.cells[0] != "42" || s.cells[1] != "old" {
		t.Fatalf("sheets=%v cells=%v", s.sheets, s.cells)
	}
}
func TestReadOldBIFF3FormulaString(t *testing.T) {
	stream := oldRec(0x0209, []byte{3, 0, 0, 0})
	formula := make([]byte, 14)
	formula[0] = 1
	formula[6] = 0
	formula[12] = 0xff
	formula[13] = 0xff
	stream = append(stream, oldRec(0x0206, formula)...)
	stream = append(stream, oldRec(0x0207, []byte{2, 0, 'o', 'k'})...)
	stream = append(stream, oldRec(0x000a, nil)...)
	s := new(oldTestSink)
	matched, err := ReadOld(context.Background(), stream, s)
	if err != nil || !matched || len(s.cells) != 1 || s.cells[0] != "ok" {
		t.Fatalf("matched=%v err=%v cells=%v", matched, err, s.cells)
	}
}
func TestReadOldDetectsOnlyOldBOF(t *testing.T) {
	for _, tc := range []struct {
		id   uint16
		want bool
	}{{0x0009, true}, {0x0209, true}, {0x0409, true}, {0x0809, false}} {
		b := oldRec(tc.id, []byte{1, 0, 0, 0})
		got, err := ReadOld(context.Background(), b, nil)
		if err != nil || got != tc.want {
			t.Fatalf("id=%#x got=%v err=%v", tc.id, got, err)
		}
	}
}

func TestReadOldFormulaSpecialValues(t *testing.T) {
	stream := oldRec(0x0409, []byte{0, 0, 0x10, 0})
	for i, entry := range []struct{ kind, value byte }{{1, 1}, {2, 7}, {3, 0}} {
		formula := make([]byte, 14)
		formula[2] = byte(i)
		copy(formula[6:], []byte{entry.kind, 0, entry.value, 0, 0, 0, 0xff, 0xff})
		stream = append(stream, oldRec(0x0406, formula)...)
	}
	stream = append(stream, oldRec(0x000a, nil)...)
	sink := new(oldTestSink)
	if matched, err := ReadOld(t.Context(), stream, sink); err != nil || !matched {
		t.Fatalf("matched=%v err=%v", matched, err)
	}
	if len(sink.cells) != 3 || sink.cells[0] != "TRUE" || sink.cells[1] != "#DIV/0!" || sink.cells[2] != "" {
		t.Fatalf("unexpected cached values: %q", sink.cells)
	}
}

func TestReadOldNumberFormats(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		bof, format, xf, cell uint16
		cellHeader, style     []byte
		value                 float64
		date1904              bool
		want                  string
	}{
		{"BIFF2 cell attributes", 0x0009, 0x001e, 0, 0x0003, []byte{0, 0, 0, 0, 0, 1, 0}, nil, .25, false, "25.0%"},
		{"BIFF2 extended XF", 0x0009, 0x001e, 0x0043, 0x0003, []byte{0, 0, 0, 0, 63, 0, 0}, []byte{0, 0, 1, 0}, .25, false, "25.0%"},
		{"BIFF3 date", 0x0209, 0x001e, 0x0243, 0x0203, []byte{0, 0, 0, 0, 0, 0}, []byte{0, 1}, 1, true, "1904-01-02"},
		{"BIFF4 cached formula", 0x0409, 0x041e, 0x0443, 0x0406, []byte{0, 0, 0, 0, 0, 0}, []byte{0, 1}, .25, false, "25.0%"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stream := oldRec(tc.bof, []byte{0, 0, 0x10, 0})
			for _, code := range []string{"General", map[bool]string{true: "yyyy-mm-dd", false: "0.0%"}[tc.date1904]} {
				data := append([]byte{byte(len(code))}, code...)
				if tc.format == 0x041e {
					data = append([]byte{0xff, 0xff}, data...) // Reserved, not an ID.
				}
				stream = append(stream, oldRec(tc.format, data)...)
			}
			if tc.date1904 {
				stream = append(stream, oldRec(recDateMode, []byte{1, 0})...)
			}
			if tc.xf != 0 {
				style := make([]byte, 12)
				copy(style, tc.style)
				if tc.xf == 0x0043 {
					style = style[:4]
					stream = append(stream, oldRec(tc.xf, []byte{0, 0, 0, 0})...)
					stream = append(stream, oldRec(0x0044, []byte{1, 0})...)
				}
				stream = append(stream, oldRec(tc.xf, style)...)
			}
			cell := binary.LittleEndian.AppendUint64(tc.cellHeader, math.Float64bits(tc.value))
			stream = append(stream, oldRec(tc.cell, cell)...)
			stream = append(stream, oldRec(recEOF, nil)...)

			sink := new(oldTestSink)
			if matched, err := ReadOld(t.Context(), stream, sink); err != nil || !matched {
				t.Fatalf("matched=%v err=%v", matched, err)
			}
			if len(sink.cells) != 1 || sink.cells[0] != tc.want {
				t.Fatalf("cell values = %q; want %q", sink.cells, tc.want)
			}
		})
	}
}
