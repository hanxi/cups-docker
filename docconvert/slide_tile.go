package docconvert

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/signintech/gopdf"
)

func (l *layout) drawSlideTile(bg *legacyppt.Background) error {
	return l.drawOfficeTile(bg.Image, *bg.Tile, 0, 0, l.width, l.height, 1, legacyppt.ErrUnsupportedLayout)
}

func (l *layout) drawOfficeTile(picture officeart.Picture, tile officeart.TileFill, x, y, w, h, coordinateScale float64, unsupported error) error {
	if tile.Mask != nil {
		step := 6 / coordinateScale // Eight pixels at 96 DPI.
		page := officeMaskTilePage(*tile.Mask, tile, w, h, step, step)
		return l.drawImage(localImage{vector: page}, x, y, &gopdf.Rect{W: w, H: h})
	}
	if len(picture.Raster) == 0 {
		return fmt.Errorf("%w: Office tiles from vector images", unsupported)
	}
	img, err := decodeLocalImage(picture.Raster)
	if err != nil {
		return err
	}
	// Untagged bitmap dimensions use the standard screen density.
	pointPerPixel := (72.0 / 96) / coordinateScale
	tw, th := float64(img.Bounds().Dx())*pointPerPixel, float64(img.Bounds().Dy())*pointPerPixel
	switch tile.SizeMode {
	case 1:
		pointPerEMU := 1 / (emuPerPoint * coordinateScale)
		tw, th = tileDimension(tile.Width, pointPerEMU, tw), tileDimension(tile.Height, pointPerEMU, th)
	case 2:
		tw, th = tileDimension(tile.Width, pointPerPixel, tw), tileDimension(tile.Height, pointPerPixel, th)
	case 3:
		tw, th = tileDimension(tile.Width, w/65536, tw), tileDimension(tile.Height, h/65536, th)
	}
	if !(tw > 0 && th > 0 && max(tw, th) <= 12000) || math.Ceil(w/tw)*math.Ceil(h/th) > 100_000 {
		return fmt.Errorf("%w: Office background tile size", unsupported)
	}
	var page []byte
	mask, monochrome := monochromeTile(img.Image)
	if tile.Pattern && monochrome {
		page = officeMaskTilePage(mask, tile, w, h, tw, th)
	} else {
		page, err = officeart.ImageTilePage(w, h, tw, th, img.Image)
		if err != nil {
			return err
		}
	}
	return l.drawImage(localImage{vector: page}, x, y, &gopdf.Rect{W: w, H: h})
}

func officeMaskTilePage(mask [8]byte, tile officeart.TileFill, w, h, tw, th float64) []byte {
	var cell bytes.Buffer
	writeTileColor(&cell, tile.Back)
	fmt.Fprintf(&cell, "0 0 %.8f %.8f re f\n", tw, th)
	writeTileColor(&cell, tile.Foreground)
	for y, row := range mask {
		for x := range 8 {
			if row&(1<<x) != 0 {
				fmt.Fprintf(&cell, "%.8f %.8f %.8f %.8f re\n", float64(x)*tw/8, float64(7-y)*th/8, tw/8, th/8)
			}
		}
	}
	cell.WriteString("f\n")
	return officeart.VectorTilePage(w, h, tw, th, &cell)
}

func tileDimension(value int32, unit, fallback float64) float64 {
	if value == 0 {
		return fallback
	}
	return float64(value) * unit
}

// Office two-color masks use black for the background and white for the
// foreground. Full-color image tiles retain their source colors.
func monochromeTile(img image.Image) ([8]byte, bool) {
	var mask [8]byte
	b := img.Bounds()
	if b.Dx() != 8 || b.Dy() != 8 {
		return mask, false
	}
	for y := range 8 {
		for x := range 8 {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			switch c {
			case (color.NRGBA{A: 255}):
			case (color.NRGBA{R: 255, G: 255, B: 255, A: 255}):
				mask[y] |= 1 << x
			default:
				return mask, false
			}
		}
	}
	return mask, true
}

func writeTileColor(out *bytes.Buffer, c uint32) {
	fmt.Fprintf(out, "%.8f %.8f %.8f rg\n", float64(uint8(c))/255, float64(uint8(c>>8))/255, float64(uint8(c>>16))/255)
}
