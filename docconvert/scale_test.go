package docconvert

import (
	"bytes"
	"context"
	"image/color"
	"image/png"
	"strings"

	pdf "github.com/F31/go-pdf"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/signintech/gopdf"
	"golang.org/x/image/font/gofont/goregular"
)

func TestScaleAndRepairPDFPreserveTextAndPageBox(t *testing.T) {
	ctx := t.Context()
	var input gopdf.GoPdf
	input.Start(gopdf.Config{PageSize: gopdf.Rect{W: 720, H: 540}})
	if err := input.AddTTFFontData("Go", goregular.TTF); err != nil {
		t.Fatal(err)
	}
	input.AddPage()
	if err := input.SetFont("Go", "", 12); err != nil {
		t.Fatal(err)
	}
	if err := input.Cell(nil, "Searchable text"); err != nil {
		t.Fatal(err)
	}
	var original, scaled, repaired bytes.Buffer
	if _, err := input.WriteTo(&original); err != nil {
		t.Fatal(err)
	}
	if err := ScalePDF(ctx, bytes.NewReader(original.Bytes()), &scaled, 50); err != nil {
		t.Fatal(err)
	}
	if err := RepairPDF(ctx, bytes.NewReader(scaled.Bytes()), &repaired); err != nil {
		t.Fatal(err)
	}

	readPage := func(data []byte) ([]byte, float64, float64) {
		t.Helper()
		doc, err := api.ReadValidateAndOptimize(ctx, bytes.NewReader(data), model.NewStatelessConfiguration(), nil)
		if err != nil {
			t.Fatal(err)
		}
		page, _, inherited, err := doc.PageDict(ctx, 1, false)
		if err != nil {
			t.Fatal(err)
		}
		content, err := doc.PageContent(page, 1)
		if err != nil {
			t.Fatal(err)
		}
		return content, inherited.MediaBox.Width(), inherited.MediaBox.Height()
	}
	before, _, _ := readPage(original.Bytes())
	after, width, height := readPage(repaired.Bytes())
	if width != 720 || height != 540 {
		t.Fatalf("page dimensions changed to %.2f × %.2f", width, height)
	}
	if !bytes.Contains(after, []byte("0.50000000 0 0 0.50000000 180.00000000 135.00000000 cm")) {
		t.Errorf("missing centered scale transform: %s", after)
	}
	if !bytes.Contains(after, before) {
		t.Errorf("original text operations changed: %s", after)
	}
}

func TestScalePDFIncludesPrintableStampAsVector(t *testing.T) {
	source := makeImpositionPDF(t, "Searchable text", func(_ context.Context, doc *model.Context, page types.Dict) {
		addTestAppearance(t, doc, page, "Printable stamp")
	})
	ctx := t.Context()
	var scaled bytes.Buffer
	if err := ScalePDF(ctx, bytes.NewReader(source), &scaled, 50); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(scaled.Bytes()), int64(scaled.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	text, err := page.Text(ctx)
	if err != nil || !strings.Contains(text.Text, "Searchable text") {
		t.Fatalf("scaled text unavailable: %q, %v", text.Text, err)
	}
	images, err := page.Images(ctx)
	if err != nil || len(images) != 0 {
		t.Fatalf("expected a vector stamp, got %d images and error %v", len(images), err)
	}
	var preview bytes.Buffer
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(scaled.Bytes()), int64(scaled.Len()), &preview, 1, 72); err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(&preview)
	if err != nil {
		t.Fatal(err)
	}
	if got := color.RGBAModel.Convert(image.At(170, 80)); got != (color.RGBA{B: 255, A: 255}) {
		t.Errorf("scaled stamp is missing at its new position: %v", got)
	}
	if got := color.RGBAModel.Convert(image.At(200, 60)); got != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Errorf("original stamp position should be empty: %v", got)
	}
}
