package docconvert

import (
	"archive/zip"
	"bytes"
	"os"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
)

func TestDOCXSymbolFallbackRemainsSearchable(t *testing.T) {
	font, err := os.ReadFile("../cmd/server/assets/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	source := minimalDOCXWithText(t, "A➔B 中文")
	var output bytes.Buffer
	warnings, err := NewOfficeConverter(font, "").Convert(t.Context(), bytes.NewReader(source), int64(len(source)), &output, "docx")
	if err != nil {
		t.Fatal(err)
	}
	for _, warning := range warnings {
		if warning == OfficeMissingGlyphs {
			t.Fatalf("symbol fallback should cover the arrow, got warnings %v", warnings)
		}
	}
	doc, err := pdf.Open(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	page, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	text, err := page.Text(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.Text, "A➔B") || !strings.Contains(text.Text, "中文") {
		t.Fatalf("expected searchable text with fallback arrow, got %q", text.Text)
	}
}

func minimalDOCXWithText(t *testing.T, text string) []byte {
	t.Helper()
	var output bytes.Buffer
	archive := zip.NewWriter(&output)
	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":         `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/document.xml":   `<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>` + text + `</w:t></w:r></w:p><w:sectPr><w:pgSz w:w="11906" w:h="16838"/></w:sectPr></w:body></w:document>`,
	}
	for name, contents := range files {
		file, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}
