package docconvert

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"math"
	"testing"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyXLSFreeformRespectsDefaultRowHeight(t *testing.T) {
	le := binary.LittleEndian
	words := func(values ...uint16) []byte {
		var data []byte
		for _, v := range values {
			data = le.AppendUint16(data, v)
		}
		return data
	}
	var stream []byte
	record := func(kind uint16, body []byte) {
		stream = append(stream, words(kind, uint16(len(body)))...)
		stream = append(stream, body...)
	}
	bof := func(kind uint16) { record(0x0809, words(0x0600, kind, 0, 0, 0, 0, 0, 0)) }
	art := func(kind, flags uint16, body []byte) []byte {
		return append(le.AppendUint32(words(flags, kind), uint32(len(body))), body...)
	}

	bof(5)
	offset := len(stream) + 4
	record(0x0085, append(make([]byte, 6), 6, 0, 'S', 'h', 'e', 'e', 't', '1'))
	record(0x000a, nil)
	le.PutUint32(stream[offset:], uint32(len(stream)))
	bof(0x10)
	record(0x00a1, words(9, 100, 1, 0, 0, 2))
	record(0x0028, le.AppendUint64(nil, math.Float64bits(.5)))
	record(0x0225, words(0, 240)) // 12 pt, including the empty rows above the drawing.

	// An open cubic in B11:D16. The color and line width belong to the
	// source shape. No cells or explicit row records are needed to print it.
	vertices := words(4, 4, 0xfff0, 0, 0, 0, 100, 100, 100, 100, 0)
	segments := words(3, 3, 2, 0x4000, 0x2001, 0x8000)
	fopt := words(0x0142, 100, 0, 0x0143, 100, 0, 0x0144, 4, 0,
		0xc145, uint16(len(vertices)-6), 0, 0xc146, uint16(len(segments)), 0,
		0x01bf, 0, 0x10, 0x01c0, 0, 0xff, 0x01cb, 25400, 0)
	fopt = append(fopt, vertices...)
	fopt = append(fopt, segments...)
	shape := art(0xf00a, 2, words(1025, 0, 0x0a00, 0))
	shape = append(shape, art(0xf00b, 0x83, fopt)...)
	shape = append(shape, art(0xf010, 0, words(0, 1, 0, 10, 0, 3, 0, 15, 0))...)
	shape = append(shape, art(0xf011, 0, nil)...)
	record(0x00ec, art(0xf004, 15, shape))
	record(0x005d, append(words(0x0015, 18, 9, 1, 0x10), make([]byte, 16)...))
	record(0x000a, nil)

	source := cfbtest.Build([]cfbtest.Entry{{Path: []string{"Workbook"}, Data: stream}})
	var output, raster bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.Convert(t.Context(), bytes.NewReader(source), int64(len(source)), &output, "xls"); err != nil {
		t.Fatal(err)
	}
	pages, err := RenderPDFPagePNG(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()), &raster, 1, 72)
	if err != nil || pages != 1 {
		t.Fatalf("rendered %d pages: %v", pages, err)
	}
	result, err := png.Decode(&raster)
	if err != nil {
		t.Fatal(err)
	}
	top, bottom := result.Bounds().Max.Y, 0
	for y := result.Bounds().Min.Y; y < result.Bounds().Max.Y; y++ {
		for x := result.Bounds().Min.X; x < result.Bounds().Max.X; x++ {
			r, g, b, _ := result.At(x, y).RGBA()
			if b > 0xc000 && r < 0x3000 && g < 0x3000 {
				top, bottom = min(top, y), max(bottom, y)
			}
		}
	}
	// y=36+10*12 at the ends, with the cubic reaching 75% of its 60 pt frame.
	if top < 154 || top > 157 || bottom < 199 || bottom > 202 {
		t.Fatalf("curve painted at rows %d–%d, want near 156–201", top, bottom)
	}
}
