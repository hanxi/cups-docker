package docconvert

import (
	"bytes"
	"context"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func TestPDFRepairAndImagePreparationKeepPrintedPageGeometry(t *testing.T) {
	const caption = "Searchable caption"
	source := makeImpositionPDF(t, caption, func(_ context.Context, _ *model.Context, page types.Dict) {
		page.Update("CropBox", types.NewNumberArray(10, 20, 260, 180))
		page.Update("Rotate", types.Integer(90))
	})
	ctx := t.Context()
	var repaired, rasterized bytes.Buffer
	if err := RepairPDF(ctx, bytes.NewReader(source), &repaired); err != nil {
		t.Fatal(err)
	}
	if count, err := RasterizePDF(ctx, bytes.NewReader(source), int64(len(source)), &rasterized); err != nil || count != 1 {
		t.Fatalf("rasterized %d pages, err = %v", count, err)
	}
	for _, output := range []struct {
		name       string
		data       []byte
		imageCount int
	}{
		{"repair", repaired.Bytes(), 0},
		{"image", rasterized.Bytes(), 1},
	} {
		t.Run(output.name, func(t *testing.T) {
			doc, err := pdf.Open(ctx, bytes.NewReader(output.data), int64(len(output.data)))
			if err != nil {
				t.Fatal(err)
			}
			defer doc.Close()
			if doc.NumPages() != 1 {
				t.Fatalf("got %d pages, want 1", doc.NumPages())
			}
			page, err := doc.Page(0)
			if err != nil {
				t.Fatal(err)
			}
			if width, height := page.Size(); width != 160 || height != 250 {
				t.Errorf("got %.2f × %.2f pt, want 160 × 250 pt", width, height)
			}
			text, err := page.Text(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if output.imageCount == 0 && !strings.Contains(text.Text, caption) {
				t.Errorf("repaired PDF lost the searchable caption: %q", text.Text)
			}
			if output.imageCount == 1 && strings.TrimSpace(text.Text) != "" {
				t.Errorf("image PDF has a text layer: %q", text.Text)
			}
			if images, err := page.Images(ctx); err != nil || len(images) != output.imageCount {
				t.Errorf("got %d images, want %d, err = %v", len(images), output.imageCount, err)
			}
			list, err := page.DisplayList(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var hasVectorPath bool
			for _, item := range list.Items {
				if _, ok := item.(*displaylist.Path); ok {
					hasVectorPath = true
					break
				}
			}
			if hasVectorPath != (output.imageCount == 0) {
				t.Errorf("vector path present = %t, want %t", hasVectorPath, output.imageCount == 0)
			}
		})
	}
}
