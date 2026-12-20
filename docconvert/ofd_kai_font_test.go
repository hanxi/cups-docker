package docconvert

import (
	"math"
	"os"
	"testing"

	"github.com/zc310/ofd/pkg/reader"
)

func TestOFDKaiFallbackFitsPositionedLatinText(t *testing.T) {
	source, err := os.Open("testdata/office/hello.ofd")
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	doc, err := reader.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	font, err := os.ReadFile("../cmd/server/assets/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	if err := useOFDFallback(t.Context(), doc, font); err != nil {
		t.Fatal(err)
	}
	runs, err := doc.Text(0)
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range runs {
		if run.Text != "Hello, World!" {
			continue
		}
		if run.FontFamily != "KaiTi" {
			t.Fatalf("title fallback font = %q, want KaiTi", run.FontFamily)
		}
		if len(run.Glyphs) != len(run.Text) {
			t.Fatalf("title has %d glyphs, want %d", len(run.Glyphs), len(run.Text))
		}
		for index, glyph := range run.Glyphs[:len(run.Glyphs)-1] {
			advance := run.Glyphs[index+1].X - glyph.X
			if math.Abs(advance-9) > 0.01 || glyph.Width > advance+0.01 {
				t.Errorf("glyph %q width = %.3f mm, advance = %.3f mm", glyph.Text, glyph.Width, advance)
			}
		}
		return
	}
	t.Fatalf("title is missing from %d searchable text runs", len(runs))
}
