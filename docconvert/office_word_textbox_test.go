package docconvert

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyWordTextboxRendersSearchableTextInsideMargins(t *testing.T) {
	ctx := t.Context()
	source := docWithTextbox(0)
	var out bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.Convert(ctx, bytes.NewReader(source), int64(len(source)), &out, "doc"); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	fragments := map[string]displaylist.Rect{}
	paths := 0
	for _, item := range list.Items {
		switch item := item.(type) {
		case *displaylist.TextRun:
			var text strings.Builder
			for _, glyph := range item.Glyphs {
				text.WriteString(glyph.Text)
			}
			fragments[text.String()] = item.Bounds
		case *displaylist.Path:
			paths++
		}
	}
	title, first := fragments["Box title"]
	second, next := fragments["Second line"]
	_, body := fragments["Main text"]
	if !first || !next || !body || len(fragments) != 3 {
		t.Fatalf("expected body and both box paragraphs, got %v", fragments)
	}
	if math.Abs(title.X0-68) > .01 || title.Y0 < 135 || title.Y0 > 155 ||
		math.Abs(second.X0-title.X0) > .01 || math.Abs(second.Y0-title.Y0-12) > .01 {
		t.Errorf("unexpected placement inside box: %v, %v", title, second)
	}
	if paths != 0 {
		t.Fatalf("transparent text box painted %d paths", paths)
	}
	linked := docWithTextbox(1)
	if _, err := converter.Convert(ctx, bytes.NewReader(linked), int64(len(linked)), &bytes.Buffer{}, "doc"); !errors.Is(err, legacydoc.ErrUnsupportedLayout) {
		t.Fatalf("linked box must report unsupported layout, got %v", err)
	}
}

func TestLegacyWordTextboxFitsHeightToText(t *testing.T) {
	ctx := t.Context()
	converter := NewOfficeConverter(goregular.TTF, "")
	const fitFlag = 0x20002
	for _, savedHeight := range []int{34, 100} {
		source := docWithTextboxHeight(0, savedHeight,
			wordTextboxProperty{0x00bf, fitFlag}, wordTextboxProperty{0x01bf, 1<<20 | 1<<4})
		var out bytes.Buffer
		if _, err := converter.Convert(ctx, bytes.NewReader(source), int64(len(source)), &out, "doc"); err != nil {
			t.Fatalf("saved height %d: %v", savedHeight, err)
		}
		document, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
		if err != nil {
			t.Fatal(err)
		}
		page, err := document.Page(0)
		if err != nil {
			document.Close()
			t.Fatal(err)
		}
		list, err := page.DisplayList(ctx)
		document.Close()
		if err != nil {
			t.Fatal(err)
		}
		paths := 0
		for _, item := range list.Items {
			if path, ok := item.(*displaylist.Path); ok {
				paths++
				if h := path.Bounds.Y1 - path.Bounds.Y0; math.Abs(h-48) > .01 {
					t.Errorf("saved height %d: painted height %g, want 48 (two lines and insets)", savedHeight, h)
				}
			}
		}
		if paths != 1 {
			t.Errorf("saved height %d: found %d painted frames, want one", savedHeight, paths)
		}
	}
	// With the use bit clear, the same short frame must still reject overflow.
	fixed := docWithTextboxHeight(0, 34, wordTextboxProperty{0x00bf, 2})
	if _, err := converter.Convert(ctx, bytes.NewReader(fixed), int64(len(fixed)), &bytes.Buffer{}, "doc"); !errors.Is(err, legacydoc.ErrUnsupportedLayout) {
		t.Fatalf("fixed textbox should reject overflow, got %v", err)
	}
}

func TestFitWordTextboxPaginatesWithItsAnchor(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	box := &legacydoc.DrawingTextBox{
		Paragraphs: []legacydoc.Block{
			{Text: "One", AfterSpacing: 4, LineSpacing: legacydoc.LineSpacing{Amount: -300, Set: true}},
			{Text: "Two", LineSpacing: legacydoc.LineSpacing{Amount: 260, Set: true}},
			{Text: "Three"},
		},
		Top: 8, Bottom: 8, Left: 6, Right: 6, Size: 10, FitToText: true,
	}
	sections := []legacydoc.Section{{
		Width: 200, Height: 140, Top: 20, Bottom: 20, Left: 20, Right: 20,
		Blocks: []legacydoc.Block{
			{Text: "First\nSecond\nThird\nFourth\nFifth"},
			{Text: "Anchor", Floating: []legacydoc.FloatingPicture{{
				Width: 100, Height: 20, VerticalOrigin: legacydoc.FloatText, HorizontalOrigin: legacydoc.FloatMargin,
				Members: []legacydoc.DrawingMember{{
					Kind: officeart.TextBox, Width: 100, Height: 20, Transform: slidegeom.Translate(0, 0), TextBox: box, Fill: true,
				}},
			}}},
		},
	}}
	if err := l.fitWordTextBoxes(sections); err != nil {
		t.Fatal(err)
	}
	if height := sections[0].Blocks[1].Floating[0].Height; height != 60 {
		t.Fatalf("got textbox height %g, want 60 including exact and minimum line spacing, paragraph gap and insets", height)
	}
	if err := l.renderLegacyWord(sections, 2); err != nil {
		t.Fatal(err)
	}
	if pages := l.pdf.GetNumberOfPages(); pages != 2 {
		t.Fatalf("got %d pages, want the resized textbox and anchor on page two", pages)
	}
}

