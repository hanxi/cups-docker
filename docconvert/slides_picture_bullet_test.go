package docconvert

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"golang.org/x/image/font/gofont/goregular"
)

func TestPPTXPictureBulletEMFRemainsVector(t *testing.T) {
	le := binary.LittleEndian
	emf := make([]byte, 88)
	le.PutUint32(emf, 1) // EMR_HEADER
	le.PutUint32(emf[4:], uint32(len(emf)))
	le.PutUint32(emf[16:], 95)
	le.PutUint32(emf[20:], 47)
	copy(emf[40:], " EMF")
	le.PutUint32(emf[44:], 0x10000)
	le.PutUint32(emf[52:], 3)
	le.PutUint32(emf[72:], 96)
	le.PutUint32(emf[76:], 96)
	le.PutUint32(emf[80:], 25)
	le.PutUint32(emf[84:], 25)
	for _, value := range []uint32{43, 24, 8, 8, 88, 40, 14, 20, 0, 0, 20} { // Rectangle, EOF
		emf = le.AppendUint32(emf, value)
	}
	le.PutUint32(emf[48:], uint32(len(emf)))

	input := officeTestArchive(t, map[string]string{"ppt/media/bullet.emf": string(emf)})
	archive, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	l := &layout{ctx: ctx}
	bullet, _, err := l.loadPPTBulletImage(archive.File[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(bullet.image.vector) == 0 || math.Abs(bullet.aspect-2) > .01 {
		t.Fatalf("expected a 2:1 vector marker, got aspect %.2f and %d vector bytes", bullet.aspect, len(bullet.image.vector))
	}
}

func TestPPTXPictureBulletsUseOwningPart(t *testing.T) {
	pngBullet := func(w, h int, c color.RGBA) string {
		t.Helper()
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				img.SetRGBA(x, y, c)
			}
		}
		var out bytes.Buffer
		if err := png.Encode(&out, img); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	const bullet = `<a:buBlip><a:blip r:embed="image1"/></a:buBlip>`
	const relNS = `http://schemas.openxmlformats.org/officeDocument/2006/relationships`
	input := officeTestArchive(t, map[string]string{
		"[Content_Types].xml":             `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/></Types>`,
		"_rels/.rels":                     `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="p" Type="` + relNS + `/officeDocument" Target="ppt/presentation.xml"/></Relationships>`,
		"ppt/presentation.xml":            `<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="` + relNS + `"><p:sldIdLst><p:sldId id="256" r:id="s"/></p:sldIdLst><p:sldSz cx="9144000" cy="6858000"/></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships><Relationship Id="s" Type="` + relNS + `/slide" Target="slides/slide1.xml"/></Relationships>`,
		"ppt/slides/slide1.xml": `<sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="` + relNS + `"><cSld><spTree><sp><nvSpPr><nvPr><ph idx="1"/></nvPr></nvSpPr>
<spPr><a:xfrm><a:off x="254000" y="254000"/><a:ext cx="5080000" cy="2540000"/></a:xfrm></spPr>
<txBody><bodyPr/>
<a:p><a:r><a:t>Inherited layout image</a:t></a:r><a:br/><a:r><a:t>Continuation without a second image</a:t></a:r></a:p>
<a:p><a:pPr><a:buSzPts val="800"/>` + bullet + `</a:pPr><a:r><a:t>Slide image</a:t></a:r></a:p>
<a:p><a:pPr lvl="1"/><a:r><a:t>Inherited master vector</a:t></a:r></a:p>
<a:p><a:pPr><a:buBlip><a:blip r:link="external"/></a:buBlip></a:pPr><a:r><a:t>External marker</a:t></a:r></a:p>
<a:p><a:pPr><a:buNone/></a:pPr><a:r><a:t>Explicitly unmarked</a:t></a:r></a:p>
</txBody></sp>
<graphicFrame><xfrm><a:off x="254000" y="3048000"/><a:ext cx="5080000" cy="635000"/></xfrm>
<a:graphic><a:graphicData><a:tbl><a:tblGrid><a:gridCol w="5080000"/></a:tblGrid>
<a:tr h="635000"><a:tc><a:txBody><a:bodyPr/><a:lstStyle><a:lvl1pPr><a:buSzPts val="1000"/>` + bullet + `</a:lvl1pPr></a:lstStyle><a:p><a:r><a:t>Table cell image</a:t></a:r></a:p></a:txBody><a:tcPr/></a:tc></a:tr>
</a:tbl></a:graphicData></a:graphic></graphicFrame>
</spTree></cSld></sld>`,
		"ppt/slides/_rels/slide1.xml.rels": `<Relationships><Relationship Id="layout" Type="` + relNS + `/slideLayout" Target="../slideLayouts/layout.xml"/><Relationship Id="image1" Type="` + relNS + `/image" Target="../media/slide.png"/><Relationship Id="external" Type="` + relNS + `/image" TargetMode="External" Target="https://example.com/image.png"/></Relationships>`,
		"ppt/slideLayouts/layout.xml": `<sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="` + relNS + `"><cSld><spTree><sp><nvSpPr><nvPr><ph idx="1"/></nvPr></nvSpPr><txBody>
<a:lstStyle><a:lvl1pPr marL="381000" indent="-381000"><a:buSzPct val="50000"/>` + bullet + `<a:defRPr sz="1200"/></a:lvl1pPr></a:lstStyle></txBody></sp></spTree></cSld></sldLayout>`,
		"ppt/slideLayouts/_rels/layout.xml.rels": `<Relationships><Relationship Id="master" Type="` + relNS + `/slideMaster" Target="../slideMasters/master.xml"/><Relationship Id="image1" Type="` + relNS + `/image" Target="../media/layout.png"/></Relationships>`,
		"ppt/slideMasters/master.xml":            `<sldMaster xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="` + relNS + `"><txStyles><bodyStyle><a:lvl2pPr marL="635000" indent="-254000">` + bullet + `<a:defRPr sz="1200"/></a:lvl2pPr></bodyStyle></txStyles></sldMaster>`,
		"ppt/slideMasters/_rels/master.xml.rels": `<Relationships><Relationship Id="image1" Type="` + relNS + `/image" Target="../media/master.wmf"/></Relationships>`,
		"ppt/media/layout.png":                   pngBullet(12, 6, color.RGBA{R: 255, A: 255}),
		"ppt/media/slide.png":                    pngBullet(4, 8, color.RGBA{B: 255, A: 255}),
		"ppt/media/master.wmf":                   string(pptBulletTestWMF()),
	})
	ctx := t.Context()
	var out bytes.Buffer
	warnings, err := NewOfficeConverter(goregular.TTF, "").Convert(ctx, bytes.NewReader(input), int64(len(input)), &out, "pptx")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(warnings, OfficeExternalImages) {
		t.Errorf("missing warning for external picture: %v", warnings)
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
	for _, phrase := range []string{"Inherited layout image", "Continuation without a second image", "Slide image", "Inherited master vector", "External marker", "Explicitly unmarked", "Table cell image"} {
		if !strings.Contains(text.Text, phrase) {
			t.Fatalf("missing searchable text %q in %q", phrase, text.Text)
		}
	}
	if strings.Count(text.Text, "•") != 1 {
		t.Errorf("expected one fallback marker for the external picture: %q", text.Text)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var markerImages []displaylist.Rect
	var vectorPaths int
	for _, item := range list.Items {
		switch item := item.(type) {
		case *displaylist.Image:
			markerImages = append(markerImages, item.Bounds)
		case *displaylist.Path:
			vectorPaths++
		}
	}
	if len(markerImages) != 3 || vectorPaths == 0 {
		t.Fatalf("want three bitmap markers and a vector marker, got %d bitmap markers and %d paths", len(markerImages), vectorPaths)
	}
	for i, size := range [][2]float64{{12, 6}, {4, 8}, {5, 10}} {
		bounds := markerImages[i]
		if math.Abs(bounds.X1-bounds.X0-size[0]) > .05 || math.Abs(bounds.Y1-bounds.Y0-size[1]) > .05 {
			t.Errorf("marker %d = %+v, expected %g × %g pt", i, bounds, size[0], size[1])
		}
	}
}

func pptBulletTestWMF() []byte {
	le := binary.LittleEndian
	wmf := make([]byte, 18)
	le.PutUint16(wmf, 1)
	le.PutUint16(wmf[2:], 9)
	le.PutUint16(wmf[4:], 0x300)
	add := func(kind uint16, params ...uint16) {
		wmf = le.AppendUint32(wmf, uint32(3+len(params)))
		wmf = le.AppendUint16(wmf, kind)
		for _, param := range params {
			wmf = le.AppendUint16(wmf, param)
		}
	}
	add(0x020c, 48, 48)       // SetWindowExt
	add(0x041b, 40, 40, 8, 8) // Rectangle
	add(0)                    // EOF
	le.PutUint32(wmf[6:], uint32(len(wmf)/2))
	le.PutUint32(wmf[12:], 7)
	return wmf
}
