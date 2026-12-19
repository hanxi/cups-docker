package docconvert

import (
	"bytes"
	"os"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
)

func TestOfficePDFSupplementaryIdeographRemainsSearchable(t *testing.T) {
	font, err := os.ReadFile("../cmd/server/assets/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	const caption = "A\U00020087B"
	ctx := t.Context()
	layout, err := NewOfficeConverter(font, "").newLayout(ctx, make(map[OfficeWarning]bool))
	if err != nil {
		t.Fatal(err)
	}
	if err := layout.paragraph(caption, 12, 0); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := layout.write(&output); err != nil {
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
	text, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.Text, caption) {
		t.Errorf("expected searchable caption %q, got %q", caption, text.Text)
	}
}

func TestPPTXGothicFallbackKeepsMixedTextSearchable(t *testing.T) {
	font, err := os.ReadFile("../cmd/server/assets/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	const caption = "中文𐌲𐌿𐍄日本語"
	ctx := t.Context()
	warnings := make(map[OfficeWarning]bool)
	l, err := NewOfficeConverter(font, "").newLayout(ctx, warnings)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	if _, err := l.pptParagraphWithFallback(caption, 30, 20, 180, 100, 12, 15); err != nil {
		t.Fatal(err)
	}
	if warnings[OfficeMissingGlyphs] {
		t.Fatal("Gothic fallback did not cover the sample")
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
	text, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.Text, caption) {
		t.Errorf("expected searchable caption %q, got %q", caption, text.Text)
	}
}

func TestLegacyPPTFallbackGlyphRemainsSearchable(t *testing.T) {
	font, err := os.ReadFile("../cmd/server/assets/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	const caption = "A➔B"
	ctx := t.Context()
	warnings := make(map[OfficeWarning]bool)
	l, err := NewOfficeConverter(font, "").newLayout(ctx, warnings)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	if err := l.setFont(16); err != nil {
		t.Fatal(err)
	}
	if got := l.printableOfficeText(caption); got != "A□B" || !warnings[OfficeMissingGlyphs] {
		t.Fatalf("the primary-font path should still report missing glyphs, got %q and warnings %v", got, warnings)
	}
	delete(warnings, OfficeMissingGlyphs)
	printable := l.printableOfficeTextWithFallbackTabs(caption, false, true)
	if printable != caption {
		t.Fatalf("fallback glyph was replaced: got %q", printable)
	}
	lines, _, _, err := l.measureSlideTextRuns(printable, nil, officeLine{start: 0, end: len(printable)}, 16, legacyppt.TextColor{}, nil, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 3 || lines[1].font == legacydoc.DefaultFont {
		t.Fatalf("expected the missing symbol to use a fallback font, got %#v", lines)
	}
	if err := l.drawLegacyTextLines(lines, 0, 30, 30); err != nil {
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
	text, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.Text, caption) {
		t.Errorf("expected searchable caption %q, got %q", caption, text.Text)
	}
	if warnings[OfficeMissingGlyphs] {
		t.Error("fallback glyph was incorrectly reported missing")
	}
}

func TestOfficeRunFallbackGlyphRemainsSearchable(t *testing.T) {
	font, err := os.ReadFile("../cmd/server/assets/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	const caption = "A➔B"
	ctx := t.Context()
	warnings := make(map[OfficeWarning]bool)
	l, err := NewOfficeConverter(font, "").newLayout(ctx, warnings)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	var builder wordRunBuilder
	if err := l.appendWordText(&builder, caption, 16, legacydoc.DefaultFont); err != nil {
		t.Fatal(err)
	}
	if len(builder.runs) != 3 || builder.runs[1].face == legacydoc.DefaultFont {
		t.Fatalf("expected the symbol run to use a fallback font, got %#v", builder.runs)
	}
	lines, err := l.wordRunLines(builder.text(16), 200)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.drawWordRunLine(lines[0], 30, 30, 200, 20, ""); err != nil {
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
	text, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.Text, caption) {
		t.Errorf("expected searchable caption %q, got %q", caption, text.Text)
	}
	if warnings[OfficeMissingGlyphs] {
		t.Error("fallback glyph was incorrectly reported missing")
	}
}