func TestLegacyWordTextboxDrawsGradientBeforeSearchableText(t *testing.T) {
	ctx := t.Context()
	source := docWithTextbox(0,
		wordTextboxProperty{0x0087, 6},
		wordTextboxProperty{0x01ce, 2}, wordTextboxProperty{0x01ff, 1<<19 | 1<<3},
		wordTextboxProperty{0x01bf, 1<<20 | 1<<4},
		wordTextboxProperty{0x0180, 7}, wordTextboxProperty{0x0181, 0x0000ff},
		wordTextboxProperty{0x0183, 0xff0000}, wordTextboxProperty{0x018c, 100},
		wordTextboxProperty{0x07c0, 400}, wordTextboxProperty{0x07c1, 200},
	)
	var out bytes.Buffer
	if _, err := NewOfficeConverter(goregular.TTF, "").Convert(ctx, bytes.NewReader(source), int64(len(source)), &out, "doc"); err != nil {
		t.Fatal(err)
	}
	pdfDoc, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer pdfDoc.Close()
	page, err := pdfDoc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	shaded, dashed, found := false, false, false
	for _, item := range list.Items {
		switch item := item.(type) {
		case *displaylist.Shading:
			shaded = true
		case *displaylist.Path:
			dashed = dashed || item.Stroke != nil && slices.Equal(item.Line.Dash, []float64{.75, .75})
		case *displaylist.Image:
			t.Fatal("the gradient must retain its vector shading")
		case *displaylist.TextRun:
			var contents strings.Builder
			for _, glyph := range item.Glyphs {
				contents.WriteString(glyph.Text)
			}
			if contents.String() == "Box title" {
				if !shaded {
					t.Fatal("the gradient must be painted before the text")
				}
				found = true
			}
		}
	}
	if !found {
		t.Fatal("the box title must remain searchable")
	}
	if !dashed {
		t.Fatal("expected a vector outline with the original preset dash")
	}
}

type wordTextboxProperty struct {
	id    uint16
	value uint32
}

func docWithTextbox(sequence uint16, extra ...wordTextboxProperty) []byte {
	return docWithTextboxHeight(sequence, 100, extra...)
}

func docWithTextboxHeight(sequence uint16, height int, extra ...wordTextboxProperty) []byte {
	le := binary.LittleEndian
	const body = "Main text\r\x08\r"
	const comment = "Comment\r"
	const box = "Box title\rSecond line\r\r"
	text := utf16.Encode([]rune(body + comment + box + "\r"))
	word := make([]byte, 4096)
	le.PutUint16(word, 0xa5ec)
	le.PutUint16(word[2:], 0x0101)
	le.PutUint32(word[0x4c:], uint32(len(body)))
	le.PutUint32(word[0x5c:], uint32(len(comment)))
	le.PutUint32(word[0x64:], uint32(len(box)+1))
	for i, ch := range text {
		le.PutUint16(word[0x800+2*i:], ch)
	}
	var table []byte
	add := func(field int, data []byte) {
		le.PutUint32(word[field:], uint32(len(table)))
		le.PutUint32(word[field+4:], uint32(len(data)))
		table = append(table, data...)
	}
	add(0x1a2, append([]byte{2, 16, 0, 0, 0}, append(noteFixturePositions(0, len(text)), 0, 0, 0, 8, 0, 0, 0, 0)...))
	anchors := noteFixturePositions(len(body)-2, len(body))
	anchors = append(anchors, noteFixturePositions(1025, 1200, 2000, 5200, 2000+20*height)...)
	anchors = le.AppendUint16(anchors, 3<<5|1<<1|1<<3) // Page-relative, in front of body text.
	add(0x1da, le.AppendUint32(anchors, 0))

	record := func(typ, header uint16, payload []byte) []byte {
		data := le.AppendUint16(nil, header)
		data = le.AppendUint16(data, typ)
		data = le.AppendUint32(data, uint32(len(payload)))
		return append(data, payload...)
	}
	root := record(0xf004, 0x000f, record(0xf00a, 2, noteFixturePositions(1024, 5)))
	member := record(0xf00a, 202<<4|2, noteFixturePositions(1025, 0x0a00))
	var props []byte
	properties := []wordTextboxProperty{
		{0x0081, 8 * 12700}, {0x0082, 10 * 12700}, {0x0083, 16 * 12700}, {0x0084, 14 * 12700},
		{0x0087, 1}, {0x01bf, 1 << 20}, {0x01ff, 1 << 19},
	}
	properties = append(properties, extra...)
	for _, prop := range properties {
		props = le.AppendUint16(props, prop.id)
		props = le.AppendUint32(props, prop.value)
	}
	member = append(member, record(0xf00b, uint16(len(properties))<<4|3, props)...)
	member = append(member, record(0xf00d, 0, le.AppendUint32(nil, 1<<16|uint32(sequence)))...)
	root = append(root, record(0xf004, 0x000f, member)...)
	drawing := append(record(0xf000, 0x000f, nil), 0)
	drawing = append(drawing, record(0xf002, 0x000f, record(0xf003, 0x000f, root))...)
	add(0x22a, drawing)

	ranges := append(noteFixturePositions(0, len(box), len(box)+len(body)+len(comment)+1), make([]byte, 44)...)
	le.PutUint32(ranges[12:], 1)
	le.PutUint32(ranges[12+14:], 1025)
	le.PutUint16(ranges[12+22+8:], 1)
	add(0x25a, ranges)
	return cfbtest.Build([]cfbtest.Entry{{Path: []string{"WordDocument"}, Data: word}, {Path: []string{"0Table"}, Data: table}})
}
