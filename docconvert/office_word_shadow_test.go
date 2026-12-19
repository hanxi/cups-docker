package docconvert

import (
	"bytes"
	"image/png"
	"io"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/image/font/gofont/goregular"
)

func TestWordDrawingShadowPreservesOpacityAndPageAxes(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	l.width, l.height = 170, 150
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	member := legacydoc.DrawingMember{
		Kind: officeart.Rectangle, Width: 60, Height: 40,
		Transform: slidegeom.Shape(slidegeom.Rect{X: 30, Y: 35, W: 60, H: 40}, 90, true, false),
		Fill:      true, FillColor: 0xff0000, Stroke: true, StrokeColor: 0xff0000, StrokeWidth: 4,
		Shadows: []legacydoc.DrawingShadow{
			{Point: slidegeom.Point{X: -13, Y: -9}, Color: 0xff, Opacity: .25},
			{Point: slidegeom.Point{X: 15, Y: 8}, Color: 0, Opacity: .5},
		},
	}
	if err := l.drawWordDrawingMember(member); err != nil {
		t.Fatal(err)
	}
	var output, imposed bytes.Buffer
	if err := l.write(&output); err != nil {
		t.Fatal(err)
	}
	if err := ImposePDF(ctx, []io.ReadSeeker{bytes.NewReader(output.Bytes())}, []PDFSheet{{
		Width: 170, Height: 150, Pages: []PDFPlacement{{Page: 1, Width: 170, Height: 150}},
	}}, &imposed); err != nil {
		t.Fatal(err)
	}
	for _, candidate := range []struct {
		name string
		data []byte
	}{{"generated", output.Bytes()}, {"imposed", imposed.Bytes()}} {
		t.Run(candidate.name, func(t *testing.T) {
			document, err := pdf.Open(ctx, bytes.NewReader(candidate.data), int64(len(candidate.data)))
			if err != nil {
				t.Fatal(err)
			}
			defer document.Close()
			page, err := document.Page(0)
			if err != nil {
				t.Fatal(err)
			}
			if images, err := page.Images(ctx); err != nil || len(images) != 0 {
				t.Fatalf("expected vector shadows, got %d raster images, error %v", len(images), err)
			}
			var preview bytes.Buffer
			if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(candidate.data), int64(len(candidate.data)), &preview, 1, 72); err != nil {
				t.Fatal(err)
			}
			raster, err := png.Decode(&preview)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range []struct{ x, y, r, g, b int }{
				{60, 55, 0, 0, 255},      // Shape covers both shadows.
				{90, 55, 128, 128, 128},  // Shadow translates right, despite shape rotation.
				{94, 55, 128, 128, 128},  // Stroke and fill overlap with a single opacity.
				{25, 55, 255, 191, 191},  // The highlighted shadow is behind the main shadow.
				{108, 55, 255, 255, 255}, // Space past the offset silhouette.
			} {
				r, g, b, _ := raster.At(p.x, p.y).RGBA()
				if got := [3]int{int(r >> 8), int(g >> 8), int(b >> 8)}; absSample(got[0]-p.r) > 2 ||
					absSample(got[1]-p.g) > 2 || absSample(got[2]-p.b) > 2 {
					t.Errorf("pixel %d,%d = %v, want %d,%d,%d", p.x, p.y, got, p.r, p.g, p.b)
				}
			}
		})
	}
}

func absSample(v int) int { return max(v, -v) }
