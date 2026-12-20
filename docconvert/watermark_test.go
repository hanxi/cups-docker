package docconvert

import (
	"bytes"
	"os"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/phpdave11/gofpdf"
)

func TestWatermarkPDFPreservesPageText(t *testing.T) {
	font, err := os.ReadFile("../cmd/server/assets/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	source := gofpdf.New("P", "mm", "A4", "")
	source.AddPage()
	source.SetFont("Helvetica", "", 14)
	source.Text(20, 20, "Source text")
	source.Rect(20, 30, 25, 30, "D")
	var input, output bytes.Buffer
	if err := source.Output(&input); err != nil {
		t.Fatal(err)
	}
	if err := WatermarkPDF(t.Context(), bytes.NewReader(input.Bytes()), &output, "内部资料", font); err != nil {
		t.Fatal(err)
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
	text, err := page.Text(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.Text, "Source text") || !strings.Contains(text.Text, "内部资料") {
		t.Errorf("PDF text did not retain the source and watermark: %q", text.Text)
	}
}
