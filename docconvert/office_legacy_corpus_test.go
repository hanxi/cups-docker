package docconvert

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
)

func TestLegacyOfficeCorpusConvertsSearchableOrVisiblePDF(t *testing.T) {
	font, err := os.ReadFile("../cmd/server/assets/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	converter := NewOfficeConverter(font, "")

	tests := []struct {
		file         string
		searchable   string
		minTextChars int
		pages        int
	}{
		{file: "Word6.doc", searchable: "quick brown fox"},
		{file: "Word95.doc", searchable: "Paragraph 2"},
		{file: "SampleDoc.doc", searchable: "I am a test document"},
		{file: "Lists.doc", searchable: "different lists"},
		{file: "PngPicture.doc", searchable: "quick brown fox"},
		{file: "testEXCEL_3.xls", searchable: "California"},
		{file: "testEXCEL_4.xls", searchable: "Year 2000"},
		{file: "testEXCEL_5.xls", minTextChars: 1},
		{file: "testEXCEL_95.xls", minTextChars: 1},
		{file: "SampleSS.xls", searchable: "Test spreadsheet"},
		{file: "SimpleChart.xls", searchable: "1/1/2000"},
		{file: "SimpleWithImages.xls"},
		{file: "SimpleWithPrintArea.xls", searchable: "hi this is some text"},
		{file: "PPT95.ppt", minTextChars: 1},
		{file: "SampleShow.ppt", searchable: "Title of the first slide"},
		{file: "basic_test_ppt_file.ppt", searchable: "This is a test title"},
		{file: "bullets.ppt", searchable: "text placeholder"},
		{file: "pictures.ppt"},
		{file: "PowerPoint4.pp40.ppt", searchable: "COMMUNITY ORGANISATIONS", pages: 87},
	}

	for _, test := range tests {
		t.Run(test.file, func(t *testing.T) {
			ctx := t.Context()
			path := filepath.Join("testdata", "legacy", test.file)
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			format := strings.TrimPrefix(filepath.Ext(test.file), ".")
			var output bytes.Buffer
			if _, err := converter.ConvertNamed(ctx, bytes.NewReader(source), int64(len(source)), &output, format, test.file); err != nil {
				t.Fatalf("convert %s: %v", test.file, err)
			}

			document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
			if err != nil {
				t.Fatalf("open converted PDF: %v", err)
			}
			defer document.Close()
			if document.NumPages() < 1 {
				t.Fatal("converted PDF has no pages")
			}
			if test.pages != 0 && document.NumPages() != test.pages {
				t.Errorf("expected %d pages, got %d", test.pages, document.NumPages())
			}

			var searchable strings.Builder
			for pageNumber := 0; pageNumber < document.NumPages(); pageNumber++ {
				page, err := document.Page(pageNumber)
				if err != nil {
					t.Fatalf("open PDF page %d: %v", pageNumber+1, err)
				}
				text, err := page.Text(ctx)
				if err != nil {
					t.Fatalf("extract PDF page %d text: %v", pageNumber+1, err)
				}
				searchable.WriteString(text.Text)
			}
			if test.searchable != "" && !strings.Contains(searchable.String(), test.searchable) {
				t.Errorf("searchable PDF text does not contain %q; got %q", test.searchable, searchable.String())
			}
			if got := len(strings.TrimSpace(searchable.String())); got < test.minTextChars {
				t.Errorf("expected at least %d searchable text characters, got %d", test.minTextChars, got)
			}

			var rendered bytes.Buffer
			if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), &rendered, 1, 36); err != nil {
				t.Fatalf("render first PDF page: %v", err)
			}
			image, err := png.Decode(&rendered)
			if err != nil {
				t.Fatalf("decode rendered PDF page: %v", err)
			}
			if !hasVisiblePixels(image) {
				t.Fatal("first PDF page rendered entirely white")
			}
		})
	}
}

func hasVisiblePixels(img image.Image) bool {
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			if a != 0 && (r < 0xffff || g < 0xffff || b < 0xffff) {
				return true
			}
		}
	}
	return false
}
