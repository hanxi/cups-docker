package docconvert

import (
	"bytes"
	"fmt"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyWordPageFurnitureWithPageNumbers(t *testing.T) {
	ctx := t.Context()
	c := NewOfficeConverter(goregular.TTF, "")
	layout, err := c.newLayout(ctx, make(map[OfficeWarning]bool))
	if err != nil {
		t.Fatal(err)
	}
	section := legacydoc.Section{
		Width: 612, Height: 792, Left: 72, Right: 72, Top: 72, Bottom: 72,
		HeaderDistance: 36, FooterDistance: 36, Break: 2, FirstPage: true, FacingPages: true,
		Blocks: []legacydoc.Block{
			{Text: "Body one"},
			{Text: "Body two", PageBreakBefore: true},
			{Text: "Body three", PageBreakBefore: true},
		},
	}
	for slot, label := range map[int]string{
		legacydoc.FirstHeader: "First title",
		legacydoc.EvenHeader:  "Even title",
		legacydoc.OddHeader:   "Odd title",
	} {
		section.Furniture[slot] = []legacydoc.Block{{Text: label, Alignment: "right"}}
	}
	for _, slot := range []int{legacydoc.FirstFooter, legacydoc.EvenFooter, legacydoc.OddFooter} {
		section.Furniture[slot] = []legacydoc.Block{{Text: "Page \x02 of \x03", Alignment: "center"}}
	}
	if !needsWordPageCount([]legacydoc.Section{section}) {
		t.Fatal("expected NUMPAGES to request pagination")
	}
	if err := layout.renderLegacyWord([]legacydoc.Section{section}, 3); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := layout.write(&output); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if document.NumPages() != 3 {
		t.Fatalf("expected 3 pages, got %d", document.NumPages())
	}
	for i, body := range []string{"Body one", "Body two", "Body three"} {
		p, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		extracted, err := p.Text(ctx)
		if err != nil {
			t.Fatal(err)
		}
		header := []string{"First title", "Even title", "Odd title"}[i]
		footer := fmt.Sprintf("Page %d of 3", i+1)
		baselines := make(map[string]float64)
		for _, line := range extracted.Lines {
			baselines[line.Text] = line.Y
		}
		top, hasHeader := baselines[header]
		middle, hasBody := baselines[body]
		bottom, hasFooter := baselines[footer]
		if !hasHeader || !hasBody || !hasFooter || (top-middle)*(middle-bottom) <= 0 {
			t.Errorf("page %d expected header, body and footer from top to bottom, got %#v", i+1, baselines)
		}
	}
}
