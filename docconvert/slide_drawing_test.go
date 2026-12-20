package docconvert

import (
	"bytes"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacySlideTextShadowIsVectorAndDoesNotDuplicateSearchText(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	const title = "Answer 9"
	box := legacyppt.Element{
		Text: title, TextColor: 0x000099, Width: 300, Height: 80,
		Transform: slidegeom.Translate(36, 36),
		TextBox: &legacyppt.TextBox{Paragraphs: []legacyppt.TextParagraph{{
			Text: title, FontSize: 38,
			Runs: []legacyppt.TextRun{{End: len(title), Size: 38, Shadow: true}},
		}}},
	}
	if err := l.drawLegacySlideElement(box, nil); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := l.write(&output); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	pageText, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(strings.Fields(pageText.Text), " ") != title {
		t.Fatalf("expected one searchable title, got %q", pageText.Text)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var shadows int
	for _, item := range list.Items {
		if path, ok := item.(*displaylist.Path); ok && path.Fill != nil && len(path.Segments) > 3 {
			shadows++
		}
	}
	if shadows == 0 {
		t.Fatal("expected filled vector glyph outlines in the shadow")
	}
	if images, err := page.Images(ctx); err != nil || len(images) != 0 {
		t.Fatalf("expected vector-only shadow, got %d images and error %v", len(images), err)
	}
}

func TestLegacyDiamondGradientClipsToShape(t *testing.T) {
	ctx := t.Context()
	converter := NewOfficeConverter(goregular.TTF, "")
	l, err := converter.newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	box := legacyppt.Element{Kind: legacyppt.Diamond, Width: 100, Height: 100,
		Gradient: &legacyppt.LinearGradient{Stops: []legacyppt.GradientStop{
			{Color: 0xff}, {Position: 1, Color: 0xff0000},
		}},
	}
	if err := l.legacySlideArtwork(box, 50, 50, 1); err != nil {
		t.Fatal(err)
	}
	l.pdf.SetFillColor(0, 255, 0)
	l.pdf.RectFromUpperLeftWithStyle(155, 55, 20, 20, "F")
	var output, preview bytes.Buffer
	if err := l.write(&output); err != nil {
		t.Fatal(err)
	}
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), &preview, 1, 72); err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(&preview)
	if err != nil {
		t.Fatal(err)
	}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	pixel := func(x, y int) color.RGBA { return color.RGBAModel.Convert(image.At(x, y)).(color.RGBA) }
	top, bottom := pixel(100, 65), pixel(100, 135)
	if pixel(55, 55) != white || top == white || bottom == white || top == bottom ||
		pixel(165, 65) != (color.RGBA{G: 255, A: 255}) {
		t.Fatalf("unexpected clipped gradient pixels: corner %v, top %v, bottom %v, adjacent shape %v", pixel(55, 55), top, bottom, pixel(165, 65))
	}
}

func TestLegacyFreeformPathsAreVectorWithSearchableText(t *testing.T) {
	ctx := t.Context()
	converter := NewOfficeConverter(goregular.TTF, "")
	l, err := converter.newLayout(ctx, make(map[OfficeWarning]bool))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	s := func(kind slidegeom.PathOp, points ...slidegeom.Point) slidegeom.Segment {
		seg := slidegeom.Segment{Op: kind}
		copy(seg.Points[:], points)
		return seg
	}
	box := legacyppt.Element{
		Text: "Shape label", Width: 180, Height: 150,
		Style: legacyppt.ShapeStyle{Fill: 0x0000ff, Filled: true},
		Paths: []slidegeom.Path{{Segments: []slidegeom.Segment{
			s(slidegeom.MoveTo, slidegeom.Point{X: .1, Y: .1}),
			s(slidegeom.CubicTo, slidegeom.Point{X: .25, Y: 0}, slidegeom.Point{X: .75, Y: 0}, slidegeom.Point{X: .9, Y: .1}),
			s(slidegeom.LineTo, slidegeom.Point{X: .9, Y: .9}),
			s(slidegeom.LineTo, slidegeom.Point{X: .1, Y: .9}),
			s(slidegeom.ClosePath),
			s(slidegeom.MoveTo, slidegeom.Point{X: .4, Y: .4}),
			s(slidegeom.LineTo, slidegeom.Point{X: .6, Y: .4}),
			s(slidegeom.LineTo, slidegeom.Point{X: .6, Y: .6}),
			s(slidegeom.LineTo, slidegeom.Point{X: .4, Y: .6}),
			s(slidegeom.ClosePath),
		}}},
	}
	// Scale through a PDF form as a legacy group would.
	box.Transform = slidegeom.Around(150, 150, 180, 150, 1.2, 1, 0, false, false)
	if err := l.drawLegacySlideElement(box, nil); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := l.write(&output); err != nil {
		t.Fatal(err)
	}
	doc, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	page, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	extracted, err := page.Text(ctx)
	if err != nil || !strings.Contains(extracted.Text, "Shape label") {
		t.Fatalf("missing searchable label: %q, %v", extracted.Text, err)
	}
	imgs, err := page.Images(ctx)
	if err != nil || len(imgs) != 0 {
		t.Fatalf("expected vector paths, got %d images and error %v", len(imgs), err)
	}
	var preview bytes.Buffer
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), &preview, 1, 72); err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(&preview)
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		x, y     int
		expected color.RGBA
	}{
		{95, 145, color.RGBA{R: 255, A: 255}},
		{150, 150, color.RGBA{R: 255, G: 255, B: 255, A: 255}},
		{150, 82, color.RGBA{R: 255, A: 255}},
	} {
		if actual := color.RGBAModel.Convert(image.At(sample.x, sample.y)); actual != sample.expected {
			t.Errorf("pixel at %d,%d = %v, want %v", sample.x, sample.y, actual, sample.expected)
		}
	}
}

func TestSlidePictureCropKeepsVectorAndScopesClip(t *testing.T) {
	ctx := t.Context()
	c := NewOfficeConverter(goregular.TTF, "")
	l, err := c.newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	// Cropping the red half and extending past the bottom puts the original
	// blue half in the upper half of the destination frame.
	vector := officeart.VectorPage(100, 100, bytes.NewBufferString("1 0 0 rg 0 0 50 100 re f\n0 0 1 rg 50 0 50 100 re f\n"))
	if err := l.drawOfficePicture(localImage{vector: vector}, slidegeom.Crop{Left: .5, Bottom: -1}, 50, 50, 100, 100); err != nil {
		t.Fatal(err)
	}
	l.pdf.SetFillColor(0, 255, 0)
	l.pdf.RectFromUpperLeftWithStyle(155, 55, 20, 20, "F")
	var output bytes.Buffer
	if err := l.write(&output); err != nil {
		t.Fatal(err)
	}
	var preview bytes.Buffer
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), &preview, 1, 72); err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(&preview)
	if err != nil {
		t.Fatal(err)
	}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for _, sample := range []struct {
		x, y     int
		expected color.RGBA
	}{
		{75, 60, color.RGBA{B: 255, A: 255}},
		{75, 125, white},
		{30, 60, white},
		{165, 65, color.RGBA{G: 255, A: 255}},
	} {
		if actual := color.RGBAModel.Convert(image.At(sample.x, sample.y)); actual != sample.expected {
			t.Errorf("pixel at %d,%d = %v, want %v", sample.x, sample.y, actual, sample.expected)
		}
	}
}
