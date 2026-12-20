package docconvert

import (
	"archive/zip"
	"bytes"
	"os"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"golang.org/x/image/font/gofont/goregular"
)

func TestPowerPointLatinApostropheUsesProportionalGlyph(t *testing.T) {
	font, err := os.ReadFile("../cmd/server/assets/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	converter := NewOfficeConverter(font, "")
	for _, fixture := range []struct {
		format, path string
	}{
		{"ppt", "testdata/legacy/SampleShow.ppt"},
		{"pptx", "testdata/office/SampleShow.pptx"},
	} {
		t.Run(fixture.format, func(t *testing.T) {
			source, err := os.ReadFile(fixture.path)
			if err != nil {
				t.Fatal(err)
			}
			ctx := t.Context()
			var output bytes.Buffer
			if _, err := converter.Convert(ctx, bytes.NewReader(source), int64(len(source)), &output, fixture.format); err != nil {
				t.Fatal(err)
			}
			doc, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer doc.Close()
			page, err := doc.Page(1)
			if err != nil {
				t.Fatal(err)
			}
			text, err := page.Text(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(strings.Fields(text.Text), " "), "They’re fun, aren’t they?") {
				t.Fatalf("contractions do not remain searchable: %q", text.Text)
			}
			list, err := page.DisplayList(ctx)
			if err != nil {
				t.Fatal(err)
			}
			quotes := 0
			for _, item := range list.Items {
				run, ok := item.(*displaylist.TextRun)
				if !ok {
					continue
				}
				for _, glyph := range run.Glyphs {
					if glyph.Text == "’" {
						quotes++
						if glyph.Advance <= 0 || glyph.Advance >= run.Size*.5 {
							t.Errorf("apostrophe advance %.2f pt at %.2f pt size", glyph.Advance, run.Size)
						}
					}
				}
			}
			if quotes != 2 {
				t.Errorf("got %d searchable apostrophes, want 2", quotes)
			}
		})
	}

	layout, err := converter.newLayout(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := layout.slideGlyphFace("中’文", len("中"), '’', legacydoc.DefaultFont); got != legacydoc.DefaultFont {
		t.Errorf("CJK apostrophe uses font %v, want bundled CJK font", got)
	}
	proportional, err := NewOfficeConverter(goregular.TTF, "").newLayout(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := proportional.slideGlyphFace("aren’t", len("aren"), '’', legacydoc.DefaultFont); got != legacydoc.DefaultFont {
		t.Errorf("apostrophe uses font %v, want the existing proportional font", got)
	}
}

func TestPPTXShapeAutoFitPreservesTextInZeroHeightShape(t *testing.T) {
	const last = "Last paragraph in the auto-fit shape"
	input := officeTestArchive(t, map[string]string{
		"ppt/slides/slide1.xml": `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
<p:cSld><p:spTree><p:sp>
<p:spPr><a:xfrm><a:off x="508000" y="254000"/><a:ext cx="4318000" cy="0"/></a:xfrm></p:spPr>
<p:txBody><a:bodyPr tIns="76200" lIns="0" wrap="none"><a:spAutoFit/></a:bodyPr>` +
			strings.Repeat(`<a:p><a:r><a:rPr sz="1200"/><a:t>Earlier paragraph</a:t></a:r></a:p>`, 18) +
			`<a:p><a:r><a:rPr sz="1200"/><a:t>` + last + `</a:t></a:r></a:p></p:txBody>
</p:sp></p:spTree></p:cSld></p:sld>`,
	})
	archive, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, make(map[OfficeWarning]bool))
	if err != nil {
		t.Fatal(err)
	}
	slide := archive.File[0]
	if err := l.pptSlide(map[string]*zip.File{slide.Name: slide}, slide.Name, false, nil, pptTableStyleList{}); err != nil {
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
	text, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.Text, last) || strings.Count(text.Text, "Earlier paragraph") != 18 {
		t.Errorf("auto-fit clipped text: %q", text.Text)
	}
}

func TestPPTXPlaceholderInheritsListStyleAndBounds(t *testing.T) {
	const slideName = "ppt/slides/slide1.xml"
	input := officeTestArchive(t, map[string]string{
		slideName: `<sld><cSld><spTree><sp><nvSpPr><nvPr><ph idx="1"/></nvPr></nvSpPr><spPr/>
<txBody><bodyPr/><lstStyle><lvl2pPr><buChar char="◦"/></lvl2pPr></lstStyle>
<p><r><t>Inherited bullet</t></r><br/><r><t>Continuation of the same item</t></r></p>
<p><pPr lvl="1"/><r><t>Bullet from slide</t></r></p>
<p><pPr><buNone/></pPr><r><t>No bullet here</t></r></p>
<p><pPr lvl="2"><buAutoNum type="arabicPeriod" startAt="3"/></pPr><r><t>First numbered item</t></r></p>
<p><pPr lvl="2"/><r><t>Second numbered item</t></r></p>
</txBody></sp></spTree></cSld></sld>`,
		"ppt/slides/_rels/slide1.xml.rels": `<Relationships><Relationship Id="layout" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/layout.xml"/></Relationships>`,
		"ppt/slideLayouts/layout.xml": `<sldLayout><cSld><spTree><sp><nvSpPr><nvPr><ph idx="1"/></nvPr></nvSpPr>
<spPr><xfrm><off x="1270000" y="1270000"/><ext cx="3810000" cy="2540000"/></xfrm></spPr>
<txBody><lstStyle><lvl1pPr marL="254000" indent="-254000"/><lvl2pPr><buChar char="◆"/></lvl2pPr></lstStyle><p><r><t>Layout prompt</t></r></p></txBody>
</sp></spTree></cSld></sldLayout>`,
		"ppt/slideLayouts/_rels/layout.xml.rels": `<Relationships><Relationship Id="master" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/master.xml"/></Relationships>`,
		"ppt/slideMasters/master.xml": `<sldMaster><txStyles><bodyStyle>
<lvl1pPr><buChar char="•"/><defRPr sz="1200"/></lvl1pPr>
<lvl2pPr><buChar char="○"/><defRPr sz="1000"/></lvl2pPr>
<lvl3pPr marL="381000" indent="-254000"><buAutoNum type="arabicPeriod" startAt="3"/><defRPr sz="1000"/></lvl3pPr>
</bodyStyle></txStyles></sldMaster>`,
	})
	archive, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]*zip.File)
	for _, file := range archive.File {
		files[file.Name] = file
	}
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, make(map[OfficeWarning]bool))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.pptSlide(files, slideName, false, nil, pptTableStyleList{}); err != nil {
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
	text, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(text.Text, "•") != 1 || strings.Count(text.Text, "◦") != 1 ||
		strings.ContainsAny(text.Text, "○◆") || strings.Contains(text.Text, "Layout prompt") ||
		!strings.Contains(text.Text, "No bullet here") || !strings.Contains(text.Text, "3.") ||
		!strings.Contains(text.Text, "4.") || !strings.Contains(text.Text, "Second numbered item") {
		t.Fatalf("unexpected placeholder text: %q", text.Text)
	}
	if text.Bounds.X0 < 106 || text.Bounds.X0 > 110 {
		t.Fatalf("expected text at the layout placeholder's x position, got %+v", text.Bounds)
	}
	var first, continuation float64
	for _, word := range text.Words {
		switch word.Text {
		case "Inherited":
			first = word.Bounds.X0
		case "Continuation":
			continuation = word.Bounds.X0
		}
	}
	if first < 126 || first > 130 || continuation < first-.1 || continuation > first+.1 {
		t.Fatalf("unexpected hanging indent at %.2f and %.2f", first, continuation)
	}
}
