package docconvert

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"golang.org/x/image/font/gofont/goregular"
)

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
