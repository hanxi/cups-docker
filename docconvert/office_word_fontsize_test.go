package docconvert

import (
	"bytes"
	"math"
	"os"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyWordKeepsSavedTextColors(t *testing.T) {
	tests := []struct {
		file string
		page int
		want map[string]uint32
		size float64
	}{
		{"Word95.doc", 0, map[string]uint32{"RED": 0xff0000, "BLUE BOLD": 0x0000ff, "text in it.": 0}, 12},
		{"SampleDoc.doc", 1, map[string]uint32{"It’s also in blue": 0x548dd4}, 16},
	}
	for _, test := range tests {
		t.Run(test.file, func(t *testing.T) {
			ctx := t.Context()
			source, err := os.ReadFile("testdata/legacy/" + test.file)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			converter := NewOfficeConverter(goregular.TTF, "")
			if _, err := converter.ConvertNamed(ctx, bytes.NewReader(source), int64(len(source)), &output, "doc", test.file); err != nil {
				t.Fatal(err)
			}
			document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer document.Close()
			page, err := document.Page(test.page)
			if err != nil {
				t.Fatal(err)
			}
			list, err := page.DisplayList(ctx)
			if err != nil {
				t.Fatal(err)
			}
			got := make(map[string]uint32)
			for _, item := range list.Items {
				run, ok := item.(*displaylist.TextRun)
				if !ok {
					continue
				}
				var text strings.Builder
				for _, glyph := range run.Glyphs {
					text.WriteString(glyph.Text)
				}
				rgb := run.Fill.RGBA
				label := strings.TrimSpace(text.String())
				got[label] = uint32(math.Round(255*rgb[0]))<<16 |
					uint32(math.Round(255*rgb[1]))<<8 | uint32(math.Round(255*rgb[2]))
				if _, expected := test.want[label]; expected && math.Abs(run.Size-test.size) > .01 {
					t.Errorf("%q size = %g pt, want %g pt", label, run.Size, test.size)
				}
			}
			for label, want := range test.want {
				if color, found := got[label]; !found || color != want {
					t.Errorf("%q PDF color = #%06x (found %t), want #%06x", label, color, found, want)
				}
			}
		})
	}
}

func TestWordMixedSizesWrapUsingSharedBaseline(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	block := legacydoc.Block{Text: "Tiny Huge Tail", FontSizes: []legacydoc.FontSizeRun{
		{End: 5, Size: 10}, {End: 10, Size: 25}, {End: 14, Size: 20},
	}}
	sections := []legacydoc.Section{{
		Width: 140, Height: 200, Left: 20, Right: 20, Top: 20, Bottom: 20, Blocks: []legacydoc.Block{block},
	}}
	if err := l.renderLegacyWord(sections, 1); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := l.write(&out); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	runs := make(map[string]*displaylist.TextRun)
	for _, item := range list.Items {
		if run, ok := item.(*displaylist.TextRun); ok {
			var text strings.Builder
			for _, glyph := range run.Glyphs {
				text.WriteString(glyph.Text)
			}
			runs[strings.TrimSpace(text.String())] = run
		}
	}
	tiny, huge, tail := runs["Tiny"], runs["Huge"], runs["Tail"]
	if tiny == nil || huge == nil || tail == nil {
		t.Fatalf("expected all three searchable runs: %v", runs)
	}
	if tiny.Size != 10 || huge.Size != 25 || tail.Size != 20 {
		t.Fatalf("font sizes = %g, %g and %g", tiny.Size, huge.Size, tail.Size)
	}
	first, second, third := tiny.Glyphs[0].Origin, huge.Glyphs[0].Origin, tail.Glyphs[0].Origin
	if math.Abs(first.Y-second.Y) > .01 || math.Abs(first.X-third.X) > .01 ||
		math.Abs(first.Y-third.Y) < 20 || second.X <= first.X {
		t.Fatalf("mixed runs share the wrong baselines: %v, %v, %v", first, second, third)
	}
}

func TestWordBodyAndTableUseTheirOwnFontSizes(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections := []legacydoc.Section{{
		Width: 200, Height: 200, Left: 20, Right: 20, Top: 20, Bottom: 20,
		Blocks: []legacydoc.Block{
			{Text: "Large", FontSize: 24},
			{Text: "Body", FontSize: 14},
			{Cells: [][]legacydoc.Block{{{Text: "Small", FontSize: 9}}}, CellEdges: []int{0, 2000}},
			{Text: "Default"},
		},
	}}
	if err := l.renderLegacyWord(sections, 1); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := l.write(&out); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[string]float64{}
	for _, item := range list.Items {
		if run, ok := item.(*displaylist.TextRun); ok {
			var text strings.Builder
			for _, glyph := range run.Glyphs {
				text.WriteString(glyph.Text)
			}
			sizes[text.String()] = run.Size
		}
	}
	for text, want := range map[string]float64{"Large": 24, "Body": 14, "Small": 9, "Default": 11} {
		if got := sizes[text]; got != want {
			t.Errorf("%q uses %g pt, want %g pt", text, got, want)
		}
	}
}
