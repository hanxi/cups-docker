package docconvert

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"golang.org/x/image/font/gofont/goregular"
)

func TestWord6SectionTitleKeepsBothParagraphRules(t *testing.T) {
	source, err := os.ReadFile("testdata/legacy/Word6_sections2.doc")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	var output bytes.Buffer
	if _, err := NewOfficeConverter(goregular.TTF, "").Convert(ctx, bytes.NewReader(source), int64(len(source)), &output, "doc"); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if document.NumPages() != 2 {
		t.Fatalf("got %d pages, want 2", document.NumPages())
	}
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const title = "STATEMENT"
	var rules []float64
	var baseline float64
	var foundTitle bool
	for _, item := range list.Items {
		switch item := item.(type) {
		case *displaylist.Path:
			if item.Stroke != nil && len(item.Segments) == 2 &&
				math.Abs(item.Line.Width-.75) < .01 && item.Bounds.X1-item.Bounds.X0 > 350 {
				rules = append(rules, item.Bounds.Y0)
			}
		case *displaylist.TextRun:
			var text strings.Builder
			for _, glyph := range item.Glyphs {
				text.WriteString(glyph.Text)
			}
			if len(item.Glyphs) > 0 && strings.HasPrefix(text.String(), title) {
				baseline = item.Glyphs[0].Origin.Y
				foundTitle = true
			}
		}
	}
	if !foundTitle || len(rules) != 2 || min(rules[0], rules[1]) >= baseline || max(rules[0], rules[1]) <= baseline {
		t.Fatalf("want two vector rules around the searchable title, got rules %v and title baseline %.2f (found %t)", rules, baseline, foundTitle)
	}
}

func TestEarlyWordCorpusKeepsTitleAndFooterRulesAsVectors(t *testing.T) {
	source, err := os.ReadFile("testdata/legacy/newsslid.doc")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	var output bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.ConvertNamed(ctx, bytes.NewReader(source), int64(len(source)), &output, "doc", "newsslid.doc"); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	for i, widths := range [][]float64{{6}, {1.5, 2.25}} {
		page, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		list, err := page.DisplayList(ctx)
		if err != nil {
			t.Fatal(err)
		}
		rules := make(map[float64]bool)
		for _, item := range list.Items {
			if path, ok := item.(*displaylist.Path); ok && path.Stroke != nil &&
				len(path.Segments) == 2 && path.Bounds.X1-path.Bounds.X0 >= 440 {
				rules[path.Line.Width] = true
			}
		}
		for _, width := range widths {
			if !rules[width] {
				t.Errorf("page %d is missing its %.2f pt vector rule: %v", i+1, width, rules)
			}
		}
	}
}

func TestLegacyWordFooterPositionsMixedSizeTextAndPageFieldsAtTabStops(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, make(map[OfficeWarning]bool))
	if err != nil {
		t.Fatal(err)
	}
	const text = "Author\tPage\x02\tDate"
	section := legacydoc.Section{
		Width: 612, Height: 792, Left: 90, Right: 90, Top: 72, Bottom: 72,
		HeaderDistance: 36, FooterDistance: 36, Break: 2,
		Blocks: []legacydoc.Block{{Text: "Body"}},
	}
	section.Furniture[legacydoc.OddFooter] = []legacydoc.Block{{
		Text: text, DefaultTab: 36,
		Tabs: []legacydoc.TabStop{{Position: 4320, Alignment: legacydoc.TabCenter}, {Position: 8640, Alignment: legacydoc.TabRight}},
		FontSizes: []legacydoc.FontSizeRun{
			{End: len("Author\t"), Size: 9}, {End: len("Author\tPage\x02\t"), Size: 12}, {End: len(text), Size: 11},
		},
	}}
	if err := l.renderLegacyWord([]legacydoc.Section{section}, 1); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := l.write(&out); err != nil {
		t.Fatal(err)
	}
	doc, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	page, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	contents, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	positions := make(map[string][3]float64)
	for _, word := range contents.Words {
		if len(word.Chars) != 0 {
			positions[word.Text] = [3]float64{word.Bounds.X0, word.Bounds.X1, word.Chars[0].Origin.Y}
		}
	}
	author, number, date := positions["Author"], positions["Page1"], positions["Date"]
	if math.Abs(author[0]-90) > .5 || math.Abs((number[0]+number[1])/2-306) > .5 || math.Abs(date[1]-522) > .5 {
		t.Fatalf("unexpected tab positions: %+v", positions)
	}
	if math.Abs(author[2]-number[2]) > .001 || math.Abs(number[2]-date[2]) > .001 {
		t.Fatalf("tab fields do not share a baseline: %+v", positions)
	}
}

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
