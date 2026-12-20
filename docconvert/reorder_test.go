package docconvert

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/phpdave11/gofpdf"
)

func TestReverseEvenPDF(t *testing.T) {
	for _, tc := range []struct {
		total int
		order []int
	}{
		{1, []int{0}},
		{2, []int{2}},
		{5, []int{0, 4, 2}},
		{6, []int{6, 4, 2}},
	} {
		t.Run(fmt.Sprint(tc.total), func(t *testing.T) {
			source := gofpdf.New("P", "mm", "Letter", "")
			for n := 1; n <= tc.total; n++ {
				source.AddPage()
				source.SetFont("Helvetica", "", 14)
				source.Text(20, 20, fmt.Sprintf("Original page %d", n))
				source.Rect(20, 25, 15, 10, "D")
			}
			var input, output bytes.Buffer
			if err := source.Output(&input); err != nil {
				t.Fatal(err)
			}
			if err := ReverseEvenPDF(t.Context(), bytes.NewReader(input.Bytes()), &output, 297, 210); err != nil {
				t.Fatal(err)
			}
			doc, err := pdf.Open(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer doc.Close()
			if doc.NumPages() != len(tc.order) {
				t.Fatalf("page count = %d, want %d", doc.NumPages(), len(tc.order))
			}
			for i, expected := range tc.order {
				page, err := doc.Page(i)
				if err != nil {
					t.Fatal(err)
				}
				text, err := page.Text(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				if expected == 0 {
					if strings.TrimSpace(text.Text) != "" {
						t.Errorf("blank sheet contains %q", text.Text)
					}
					w, h := page.Size()
					if math.Abs(w-297*72/25.4) > 0.1 || math.Abs(h-210*72/25.4) > 0.1 {
						t.Errorf("incorrect blank sheet paper box: %g × %g", w, h)
					}
				} else {
					if want := fmt.Sprintf("Original page %d", expected); !strings.Contains(text.Text, want) {
						t.Errorf("page %d text = %q, want %q", i+1, text.Text, want)
					}
					foundPath := false
					if err := page.Walk(t.Context(), func(item displaylist.Item) error {
						if _, ok := item.(*displaylist.Path); ok {
							foundPath = true
						}
						return nil
					}); err != nil {
						t.Fatal(err)
					}
					if !foundPath {
						t.Errorf("page %d is missing vector artwork", i+1)
					}
				}
			}
		})
	}
}
