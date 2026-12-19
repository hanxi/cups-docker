// SPDX-License-Identifier: MIT

package winmetafile

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image"
	"image/color"
	_ "image/jpeg" // a DIB may hold a JPEG or a PNG
	"image/png"
	"io"
	"math/bits"
)

// Device-independent bitmaps (DIBs), as WMF, EMF and SVM keep their
// pictures: a BITMAPCOREHEADER or BITMAPINFOHEADER (and its V4, V5
// growths), the colour table, the pixels, 1 to 32 bits a pixel, RLE4
// and RLE8 too, or a JPEG or PNG inside.

// maxDIBPixels caps a bitmap's pixels.
const maxDIBPixels = 1 << 26

// dibInfo is a DIB's header.
type dibInfo struct {
	w, h        int
	topDown     bool
	bpp         int
	compression uint32
	masks       [4]uint32 // red, green, blue, alpha (BI_BITFIELDS)
	palette     []color.RGBA
	headerLen   int // the header with its masks and colour table
	imageSize   int
	used        uint32 // the colours the table has (0: all)
	alpha       bool   // the alpha is meant, even if all 0
}

// readDIBInfo reads a DIB's header and colour table from b.
func readDIBInfo(b []byte) (*dibInfo, bool) {
	r := &reader{b: b}
	size := int(r.u32())
	d := &dibInfo{}
	palEntry := 4
	switch {
	case size == 12:
		d.w, d.h = int(r.u16()), int(r.u16())
		r.u16()
		d.bpp = int(r.u16())
		palEntry = 3
	case size >= 40:
		if !d.readInfoHeader(r, size) {
			return nil, false
		}
	default:
		return nil, false
	}
	n := 0
	if d.bpp <= 8 {
		n = 1 << max(d.bpp, 0)
	}
	if d.used > 0 && d.used <= 256 {
		n = int(d.used)
	}
	for range n {
		c := r.take(palEntry)
		if c == nil {
			break
		}
		d.palette = append(d.palette, rgb(c[2], c[1], c[0]))
	}
	d.headerLen = r.off
	return d, d.w > 0 && d.h > 0 && int64(d.w)*int64(d.h) <= maxDIBPixels
}

// readInfoHeader reads a BITMAPINFOHEADER (or a V4 or V5 one, size
// bytes) and the bit fields after it.
func (d *dibInfo) readInfoHeader(r *reader, size int) bool {
	w, h := r.i32(), r.i32()
	d.w, d.h = int(w), int(h)
	if h < 0 {
		d.h, d.topDown = -int(h), true
	}
	r.u16()
	d.bpp = int(r.u16())
	d.compression = r.u32()
	d.imageSize = int(r.u32())
	r.skip(8)
	d.used = r.u32()
	r.u32()
	bitfields := d.compression == 3 || d.compression == 6
	switch {
	case size > 40: // the masks are in the header
		d.masks[0], d.masks[1], d.masks[2], d.masks[3] = r.u32(), r.u32(), r.u32(), r.u32()
		r.off = size
	case bitfields:
		d.masks[0], d.masks[1], d.masks[2] = r.u32(), r.u32(), r.u32()
		if d.compression == 6 {
			d.masks[3] = r.u32()
		}
	}
	return !r.bad
}

// decodeDIB reads a DIB whose header (and colour table) is info and
// pixels px; nil if it cannot. alpha: a 32-bit DIB's fourth byte is its
// alpha (AlphaBlend's), bit fields or not.
func decodeDIB(info, px []byte, alpha bool) image.Image {
	d, ok := readDIBInfo(info)
	if !ok {
		return nil
	}
	if alpha && d.bpp == 32 {
		d.alpha = true
		if d.compression == 3 && d.masks[3] == 0 {
			d.masks[3] = 0xFF000000
		}
	}
	return d.decode(px)
}

// decodePackedDIB reads a DIB with its pixels after its colour table.
func decodePackedDIB(b []byte) image.Image {
	d, ok := readDIBInfo(b)
	if !ok || d.headerLen > len(b) {
		return nil
	}
	return d.decode(b[d.headerLen:])
}

// decodeBMP reads a BMP file (a DIB after a "BM" file header), or a PNG.
func decodeBMP(b []byte) image.Image {
	if bytes.HasPrefix(b, []byte("\x89PNG")) {
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			return nil
		}
		return img
	}
	if len(b) < 14 || b[0] != 'B' || b[1] != 'M' {
		return nil
	}
	off := int(binary.LittleEndian.Uint32(b[10:]))
	d, ok := readDIBInfo(b[14:])
	if !ok {
		return nil
	}
	if off < 14+d.headerLen || off > len(b) {
		off = 14 + d.headerLen
	}
	if off > len(b) {
		return nil
	}
	return d.decode(b[off:])
}

func (d *dibInfo) decode(px []byte) image.Image {
	if d.compression&0xFF000000 == 0x01000000 { // LibreOffice's zlib-compressed pixels
		r := &reader{b: px}
		r.u32()
		size := r.u32()
		d.compression = r.u32()
		if r.bad || size > maxDIBPixels*4 {
			return nil
		}
		zr, err := zlib.NewReader(bytes.NewReader(px[r.off:]))
		if err != nil {
			return nil
		}
		defer zr.Close()
		raw, err := io.ReadAll(io.LimitReader(zr, int64(size)))
		if err != nil && len(raw) == 0 {
			return nil
		}
		px = raw
	}
	switch d.compression {
	case 4, 5: // JPEG, PNG
		img, _, err := image.Decode(bytes.NewReader(px))
		if err != nil {
			return nil
		}
		return img
	case 1, 2:
		return d.rle(px)
	}
	stride := d.stride()
	if stride == 0 {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, d.w, d.h))
	alpha := false
	for y := range d.h {
		row := y
		if !d.topDown {
			row = d.h - 1 - y
		}
		o := row * stride
		if o+stride > len(px) {
			continue
		}
		line := px[o : o+stride]
		for x := range d.w {
			c := d.pixel(line, x)
			if c.A != 0 {
				alpha = alpha || c.A != 255
			}
			img.SetNRGBA(x, y, color.NRGBA(c))
		}
	}
	if !d.hasAlpha(img, alpha) {
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 255
		}
	}
	return img
}

