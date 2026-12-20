package officeart

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"io"
)

type pictBitmap struct {
	bounds  image.Rectangle
	rowSize int
	depth   int
	packing int
	palette [256][3]byte
	present [256]bool
}

type pictPDFImage struct {
	width, height int
	data          []byte
}

func (p *pictDecoder) bitmap(op uint16) error {
	bitmap, err := p.bitmapHeader(op)
	if err != nil {
		return err
	}
	rects, err := p.take(18)
	if err != nil {
		return err
	}
	src, dst := pictRect(rects), pictRect(rects[8:])
	if src.Empty() || !src.In(bitmap.bounds) || dst.Empty() {
		return fmt.Errorf("%w: invalid QuickDraw bitmap rectangles", ErrUnsupportedImage)
	}
	if mode := binary.BigEndian.Uint16(rects[16:]); mode != 0 && mode != 64 { // Copy and dithered copy are equivalent in DeviceRGB.
		return fmt.Errorf("%w: QuickDraw bitmap transfer mode %d", ErrUnsupportedImage, mode)
	}
	clip := []image.Rectangle{dst}
	if op&1 != 0 {
		mask, err := p.region()
		if err != nil {
			return err
		}
		clip = mask[:0]
		for _, rect := range mask {
			if visible := dst.Intersect(rect); !visible.Empty() {
				clip = append(clip, visible)
			}
		}
	}
	rowStart := p.position
	pixels, err := p.bitmapPixels(bitmap, bitmap.rowSize > 250)
	if err != nil && bitmap.packing == 4 && bitmap.rowSize > 250 {
		// Some PICT writers use byte lengths for component-packed rows even
		// when the original 32-bit stride calls for a 16-bit length.
		p.position = rowStart
		pixels, err = p.bitmapPixels(bitmap, false)
	}
	if err != nil {
		return err
	}
	if len(clip) == 0 {
		return nil
	}
	p.images = append(p.images, pictPDFImage{width: bitmap.bounds.Dx(), height: bitmap.bounds.Dy(), data: pixels})
	sx, sy := float64(dst.Dx())/float64(src.Dx()), float64(dst.Dy())/float64(src.Dy())
	dst = dst.Add(p.origin)
	x := float64(dst.Min.X-p.frame.Min.X) - float64(src.Min.X-bitmap.bounds.Min.X)*sx
	y := float64(p.frame.Max.Y-dst.Max.Y) - float64(bitmap.bounds.Max.Y-src.Max.Y)*sy
	p.content.WriteString("q\n")
	for _, rect := range clip {
		p.rectPath(rect.Add(p.origin))
	}
	fmt.Fprintf(&p.content, "W* n\n%.6f 0 0 %.6f %.6f %.6f cm\n/Im%d Do\nQ\n",
		float64(bitmap.bounds.Dx())*sx, float64(bitmap.bounds.Dy())*sy, x, y, len(p.images))
	p.drawings++
	return nil
}

func (p *pictDecoder) bitmapHeader(op uint16) (pictBitmap, error) {
	direct := op >= 0x9a
	if direct {
		if _, err := p.take(4); err != nil { // PixMap.baseAddr is not a file offset.
			return pictBitmap{}, err
		}
	}
	header, err := p.take(10)
	if err != nil {
		return pictBitmap{}, err
	}
	rowFlags := binary.BigEndian.Uint16(header)
	bitmap := pictBitmap{bounds: pictRect(header[2:]), rowSize: int(rowFlags & 0x3fff), depth: 1, packing: 1}
	width, height := bitmap.bounds.Dx(), bitmap.bounds.Dy()
	if bitmap.bounds.Empty() || width > 8192 || height > 8192 ||
		width*height > 12_000_000-p.bitmapPixelsUsed || bitmap.rowSize == 0 {
		return pictBitmap{}, fmt.Errorf("%w: QuickDraw bitmap exceeds render budget", ErrUnsupportedImage)
	}
	p.bitmapPixelsUsed += width * height
	switch {
	case direct, rowFlags&0x8000 != 0:
		fields, err := p.take(36)
		if err != nil {
			return pictBitmap{}, err
		}
		bitmap.depth = int(binary.BigEndian.Uint16(fields[18:]))
		bitmap.packing = int(binary.BigEndian.Uint16(fields[2:]))
		pixelType := binary.BigEndian.Uint16(fields[16:])
		components := binary.BigEndian.Uint16(fields[20:])
		componentSize := binary.BigEndian.Uint16(fields[22:])
		if direct {
			if pixelType != 16 || components != 3 ||
				(bitmap.depth != 16 || componentSize != 5) && (bitmap.depth != 32 || componentSize != 8) {
				return pictBitmap{}, fmt.Errorf("%w: unsupported QuickDraw direct color layout", ErrUnsupportedImage)
			}
			if bitmap.rowSize < 8 {
				bitmap.packing = 1
			} else if bitmap.packing == 0 {
				bitmap.packing = bitmap.depth/16 + 2
			}
			if bitmap.packing != 1 &&
				(bitmap.depth != 16 || bitmap.packing != 3) &&
				(bitmap.depth != 32 || bitmap.packing != 2 && bitmap.packing != 4) {
				return pictBitmap{}, fmt.Errorf("%w: unsupported QuickDraw direct packing", ErrUnsupportedImage)
			}
		} else {
			// Some PowerPoint-generated indexed PixMaps leave both component
			// fields zero while still supplying bit depth and a color table.
			indexedComponents := components == 1 && int(componentSize) == bitmap.depth ||
				components == 0 && componentSize == 0
			if pixelType != 0 || !indexedComponents ||
				bitmap.depth != 1 && bitmap.depth != 2 && bitmap.depth != 4 && bitmap.depth != 8 {
				return pictBitmap{}, fmt.Errorf("%w: unsupported QuickDraw indexed color layout", ErrUnsupportedImage)
			}
			if err := p.bitmapPalette(&bitmap); err != nil {
				return pictBitmap{}, err
			}
		}
	default:
		for i := range 3 {
			bitmap.palette[0][i] = byte(p.background[i] >> 8)
			bitmap.palette[1][i] = byte(p.foreground[i] >> 8)
		}
		bitmap.present[0], bitmap.present[1] = true, true
	}
	if !direct {
		if bitmap.rowSize >= 8 && op >= 0x98 {
			bitmap.packing = 5 // Packed byte rows in indexed QuickDraw images.
		} else {
			bitmap.packing = 1
		}
	}
	if bitmap.rowSize < (width*bitmap.depth+7)/8 ||
		(bitmap.packing == 2 || bitmap.packing == 4) && bitmap.rowSize%4 != 0 {
		return pictBitmap{}, fmt.Errorf("%w: invalid QuickDraw bitmap row width", ErrUnsupportedImage)
	}
	return bitmap, nil
}

