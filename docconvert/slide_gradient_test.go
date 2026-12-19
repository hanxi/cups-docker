package docconvert

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"io"
	"strings"
	"testing"

	"github.com/F31/go-pdf"
	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyPPTGradientRemainsVector(t *testing.T) {
	le := binary.LittleEndian
	record := func(kind, options uint16, body []byte) []byte {
		data := le.AppendUint16(nil, options)
		data = le.AppendUint16(data, kind)
		data = le.AppendUint32(data, uint32(len(body)))
		return append(data, body...)
	}
	container := func(kind uint16, records ...[]byte) []byte {
		return record(kind, 15, bytes.Join(records, nil))
	}
	words := func(values ...uint32) []byte {
		var data []byte
		for _, value := range values {
			data = le.AppendUint32(data, value)
		}
		return data
	}

	properties := le.AppendUint16(nil, 0x0180)
	properties = le.AppendUint32(properties, 7)
	properties = le.AppendUint16(properties, 0x8197)
	properties = le.AppendUint32(properties, 24) // IMsoArray size without its header.
	properties = append(properties, 3, 0, 3, 0, 8, 0)
	properties = append(properties, words(0x0000ff, 65536, 0x00ff00, 32768, 0xff0000, 0)...)
	background := container(0xf004, record(0xf00a, 0x12, words(1, 0x400)), record(0xf00b, 0x23, properties))
	slide := container(0x03ee, container(0x040c, container(0xf002, background)))

	document := container(0x03e8, record(0x03e9, 0, words(3600, 2400)),
		container(0x0ff0, record(0x03f3, 0, words(2, 0, 0, 256))))
	slideOffset := uint32(len(document))
	document = append(document, slide...)
	directoryOffset := uint32(len(document))
	document = append(document, record(0x1772, 0, words(2<<20|1, 0, slideOffset))...)
	editOffset := uint32(len(document))
	document = append(document, record(0x0ff5, 0, words(0, 0, 0, directoryOffset, 1, 3))...)
	source := cfbtest.Build([]cfbtest.Entry{
		{Path: []string{"PowerPoint Document"}, Data: document},
		{Path: []string{"Current User"}, Data: record(0x0ff6, 0, words(0, 0xe391c05f, editOffset))},
	})
	var output bytes.Buffer
	if _, err := NewOfficeConverter(goregular.TTF, "").Convert(t.Context(), bytes.NewReader(source), int64(len(source)), &output, "ppt"); err != nil {
		t.Fatal(err)
	}
	t.Run("converted", func(t *testing.T) {
		checkSlideGradient(t, output.Bytes())
	})
	t.Run("imposed", func(t *testing.T) {
		var imposed bytes.Buffer
		const width, height = 450, 300
		if err := ImposePDF(t.Context(), []io.ReadSeeker{bytes.NewReader(output.Bytes())}, []PDFSheet{{
			Width: width, Height: height,
			Pages: []PDFPlacement{{Page: 1, Width: width, Height: height}},
		}}, &imposed); err != nil {
			t.Fatal(err)
		}
		checkSlideGradient(t, imposed.Bytes())
	})
}

func checkSlideGradient(t *testing.T, data []byte) {
	t.Helper()
	pdfDoc, err := pdf.Open(t.Context(), bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	defer pdfDoc.Close()
	page, err := pdfDoc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	images, err := page.Images(t.Context())
	if err != nil || len(images) != 0 {
		t.Fatalf("gradient PDF contains raster images: %d, err = %v", len(images), err)
	}
	var raster bytes.Buffer
	if _, err := RenderPDFPagePNG(t.Context(), bytes.NewReader(data), int64(len(data)), &raster, 1, 48); err != nil {
		t.Fatal(err)
	}
	rendered, err := png.Decode(&raster)
	if err != nil {
		t.Fatal(err)
	}
	bounds := rendered.Bounds()
	for channel, y := range []int{3, bounds.Dy() / 2, bounds.Dy() - 4} {
		r, g, b, _ := rendered.At(bounds.Dx()/2, y).RGBA()
		values := [3]uint32{r >> 8, g >> 8, b >> 8}
		if values[channel] < 225 || values[(channel+1)%3] > 30 || values[(channel+2)%3] > 30 {
			t.Fatalf("pixel at row %d has RGB %v, want channel %d dominant", y, values, channel)
		}
	}
}

func TestSlideGradientPreservesSharpTransitionAndAngle(t *testing.T) {
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	l.width, l.height = 240, 120
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	const blue, red = 0xff0000, 0x0000ff
	if err := l.drawSlideGradient(&legacyppt.LinearGradient{
		Angle: 90,
		Stops: []legacyppt.GradientStop{
			{Color: blue}, {Position: .5, Color: blue},
			{Position: .5, Color: red}, {Position: 1, Color: red},
		},
	}); err != nil {
		t.Fatal(err)
	}
	var output, raster bytes.Buffer
	if err := l.write(&output); err != nil {
		t.Fatal(err)
	}
	if _, err := RenderPDFPagePNG(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()), &raster, 1, 72); err != nil {
		t.Fatal(err)
	}
	rendered, err := png.Decode(&raster)
	if err != nil {
		t.Fatal(err)
	}
	x, y := rendered.Bounds().Dx()/2, rendered.Bounds().Dy()/2
	leftR, _, leftB, _ := rendered.At(x-2, y).RGBA()
	rightR, _, rightB, _ := rendered.At(x+2, y).RGBA()
	if !(leftR > 65000 && leftB < 300 && rightR < 300 && rightB > 65000) {
		t.Fatalf("expected a sharp red-to-blue transition, got (%d,%d) and (%d,%d)", leftR, leftB, rightR, rightB)
	}
}