// hasAlpha: the pixels' alpha is meant (a 32-bit DIB whose alpha bytes
// are not all 0).
func (d *dibInfo) hasAlpha(img *image.NRGBA, partial bool) bool {
	if d.alpha {
		return true
	}
	if d.bpp != 32 || (d.compression == 3 && d.masks[3] == 0) {
		return false
	}
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 {
			return true
		}
	}
	return partial
}

func (d *dibInfo) stride() int {
	if d.bpp <= 0 || d.bpp > 32 {
		return 0
	}
	return (d.w*d.bpp + 31) / 32 * 4
}

// pixel is the colour of pixel x of a row (alpha 0 in a 32-bit pixel
// with no alpha byte set; the caller decides).
func (d *dibInfo) pixel(line []byte, x int) color.RGBA {
	pal := func(i int) color.RGBA {
		if i < len(d.palette) {
			return d.palette[i]
		}
		if d.bpp == 1 && len(d.palette) == 0 { // a monochrome bitmap with no table
			if i == 0 {
				return rgb(0, 0, 0)
			}
			return rgb(255, 255, 255)
		}
		return rgb(0, 0, 0)
	}
	switch d.bpp {
	case 1:
		return pal(int(line[x/8]>>(7-uint(x%8))) & 1)
	case 2:
		return pal(int(line[x/4]>>(6-2*uint(x%4))) & 3)
	case 4:
		return pal(int(line[x/2]>>(4-4*uint(x%2))) & 15)
	case 8:
		return pal(int(line[x]))
	case 16:
		v := uint32(binary.LittleEndian.Uint16(line[2*x:]))
		if d.compression == 3 || d.compression == 6 {
			return d.masked(v)
		}
		return rgb(uint8((v>>10&31)*255/31), uint8((v>>5&31)*255/31), uint8((v&31)*255/31))
	case 24:
		p := line[3*x:]
		return rgb(p[2], p[1], p[0])
	case 32:
		v := binary.LittleEndian.Uint32(line[4*x:])
		if d.compression == 3 || d.compression == 6 {
			return d.masked(v)
		}
		return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), uint8(v >> 24)}
	}
	return color.RGBA{}
}

// masked is a pixel by its bit fields.
func (d *dibInfo) masked(v uint32) color.RGBA {
	ch := func(m uint32) uint8 {
		if m == 0 {
			return 0
		}
		s := bits.TrailingZeros32(m)
		n := bits.OnesCount32(m)
		x := (v & m) >> s
		return uint8(x * 255 / (1<<n - 1))
	}
	c := color.RGBA{ch(d.masks[0]), ch(d.masks[1]), ch(d.masks[2]), 255}
	if d.masks[3] != 0 {
		c.A = ch(d.masks[3])
	} else if d.bpp == 32 {
		c.A = 0
	}
	return c
}

// rle decodes RLE8 (compression 1) or RLE4 (2) pixels.
func (d *dibInfo) rle(px []byte) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, d.w, d.h))
	four := d.compression == 2
	x, y := 0, 0
	set := func(i int) {
		if x < d.w && y < d.h {
			c := d.pixel([]byte{byte(i)}, 0)
			if four {
				c = d.pal4(i)
			}
			row := d.h - 1 - y
			if d.topDown {
				row = y
			}
			img.SetNRGBA(x, row, color.NRGBA{c.R, c.G, c.B, 255})
		}
		x++
	}
	for i := 0; i+1 < len(px); {
		n, v := int(px[i]), px[i+1]
		i += 2
		if n > 0 {
			for k := range n {
				if four {
					set(int(v>>(4-4*uint(k%2))) & 15)
				} else {
					set(int(v))
				}
			}
			continue
		}
		switch v {
		case 0:
			x, y = 0, y+1
		case 1:
			return img
		case 2:
			if i+1 < len(px) {
				x, y = x+int(px[i]), y+int(px[i+1])
			}
			i += 2
		default:
			cnt := int(v)
			nb := cnt
			if four {
				nb = (cnt + 1) / 2
			}
			for k := range cnt {
				if four {
					if i+k/2 < len(px) {
						set(int(px[i+k/2]>>(4-4*uint(k%2))) & 15)
					}
				} else if i+k < len(px) {
					set(int(px[i+k]))
				}
			}
			i += nb + nb%2
		}
	}
	return img
}

func (d *dibInfo) pal4(i int) color.RGBA {
	if i < len(d.palette) {
		return d.palette[i]
	}
	return rgb(0, 0, 0)
}

// nrgbaAt is a picture's pixel, not premultiplied.
func nrgbaAt(img image.Image, x, y int) color.NRGBA {
	c, _ := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	return c
}

// grayAt is a picture's pixel's lightness.
func grayAt(img image.Image, x, y int) color.Gray {
	c, _ := color.GrayModel.Convert(img.At(x, y)).(color.Gray)
	return c
}

func subImage(img image.Image, r image.Rectangle) image.Image {
	b := img.Bounds()
	r = r.Add(b.Min).Intersect(b)
	if r.Empty() {
		return nil
	}
	if s, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return s.SubImage(r)
	}
	return nil
}
