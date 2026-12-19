package docconvert

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/F31/go-pdf"
	"golang.org/x/image/font/gofont/goregular"
)

func TestPPTXHiddenSlidePrintSetting(t *testing.T) {
	for _, tc := range []struct {
		name, property string
		wantPages      int
		hideAll        bool
	}{
		{name: "default", wantPages: 1},
		{name: "excluded", property: "false", wantPages: 1},
		{name: "included", property: "1", wantPages: 2},
		{name: "all hidden", hideAll: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const pres = "http://schemas.openxmlformats.org/presentationml/2006/main"
			const rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
			const drawing = "http://schemas.openxmlformats.org/drawingml/2006/main"
			const packageRels = "http://schemas.openxmlformats.org/package/2006/relationships"
			relationships := `<Relationships xmlns="` + packageRels +
				`"><Relationship Id="first" Type="` + rel + `/slide" Target="slides/first.xml"/><Relationship Id="hidden" Type="` +
				rel + `/slide" Target="slides/hidden.xml"/>`
			archive := map[string]string{
				"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/></Types>`,
				"_rels/.rels":         `<Relationships xmlns="` + packageRels + `"><Relationship Id="ppt" Type="` + rel + `/officeDocument" Target="ppt/presentation.xml"/></Relationships>`,
				"ppt/presentation.xml": `<p:presentation xmlns:p="` + pres + `" xmlns:r="` + rel +
					`"><p:sldIdLst><p:sldId id="256" r:id="first"/><p:sldId id="257" r:id="hidden"/></p:sldIdLst><p:sldSz cx="9144000" cy="6858000"/></p:presentation>`,
			}
			if tc.property != "" {
				relationships += `<Relationship Id="properties" Type="` + rel + `/presProps" Target="settings.xml"/>`
				archive["ppt/settings.xml"] = `<p:presentationPr xmlns:p="` + pres + `"><p:prnPr hiddenSlides="` + tc.property + `"/></p:presentationPr>`
			}
			archive["ppt/_rels/presentation.xml.rels"] = relationships + "</Relationships>"
			first := `<p:sld xmlns:p="` + pres + `"><p:cSld><p:spTree/></p:cSld></p:sld>`
			if tc.hideAll {
				first = strings.Replace(first, "<p:sld ", `<p:sld show="false" `, 1)
			}
			archive["ppt/slides/first.xml"] = first
			archive["ppt/slides/hidden.xml"] = `<p:sld show="0" xmlns:p="` + pres + `" xmlns:a="` + drawing +
				`"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>Hidden text</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`
			input := officeTestArchive(t, archive)
			var output bytes.Buffer
			_, err := NewOfficeConverter(goregular.TTF, "").Convert(t.Context(), bytes.NewReader(input), int64(len(input)), &output, "pptx")
			if tc.wantPages == 0 {
				if err == nil || output.Len() != 0 {
					t.Fatal("all-hidden deck should fail without producing a PDF")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			document, err := pdf.Open(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer document.Close()
			if got := document.NumPages(); got != tc.wantPages {
				t.Fatalf("output has %d pages, want %d", got, tc.wantPages)
			}
			if tc.wantPages == 2 {
				page, err := document.Page(1)
				if err != nil {
					t.Fatal(err)
				}
				text, err := page.Text(t.Context())
				if err != nil || !strings.Contains(text.Text, "Hidden text") {
					t.Fatalf("included hidden slide lost searchable text: %v, %v", text, err)
				}
			}
		})
	}
}

func TestPPTXNestedGroupRetainsPaintOrderAndSearchableText(t *testing.T) {
	transform := func(attrs string, x, y, w, h int, children string) string {
		return fmt.Sprintf(`<a:xfrm %s><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/>%s</a:xfrm>`,
			attrs, x*emuPerPoint, y*emuPerPoint, w*emuPerPoint, h*emuPerPoint, children)
	}
	childBox := func(x, y, w, h int) string {
		return fmt.Sprintf(`<a:chOff x="%d" y="%d"/><a:chExt cx="%d" cy="%d"/>`,
			x*emuPerPoint, y*emuPerPoint, w*emuPerPoint, h*emuPerPoint)
	}
	shape := func(fill, transform, text string) string {
		return `<p:sp><p:spPr>` + transform + `<a:prstGeom prst="rect"/><a:solidFill><a:srgbClr val="` + fill + `"/></a:solidFill></p:spPr>` + text + `</p:sp>`
	}
	group := func(transform, contents string) string {
		return `<p:grpSp><p:grpSpPr>` + transform + `</p:grpSpPr>` + contents + `</p:grpSp>`
	}
	input := officeTestArchive(t, map[string]string{
		"ppt/slides/slide1.xml": `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree>` +
			shape("FF0000", transform("", 80, 80, 120, 100, ""), "") +
			group(transform("", 90, 90, 100, 80, childBox(10, 10, 100, 80)),
				group(transform(`rot="5400000" flipH="1"`, 20, 20, 80, 60, childBox(0, 0, 40, 30)),
					shape("00FF00", transform("", 0, 0, 40, 30, ""),
						`<p:txBody><a:p><a:r><a:rPr sz="800"/><a:t>Group</a:t></a:r></a:p></p:txBody>`))) +
			shape("0000FF", transform("", 130, 120, 20, 20, ""), "") +
			`</p:spTree></p:cSld></p:sld>`,
	})
	archive, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	converter := NewOfficeConverter(goregular.TTF, "")
	l, err := converter.newLayout(ctx, make(map[OfficeWarning]bool))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.pptSlide(map[string]*zip.File{archive.File[0].Name: archive.File[0]}, archive.File[0].Name, false, nil, pptTableStyleList{}); err != nil {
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
	extracted, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(strings.Fields(extracted.Text), ""), "Group") {
		t.Errorf("transformed text was not searchable: %q", extracted.Text)
	}
	images, err := page.Images(ctx)
	if err != nil || len(images) != 0 {
		t.Errorf("expected vector shapes, got %d images and error %v", len(images), err)
	}
	var preview bytes.Buffer
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), &preview, 1, 72); err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(&preview)
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		x, y int
		want color.RGBA
	}{{85, 85, color.RGBA{R: 255, A: 255}}, {120, 105, color.RGBA{G: 255, A: 255}}, {140, 130, color.RGBA{B: 255, A: 255}}, {111, 160, color.RGBA{G: 255, A: 255}}, {175, 120, color.RGBA{R: 255, A: 255}}} {
		if got := color.RGBAModel.Convert(image.At(sample.x, sample.y)); got != sample.want {
			t.Errorf("pixel %d,%d = %v, expected %v", sample.x, sample.y, got, sample.want)
		}
	}
}