func TestRectangularSlideGradientPreservesFocusAndVectorFill(t *testing.T) {
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	l.width, l.height = 180, 120
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	if err := l.drawRectangularSlideGradient(&legacyppt.RectangularGradient{
		FocusX: .4, FocusY: .7,
		Stops: []legacyppt.GradientStop{{Color: 0xff}, {Position: 1, Color: 0xff0000}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := l.setFont(10); err != nil {
		t.Fatal(err)
	}
	if err := l.line("Searchable", 100, 18, 12); err != nil {
		t.Fatal(err)
	}
	var output, raster bytes.Buffer
	if err := l.write(&output); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(output.Bytes(), []byte("/Subtype /Image")) {
		t.Fatal("rectangular gradient was rasterized")
	}
	doc, err := pdf.Open(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	page, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	words, err := page.Text(t.Context())
	if err != nil || !strings.Contains(words.Text, "Searchable") {
		t.Fatalf("missing searchable text above the mesh: %q, error %v", words.Text, err)
	}
	if _, err := RenderPDFPagePNG(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()), &raster, 1, 72); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&raster)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct{ x, y, wantRed int }{
		{72, 84, 255}, {36, 83, 128}, {126, 83, 128}, {72, 42, 128}, {72, 102, 128},
		{2, 82, 7}, {177, 82, 6}, {71, 2, 7}, {71, 117, 18},
	} {
		r, g, b, _ := img.At(p.x, p.y).RGBA()
		red, green, blue := int(r>>8), int(g>>8), int(b>>8)
		if red < p.wantRed-7 || red > p.wantRed+7 || green > 5 || red+blue < 250 || red+blue > 260 {
			t.Errorf("pixel (%d,%d) = (%d,%d,%d), want red %d with complementary blue", p.x, p.y, red, green, blue, p.wantRed)
		}
	}
}

func TestLegacyPPTSolidFillTransparencyLeavesStrokeAndTextOpaque(t *testing.T) {
	t.Run("rectangle", func(t *testing.T) { checkLegacyPPTSolidFillTransparency(t, nil) })
	t.Run("path", func(t *testing.T) {
		checkLegacyPPTSolidFillTransparency(t, []slidegeom.Path{{Segments: []slidegeom.Segment{
			{Op: slidegeom.MoveTo},
			{Op: slidegeom.LineTo, Points: [3]slidegeom.Point{{X: 1}}},
			{Op: slidegeom.LineTo, Points: [3]slidegeom.Point{{X: 1, Y: 1}}},
			{Op: slidegeom.LineTo, Points: [3]slidegeom.Point{{Y: 1}}},
			{Op: slidegeom.ClosePath},
		}}})
	})
}

func checkLegacyPPTSolidFillTransparency(t *testing.T, paths []slidegeom.Path) {
	t.Helper()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	l.width, l.height = 120, 100
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	l.pdf.SetFillColor(0, 0, 255)
	l.pdf.RectFromUpperLeftWithStyle(0, 0, 120, 100, "F")
	if err := l.drawLegacySlideElement(legacyppt.Element{
		Kind: legacyppt.Rectangle, Width: 80, Height: 60, Transform: slidegeom.Translate(20, 20),
		Style:            legacyppt.ShapeStyle{Filled: true, Fill: 0xff, Stroked: true, StrokeWidth: 4},
		FillTransparency: .5, Text: "Label", Paths: paths,
	}, nil); err != nil {
		t.Fatal(err)
	}
	var output, raster bytes.Buffer
	if err := l.write(&output); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	search, err := page.Text(t.Context())
	if err != nil || !strings.Contains(search.Text, "Label") {
		t.Fatalf("searchable label: %v, %v", search, err)
	}
	if bytes.Contains(output.Bytes(), []byte("/Subtype /Image")) {
		t.Fatal("solid fill should remain vector")
	}
	if _, err := RenderPDFPagePNG(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()), &raster, 1, 72); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&raster)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []struct{ x, y, red, blue int }{
		{60, 60, 128, 128}, {20, 60, 0, 0}, {10, 60, 0, 255},
	} {
		r, g, b, _ := img.At(s.x, s.y).RGBA()
		if int(r>>8) < s.red-3 || int(r>>8) > s.red+3 || g>>8 > 3 || int(b>>8) < s.blue-3 || int(b>>8) > s.blue+3 {
			t.Errorf("pixel (%d,%d) = (%d,%d,%d), want (%d,0,%d)", s.x, s.y, r>>8, g>>8, b>>8, s.red, s.blue)
		}
	}
}

