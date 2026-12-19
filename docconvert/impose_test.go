package docconvert

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"github.com/signintech/gopdf"
	"golang.org/x/image/font/gofont/goregular"
)

func makeImpositionPDF(t *testing.T, caption string, edit func(context.Context, *model.Context, types.Dict)) []byte {
	t.Helper()
	var original gopdf.GoPdf
	original.Start(gopdf.Config{PageSize: gopdf.Rect{W: 300, H: 200}})
	if err := original.AddTTFFontData("Go", goregular.TTF); err != nil {
		t.Fatal(err)
	}
	original.AddPage()
	if err := original.SetFont("Go", "", 18); err != nil {
		t.Fatal(err)
	}
	original.SetXY(90, 65)
	if err := original.Cell(nil, caption); err != nil {
		t.Fatal(err)
	}
	original.SetFillColor(255, 0, 0)
	original.RectFromUpperLeftWithStyle(20, 40, 70, 40, "F")
	var data bytes.Buffer
	if _, err := original.WriteTo(&data); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	conf := model.NewStatelessConfiguration()
	conf.WriteObjectStream, conf.WriteXRefStream = true, true
	doc, err := api.ReadValidateAndOptimize(ctx, bytes.NewReader(data.Bytes()), conf, nil)
	if err != nil {
		t.Fatal(err)
	}
	page, _, _, err := doc.PageDict(ctx, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(ctx, doc, page)
	}
	data.Reset()
	if err := api.WriteContext(ctx, doc, &data); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func addTestAppearance(t *testing.T, doc *model.Context, page types.Dict, caption string) {
	t.Helper()
	stream, err := doc.NewStreamDictForBuf([]byte("0 0 1 rg 0 0 10 10 re f\n"))
	if err != nil {
		t.Fatal(err)
	}
	stream.Update("Type", types.Name("XObject"))
	stream.Update("Subtype", types.Name("Form"))
	stream.Update("BBox", types.NewNumberArray(0, 0, 10, 10))
	stream.Update("Matrix", types.NewNumberArray(0, 1, -1, 0, 12, 7))
	stream.Update("Resources", types.NewDict())
	if err := stream.Encode(); err != nil {
		t.Fatal(err)
	}
	ref, err := doc.IndRefForNewObject(*stream)
	if err != nil {
		t.Fatal(err)
	}
	note, err := doc.IndRefForNewObject(types.Dict{
		"Type": types.Name("Annot"), "Subtype": types.Name("Stamp"),
		"F": types.Integer(4), "Rect": types.NewNumberArray(175, 110, 215, 150),
		"AP": types.Dict{"N": *ref}, "Contents": types.StringLiteral(caption),
	})
	if err != nil {
		t.Fatal(err)
	}
	page.Update("Annots", types.Array{*note})
}

func TestImposePDFKeepsTextCropRotationAndPrintableAppearance(t *testing.T) {
	first := makeImpositionPDF(t, "Top source", func(_ context.Context, _ *model.Context, page types.Dict) {
		page.Update("CropBox", types.NewNumberArray(60, 20, 260, 180))
		page.Update("Rotate", types.Integer(90))
	})
	second := makeImpositionPDF(t, "Bottom source", func(_ context.Context, doc *model.Context, page types.Dict) {
		addTestAppearance(t, doc, page, "Printable blue stamp")
	})
	sheet := PDFSheet{Width: 300, Height: 400, Pages: []PDFPlacement{
		{Source: 0, Page: 1, X: 50, Y: 0, Width: 200, Height: 200},
		{Source: 1, Page: 1, X: 0, Y: 200, Width: 300, Height: 200},
	}}
	ctx := t.Context()
	var output bytes.Buffer
	if err := ImposePDF(ctx, []io.ReadSeeker{bytes.NewReader(first), bytes.NewReader(second)}, []PDFSheet{sheet}, &output); err != nil {
		t.Fatal(err)
	}
	doc, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	page, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	text, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if text := strings.Join(strings.Fields(text.Text), " "); !strings.Contains(text, "Top source") || !strings.Contains(text, "Bottom source") {
		t.Errorf("lost searchable text in imposition: %q", text)
	}
	images, err := page.Images(ctx)
	if err != nil || len(images) != 0 {
		t.Errorf("expected vector sources and appearance, got %d images and %v", len(images), err)
	}
	var bitmap bytes.Buffer
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), &bitmap, 1, 72); err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(&bitmap)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		x, y int
		want color.RGBA
	}{
		{190, 260, color.RGBA{B: 255, A: 255}},                // printable appearance
		{40, 260, color.RGBA{R: 255, A: 255}},                 // original page graphics
		{180, 15, color.RGBA{R: 255, A: 255}},                 // portion of the cropped, rotated rectangle
		{230, 15, color.RGBA{R: 255, G: 255, B: 255, A: 255}}, // outside original rectangle
	} {
		if got := color.RGBAModel.Convert(image.At(p.x, p.y)); got != p.want {
			t.Errorf("pixel (%d,%d) = %v, want %v", p.x, p.y, got, p.want)
		}
	}
}

func TestImposePDFFailsWithoutPrintableAppearance(t *testing.T) {
	source := makeImpositionPDF(t, "Keep source text", func(_ context.Context, doc *model.Context, page types.Dict) {
		annot, err := doc.IndRefForNewObject(types.Dict{
			"Type": types.Name("Annot"), "Subtype": types.Name("Stamp"),
			"Rect": types.NewNumberArray(10, 10, 50, 50), "F": types.Integer(4),
		})
		if err != nil {
			t.Fatal(err)
		}
		page.Update("Annots", types.Array{*annot})
	})
	sheets := []PDFSheet{{Width: 300, Height: 200, Pages: []PDFPlacement{{Page: 1, Width: 300, Height: 200}}}}
	var output bytes.Buffer
	err := ImposePDF(t.Context(), []io.ReadSeeker{bytes.NewReader(source)}, sheets, &output)
	if !errors.Is(err, ErrUnsupportedPrintAppearance) || output.Len() != 0 {
		t.Fatalf("expected preparation error before writing a print PDF, got %v and %d output bytes", err, output.Len())
	}
}
