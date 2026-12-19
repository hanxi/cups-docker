package docconvert

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyWordWidowControlPageContents(t *testing.T) {
	for _, test := range []struct {
		name, filler string
		control      bool
		heading      bool
		body         string
		before       float64
		want         [][]string
	}{
		{
			name: "orphan moves with its paragraph", filler: "Fill one\nFill two\nFill three", control: true,
			body: "Line one\nLine two",
			want: [][]string{{"Fill one", "Fill two", "Fill three"}, {"Line one", "Line two"}},
		},
		{
			name: "disabled allows single lines", filler: "Fill one\nFill two\nFill three",
			body: "Line one\nLine two",
			want: [][]string{{"Fill one", "Fill two", "Fill three", "Line one"}, {"Line two"}},
		},
		{
			name: "widow moves with the previous line", filler: "Fill one", control: true,
			body: "Line one\nLine two\nLine three\nLine four",
			want: [][]string{{"Fill one", "Line one", "Line two"}, {"Line three", "Line four"}},
		},
		{
			name: "keep with next takes the first two lines", filler: "Fill one\nFill two", heading: true, control: true,
			body: "Line one\nLine two",
			want: [][]string{{"Fill one", "Fill two"}, {"Heading", "Line one", "Line two"}},
		},
		{
			name: "leading spacing does not create a blank page", control: true, before: 60,
			body: "Line one\nLine two",
			want: [][]string{{"Line one"}, {"Line two"}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var blocks []legacydoc.Block
			if test.filler != "" {
				blocks = append(blocks, legacydoc.Block{Text: test.filler})
			}
			if test.heading {
				blocks = append(blocks, legacydoc.Block{Text: "Heading", KeepWithNext: true})
			}
			blocks = append(blocks, legacydoc.Block{Text: test.body, WidowControl: test.control, BeforeSpacing: test.before})
			for i := range blocks {
				blocks[i].LineSpacing = legacydoc.LineSpacing{Amount: -400, Set: true}
			}
			ctx := t.Context()
			layout, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			section := legacydoc.Section{Width: 200, Height: 120, Left: 15, Right: 15, Top: 15, Bottom: 15, Blocks: blocks}
			if err := layout.renderLegacyWord([]legacydoc.Section{section}, len(test.want)); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := layout.write(&out); err != nil {
				t.Fatal(err)
			}
			document, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer document.Close()
			if document.NumPages() != len(test.want) {
				t.Fatalf("pages = %d, want %d", document.NumPages(), len(test.want))
			}
			for i, want := range test.want {
				page, err := document.Page(i)
				if err != nil {
					t.Fatal(err)
				}
				text, err := page.Text(ctx)
				if err != nil {
					t.Fatal(err)
				}
				lines := strings.Split(strings.TrimSpace(text.Text), "\n")
				if !slices.Equal(lines, want) {
					t.Errorf("page %d text = %q, want %q", i+1, lines, want)
				}
			}
		})
	}
}