func TestLegacyGradientCompositesVectorOpacity(t *testing.T) {
	for _, name := range []string{"linear", "rectangular", "rotated linear"} {
		t.Run(name, func(t *testing.T) {
			l, err := NewOfficeConverter(goregular.TTF, "").newLayout(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			l.width, l.height = 120, 100
			if err := l.page(); err != nil {
				t.Fatal(err)
			}
			l.pdf.SetFillColor(0, 0, 255)
			l.pdf.RectFromUpperLeftWithStyle(0, 0, l.width, l.height, "F")
			stops := []legacyppt.GradientStop{{Color: 0xff, Transparency: 1}, {Position: 1, Color: 0xff}}
			switch name {
			case "linear":
				err = l.drawLinearFill(&legacyppt.LinearGradient{Stops: stops}, 10, 10, 100, 80)
			case "rectangular":
				err = l.drawRectangularSlideGradient(&legacyppt.RectangularGradient{FocusX: .5, FocusY: .5, Stops: stops})
			case "rotated linear":
				matrix := slidegeom.Matrix{B: 1, C: -1, X: 100, Y: 10}
				err = l.drawSlideShape(matrix, 80, 80, 0, func(layer *layout, x, y float64) error {
					return layer.drawLinearFill(&legacyppt.LinearGradient{Stops: stops}, x, y, 80, 80)
				})
			}
			if err != nil {
				t.Fatal(err)
			}
			var output, imposed bytes.Buffer
			if err := l.write(&output); err != nil {
				t.Fatal(err)
			}
			if err := ImposePDF(t.Context(), []io.ReadSeeker{bytes.NewReader(output.Bytes())}, []PDFSheet{{
				Width: 120, Height: 100, Pages: []PDFPlacement{{Page: 1, Width: 120, Height: 100}},
			}}, &imposed); err != nil {
				t.Fatal(err)
			}
			samples := [][2]int{{12, 247}, {50, 128}, {87, 8}, {92, 0}}
			if name == "rectangular" {
				samples = [][2]int{{1, 247}, {25, 125}, {49, 3}, {75, 130}}
			}
			for _, tc := range []struct {
				stage string
				data  []byte
			}{{"exported", output.Bytes()}, {"imposed", imposed.Bytes()}} {
				t.Run(tc.stage, func(t *testing.T) {
					if bytes.Contains(tc.data, []byte("/Subtype /Image")) || !bytes.Contains(tc.data, []byte("/SMask")) {
						t.Fatal("expected a PDF vector soft mask")
					}
					var raster bytes.Buffer
					if _, err := RenderPDFPagePNG(t.Context(), bytes.NewReader(tc.data), int64(len(tc.data)), &raster, 1, 72); err != nil {
						t.Fatal(err)
					}
					img, err := png.Decode(&raster)
					if err != nil {
						t.Fatal(err)
					}
					for _, sample := range samples {
						x, y, expected := 59, sample[0], sample[1]
						if name == "rotated linear" {
							x, y = 109-sample[0], 50
							if x < 20 || x >= 100 {
								expected = 0
							}
						}
						r, g, b, _ := img.At(x, y).RGBA()
						red, green, blue := int(r>>8), int(g>>8), int(b>>8)
						if red < expected-6 || red > expected+6 || green > 4 || red+blue < 250 {
							t.Errorf("pixel (%d,%d) = (%d,%d,%d), want red %d over blue", x, y, red, green, blue, expected)
						}
					}
				})
			}
		})
	}
}
