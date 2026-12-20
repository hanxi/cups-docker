package docconvert

import (
	"math"
	"strings"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"golang.org/x/image/font/gofont/goregular"
)

func TestWordListTabAndHangingIndentOnContinuation(t *testing.T) {
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(t.Context(), map[OfficeWarning]bool{})
	if err != nil {
		t.Fatal(err)
	}
	block := legacydoc.Block{
		Text: "1.\tFirst line followed by words that wrap", FontSize: 12,
		DefaultTab: 36, Tabs: []legacydoc.TabStop{{Position: 720}},
		FirstIndent: 12, LeftIndent: 36,
	}
	text, err := l.prepareWordRuns(block, 12, nil)
	if err != nil {
		t.Fatal(err)
	}
	lines, err := l.wordRunLines(text, 126)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) < 2 {
		t.Fatalf("list item did not wrap: %+v", lines)
	}
	var x float64
	for _, fragment := range lines[0].fragments {
		if strings.HasPrefix(fragment.text, "First") {
			break
		}
		x += fragment.advance
	}
	if math.Abs(x-36) > .01 || lines[0].fragments[0].advance != 12 || lines[1].fragments[0].advance != 36 {
		t.Fatalf("unexpected list positions: first text %f, lines %+v", x, lines)
	}
}
