package docconvert

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"
	"unicode/utf16"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyWordHeaderWatermarkRemainsSearchable(t *testing.T) {
	input := wordWithHeaderWatermark()
	var out bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.Convert(t.Context(), bytes.NewReader(input), int64(len(input)), &out, "doc"); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(t.Context(), bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if document.NumPages() != 2 {
		t.Fatalf("expected two pages, got %d", document.NumPages())
	}
	for i, body := range []string{"First page", "Second page"} {
		page, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		content, err := page.DisplayList(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		runs := make(map[string]*displaylist.TextRun)
		for _, item := range content.Items {
			switch item := item.(type) {
			case *displaylist.Image:
				t.Fatal("watermark should be vector text")
			case *displaylist.TextRun:
				var text strings.Builder
				for _, glyph := range item.Glyphs {
					if !glyph.UnicodeOK {
						t.Fatalf("page %d: text lacks a Unicode mapping", i+1)
					}
					text.WriteString(glyph.Text)
				}
				runs[text.String()] = item
			}
		}
		mark, text := runs["DRAFT"], runs[body]
		if mark == nil || text == nil {
			t.Fatalf("page %d: missing watermarked or body text: %v", i+1, runs)
		}
		if mark.Z >= text.Z || math.Abs(mark.Alpha-.5) > .01 || text.Alpha != 1 {
			t.Fatalf("page %d: expected translucent text behind opaque body text", i+1)
		}
		a, b := mark.Glyphs[0].Origin, mark.Glyphs[len(mark.Glyphs)-1].Origin
		if b.X-a.X < 20 || math.Abs(b.Y-a.Y) < 20 ||
			math.Abs(math.Abs(b.X-a.X)-math.Abs(b.Y-a.Y)) > .1 {
			t.Fatalf("page %d: watermark baseline is not rotated by 45 degrees: %+v, %+v", i+1, a, b)
		}
	}
}

func wordWithHeaderWatermark() []byte {
	le := binary.LittleEndian
	const body = "First page\r\fSecond page\r"
	const header = "\x08\r\r\r"
	const textOffset = 0x800
	encode := func(s string) []byte {
		var out []byte
		for _, unit := range utf16.Encode([]rune(s)) {
			out = le.AppendUint16(out, unit)
		}
		return out
	}
	word := make([]byte, 4096)
	le.PutUint16(word, 0xA5EC)
	le.PutUint16(word[2:], 0x0101)
	le.PutUint32(word[0x4C:], uint32(len(body)))
	le.PutUint32(word[0x54:], uint32(len(header)))
	copy(word[textOffset:], encode(body+header))
	var table []byte
	add := func(field int, data []byte) {
		le.PutUint32(word[field:], uint32(len(table)))
		le.PutUint32(word[field+4:], uint32(len(data)))
		table = append(table, data...)
	}
	clx := append([]byte{2, 16, 0, 0, 0}, noteFixturePositions(0, len(body+header))...)
	clx = append(clx, 0, 0, 0, 8, 0, 0, 0, 0)
	add(0x1A2, clx)
	add(0xF2, noteFixturePositions(0, 0, 0, 0, 0, 0, 0, 0, 3, 3, 3, 3, 3, 4))

	anchor := make([]byte, 34)
	le.PutUint32(anchor[4:], uint32(len(header)))
	le.PutUint32(anchor[8:], 1025)
	le.PutUint32(anchor[20:], 4800)
	le.PutUint32(anchor[24:], 4800)
	le.PutUint16(anchor[28:], 0x4074) // Paragraph origins, nonwrapping, behind body.
	add(0x1E2, anchor)

	record := func(kind, flags uint16, data []byte) []byte {
		b := le.AppendUint16(nil, flags)
		b = le.AppendUint16(b, kind)
		b = le.AppendUint32(b, uint32(len(data)))
		return append(b, data...)
	}
	mark, name := encode("DRAFT\x00"), encode("PowerPlusWaterMarkObject1\x00")
	var properties []byte
	set := func(id uint16, value uint32) {
		properties = le.AppendUint32(le.AppendUint16(properties, id), value)
	}
	set(0x0004, 315*65536)
	set(0xc0c0, uint32(len(mark)))
	set(0x00ff, 0xffff4500)
	set(0x0147, 10800)
	set(0x0181, 0)
	set(0x0182, 32768)
	set(0x01ff, 1<<19)
	set(0xc380, uint32(len(name)))
	set(0x038f, 2)
	set(0x0390, 0)
	set(0x0391, 2)
	set(0x0392, 0)
	foptFlags := uint16(len(properties)/6)<<4 | 3
	properties = append(properties, mark...)
	properties = append(properties, name...)
	fsp := record(0xf00a, 136<<4|2, le.AppendUint32(le.AppendUint32(nil, 1025), 0x0a00))
	shape := record(0xf004, 15, append(fsp, record(0xf00b, foptFlags, properties)...))
	story := record(0xf002, 15, record(0xf003, 15, shape))
	drawing := append(record(0xf000, 15, nil), 1)
	add(0x22A, append(drawing, story...))
	return cfbtest.Build([]cfbtest.Entry{{Path: []string{"WordDocument"}, Data: word}, {Path: []string{"0Table"}, Data: table}})
}
