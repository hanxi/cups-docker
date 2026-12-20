package docconvert

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacySlideNativePatternClipsToPolygon(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	l.width, l.height = 96, 96
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	shape := legacyppt.Element{
		Width: 48, Height: 48, Transform: slidegeom.Translate(12, 12),
		Tile: &legacyppt.TileFill{Pattern: true, Mask: &[8]byte{255, 255, 255, 255}, Foreground: 0xff, Back: 0xff00},
		Paths: []slidegeom.Path{{Segments: []slidegeom.Segment{
			{Op: slidegeom.MoveTo},
			{Op: slidegeom.LineTo, Points: [3]slidegeom.Point{{X: 1}}},
			{Op: slidegeom.LineTo, Points: [3]slidegeom.Point{{Y: 1}}},
			{Op: slidegeom.ClosePath},
		}}},
	}
	if err := l.drawLegacySlideElement(shape, nil); err != nil {
		t.Fatal(err)
	}
	var result, rendered bytes.Buffer
	if err := l.write(&result); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(result.Bytes(), []byte("/Subtype /Image")) || !bytes.Contains(result.Bytes(), []byte("/PatternType 1")) {
		t.Fatal("expected a vector tiling pattern in the PDF")
	}
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(result.Bytes()), int64(result.Len()), &rendered, 1, 96); err != nil {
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
		{20, 17, color.NRGBA{R: 255, A: 255}},
		{20, 22, color.NRGBA{G: 255, A: 255}},
		{68, 68, color.NRGBA{R: 255, G: 255, B: 255, A: 255}},
	} {
		if got := color.NRGBAModel.Convert(img.At(pixel.x, pixel.y)); got != pixel.want {
			t.Errorf("pixel (%d, %d) = %v, want %v", pixel.x, pixel.y, got, pixel.want)
		}
	}
}

func TestLegacySlideClipsPatternAndGradientToCubicSector(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	l.width, l.height = 150, 96
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	shape := legacyppt.Element{
		Width: 48, Height: 48, Transform: slidegeom.Translate(12, 12),
		Tile: &legacyppt.TileFill{Pattern: true, Mask: &[8]byte{255, 255, 255, 255}, Foreground: 0xff, Back: 0xff00},
		Paths: []slidegeom.Path{{Segments: []slidegeom.Segment{
			{Op: slidegeom.MoveTo, Points: [3]slidegeom.Point{{X: .5, Y: .5}}},
			{Op: slidegeom.LineTo, Points: [3]slidegeom.Point{{X: 1, Y: .5}}},
			{Op: slidegeom.CubicTo, Points: [3]slidegeom.Point{{X: 1, Y: .224}, {X: .776}, {X: .5}}},
			{Op: slidegeom.ClosePath},
		}}},
	}
	if err := l.drawLegacySlideElement(shape, nil); err != nil {
		t.Fatal(err)
	}
	shape.Transform = slidegeom.Translate(78, 12)
	shape.Tile = nil
	shape.Gradient = &legacyppt.LinearGradient{Stops: []legacyppt.GradientStop{{Position: 0, Color: 0xff0000}, {Position: 1, Color: 0xff0000}}}
	if err := l.drawLegacySlideElement(shape, nil); err != nil {
		t.Fatal(err)
	}
	var result, rendered bytes.Buffer
	if err := l.write(&result); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(result.Bytes(), []byte("/Subtype /Image")) || !bytes.Contains(result.Bytes(), []byte("/PatternType 1")) ||
		!bytes.Contains(result.Bytes(), []byte("/ShadingType 2")) {
		t.Fatal("expected vector pattern and shading resources")
	}
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(result.Bytes()), int64(result.Len()), &rendered, 1, 96); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&rendered)
	if err != nil {
		t.Fatal(err)
	}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	for _, pixel := range []struct {
		x, y int
		want color.NRGBA
	}{
		{55, 38, color.NRGBA{G: 255, A: 255}},
		{77, 18, white},
		{143, 38, color.NRGBA{B: 255, A: 255}},
		{165, 18, white},
	} {
		if got := color.NRGBAModel.Convert(img.At(pixel.x, pixel.y)); got != pixel.want {
			t.Errorf("pixel (%d, %d) = %v, want %v", pixel.x, pixel.y, got, pixel.want)
		}
	}
}

