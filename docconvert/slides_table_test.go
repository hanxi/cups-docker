package docconvert

import (
	"archive/zip"
	"bytes"
	"errors"
	"image/png"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"golang.org/x/image/font/gofont/goregular"
)

func TestPPTXTableKeepsMergedTextAndVectorCellArtwork(t *testing.T) {
	const slideXML = `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree>
<p:graphicFrame><p:xfrm><a:off x="254000" y="254000"/><a:ext cx="3302000" cy="1397000"/></p:xfrm>
<a:graphic><a:graphicData><a:tbl>
<a:tblGrid><a:gridCol w="1016000"/><a:gridCol w="1016000"/><a:gridCol w="1270000"/></a:tblGrid>
<a:tr h="0">
  <a:tc gridSpan="2" rowSpan="2"><a:txBody><a:p><a:r><a:rPr sz="1000"/><a:t>Merged heading</a:t></a:r></a:p></a:txBody>
    <a:tcPr marT="0" marB="0" anchor="ctr"><a:lnL w="25400"><a:solidFill><a:srgbClr val="AA0000"/></a:solidFill></a:lnL><a:solidFill><a:srgbClr val="22AA22"/></a:solidFill></a:tcPr></a:tc>
  <a:tc hMerge="1" rowSpan="2"><a:txBody><a:p><a:r><a:t>Hidden continuation</a:t></a:r></a:p></a:txBody></a:tc>
  <a:tc><a:txBody><a:lstStyle><a:lvl1pPr><a:buAutoNum type="arabicParenR" startAt="6"/></a:lvl1pPr></a:lstStyle><a:p><a:r><a:rPr sz="1000"/><a:t>First right</a:t></a:r></a:p></a:txBody><a:tcPr marT="0" marB="0"/></a:tc>
</a:tr>
<a:tr h="0">
  <a:tc vMerge="1" gridSpan="2"/><a:tc hMerge="1" vMerge="1"/>
  <a:tc><a:txBody><a:lstStyle><a:lvl1pPr><a:buAutoNum type="arabicParenR" startAt="6"/></a:lvl1pPr></a:lstStyle><a:p><a:r><a:rPr sz="1000"/><a:t>Second right</a:t></a:r></a:p></a:txBody><a:tcPr marT="0" marB="0"/></a:tc>
</a:tr>
<a:tr h="762000">
  <a:tc><a:txBody><a:p><a:r><a:rPr sz="1000"/><a:t>Last left</a:t></a:r></a:p></a:txBody></a:tc><a:tc/>
  <a:tc><a:txBody><a:p><a:r><a:rPr sz="1000"/><a:t>UP</a:t></a:r><a:br/><a:r><a:t>END</a:t></a:r></a:p></a:txBody><a:tcPr vert="vert270"/></a:tc>
</a:tr>
</a:tbl></a:graphicData></a:graphic></p:graphicFrame></p:spTree></p:cSld></p:sld>`
	render := func(source string) ([]byte, error) {
		ctx := t.Context()
		input := officeTestArchive(t, map[string]string{"ppt/slides/slide1.xml": source})
		reader, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
		if err != nil {
			return nil, err
		}
		l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, make(map[OfficeWarning]bool))
		if err != nil {
			return nil, err
		}
		slide := reader.File[0]
		if err := l.pptSlide(map[string]*zip.File{slide.Name: slide}, slide.Name, false, nil, pptTableStyleList{}); err != nil {
			return nil, err
		}
		var output bytes.Buffer
		err = l.write(&output)
		return output.Bytes(), err
	}
	data, err := render(slideXML)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	document, err := pdf.Open(ctx, bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	text, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Merged heading", "First right", "Second right", "Last left", "UP", "END"} {
		if strings.Count(text.Text, want) != 1 {
			t.Errorf("expected %q once in %q", want, text.Text)
		}
	}
	if strings.Contains(text.Text, "Hidden continuation") {
		t.Errorf("printed text from a merged continuation: %q", text.Text)
	}
	if strings.Count(text.Text, "6)") != 2 {
		t.Errorf("expected numbering to start independently in each cell: %q", text.Text)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	vectorPaths := 0
	rotated := false
	for _, item := range list.Items {
		if _, ok := item.(*displaylist.Path); ok {
			vectorPaths++
		}
		if run, ok := item.(*displaylist.TextRun); ok && len(run.Glyphs) == 2 && run.Glyphs[0].Text+run.Glyphs[1].Text == "UP" {
			rotated = run.Glyphs[0].Origin.X == run.Glyphs[1].Origin.X && run.Glyphs[1].Origin.Y < run.Glyphs[0].Origin.Y
		}
	}
	if vectorPaths < 2 {
		t.Fatalf("expected vector paths for the cell fill and border, got %d", vectorPaths)
	}
	if !rotated {
		t.Error("vert270 cell text must advance upward")
	}
	var rendered bytes.Buffer
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(data), int64(len(data)), &rendered, 1, 72); err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(&rendered)
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		x, y    int
		r, g, b int
	}{
		{60, 62, 0x22, 0xaa, 0x22}, // Fill extends through the second row.
		{20, 62, 0xaa, 0x00, 0x00}, // Left border extends through both rows.
		{185, 62, 0xff, 0xff, 0xff},
	} {
		r, g, b, _ := image.At(sample.x, sample.y).RGBA()
		dr, dg, db := int(r>>8)-sample.r, int(g>>8)-sample.g, int(b>>8)-sample.b
		// Renderer color conversion may round a channel by one byte.
		if min(dr, dg, db) < -1 || max(dr, dg, db) > 1 {
			t.Errorf("pixel (%d, %d) = #%02x%02x%02x", sample.x, sample.y, r>>8, g>>8, b>>8)
		}
	}
	invalid := strings.Replace(slideXML, `gridSpan="2" rowSpan="2"`, `gridSpan="4" rowSpan="2"`, 1)
	if _, err := render(invalid); !errors.Is(err, ErrInvalidOfficeDocument) {
		t.Errorf("out-of-bounds merge returned %v", err)
	}
}
