package docconvert

import (
	"bytes"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"golang.org/x/image/font/gofont/goregular"
)

func TestComposeDocumentsUsesFallbackFontForUnembeddedOFD(t *testing.T) {
	const ns = `xmlns:ofd="http://www.ofdspec.org/2016"`
	ofd := officeTestArchive(t, map[string]string{
		"OFD.xml":          `<ofd:OFD ` + ns + ` Version="1.0" DocType="OFD"><ofd:DocBody><ofd:DocInfo><ofd:DocID>print-test</ofd:DocID><ofd:CreationDate>D:20220708103442+02&apos;34&apos;</ofd:CreationDate><ofd:ModDate>2014-8-24T12:4:44</ofd:ModDate></ofd:DocInfo><ofd:DocRoot>Doc/Document.xml</ofd:DocRoot></ofd:DocBody></ofd:OFD>`,
		"Doc/Document.xml": `<ofd:Document ` + ns + `><ofd:CommonData><ofd:MaxUnitID>4</ofd:MaxUnitID><ofd:PageArea><ofd:PhysicalBox>0 0 210 297</ofd:PhysicalBox></ofd:PageArea><ofd:PublicRes>Res.xml</ofd:PublicRes></ofd:CommonData><ofd:Pages><ofd:Page ID="1" BaseLoc="Page.xml"/></ofd:Pages></ofd:Document>`,
		"Doc/Res.xml":      `<ofd:Res ` + ns + ` BaseLoc="Fonts"><ofd:Fonts><ofd:Font ID="3" FamilyName="Print Test Missing Font" FontName="Print Test Missing Font"/></ofd:Fonts></ofd:Res>`,
		"Doc/Page.xml":     `<ofd:Page ` + ns + `><ofd:Content><ofd:Layer ID="2"><ofd:TextObject ID="4" Boundary="20 30 100 8" Font="3" Size="4"><ofd:TextCode X="0" Y="5">OFD with a missing font</ofd:TextCode></ofd:TextObject></ofd:Layer></ofd:Content></ofd:Page>`,
	})
	sourcePDF := makeImpositionPDF(t, "Second invoice", nil)
	converter := NewOfficeConverter(goregular.TTF, "")
	ctx := t.Context()
	var output bytes.Buffer
	changed, err := converter.ComposeDocuments(ctx, []CompositionInput{{Format: "ofd", Data: ofd}, {Format: "pdf", Data: sourcePDF}}, "invoice", "A4", &output)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Error("PDF and OFD inputs should not activate Office layout warnings")
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if document.NumPages() != 1 {
		t.Fatalf("wanted a single print sheet, got %d", document.NumPages())
	}
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	text, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	normalized := strings.Join(strings.Fields(text.Text), "")
	if !strings.Contains(normalized, "OFDwithamissingfont") || !strings.Contains(normalized, "Secondinvoice") {
		t.Errorf("print sheet is missing selectable text: %q", text.Text)
	}
}
