package docconvert

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyXLSPictureAfterDrawingTextContinuation(t *testing.T) {
	le := binary.LittleEndian
	words := func(values ...uint16) []byte {
		var data []byte
		for _, value := range values {
			data = le.AppendUint16(data, value)
		}
		return data
	}
	art := func(kind, flags uint16, body []byte) []byte {
		header := le.AppendUint32(words(flags, kind), uint32(len(body)))
		return append(header, body...)
	}
	var workbook []byte
	biff := func(kind uint16, body []byte) {
		workbook = append(workbook, words(kind, uint16(len(body)))...)
		workbook = append(workbook, body...)
	}
	bof := func(kind uint16) { biff(0x0809, words(0x0600, kind, 0, 0, 0, 0, 0, 0)) }

	pixels := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			pixel := color.RGBA{R: 255, A: 255}
			if x >= 4 {
				pixel = color.RGBA{G: 255, A: 255}
			}
			pixels.SetRGBA(x, y, pixel)
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, pixels); err != nil {
		t.Fatal(err)
	}
	blip := art(0xf01e, 0x6e00, append(make([]byte, 17), encoded.Bytes()...))
	store := art(0xf000, 15, art(0xf001, 31, art(0xf007, 2, append(make([]byte, 36), blip...))))
	bof(5)
	biff(0x00eb, store[:20])
	biff(0x003c, store[20:])
	sheetOffset := len(workbook) + 4
	biff(0x0085, append(make([]byte, 6), 6, 0, 'S', 'h', 'e', 'e', 't', '1'))
	biff(0x000a, nil)
	le.PutUint32(workbook[sheetOffset:], uint32(len(workbook)))
	bof(0x10)
	biff(0x0204, append(append(words(0, 0, 0, 5), 0), "Cells"...))
	pageOptions := len(workbook) + 4 + 10
	biff(0x00a1, words(1, 100, 1, 0, 0, 2))

	client := art(0xf011, 0, nil)
	textbox := art(0xf00d, 0, nil)
	first := art(0xf004, 15, append(client, textbox...))
	properties := le.AppendUint32(words(0x0102), 32768) // Crop the red left half.
	properties = le.AppendUint32(append(properties, words(0x4104)...), 2)
	properties = le.AppendUint32(append(properties, words(0x410f)...), 1) // Use the printing BLIP.
	properties = le.AppendUint32(append(properties, words(0x0004)...), 0) // Shape rotation.
	anchor := art(0xf010, 0, words(0, 0, 0, 1, 0, 1, 0, 2, 0))
	shape := art(0xf00a, 0x4b2, words(1025, 0, 0x0a00, 0))
	second := art(0xf004, 15, bytes.Join([][]byte{shape, art(0xf00b, 67, properties), anchor, client}, nil))
	drawing := art(0xf002, 15, append(first, second...))
	obj := func(kind, flags uint16) []byte {
		return append(words(0x0015, 18, kind, 1, flags), make([]byte, 16)...)
	}
	cut := 8 + len(first) - len(textbox)
	biff(0x00ec, drawing[:cut])
	biff(0x005d, obj(0x19, 0x10)) // SETUP does not request printed notes.
	biff(0x003c, drawing[cut:cut+len(textbox)])
	biff(0x01b6, words(0, 0, 0, 0, 0, 3, 16, 0))
	biff(0x003c, []byte{0, 'a'})
	biff(0x003c, []byte{1, 'b', 0, 'c', 0})
	biff(0x003c, make([]byte, 16))
	biff(0x003c, drawing[cut+len(textbox):])
	biff(0x005d, obj(8, 0x10))
	biff(0x000a, nil)

	source := cfbtest.Build([]cfbtest.Entry{{Path: []string{"Workbook"}, Data: workbook}})
	var pdf, raster bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.Convert(t.Context(), bytes.NewReader(source), int64(len(source)), &pdf, "xls"); err != nil {
		t.Fatal(err)
	}
	pages, err := RenderPDFPagePNG(t.Context(), bytes.NewReader(pdf.Bytes()), int64(pdf.Len()), &raster, 1, 72)
	if err != nil || pages != 1 {
		t.Fatalf("rendered %d pages: %v", pages, err)
	}
	result, err := png.Decode(&raster)
	if err != nil {
		t.Fatal(err)
	}
	green, red := 0, 0
	for y := result.Bounds().Min.Y; y < result.Bounds().Max.Y; y++ {
		for x := result.Bounds().Min.X; x < result.Bounds().Max.X; x++ {
			r, g, b, _ := result.At(x, y).RGBA()
			if g > 0xc000 && r < 0x3000 && b < 0x3000 {
				green++
			}
			if r > 0xc000 && g < 0x3000 && b < 0x3000 {
				red++
			}
		}
	}
	if green < 100 || red != 0 {
		t.Fatalf("expected cropped green picture, found %d green and %d red pixels", green, red)
	}
	shapeOffset := bytes.Index(workbook, shape)
	propOffset := bytes.Index(workbook, properties)
	if shapeOffset < 0 || propOffset < 0 {
		t.Fatal("picture records not found")
	}
	le.PutUint32(workbook[propOffset+2:], 0) // Expose both color markers.
	rotationOffset := propOffset + 3*6 + 2
	le.PutUint32(workbook[rotationOffset:], 90<<16)
	le.PutUint16(workbook[shapeOffset+12:], 0x0a80) // Flip vertically after turning.
	source = cfbtest.Build([]cfbtest.Entry{{Path: []string{"Workbook"}, Data: workbook}})
	pdf.Reset()
	raster.Reset()
	if _, err := converter.Convert(t.Context(), bytes.NewReader(source), int64(len(source)), &pdf, "xls"); err != nil {
		t.Fatal(err)
	}
	if pages, err := RenderPDFPagePNG(t.Context(), bytes.NewReader(pdf.Bytes()), int64(pdf.Len()), &raster, 1, 72); err != nil || pages != 1 {
		t.Fatalf("rendered %d pages: %v", pages, err)
	}
	result, err = png.Decode(&raster)
	if err != nil {
		t.Fatal(err)
	}
	var redBounds, greenBounds image.Rectangle
	for y := result.Bounds().Min.Y; y < result.Bounds().Max.Y; y++ {
		for x := result.Bounds().Min.X; x < result.Bounds().Max.X; x++ {
			r, g, b, _ := result.At(x, y).RGBA()
			pixel := image.Rect(x, y, x+1, y+1)
			if g > 0xc000 && r < 0x3000 && b < 0x3000 {
				greenBounds = greenBounds.Union(pixel)
			}
			if r > 0xc000 && g < 0x3000 && b < 0x3000 {
				redBounds = redBounds.Union(pixel)
			}
		}
	}
	if redBounds.Empty() || greenBounds.Empty() || greenBounds.Max.Y > redBounds.Min.Y || redBounds.Dx() < 2*redBounds.Dy() {
		t.Fatalf("expected a wide picture with green above red after rotating and flipping, got red=%v green=%v", redBounds, greenBounds)
	}

	le.PutUint32(workbook[rotationOffset:], 0)
	le.PutUint16(workbook[shapeOffset+12:], 0x0a00)
	le.PutUint16(workbook[pageOptions:], 0x0022)
	source = cfbtest.Build([]cfbtest.Entry{{Path: []string{"Workbook"}, Data: workbook}})
	pdf.Reset()
	_, err = converter.Convert(t.Context(), bytes.NewReader(source), int64(len(source)), &pdf, "xls")
	if err == nil || !strings.Contains(err.Error(), "printed cell notes") || pdf.Len() != 0 {
		t.Fatalf("printed notes require compatibility conversion: %v", err)
	}

	// Printer settings are absent and the stored scale is undefined. At the
	// default 100%, the two halves of this picture belong to adjacent pages.
	le.PutUint16(workbook[pageOptions-8:], 255)
	le.PutUint16(workbook[pageOptions:], 0x0004)
	anchorOffset := bytes.Index(workbook, anchor)
	if anchorOffset < 0 {
		t.Fatal("picture anchor not found")
	}
	le.PutUint16(workbook[anchorOffset+8+10:], 4)
	workbook = workbook[:len(workbook)-4]
	biff(0x007d, words(0, 3, 40*256, 0, 0, 0))
	biff(0x000a, nil)
	source = cfbtest.Build([]cfbtest.Entry{{Path: []string{"Workbook"}, Data: workbook}})
	if _, err := converter.Convert(t.Context(), bytes.NewReader(source), int64(len(source)), &pdf, "xls"); err != nil {
		t.Fatal(err)
	}
	for page, expected := range []color.RGBA{{R: 255, A: 255}, {G: 255, A: 255}} {
		raster.Reset()
		pages, err := RenderPDFPagePNG(t.Context(), bytes.NewReader(pdf.Bytes()), int64(pdf.Len()), &raster, page+1, 72)
		if err != nil || pages != 2 {
			t.Fatalf("rendered %d pages: %v", pages, err)
		}
		result, err := png.Decode(&raster)
		if err != nil {
			t.Fatal(err)
		}
		want, opposite := 0, 0
		for y := result.Bounds().Min.Y; y < result.Bounds().Max.Y; y++ {
			for x := result.Bounds().Min.X; x < result.Bounds().Max.X; x++ {
				r, g, b, _ := result.At(x, y).RGBA()
				if b < 0x1000 && (r > 0xf000 && g < 0x1000 || g > 0xf000 && r < 0x1000) {
					if (r > g) == (expected.R > expected.G) {
						want++
					} else {
						opposite++
					}
				}
			}
		}
		if want < 100 || opposite != 0 {
			t.Fatalf("page %d: expected %v half, found %d matching and %d opposite pixels", page+1, expected, want, opposite)
		}
	}
}
