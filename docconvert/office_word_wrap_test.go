package docconvert

import (
	"bytes"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/image/font/gofont/goregular"
)

func TestWordFloatingAnchorUsesTextAreaBesideEarlierDrawing(t *testing.T) {
	l := layout{width: 300, height: 300, left: 20, right: 20, y: 50}
	l.wordPictureBands = []wordPictureBand{{left: 20, right: 150, top: 30, bottom: 85}}
	picture := legacydoc.FloatingPicture{X: 10, Y: 8, Width: 60, Height: 35, WrapAround: true,
		HorizontalOrigin: legacydoc.FloatText, VerticalOrigin: legacydoc.FloatText}
	position := l.positionWordFloatingPicture(legacydoc.Section{}, picture, wordBodyLineHeight)
	if position.x != 160 || position.y != 58 {
		t.Fatalf("got anchor at (%g, %g), want (160, 58)", position.x, position.y)
	}
	picture.HorizontalOrigin = legacydoc.FloatMargin
	if x := l.positionWordFloatingPicture(legacydoc.Section{}, picture, wordBodyLineHeight).x; x != 30 {
		t.Fatalf("margin-relative drawing moved to %g, want 30", x)
	}
}

func TestLegacyWordSquareWrapUsesBothSidesOfSameLine(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections := []legacydoc.Section{{
		Width: 260, Height: 230, Left: 20, Right: 20, Top: 20, Bottom: 20,
		Blocks: []legacydoc.Block{
			{Text: "Alpha beta gamma delta\nEpsilon eta theta iota", Floating: []legacydoc.FloatingPicture{{
				Image: officeart.Picture{Vector: officeart.VectorPage(50, 50, bytes.NewBufferString("0 0 1 rg 0 0 50 50 re f\n"))},
				Width: 50, Height: 60, BorderWidth: 2, BorderColor: 0x808080,
				HorizontalOrigin: legacydoc.FloatPage, HorizontalAlignment: 2, VerticalOrigin: legacydoc.FloatText,
				WrapAround: true, WrapDistances: legacydoc.WrapDistances{Left: 9, Right: 9, Bottom: 4},
			}}},
			{Text: "Page two starts at the full-width margin", PageBreakBefore: true},
		},
	}}
	if err := l.renderLegacyWord(sections, 2); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := l.write(&out); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if document.NumPages() != 2 {
		t.Fatalf("expected two pages, got %d", document.NumPages())
	}
	first, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := first.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var runs []displaylist.Rect
	var fragments []string
	stroked := false
	for _, item := range list.Items {
		switch item := item.(type) {
		case *displaylist.TextRun:
			runs = append(runs, item.Bounds)
			var fragment strings.Builder
			for _, glyph := range item.Glyphs {
				fragment.WriteString(glyph.Text)
			}
			fragments = append(fragments, fragment.String())
		case *displaylist.Path:
			stroked = stroked || item.Stroke != nil && math.Abs(item.Line.Width-2) < .01
		}
	}
	if len(runs) != 4 || !stroked {
		t.Fatalf("expected four text fragments and a vector picture border, got %v and border=%v", runs, stroked)
	}
	if want := []string{"Alpha beta", "gamma delta", "Epsilon eta", "theta iota"}; !slices.Equal(fragments, want) {
		t.Errorf("PDF content stream fragments = %v, want %v", fragments, want)
	}
	for i := 0; i < len(runs); i += 2 {
		left, right := runs[i], runs[i+1]
		if left.X1 > 95 || right.X0 < 165 || math.Abs(left.Y0-right.Y0) > .001 {
			t.Errorf("fragments cross the picture or occupy different lines: %v, %v", left, right)
		}
	}
	for i, expected := range []string{"Alpha beta gamma delta Epsilon eta theta iota", "Page two starts at the full-width margin"} {
		page, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		extracted, err := page.Text(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var text string
		for _, line := range extracted.Lines {
			if text != "" {
				text += " "
			}
			text += line.Text
		}
		gotWords, wantWords := strings.Fields(text), strings.Fields(expected)
		// A text extractor may group the split lines by column.
		if i == 0 {
			slices.Sort(gotWords)
			slices.Sort(wantWords)
		}
		if !slices.Equal(gotWords, wantWords) {
			t.Errorf("page %d searchable text = %q, want %q", i+1, text, expected)
		}
	}
}

func TestWordPictureWrapSideAndSpacing(t *testing.T) {
	for _, tc := range []struct {
		side uint8
		want []wordTextSpan
	}{
		{legacydoc.WrapBothSides, []wordTextSpan{{20, 71}, {131, 220}}},
		{legacydoc.WrapLeftSide, []wordTextSpan{{20, 71}}},
		{legacydoc.WrapRightSide, []wordTextSpan{{131, 220}}},
		{legacydoc.WrapLargestSide, []wordTextSpan{{131, 220}}},
	} {
		l := layout{width: 240, height: 240, left: 20, right: 20, top: 20, bottom: 20, y: 20}
		picture := legacydoc.FloatingPicture{Width: 40, Height: 50, BorderWidth: 2, WrapAround: true,
			WrapSide: tc.side, WrapDistances: legacydoc.WrapDistances{Left: 8, Right: 10, Top: 6, Bottom: 3}}
		if err := l.addWordPictureBand(wordFloatingImage{picture: picture, x: 80, y: 40}); err != nil {
			t.Fatal(err)
		}
		spans, next := l.wordTextSpans(12)
		if !reflect.DeepEqual(spans, []wordTextSpan{{20, 220}}) || !math.IsInf(next, 1) {
			t.Errorf("side %d before picture: %v, next %v", tc.side, spans, next)
		}
		l.y = 28
		spans, next = l.wordTextSpans(12)
		if !reflect.DeepEqual(spans, tc.want) || next != 94 {
			t.Errorf("side %d at picture: %v, next %v, want %v and 94", tc.side, spans, next, tc.want)
		}
	}
}

func TestWordContourWrapPreservesOpeningsOnlyInThroughMode(t *testing.T) {
	notched := []slidegeom.Point{
		{X: 0, Y: 0}, {X: .25, Y: 0}, {X: .25, Y: .7}, {X: .75, Y: .7},
		{X: .75, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
	}
	for _, tc := range []struct {
		name    string
		through bool
		want    []wordTextSpan
	}{
		{"tight", false, []wordTextSpan{{20, 68}, {192, 240}}},
		{"through", true, []wordTextSpan{{20, 68}, {102, 158}, {192, 240}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			l.width, l.height, l.left, l.right, l.top, l.bottom = 260, 240, 20, 20, 20, 20
			if err := l.page(); err != nil {
				t.Fatal(err)
			}
			picture := legacydoc.FloatingPicture{
				Width: 120, Height: 80, WrapAround: true, WrapThrough: tc.through,
				WrapPolygon: notched, WrapDistances: legacydoc.WrapDistances{Left: 2, Right: 2, Bottom: 1},
			}
			if err := l.addWordPictureBand(wordFloatingImage{picture: picture, x: 70, y: 30}); err != nil {
				t.Fatal(err)
			}
			l.y = 40
			spans, _ := l.wordTextSpans(wordBodyLineHeight)
			if !slices.Equal(spans, tc.want) {
				t.Fatalf("text spans = %v, want %v", spans, tc.want)
			}
			if err := l.wordBodyParagraph("Alpha Center Gamma", "", wordBodyFontSize, wordBodyLineHeight); err != nil {
				t.Fatal(err)
			}
			l.y = 75
			if spans, _ := l.wordTextSpans(wordBodyLineHeight); !slices.Equal(spans, []wordTextSpan{{20, 68}, {192, 240}}) {
				t.Fatalf("a line spanning the closed part of the notch has spans %v", spans)
			}
			var out bytes.Buffer
			if err := l.write(&out); err != nil {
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
			var found bool
			for _, item := range list.Items {
				if run, ok := item.(*displaylist.TextRun); ok {
					var text strings.Builder
					for _, glyph := range run.Glyphs {
						text.WriteString(glyph.Text)
					}
					if text.String() == "Center" {
						found = true
						inOpening := run.Bounds.X0 >= 102 && run.Bounds.X1 <= 158
						if inOpening != tc.through {
							t.Errorf("word location = %v, inOpening = %v", run.Bounds, inOpening)
						}
					}
				}
			}
			if !found {
				t.Error("Center was lost from the PDF text")
			}
		})
	}
}

func TestWordContourAndAnchorMoveTogetherAtPageBottom(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections := []legacydoc.Section{{
		Width: 260, Height: 240, Left: 20, Right: 20, Top: 20, Bottom: 20,
		Blocks: []legacydoc.Block{
			{Text: strings.Repeat("Previous paragraph\n", 9) + "Still on page one"},
			{Text: "Anchor paragraph", Floating: []legacydoc.FloatingPicture{{
				Image: officeart.Picture{Vector: officeart.VectorPage(60, 80, bytes.NewBufferString("0 0 1 rg 0 0 60 80 re f\n"))},
				Width: 60, Height: 80, HorizontalOrigin: legacydoc.FloatPage, HorizontalAlignment: 3,
				VerticalOrigin: legacydoc.FloatText, WrapAround: true,
				WrapPolygon: []slidegeom.Point{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: .75, Y: 1}, {X: 0, Y: 1}},
			}}},
		},
	}}
	if err := l.renderLegacyWord(sections, 2); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := l.write(&out); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if document.NumPages() != 2 {
		t.Fatalf("pages = %d, want 2", document.NumPages())
	}
	for i := range 2 {
		page, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		list, err := page.DisplayList(ctx)
		if err != nil {
			t.Fatal(err)
		}
		picture := false
		for _, item := range list.Items {
			if path, ok := item.(*displaylist.Path); ok && path.Fill != nil {
				picture = true
			}
		}
		text, err := page.Text(ctx)
		if err != nil {
			t.Fatal(err)
		}
		anchored := false
		for _, line := range text.Lines {
			anchored = anchored || line.Text == "Anchor paragraph"
		}
		if picture != (i == 1) || anchored != (i == 1) {
			t.Errorf("page %d: picture = %v, anchor = %v", i+1, picture, anchored)
		}
	}
}
