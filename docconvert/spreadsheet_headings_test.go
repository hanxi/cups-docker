package docconvert

import (
	"bytes"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyXLSPrintsHeadingsOnEveryVerticalAndHorizontalPage(t *testing.T) {
	input := biffPrintTitlesFixture("overThenDown", false, true, false)
	var output bytes.Buffer
	ctx := t.Context()
	if _, err := NewOfficeConverter(goregular.TTF, "").Convert(ctx, bytes.NewReader(input), int64(len(input)), &output, "xls"); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()

	want := [][]string{
		{"A", "C", "1", "3", "5", "ATOP", "CTOP", "ID3"},
		{"A", "D", "1", "3", "5", "ATOP", "DTOP", "ID3"},
		{"A", "C", "1", "6", "7", "8", "ATOP", "CTOP", "ID6"},
		{"A", "D", "1", "6", "7", "8", "ATOP", "DTOP", "ID6"},
	}
	if actual := document.NumPages(); actual != len(want) {
		t.Fatalf("%d pages, want %d", actual, len(want))
	}
	for i, required := range want {
		page, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		text, err := page.Text(ctx)
		if err != nil {
			t.Fatal(err)
		}
		count := make(map[string]int)
		for _, word := range strings.Fields(text.Text) {
			count[word]++
		}
		for _, word := range required {
			if count[word] != 1 {
				t.Errorf("page %d should print %q once, got %q", i+1, word, text.Text)
			}
		}
		for _, hidden := range []string{"B", "2", "4", "ID4"} {
			if count[hidden] != 0 {
				t.Errorf("page %d printed excluded %q: %q", i+1, hidden, text.Text)
			}
		}
	}
}
