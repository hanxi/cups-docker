package docconvert

import (
	"bytes"
	"math"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/hanxi/cups-web/docconvert/internal/legacyxls"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyXLSRotatedShapeKeepsSearchableTextRuns(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, make(map[OfficeWarning]bool))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	shape := legacyxls.Shape{
		Kind: officeart.Rectangle, Rotation: 30, Filled: true, Fill: 0xffffff,
		Stroked: true, StrokeWidth: 2, Dashes: []float64{4, 3, 1, 3},
		Text: &legacyxls.ShapeText{
			Text: "First Second", Horizontal: 2, Vertical: 2,
			Runs: []legacyxls.ShapeTextRun{{End: 6, Size: 11, Color: 0x0000ff}, {End: 12, Size: 15, Color: 0xff0000}},
		},
	}
	if err := l.drawWorksheetShape(shape, chartRect{x: 100, y: 100, w: 170, h: 80}, 1); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := l.write(&out); err != nil {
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
	display, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	var reds, blues, tilted int
	for _, item := range display.Items {
		switch run := item.(type) {
		case *displaylist.Image:
			t.Fatal("shape became a raster image")
		case *displaylist.TextRun:
			for _, g := range run.Glyphs {
				if !g.UnicodeOK {
					t.Fatalf("glyph missing Unicode mapping: %+v", g)
				}
				text.WriteString(g.Text)
			}
			r, b := run.Fill.RGBA[0], run.Fill.RGBA[2]
			if r > .99 && b < .01 {
				reds++
			}
			if b > .99 && r < .01 {
				blues++
			}
			if len(run.Glyphs) > 1 {
				first, last := run.Glyphs[0].Origin, run.Glyphs[len(run.Glyphs)-1].Origin
				if math.Abs(last.Y-first.Y) > 1 {
					tilted++
				}
			}
		}
	}
	if text.String() != "First Second" || reds != 1 || blues != 1 || tilted != 2 {
		t.Fatalf("expected two rotated searchable runs with source colors, got %q, red=%d blue=%d tilted=%d", text.String(), reds, blues, tilted)
	}
}
