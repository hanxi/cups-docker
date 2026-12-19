package docconvert

import (
	"archive/zip"
	"bytes"
	"image/png"
	"strings"
	"testing"

	"github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"golang.org/x/image/font/gofont/goregular"
)

func TestPPTXTableThemeFromSlideMasterAndCustomStyles(t *testing.T) {
	const drawing = "http://schemas.openxmlformats.org/drawingml/2006/main"
	const presentation = "http://schemas.openxmlformats.org/presentationml/2006/main"
	const rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	const packageRel = "http://schemas.openxmlformats.org/package/2006/relationships"
	relationships := func(kindTarget ...string) string {
		data := `<Relationships xmlns="` + packageRel + `">`
		for i := 0; i < len(kindTarget); i += 2 {
			data += `<Relationship Id="` + kindTarget[i] + `" Type="` + rel + "/" + kindTarget[i] +
				`" Target="` + kindTarget[i+1] + `"/>`
		}
		return data + "</Relationships>"
	}
	cell := func(text, props string) string {
		return `<a:tc><a:txBody><a:p><a:r><a:rPr sz="1000"/><a:t>` + text + `</a:t></a:r></a:p></a:txBody><a:tcPr>` + props + `</a:tcPr></a:tc>`
	}
	const row = `<a:tr h="508000">`
	input := officeTestArchive(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/></Types>`,
		"_rels/.rels":         relationships("officeDocument", "ppt/presentation.xml"),
		"ppt/presentation.xml": `<p:presentation xmlns:p="` + presentation + `" xmlns:r="` + rel +
			`"><p:sldIdLst><p:sldId id="256" r:id="slide"/></p:sldIdLst><p:sldSz cx="2540000" cy="2540000"/></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": relationships("slide", "slides/slide.xml", "tableStyles", "styles/custom.xml"),
		"ppt/slides/slide.xml": `<p:sld xmlns:p="` + presentation + `" xmlns:a="` + drawing + `"><p:cSld><p:spTree>
<p:graphicFrame><p:xfrm><a:off x="254000" y="254000"/><a:ext cx="2032000" cy="1524000"/></p:xfrm><a:graphic><a:graphicData><a:tbl>
<a:tblPr firstRow="1" bandRow="1">
<a:gradFill><a:gsLst><a:gs pos="0"><a:srgbClr val="000000"/></a:gs><a:gs pos="100000"><a:srgbClr val="FFFFFF"/></a:gs></a:gsLst><a:lin ang="0"/></a:gradFill>
<a:tableStyleId>{Custom}</a:tableStyleId></a:tblPr>
<a:tblGrid><a:gridCol w="1016000"/><a:gridCol w="1016000"/></a:tblGrid>` +
			row + cell("Heading", "") + cell("Clear", "<a:noFill/>") + "</a:tr>" +
			row + cell("Banded", "") + cell("Override", `<a:solidFill><a:srgbClr val="22AA22"/></a:solidFill>`) + "</a:tr>" +
			row + cell("Base", "") + cell("Last", "") + "</a:tr>" +
			`</a:tbl></a:graphicData></a:graphic></p:graphicFrame></p:spTree></p:cSld><p:clrMapOvr><a:overrideClrMapping accent1="accent2"/></p:clrMapOvr></p:sld>`,
		"ppt/slides/_rels/slide.xml.rels":   relationships("slideLayout", "../layouts/layout.xml"),
		"ppt/layouts/layout.xml":            `<p:sldLayout xmlns:p="` + presentation + `"/>`,
		"ppt/layouts/_rels/layout.xml.rels": relationships("slideMaster", "../masters/master.xml"),
		"ppt/masters/master.xml":            `<p:sldMaster xmlns:p="` + presentation + `"><p:clrMap accent1="accent1"/></p:sldMaster>`,
		"ppt/masters/_rels/master.xml.rels": relationships("theme", "../themes/custom.xml"),
		"ppt/themes/custom.xml": `<a:theme xmlns:a="` + drawing + `"><a:themeElements>
<a:clrScheme><a:accent1><a:srgbClr val="FF0000"/></a:accent1><a:accent2><a:srgbClr val="0000FF"/></a:accent2><a:lt1><a:sysClr val="window" lastClr="FFFFFF"/></a:lt1></a:clrScheme>
<a:fmtScheme><a:fillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:fillStyleLst>
<a:lnStyleLst><a:ln w="25400"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln></a:lnStyleLst></a:fmtScheme>
</a:themeElements></a:theme>`,
		"ppt/styles/custom.xml": `<a:tblStyleLst xmlns:a="` + drawing + `"><a:tblStyle styleId="{custom}">
<a:wholeTbl><a:tcStyle><a:tcBdr><a:left><a:lnRef idx="1"><a:schemeClr val="accent1"/></a:lnRef></a:left></a:tcBdr>
<a:fill><a:solidFill><a:srgbClr val="EEEEEE"/></a:solidFill></a:fill></a:tcStyle></a:wholeTbl>
<a:band1H><a:tcStyle><a:fill><a:solidFill><a:schemeClr val="accent1"><a:tint val="50000"/></a:schemeClr></a:solidFill></a:fill></a:tcStyle></a:band1H>
<a:firstRow><a:tcTxStyle><a:schemeClr val="bg1"/></a:tcTxStyle><a:tcStyle><a:fillRef idx="1"><a:schemeClr val="accent1"/></a:fillRef></a:tcStyle></a:firstRow>
</a:tblStyle></a:tblStyleLst>`,
	})
	ctx := t.Context()
	var output bytes.Buffer
	_, err := NewOfficeConverter(goregular.TTF, "").Convert(ctx, bytes.NewReader(input), int64(len(input)), &output, "pptx")
	if err != nil {
		t.Fatal(err)
	}
	var rendered bytes.Buffer
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), &rendered, 1, 72); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&rendered)
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		x, y int
		want [3]int
	}{
		{60, 45, [3]int{0, 0, 255}}, {20, 80, [3]int{0, 0, 255}},
		{140, 45, [3]int{192, 192, 192}}, {60, 85, [3]int{128, 128, 255}},
		{140, 85, [3]int{34, 170, 34}}, {60, 125, [3]int{238, 238, 238}},
	} {
		r, g, b, _ := img.At(sample.x, sample.y).RGBA()
		got := [3]int{int(r >> 8), int(g >> 8), int(b >> 8)}
		if !closeRGB(got, sample.want) {
			t.Errorf("pixel (%d,%d) = %v, want %v", sample.x, sample.y, got, sample.want)
		}
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	text, err := page.Text(ctx)
	if err != nil || !strings.Contains(text.Text, "Heading") {
		t.Fatalf("themed heading must be searchable: %v, %v", text, err)
	}
}

func TestPPTXTableWrapsStyledRunsAndKeepsSearchableText(t *testing.T) {
	const drawing = "http://schemas.openxmlformats.org/drawingml/2006/main"
	const presentation = "http://schemas.openxmlformats.org/presentationml/2006/main"
	const relationships = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	const source = `<p:sld xmlns:p="` + presentation + `" xmlns:a="` + drawing + `"><p:cSld><p:spTree>
<p:graphicFrame><p:xfrm><a:off x="254000" y="254000"/><a:ext cx="762000" cy="127000"/></p:xfrm><a:graphic><a:graphicData><a:tbl>
<a:tblGrid><a:gridCol w="762000"/></a:tblGrid><a:tr h="127000"><a:tc><a:txBody><a:p>
<a:pPr><a:defRPr sz="1000" b="1"><a:solidFill><a:srgbClr val="008000"/></a:solidFill></a:defRPr></a:pPr>
<a:r><a:t>Small </a:t></a:r>
<a:r><a:rPr sz="2200" b="0" i="1"><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:rPr><a:t>Wide</a:t></a:r>
<a:br/><a:fld><a:rPr i="1"><a:solidFill><a:srgbClr val="B00000"/></a:solidFill></a:rPr><a:t>Tail</a:t></a:fld>
</a:p></a:txBody><a:tcPr marL="0" marR="0" marT="0" marB="0"/></a:tc></a:tr>
</a:tbl></a:graphicData></a:graphic></p:graphicFrame></p:spTree></p:cSld></p:sld>`
	const slideName = "ppt/slides/slide.xml"
	input := officeTestArchive(t, map[string]string{
		slideName:             source,
		"ppt/theme/theme.xml": `<a:theme xmlns:a="` + drawing + `"><a:themeElements><a:clrScheme><a:accent1><a:srgbClr val="0000C0"/></a:accent1></a:clrScheme></a:themeElements></a:theme>`,
	})
	archive, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]*zip.File)
	for _, part := range archive.File {
		files[part.Name] = part
	}
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, make(map[OfficeWarning]bool))
	if err != nil {
		t.Fatal(err)
	}
	deck := map[string]packageTarget{"theme": {path: "ppt/theme/theme.xml", kind: relationships + "/theme"}}
	if err := l.pptSlide(files, slideName, false, deck, pptTableStyleList{}); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := l.write(&output); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	text, err := page.Text(ctx)
	if err != nil || strings.Join(strings.Fields(text.Text), " ") != "Small Wide Tail" {
		t.Fatalf("table text changed: %q, %v", text.Text, err)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]struct {
		font string
		size float64
	}{
		"Small": {"DejaVuSans-Bold", 10},
		"Wide":  {"DejaVuSans-Oblique", 22},
		"Tail":  {"DejaVuSans-BoldOblique", 10},
	}
	for _, item := range list.Items {
		run, ok := item.(*displaylist.TextRun)
		if !ok {
			continue
		}
		var content strings.Builder
		for _, glyph := range run.Glyphs {
			content.WriteString(glyph.Text)
		}
		word := strings.TrimSpace(content.String())
		want, known := expected[word]
		if !known {
			continue
		}
		if run.Font == nil || !strings.HasSuffix(run.Font.BaseFont, want.font) || run.Size != want.size {
			t.Errorf("%s font or size changed: font %v, size %g", word, run.Font, run.Size)
		}
		delete(expected, word)
	}
	if len(expected) != 0 {
		t.Fatalf("missing styled PDF text runs: %v", expected)
	}
	var rendered bytes.Buffer
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), &rendered, 1, 144); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&rendered)
	if err != nil {
		t.Fatal(err)
	}
	colors := [3][3]int{{0, 128, 0}, {0, 0, 192}, {176, 0, 0}}
	top, bottom := [3]int{180, 180, 180}, [3]int{}
	for y := 40; y < 180; y++ {
		for x := 40; x < 160; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			got := [3]int{int(r >> 8), int(g >> 8), int(b >> 8)}
			for i, want := range colors {
				if closeRGB(got, want) {
					top[i], bottom[i] = min(top[i], y), max(bottom[i], y)
				}
			}
		}
	}
	if bottom[0] == 0 || bottom[1] == 0 || bottom[2] == 0 {
		t.Fatalf("missing inherited, scheme, or explicit run color: %v %v", top, bottom)
	}
	if top[1] <= bottom[0] || top[2] <= bottom[1] ||
		bottom[1]-top[1] <= max(bottom[0]-top[0], bottom[2]-top[2]) {
		t.Errorf("mixed-size text should wrap to separate lines and preserve height: %v %v", top, bottom)
	}
}

func closeRGB(got, want [3]int) bool {
	for i, value := range got {
		if delta := value - want[i]; delta < -1 || delta > 1 {
			return false
		}
	}
	return true
}
