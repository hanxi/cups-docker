package docconvert

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
)

func TestOfficeCorpusConvertsSearchableOrVisiblePDF(t *testing.T) {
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
		sheetArtwork bool
	}{
		{file: "word2.doc", searchable: "PARTICIPANTS LIST", pages: 4},
		{file: "newsslid.doc", pages: 13, searchable: "•"},
		{file: "Word6.doc", searchable: "quick brown fox"},
		{file: "Word95.doc", searchable: "Paragraph 2"},
		{file: "SampleDoc.doc", searchable: "I am a test document"},
		{file: "Lists.doc", searchable: "different lists"},
		{file: "PngPicture.doc", searchable: "quick brown fox"},
		{file: "Word6_sections2.doc", pages: 2, minTextChars: 1},
		{file: "simple-table.doc", pages: 1, minTextChars: 1},
		{file: "table-merges.doc", pages: 1, minTextChars: 1},
		{file: "footnote.doc", pages: 1, minTextChars: 1},
		{file: "FloatingPictures.doc", pages: 8, minTextChars: 1},
		{file: "testEXCEL_3.xls", searchable: "California", pages: 2},
		{file: "testEXCEL_4.xls", searchable: "Examination Management Information", pages: 9},
		{file: "testEXCEL_5.xls", minTextChars: 1},
		{file: "testEXCEL_95.xls", minTextChars: 1},
		{file: "SampleSS.xls", searchable: "Test spreadsheet"},
		{file: "reviews.xls", pages: 12, searchable: "Reference"},
		{file: "SimpleChart.xls", searchable: "1/1/2000"},
		{file: "44010-TwoCharts.xls", pages: 3, minTextChars: 1},
		{file: "SimpleScatterChart.xls", minTextChars: 1},
		{file: "testArraysAndTables.xls", pages: 1, minTextChars: 1},
		{file: "SimpleWithImages.xls"},
		{file: "SimpleWithPrintArea.xls", searchable: "hi this is some text"},
		{file: "PPT95.ppt", minTextChars: 1},
		{file: "SampleShow.ppt", searchable: "Title of the first slide"},
		{file: "basic_test_ppt_file.ppt", searchable: "This is a test title"},
		{file: "bullets.ppt", searchable: "text placeholder"},
		{file: "pictures.ppt"},
		{file: "PowerPoint4.pp40.ppt", searchable: "COMMUNITY ORGANISATIONS", pages: 87},
		{file: "ecdl-paris.ppt", pages: 16, minTextChars: 1},
		{file: "unc-oxford.ppt", pages: 38, searchable: "Chris Rusbridge: Electronic Libraries Program (eLib)"},
		{file: "ecdl-paris2001.ppt", pages: 16, searchable: "JISC Digital Library initiatives"},
		{file: "unc-oxford2001.ppt", pages: 38, searchable: "Chris Rusbridge"},
		{file: "WithMaster.ppt", pages: 2, minTextChars: 1},
		{file: "backgrounds.ppt", pages: 4},
		{file: "table_test.ppt", pages: 1},
		{file: "bug55902-mixedFontChineseCharacters.ppt", pages: 1, searchable: "𠮟"},
		{file: "SampleDoc.docx", searchable: "I am a test document", pages: 2},
		{file: "SimpleHeadThreeColFoot.docx", searchable: "FooterMiddle", pages: 2},
		{file: "TestTableCellAlign.docx", searchable: "Top Center Bottom", pages: 1},
		{file: "SampleSS.xlsx", searchable: "Test spreadsheet", pages: 2},
		{file: "WithChartSheet.xlsx", searchable: "80000000", pages: 9},
		{file: "picture-and-shape-same-size.xlsx", searchable: "exact same size", pages: 1, sheetArtwork: true},
		{file: "SampleShow.pptx", searchable: "Title of the first slide", pages: 2},
		{file: "bar-chart.pptx", searchable: "4th Qtr", pages: 1},
		{file: "table-with-theme.pptx", searchable: "Abc", pages: 1},
		{file: "hello.ofd", searchable: "Hello, World!", pages: 1},
		{file: "multi-doc.ofd", searchable: "文档体 B", pages: 2},
		{file: "shading.ofd", searchable: "AxialShd", pages: 5},
	}

	for _, test := range tests {
		t.Run(test.file, func(t *testing.T) {
			ctx := t.Context()
			format := strings.TrimPrefix(filepath.Ext(test.file), ".")
			folder := "office"
			switch format {
			case "doc", "xls", "ppt":
				folder = "legacy"
			}
			path := filepath.Join("testdata", folder, test.file)
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if format == "ofd" {
				_, err = ConvertOFDWithFallbackFont(ctx, bytes.NewReader(source), int64(len(source)), &output, font)
			} else {
				_, err = converter.ConvertNamed(ctx, bytes.NewReader(source), int64(len(source)), &output, format, test.file)
			}
			if err != nil {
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
				if test.sheetArtwork && pageNumber == 0 {
					display, err := page.DisplayList(ctx)
					if err != nil {
						t.Fatal(err)
					}
					shape, pictureAboveShape := false, false
					for _, item := range display.Items {
						switch item := item.(type) {
						case *displaylist.Path:
							if item.Fill != nil {
								c := item.Fill.RGBA
								shape = shape || math.Abs(c[0]-0x72/255.0) < .01 &&
									math.Abs(c[1]-0x9f/255.0) < .01 && math.Abs(c[2]-0xcf/255.0) < .01
							}
						case *displaylist.Image:
							pictureAboveShape = pictureAboveShape || shape
						}
					}
					if !pictureAboveShape {
						t.Error("expected the embedded picture painted over the blue vector shape")
					}
				}
				text, err := page.Text(ctx)
				if err != nil {
					t.Fatalf("extract PDF page %d text: %v", pageNumber+1, err)
				}
				searchable.WriteString(text.Text)
			}
			extracted := searchable.String()
			expected, actual := test.searchable, extracted
			if folder == "office" {
				// PDF text extraction may infer spaces from positions, even inside a word.
				expected = strings.Join(strings.Fields(expected), "")
				actual = strings.Join(strings.Fields(actual), "")
			}
			if !strings.Contains(actual, expected) {
				t.Errorf("searchable PDF text does not contain %q; got %q", test.searchable, extracted)
			}
			if got := len(strings.TrimSpace(extracted)); got < test.minTextChars {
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
