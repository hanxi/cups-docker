package docconvert

import (
	"bytes"
	"os"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
)

func TestLegacyWordEmbedsSubstitutionAndKeepsCJKSearchable(t *testing.T) {
	font, err := os.ReadFile("../cmd/server/assets/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	l, err := NewOfficeConverter(font, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	const regular = "Latin 中文"
	const bold = "Heavy"
	block := legacydoc.Block{
		Text: regular + bold, WidowControl: true,
		FontSizes: []legacydoc.FontSizeRun{
			{End: len(regular), Size: 12, Face: legacydoc.DejaVuSans},
			{End: len(regular + bold), Size: 12, Face: legacydoc.DejaVuSansBold},
		},
	}
	section := legacydoc.Section{Width: 190, Height: 150, Left: 20, Right: 20, Top: 20, Bottom: 20, Blocks: []legacydoc.Block{block}}
	if err := l.renderLegacyWord([]legacydoc.Section{section}, 1); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := l.write(&output); err != nil {
		t.Fatal(err)
	}
	doc, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	page, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"Latin": "DejaVuSans", "中文": "workbench", "Heavy": "DejaVuSans-Bold"}
	for _, item := range list.Items {
		run, ok := item.(*displaylist.TextRun)
		if !ok {
			continue
		}
		var text strings.Builder
		for _, glyph := range run.Glyphs {
			text.WriteString(glyph.Text)
		}
		word := strings.TrimSpace(text.String())
		family, expected := want[word]
		if !expected || run.Font == nil || !run.Font.Embedded || !strings.HasSuffix(run.Font.BaseFont, family) {
			t.Fatalf("unexpected PDF font for %q: %+v", word, run.Font)
		}
		delete(want, word)
	}
	if len(want) != 0 {
		t.Errorf("missing searchable text with embedded fonts: %v", want)
	}
}
