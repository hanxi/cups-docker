package docconvert

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func TestScanPNGToPDFUsesScanResolution(t *testing.T) {
	ctx := context.Background()
	scan := image.NewGray16(image.Rect(0, 0, 300, 600))
	scan.SetGray16(25, 50, color.Gray16{Y: 0x5823})
	var input, output bytes.Buffer
	if err := png.Encode(&input, scan); err != nil {
		t.Fatal(err)
	}
	if err := ScanPNGToPDF(ctx, bytes.NewReader(input.Bytes()), int64(input.Len()), &output, 300); err != nil {
		t.Fatal(err)
	}
	dimensions, err := api.PageDims(ctx, bytes.NewReader(output.Bytes()), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(dimensions) != 1 || math.Abs(dimensions[0].Width-72) > 0.01 || math.Abs(dimensions[0].Height-144) > 0.01 {
		t.Fatalf("page dimensions = %v, want one 72 × 144 pt page", dimensions)
	}
}