func TestLegacySlideTilesAndSlideFill(t *testing.T) {
	red := color.NRGBA{R: 255, A: 255}
	green := color.NRGBA{G: 255, A: 255}
	blue := color.NRGBA{B: 255, A: 255}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	for _, tc := range []struct {
		name       string
		mask       bool
		kind       uint16
		top, lower color.NRGBA
		corner     color.NRGBA
	}{
		{"vector mask", true, legacyppt.Rectangle, red, green, red},
		{"bitmap texture", false, legacyppt.Rectangle, red, white, red},
		{"oval mask", true, legacyppt.Ellipse, red, green, blue},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tile := image.NewNRGBA(image.Rect(0, 0, 8, 8))
			for y := range 8 {
				for x := range 8 {
					p := red
					if tc.mask {
						p = white
					}
					if y >= 4 {
						p = color.NRGBA{A: 255}
						if !tc.mask {
							p.A = 0
						}
					}
					tile.SetNRGBA(x, y, p)
				}
			}
			bg := &legacyppt.Background{Tile: &legacyppt.TileFill{Pattern: tc.mask, Foreground: 0xff, Back: 0xff00}}
			if tc.mask {
				dib := make([]byte, 40+8+32)
				le := binary.LittleEndian
				le.PutUint32(dib, 40)
				le.PutUint32(dib[4:], 8)
				le.PutUint32(dib[8:], 8)
				le.PutUint16(dib[12:], 1)
				le.PutUint16(dib[14:], 1)
				copy(dib[44:], []byte{255, 255, 255})
				for y := 4; y < 8; y++ {
					dib[48+y*4] = 255 // Bottom-up source.
				}
				var err error
				bg.Image, err = officeart.DecodeBLIP(0xf01f, 0x7a8, append(make([]byte, 17), dib...))
				if err != nil {
					t.Fatal(err)
				}
			} else {
				var source bytes.Buffer
				if err := png.Encode(&source, tile); err != nil {
					t.Fatal(err)
				}
				bg.Image.Raster = source.Bytes()
			}
			converter := NewOfficeConverter(goregular.TTF, "")
			l, err := converter.newLayout(t.Context(), make(map[OfficeWarning]bool))
			if err != nil {
				t.Fatal(err)
			}
			l.width, l.height = 30, 26 // Top anchor matters when leftover rows remain.
			if err := l.page(); err != nil {
				t.Fatal(err)
			}
			if err := l.drawLegacySlideBackground(bg); err != nil {
				t.Fatal(err)
			}
			l.drawLegacySlideGeometry(legacyppt.Rectangle, legacyppt.ShapeStyle{Filled: true, Fill: 0xff0000}, 0, 0, 18, 18)
			box := legacyppt.Element{Kind: tc.kind, Width: 6, Height: 6, Transform: slidegeom.Translate(6, 6)}
			if err := l.drawShapeSlideFill(box, bg); err != nil {
				t.Fatal(err)
			}
			var result, rendered bytes.Buffer
			if err := l.write(&result); err != nil {
				t.Fatal(err)
			}
			if _, err := RenderPDFPagePNG(t.Context(), bytes.NewReader(result.Bytes()), int64(result.Len()), &rendered, 1, 96); err != nil {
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
				{33, 1, tc.top}, {33, 6, tc.lower}, {33, 9, tc.top},
				{4, 9, blue}, {8, 8, tc.corner}, {11, 9, tc.top}, {11, 13, tc.lower},
			} {
				if got := color.NRGBAModel.Convert(img.At(pixel.x, pixel.y)); got != pixel.want {
					t.Errorf("pixel (%d, %d) = %v, want %v", pixel.x, pixel.y, got, pixel.want)
				}
			}
			hasImage := bytes.Contains(result.Bytes(), []byte("/Subtype /Image"))
			if tc.mask && hasImage || !tc.mask && !hasImage {
				t.Fatalf("unexpected image resources for %s", tc.name)
			}
		})
	}
}
