package photopdf

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"math"

	"golang.org/x/image/draw"
)

const (
	MaxEncodedBytes = 800_000
	MaxEncodedEdge  = 3000
)

func NeedsCompression(size int64, cfg image.Config) bool {
	return size > MaxEncodedBytes || max(cfg.Width, cfg.Height) > MaxEncodedEdge
}

// Compress encodes a photo as JPEG within the photo compression limits.
func Compress(source io.Reader, cfg image.Config) ([]byte, image.Config, error) {
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, image.Config{}, errors.New("invalid image dimensions")
	}
	src, _, err := image.Decode(source)
	if err != nil {
		return nil, image.Config{}, err
	}
	w, h := cfg.Width, cfg.Height
	scale := math.Min(1, float64(MaxEncodedEdge)/float64(max(w, h)))
	w, h = max(1, int(math.Round(float64(w)*scale))), max(1, int(math.Round(float64(h)*scale)))
	var encoded bytes.Buffer
	for {
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
		for quality := 85; quality >= 45; quality -= 10 {
			encoded.Reset()
			if err := jpeg.Encode(&encoded, dst, &jpeg.Options{Quality: quality}); err != nil {
				return nil, image.Config{}, err
			}
			if encoded.Len() <= MaxEncodedBytes {
				return encoded.Bytes(), image.Config{Width: w, Height: h, ColorModel: color.YCbCrModel}, nil
			}
		}
		if w == 1 && h == 1 {
			return nil, image.Config{}, errors.New("无法将图片压缩至 800KB 以下")
		}
		w, h = max(1, w*4/5), max(1, h*4/5)
	}
}
