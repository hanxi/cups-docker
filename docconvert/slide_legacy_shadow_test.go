package docconvert

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacySlideShadowsKeepEmbossCenterTransparent(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	l.width, l.height = 150, 80
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	emboss := legacyppt.Element{
		Kind: legacyppt.Rectangle, Width: 40, Height: 30,
		Transform: slidegeom.Matrix{A: -1, D: 1, X: 60, Y: 20},
		Shadows: []legacyppt.ShapeShadow{
			{Offset: slidegeom.Point{X: -4, Y: -4}, Color: 0x111111, EdgesOnly: true},
			{Offset: slidegeom.Point{X: 4, Y: 4}, Color: 0x666666, EdgesOnly: true},
		},
	}
	rectangle := legacyppt.Element{
		Kind: legacyppt.Rectangle, Width: 40, Height: 30, Transform: slidegeom.Translate(92, 20),
		Style:   legacyppt.ShapeStyle{Filled: true, Fill: 0x0000ff},
		Shadows: []legacyppt.ShapeShadow{{Offset: slidegeom.Point{X: 6, Y: 6}, Color: 0xff0000}},
	}
	for _, element := range []legacyppt.Element{emboss, rectangle} {
		if err := l.drawLegacySlideElement(element, nil); err != nil {
			t.Fatal(err)
		}
	}
	var result, rendered bytes.Buffer
	if err := l.write(&result); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(result.Bytes(), []byte("/Subtype /Image")) {
		t.Fatal("shadows must remain vector")
	}
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(result.Bytes()), int64(result.Len()), &rendered, 1, 72); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&rendered)
	if err != nil {
		t.Fatal(err)
	}
	for _, pixel := range []struct {
		x, y int
		want color.NRGBA
	}{
		{18, 29, color.NRGBA{R: 17, G: 17, B: 17, A: 255}},
		{62, 29, color.NRGBA{R: 102, G: 102, B: 102, A: 255}},
		{44, 35, color.NRGBA{R: 255, G: 255, B: 255, A: 255}},
		{115, 35, color.NRGBA{R: 255, A: 255}},
		{135, 35, color.NRGBA{B: 255, A: 255}},
	} {
		if got := color.NRGBAModel.Convert(img.At(pixel.x, pixel.y)); got != pixel.want {
			t.Errorf("pixel (%d,%d) = %v, want %v", pixel.x, pixel.y, got, pixel.want)
		}
	}
}
