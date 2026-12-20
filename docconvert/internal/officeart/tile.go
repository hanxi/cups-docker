package officeart

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/color"
	"math"
)

// TileFill describes a repeating OfficeArt image or two-color mask.
type TileFill struct {
	Pattern          bool
	Mask             *[8]byte // Native two-color rows, with bit 0 at the left.
	Foreground, Back uint32
	Width, Height    int32
	SizeMode         uint32
}

// VectorTilePage repeats a vector tile across the page with a PDF tiling pattern.
func VectorTilePage(width, height, tileWidth, tileHeight float64, tile *bytes.Buffer) []byte {
	var page bytes.Buffer
	fmt.Fprintf(&page, "/Pattern cs /Tile scn 0 0 %.8f %.8f re f\n", width, height)
	// PDF's origin is at the bottom. Move the tiling grid so the first
	// complete tile starts at the top-left corner as in a slide.
	shift := math.Mod(height, tileHeight)
	pattern := fmt.Sprintf("<< /Type /Pattern /PatternType 1 /PaintType 1 /TilingType 1 /BBox [0 0 %.8f %.8f] /XStep %.8f /YStep %.8f /Matrix [1 0 0 1 0 %.8f] /Resources << >> /Length %d >>\nstream\n%sendstream",
		tileWidth, tileHeight, tileWidth, tileHeight, shift, tile.Len(), tile.Bytes())
	return drawingPage(width, height, &page, "/Pattern << /Tile 5 0 R >>", nil, pattern)
}

// ImageTilePage repeats one image resource. Source pixels and transparency
// remain in the tile and are independent of the output page resolution.
func ImageTilePage(width, height, tileWidth, tileHeight float64, img image.Image) ([]byte, error) {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	var pixels, alpha bytes.Buffer
	rgbEncoder, alphaEncoder := zlib.NewWriter(&pixels), zlib.NewWriter(&alpha)
	rgb, opacity := make([]byte, w*3), make([]byte, w)
	hasAlpha := false
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := range w {
			p := color.NRGBAModel.Convert(img.At(x+bounds.Min.X, y)).(color.NRGBA)
			copy(rgb[3*x:], []byte{p.R, p.G, p.B})
			opacity[x] = p.A
			hasAlpha = hasAlpha || p.A != 255
		}
		if _, err := rgbEncoder.Write(rgb); err != nil {
			return nil, err
		}
		if _, err := alphaEncoder.Write(opacity); err != nil {
			return nil, err
		}
	}
	if err := rgbEncoder.Close(); err != nil {
		return nil, err
	}
	if err := alphaEncoder.Close(); err != nil {
		return nil, err
	}
	var page bytes.Buffer
	fmt.Fprintf(&page, "q 0 0 %.8f %.8f re W n\n", width, height)
	for row := range int(math.Ceil(height / tileHeight)) {
		for col := range int(math.Ceil(width / tileWidth)) {
			fmt.Fprintf(&page, "q %.8f 0 0 %.8f %.8f %.8f cm /TileImage Do Q\n",
				tileWidth, tileHeight, float64(col)*tileWidth, height-float64(row+1)*tileHeight)
		}
	}
	page.WriteString("Q\n")
	const resources = "/XObject << /TileImage 5 0 R >>"
	stream := func(colorSpace, entries string, data *bytes.Buffer) string {
		return fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /BitsPerComponent 8 /ColorSpace /%s /Filter /FlateDecode %s /Length %d >>\nstream\n%s\nendstream",
			w, h, colorSpace, entries, data.Len(), data.Bytes())
	}
	if hasAlpha {
		return drawingPage(width, height, &page, resources, nil,
			stream("DeviceRGB", "/SMask 6 0 R", &pixels), stream("DeviceGray", "", &alpha)), nil
	}
	return drawingPage(width, height, &page, resources, nil, stream("DeviceRGB", "", &pixels)), nil
}
