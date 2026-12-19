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

func TestConvertLegacyWordUsesDirectLineSpacing(t *testing.T) {
	ctx := t.Context()
	source := docWithWordLineSpacing()
	var out bytes.Buffer
	if _, err := NewOfficeConverter(goregular.TTF, "").Convert(ctx, bytes.NewReader(source), int64(len(source)), &out, "doc"); err != nil {
		t.Fatal(err)
	}
	doc, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	page, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	positions := make(map[string]float64)
	for _, item := range list.Items {
		if run, ok := item.(*displaylist.TextRun); ok {
			var line strings.Builder
			for _, glyph := range run.Glyphs {
				line.WriteString(glyph.Text)
			}
			positions[line.String()] = run.Bounds.Y0
		}
	}
	for _, test := range []struct {
		first, second string
		advance       float64
	}{
		{"Exact first", "Exact second", 20},
		{"Minimum first", "Minimum second", 19},
		{"Double first", "Double second", 22},
	} {
		first, firstOK := positions[test.first]
		second, secondOK := positions[test.second]
		if !firstOK || !secondOK || math.Abs(second-first-test.advance) > .01 {
			t.Errorf("%q to %q: advance %g, want %g; found %v", test.first, test.second, second-first, test.advance, positions)
		}
	}
}

func docWithWordLineSpacing() []byte {
	le := binary.LittleEndian
	word := make([]byte, 4096)
	le.PutUint16(word, 0xa5ec)
	le.PutUint16(word[2:], 0x0101)
	const exact = "Exact first\vExact second\r"
	const minimum = "Minimum first\vMinimum second\r"
	const double = "Double first\vDouble second\r"
	text := utf16.Encode([]rune(exact + minimum + double))
	le.PutUint32(word[0x4c:], uint32(len(text)))
	const fcText = 0x800
	for i, ch := range text {
		le.PutUint16(word[fcText+2*i:], ch)
	}

	clx := []byte{2, 16, 0, 0, 0}
	clx = append(clx, noteFixturePositions(0, len(text))...)
	clx = append(clx, 0, 0, 0, 8, 0, 0, 0, 0)
	le.PutUint32(word[0x1a6:], uint32(len(clx)))
	const fkpPage = 6
	papxTable := noteFixturePositions(fcText, fcText+2*len(text), fkpPage)
	le.PutUint32(word[0x102:], uint32(len(clx)))
	le.PutUint32(word[0x106:], uint32(len(papxTable)))
	fkp := word[fkpPage*512 : (fkpPage+1)*512]
	for i, cp := range []int{0, len(exact), len(exact + minimum), len(text)} {
		le.PutUint32(fkp[4*i:], uint32(fcText+2*cp))
	}
	fkp[511] = 3
	for i, setting := range []struct {
		amount   int16
		multiple uint16
	}{{-400, 0}, {380, 0}, {480, 1}} {
		offset := 400 + 20*i
		fkp[16+13*i] = byte(offset / 2)
		fkp[offset+1] = 4 // Eight bytes with the style index and the six-byte SPRM record.
		le.PutUint16(fkp[offset+4:], 0x6412)
		le.PutUint16(fkp[offset+6:], uint16(setting.amount))
		le.PutUint16(fkp[offset+8:], setting.multiple)
	}
	return cfbtest.Build([]cfbtest.Entry{
		{Path: []string{"WORDDOCUMENT"}, Data: word},
		{Path: []string{"0table"}, Data: append(clx, papxTable...)},
	})
}
