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

func TestLegacyWordColumns(t *testing.T) {
	equal := []byte{0x0b, 0x50, 1, 0, 0x0c, 0x90, 0xd0, 2}
	unequal := []byte{
		0x0b, 0x50, 1, 0, 0x05, 0x30, 0,
		0x03, 0xf2, 0, 0xb8, 0x0b, // 150 points in the first column.
		0x04, 0xf2, 0, 0xd0, 2, // 36-point gap.
		0x03, 0xf2, 1, 0xc0, 0x12, // 240 points in the second column.
	}
	for _, tc := range []struct {
		name, columnText, following string
		properties                  []byte
		right                       float64
		pages                       int
	}{
		{"manual break in unequal columns", "Left\x0eRight\r", "", unequal, 276, 1},
		{"automatic overflow", "Left\r" + strings.Repeat("Body\r", 39) + "Right\r", "", equal, 324, 1},
		{"balance before continuous section", "Left\rSecond\rRight\rFourth\f", "After\r", equal, 324, 1},
		{"balance final page", strings.Repeat("Body\r", 80) + "Left\rSecond\rRight\rFourth\f", "After\r", equal, 324, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			source := wordColumnFixture(tc.columnText, tc.following, tc.properties)
			var output bytes.Buffer
			if _, err := NewOfficeConverter(goregular.TTF, "").Convert(ctx, bytes.NewReader(source), int64(len(source)), &output, "doc"); err != nil {
				t.Fatal(err)
			}
			document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer document.Close()
			if document.NumPages() != tc.pages {
				t.Fatalf("expected %d pages, got %d", tc.pages, document.NumPages())
			}
			page, err := document.Page(tc.pages - 1)
			if err != nil {
				t.Fatal(err)
			}
			list, err := page.DisplayList(ctx)
			if err != nil {
				t.Fatal(err)
			}
			runs := make(map[string]*displaylist.TextRun)
			for _, item := range list.Items {
				if run, ok := item.(*displaylist.TextRun); ok {
					var text strings.Builder
					for _, glyph := range run.Glyphs {
						text.WriteString(glyph.Text)
					}
					runs[text.String()] = run
				}
			}
			left, right := runs["Left"], runs["Right"]
			if left == nil || right == nil ||
				math.Abs(right.Bounds.X0-tc.right) > 1 || math.Abs(left.Bounds.Y0-right.Bounds.Y0) > .01 {
				t.Fatalf("expected labels at the top of both columns, got left %+v and right %+v", left, right)
			}
			if tc.following != "" {
				after, fourth := runs["After"], runs["Fourth"]
				if after == nil || fourth == nil || after.Bounds.Y0 <= fourth.Bounds.Y0 ||
					math.Abs(after.Bounds.X0-left.Bounds.X0) > 1 {
					t.Fatalf("expected the next section below both columns, got %+v", after)
				}
			}
		})
	}
}

func wordColumnFixture(body, following string, properties []byte) []byte {
	le := binary.LittleEndian
	word := make([]byte, 4096)
	const fcText, fcColumns, fcContinuous = 0x800, 0xe00, 0xf00
	le.PutUint16(word, 0xa5ec)
	le.PutUint16(word[2:], 0x0101)
	text := utf16.Encode([]rune(body + following))
	le.PutUint32(word[0x4c:], uint32(len(text)))
	for i, ch := range text {
		le.PutUint16(word[fcText+2*i:], ch)
	}
	le.PutUint16(word[fcColumns:], uint16(len(properties)))
	copy(word[fcColumns+2:], properties)
	le.PutUint16(word[fcContinuous:], 3)
	copy(word[fcContinuous+2:], []byte{0x09, 0x30, 0})
	clx := append([]byte{2, 16, 0, 0, 0}, noteFixturePositions(0, len(text))...)
	clx = append(clx, 0, 0, 0, 8, 0, 0, 0, 0)
	sections := noteFixturePositions(0, len(body))
	if following != "" {
		sections = append(sections, noteFixturePositions(len(text))...)
	}
	addSection := func(offset uint32) {
		var record [12]byte
		le.PutUint32(record[2:], offset)
		sections = append(sections, record[:]...)
	}
	addSection(fcColumns)
	if following != "" {
		addSection(fcContinuous)
	}
	le.PutUint32(word[0x1a6:], uint32(len(clx)))
	le.PutUint32(word[0xca:], uint32(len(clx)))
	le.PutUint32(word[0xce:], uint32(len(sections)))
	return cfbtest.Build([]cfbtest.Entry{
		{Path: []string{"WordDocument"}, Data: word},
		{Path: []string{"0Table"}, Data: append(clx, sections...)},
	})
}