func (p *pictDecoder) bitmapPalette(bitmap *pictBitmap) error {
	header, err := p.take(8)
	if err != nil {
		return err
	}
	flags := binary.BigEndian.Uint16(header[4:])
	count := 1 + int(binary.BigEndian.Uint16(header[6:]))
	if count > 1<<bitmap.depth {
		return fmt.Errorf("%w: too many QuickDraw palette entries", ErrUnsupportedImage)
	}
	for i := range count {
		entry, err := p.take(8)
		if err != nil {
			return err
		}
		index := i
		if flags&0x8000 == 0 {
			index = int(binary.BigEndian.Uint16(entry))
		}
		if index >= 1<<bitmap.depth || bitmap.present[index] {
			return fmt.Errorf("%w: invalid QuickDraw palette index", ErrUnsupportedImage)
		}
		bitmap.palette[index] = [3]byte{entry[2], entry[4], entry[6]}
		bitmap.present[index] = true
	}
	return nil
}

func (p *pictDecoder) bitmapPixels(bitmap pictBitmap, wideCounts bool) ([]byte, error) {
	var compressed bytes.Buffer
	writer, err := zlib.NewWriterLevel(&compressed, zlib.BestSpeed)
	if err != nil {
		return nil, err
	}
	defer writer.Close()
	decodedSize := bitmap.rowSize
	if bitmap.packing == 2 || bitmap.packing == 4 {
		decodedSize = decodedSize / 4 * 3
	}
	scanline := make([]byte, decodedSize)
	rgb := make([]byte, bitmap.bounds.Dx()*3)
	for range bitmap.bounds.Dy() {
		raw, err := p.bitmapRow(bitmap, scanline, wideCounts)
		if err != nil {
			return nil, err
		}
		if err := bitmap.rgbRow(rgb, raw); err != nil {
			return nil, err
		}
		if _, err := writer.Write(rgb); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return compressed.Bytes(), nil
}

func (p *pictDecoder) bitmapRow(bitmap pictBitmap, scanline []byte, wideCounts bool) ([]byte, error) {
	if bitmap.packing <= 2 {
		return p.take(len(scanline))
	}
	countSize := 1
	if wideCounts {
		countSize = 2
	}
	count, err := p.take(countSize)
	if err != nil {
		return nil, err
	}
	n := int(count[0])
	if countSize == 2 {
		n = int(binary.BigEndian.Uint16(count))
	}
	input, err := p.take(n)
	if err != nil {
		return nil, err
	}
	unit := 1
	if bitmap.packing == 3 {
		unit = 2
	}
	if err := unpackPICTRow(scanline, input, unit); err != nil {
		return nil, err
	}
	return scanline, nil
}

func unpackPICTRow(dst, data []byte, unit int) error {
	for len(data) != 0 {
		count := int(int8(data[0]))
		data = data[1:]
		switch {
		case count == -128:
		case count >= 0:
			size := (count + 1) * unit
			if len(data) < size || len(dst) < size {
				return io.ErrUnexpectedEOF
			}
			copy(dst, data[:size])
			dst, data = dst[size:], data[size:]
		default:
			size := (1 - count) * unit
			if len(data) < unit || len(dst) < size {
				return io.ErrUnexpectedEOF
			}
			for i := 0; i < size; i += unit {
				copy(dst[i:i+unit], data[:unit])
			}
			dst, data = dst[size:], data[unit:]
		}
	}
	if len(dst) != 0 {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func (bitmap pictBitmap) rgbRow(dst, src []byte) error {
	for x := 0; x < len(dst)/3; x++ {
		pixel := dst[3*x : 3*x+3]
		switch {
		case bitmap.depth == 16:
			packed := binary.BigEndian.Uint16(src[x*2:])
			for component := range 3 {
				value := byte((packed >> (10 - 5*component)) & 31)
				pixel[component] = value<<3 | value>>2
			}
		case bitmap.packing == 4:
			for component := range 3 {
				pixel[component] = src[component*(bitmap.rowSize/4)+x]
			}
		case bitmap.packing == 2:
			copy(pixel, src[3*x:3*x+3])
		case bitmap.depth == 32:
			copy(pixel, src[4*x+1:4*x+4])
		default:
			bit := x * bitmap.depth
			index := (src[bit/8] >> uint(8-bitmap.depth-bit%8)) & byte((1<<bitmap.depth)-1)
			if !bitmap.present[index] {
				return fmt.Errorf("%w: missing QuickDraw palette color", ErrUnsupportedImage)
			}
			color := bitmap.palette[index]
			copy(pixel, color[:])
		}
	}
	return nil
}
