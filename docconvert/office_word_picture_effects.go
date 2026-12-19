package docconvert

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
)

func (l *layout) applyWordPictureEffects(img localImage, effects legacydoc.PictureEffects) (localImage, error) {
	if effects == (legacydoc.PictureEffects{}) {
		return img, nil
	}
	if img.Image == nil {
		return localImage{}, fmt.Errorf("%w: Word picture effects on vector artwork", legacydoc.ErrUnsupportedLayout)
	}
	brightness := 255 * float64(effects.Brightness) / 32768
	contrast := 1 + float64(effects.Contrast)/65536
	gamma := 1 + float64(effects.Gamma)/65536
	// The washed-out picture preset is stored as brightness +70% and
	// contrast -70%. Its brightness is applied after contrast at 50%.
	washout := !effects.Grayscale && !effects.Monochrome &&
		math.Round(100*brightness/255) == 70 && math.Round(100*contrast) == 30
	var palette [256]uint8
	for i := range palette {
		// Word applies half of the brightness correction on either side
		// of the contrast adjustment when both are present.
		v := (float64(i)+brightness/2-128)*contrast + 128 + brightness/2
		if washout {
			v = (float64(i)-128)*contrast + 128 + 127.5
		}
		v = max(0, min(255, v))
		if gamma != 1 {
			v = 255 * math.Pow(v/255, 1/gamma)
		}
		palette[i] = uint8(math.Round(v))
	}
	bounds := img.Bounds()
	result := image.NewNRGBA(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		if (y-bounds.Min.Y)%64 == 0 {
			if err := l.ctx.Err(); err != nil {
				return localImage{}, err
			}
		}
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			p := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if effects.Grayscale || effects.Monochrome {
				gray := (77*int(p.R) + 150*int(p.G) + 29*int(p.B)) >> 8
				if effects.Monochrome {
					if gray >= 128 {
						gray = 255
					} else {
						gray = 0
					}
				}
				p.R, p.G, p.B = uint8(gray), uint8(gray), uint8(gray)
			}
			p.R, p.G, p.B = palette[p.R], palette[p.G], palette[p.B]
			result.SetNRGBA(x, y, p)
		}
	}
	return localImage{Image: result}, nil
}
