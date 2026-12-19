package docconvert

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/image/font/gofont/goregular"
)

func TestWordGroupTextboxKeepsTextInPageUnits(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	box := &legacydoc.DrawingTextBox{
		Paragraphs: []legacydoc.Block{{Text: "First"}, {Text: "Second"}},
		Left:       6, Right: 6, Top: 3, Bottom: 3, Size: 10, FitToText: true,
	}
	group := legacydoc.FloatingPicture{
		Group: true, X: 30, Y: 55, Width: 140, Height: 80,
		HorizontalOrigin: legacydoc.FloatPage, VerticalOrigin: legacydoc.FloatPage,
		Members: []legacydoc.DrawingMember{
			{Kind: officeart.TextBox, Width: 64, Height: 15, Transform: slidegeom.Translate(0, 0), TextBox: box, Fill: true},
			{Kind: officeart.TextBox, Width: 32, Height: 5, Transform: slidegeom.Matrix{A: 2, D: 3, X: 80}, TextBox: box, Fill: true},
		},
	}
	sections := []legacydoc.Section{{
		Width: 220, Height: 220, Left: 20, Top: 20, Right: 20, Bottom: 20,
		Blocks: []legacydoc.Block{{Floating: []legacydoc.FloatingPicture{group}}},
	}}
	if err := l.fitWordTextBoxes(sections); err != nil {
		t.Fatal(err)
	}
	if group.Members[0].Height != 30 || group.Members[1].Height != 10 {
		t.Fatalf("fitted heights are %g and %g, want equal 30-point frames", group.Members[0].Height, 3*group.Members[1].Height)
	}
	fitted := sections[0].Blocks[0].Floating[0]
	bounds, _ := (wordFloatingImage{picture: fitted, x: fitted.X, y: fitted.Y}).wordWrapGeometry()
	if fitted.Width != 140 || bounds.X != 30 || bounds.W != 144 {
		t.Fatalf("fit moved the group frame or omitted its extended wrap bounds: frame %g, bounds %v", fitted.Width, bounds)
	}
	if err := l.renderLegacyWord(sections, 1); err != nil {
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
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var words []displaylist.Rect
	for _, item := range list.Items {
		if text, ok := item.(*displaylist.TextRun); ok {
			words = append(words, text.Bounds)
		}
	}
	if len(words) != 4 {
		t.Fatalf("got %d searchable text runs, want four", len(words))
	}
	for i, left := range words[:2] {
		right := words[i+2]
		if math.Abs(left.X0+80-right.X0) > .01 || math.Abs(left.X1+80-right.X1) > .01 ||
			math.Abs(left.Y0-right.Y0) > .01 || math.Abs(left.Y1-right.Y1) > .01 {
			t.Errorf("group scaling changed rendered font size or insets: %v versus %v", left, right)
		}
	}
}

func TestWordDrawingGroupPDFKeepsPaintOrderAndOriginalImage(t *testing.T) {
	var encoded bytes.Buffer
	bitmap := image.NewRGBA(image.Rect(0, 0, 4, 3))
	green := color.RGBA{G: 255, A: 255}
	for y := range 3 {
		for x := range 4 {
			bitmap.SetRGBA(x, y, green)
		}
	}
	if err := png.Encode(&encoded, bitmap); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections := []legacydoc.Section{{
		Width: 220, Height: 220, Left: 20, Right: 20, Top: 20, Bottom: 20,
		Blocks: []legacydoc.Block{{Text: "Searchable caption", Floating: []legacydoc.FloatingPicture{{
			X: 30, Y: 55, Width: 120, Height: 80, HorizontalOrigin: legacydoc.FloatPage, VerticalOrigin: legacydoc.FloatPage,
			Members: []legacydoc.DrawingMember{
				{Kind: officeart.Rectangle, Width: 80, Height: 70, Transform: slidegeom.Translate(0, 0), Fill: true, FillColor: 0xff},
				{Kind: officeart.Ellipse, Width: 60, Height: 60, Transform: slidegeom.Translate(35, 10), Fill: true, FillColor: 0xff0000},
				{Kind: officeart.PictureFrame, Width: 30, Height: 30, Transform: slidegeom.Translate(50, 20), Image: officeart.Picture{Raster: encoded.Bytes()}},
			},
		}}}},
	}}
	if err := l.renderLegacyWord(sections, 1); err != nil {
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
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	vectors, bitmaps := 0, 0
	for _, item := range list.Items {
		switch actual := item.(type) {
		case *displaylist.Path:
			if actual.Fill != nil {
				vectors++
			}
		case *displaylist.Image:
			bitmaps++
			if actual.Info.Width != 4 || actual.Info.Height != 3 {
				t.Errorf("picture resolution changed: %#v", actual.Info)
			}
		}
	}
	if vectors != 2 || bitmaps != 1 {
		t.Fatalf("painted paths = %d, bitmaps = %d, want two paths and one bitmap", vectors, bitmaps)
	}
	text, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(text.Lines) != 1 || text.Lines[0].Text != "Searchable caption" {
		t.Fatalf("unexpected searchable text: %#v", text.Lines)
	}
	var preview bytes.Buffer
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()), &preview, 1, 72); err != nil {
		t.Fatal(err)
	}
	raster, err := png.Decode(&preview)
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		x, y int
		want color.RGBA
	}{
		{45, 85, color.RGBA{R: 255, A: 255}},
		{75, 95, color.RGBA{B: 255, A: 255}},
		{90, 95, green},
	} {
		if got := color.RGBAModel.Convert(raster.At(sample.x, sample.y)); got != sample.want {
			t.Errorf("pixel at %d,%d = %v, want %v", sample.x, sample.y, got, sample.want)
		}
	}
}
