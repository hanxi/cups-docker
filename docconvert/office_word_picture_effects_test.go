package docconvert

import (
	"image"
	"image/color"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
)

func TestWordRasterPictureEffectsPreserveAlphaAndOriginalImage(t *testing.T) {
	input := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	original := color.NRGBA{R: 64, G: 128, B: 192, A: 231}
	input.SetNRGBA(0, 0, original)
	l := &layout{ctx: t.Context()}
	for _, tc := range []struct {
		name   string
		effect legacydoc.PictureEffects
		want   color.NRGBA
	}{
		{"grayscale", legacydoc.PictureEffects{Grayscale: true}, color.NRGBA{116, 116, 116, 231}},
		{"monochrome", legacydoc.PictureEffects{Grayscale: true, Monochrome: true}, color.NRGBA{0, 0, 0, 231}},
		{"contrast", legacydoc.PictureEffects{Contrast: 65536}, color.NRGBA{0, 128, 255, 231}},
		{"brightness", legacydoc.PictureEffects{Brightness: 16384}, color.NRGBA{192, 255, 255, 231}},
		{"washout", legacydoc.PictureEffects{Contrast: -45875, Brightness: 22938}, color.NRGBA{236, 255, 255, 231}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adjusted, err := l.applyWordPictureEffects(localImage{Image: input}, tc.effect)
			if err != nil {
				t.Fatal(err)
			}
			if got := adjusted.At(0, 0); got != tc.want {
				t.Fatalf("adjusted pixel = %v, want %v", got, tc.want)
			}
			if input.NRGBAAt(0, 0) != original {
				t.Fatal("picture effects modified the source image")
			}
		})
	}
}
