package docconvert

import (
	"bytes"
	"image/png"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyStrokeDecorationsStayVector(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	draw := func(x, y, width float64, flip bool, line legacyppt.LineStyle) {
		t.Helper()
		line.Horizontal = true
		box := legacyppt.Element{
			Width: 120, Height: .05, Kind: legacyppt.Line,
			Style: legacyppt.ShapeStyle{StrokeWidth: width, Stroked: true},
			Line:  &line,
		}
		m := slidegeom.Shape(slidegeom.Rect{X: x, Y: y, W: box.Width, H: box.Height}, 0, flip, false)
		if err := l.drawSlideShape(m, box.Width, box.Height, decoratedLineExtent(&line, width), func(dst *layout, x, y float64) error {
			return dst.legacySlideArtwork(box, x, y, 1)
		}); err != nil {
			t.Fatal(err)
		}
	}
	draw(80, 40, 4, false, legacyppt.LineStyle{
		Dashes: []float64{4, 3}, Bands: []legacyppt.StrokeBand{{Offset: 0, Width: 1}},
	})
	draw(80, 100, 14, false, legacyppt.LineStyle{
		Bands: []legacyppt.StrokeBand{{Offset: -3.0 / 7, Width: 1.0 / 7}, {Offset: 0, Width: 3.0 / 7}, {Offset: 3.0 / 7, Width: 1.0 / 7}},
	})
	draw(100, 150, 4, true, legacyppt.LineStyle{
		Bands: []legacyppt.StrokeBand{{Offset: 0, Width: 1}},
		End:   legacyppt.Arrowhead{Kind: legacyppt.TriangleArrowhead, Width: 3, Length: 3},
	})
	curve := legacyppt.Element{
		Width: 100, Height: 60, Transform: slidegeom.Translate(100, 200),
		Style: legacyppt.ShapeStyle{StrokeWidth: 4, Stroked: true},
		Line:  &legacyppt.LineStyle{End: legacyppt.Arrowhead{Kind: legacyppt.TriangleArrowhead, Width: 3, Length: 3}},
		Paths: []slidegeom.Path{{Segments: []slidegeom.Segment{
			{Op: slidegeom.MoveTo},
			{Op: slidegeom.CubicTo, Points: [3]slidegeom.Point{{X: .7}, {X: 1, Y: .4}, {X: 1, Y: 1}}},
		}}},
	}
	if err := l.drawLegacySlideElement(curve, nil); err != nil {
		t.Fatal(err)
	}
	var output, preview bytes.Buffer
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
	images, err := page.Images(ctx)
	if err != nil || len(images) != 0 {
		t.Fatalf("decorations should be vector strokes, found %d images, error %v", len(images), err)
	}
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), &preview, 1, 72); err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(&preview)
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		x, y int
		ink  bool
	}{
		{88, 40, true}, {102, 40, false}, {112, 40, true},
		{100, 94, true}, {100, 96, false}, {100, 100, true}, {100, 104, false}, {100, 106, true},
		{109, 154, true}, {210, 154, false}, {180, 150, true},
		{204, 249, true}, {193, 249, false},
	} {
		r, _, _, _ := image.At(sample.x, sample.y).RGBA()
		if ink := r < 0x8000; ink != sample.ink {
			t.Errorf("pixel at %d,%d ink=%v, want %v", sample.x, sample.y, ink, sample.ink)
		}
	}
}

func TestLegacyDashedShapeOutline(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	box := legacyppt.Element{
		Width: 120, Height: 48, Kind: legacyppt.Rectangle,
		Transform: slidegeom.Translate(80, 40),
		Style: legacyppt.ShapeStyle{
			Filled: true, Fill: 0x0000ff, Stroked: true, StrokeWidth: 4, StrokeDashes: []float64{1, 1},
		},
	}
	if err := l.drawLegacySlideElement(box, nil); err != nil {
		t.Fatal(err)
	}
	box.Transform = slidegeom.Translate(80, 120)
	box.Style.StrokeDashes = nil
	if err := l.drawLegacySlideElement(box, nil); err != nil {
		t.Fatal(err)
	}
	var output, preview bytes.Buffer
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
	images, err := page.Images(ctx)
	if err != nil || len(images) != 0 {
		t.Fatalf("expected a vector outline, found %d images, error %v", len(images), err)
	}
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), &preview, 1, 72); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&preview)
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		x, y int
		rgb  [3]uint32
	}{
		{82, 39, [3]uint32{255, 255, 255}},
		{86, 39, [3]uint32{0, 0, 0}},
		{100, 60, [3]uint32{255, 0, 0}},
		{86, 119, [3]uint32{0, 0, 0}},
	} {
		r, g, b, _ := img.At(sample.x, sample.y).RGBA()
		if got := [3]uint32{r >> 8, g >> 8, b >> 8}; got != sample.rgb {
			t.Errorf("pixel at %d,%d = %v, want %v", sample.x, sample.y, got, sample.rgb)
		}
	}
}
