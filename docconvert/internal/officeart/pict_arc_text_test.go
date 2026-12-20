package officeart

import (
	"bytes"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
)

func TestPICTWedgeAndOpenArcRemainVector(t *testing.T) {
	data := quickDrawBytes(t, `
		0000 0000 0000 0064 0096 0011 02ff 0c00
		ffff ffff 0000 0000 0000 0000 0096 0000 0064 0000 0000 0000
		0061 000a 0014 005a 0082 0000 005a
		0008 0009
		0068 0000 ffa6
		00ff
	`)
	page, err := pictPDF(data)
	if err != nil {
		t.Fatal(err)
	}
	content := string(page)
	if !strings.Contains(content, "75.000000 50.000000 m\n75.000000 90.000000 l\n") ||
		!strings.Contains(content, "130.000000 50.000000 c\nf*\n") ||
		!strings.Contains(content, "20.500000 50.000000 c\nS\n") {
		t.Fatal("missing clockwise wedge or open counterclockwise arc in PDF")
	}
	checkPICTDrawing(t, page, 2, 0)
}

func TestPICTTextPreservesMacRomanCharacters(t *testing.T) {
	data := quickDrawBytes(t, `
		0000 0000 0000 0064 0096 0011 02ff 0c00
		ffff ffff 0000 0000 0000 0000 0096 0000 0064 0000 0000 0000
		002c 0008 0014 05 54696d6573
		0003 0014
		0004 01 00
		000d 000c
		0028 0014 000a 04 4361668e 00
		002b 00 14 04 44617461 00
		00ff
	`)
	page, err := pictPDF(data)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	document, err := pdf.Open(ctx, bytes.NewReader(page), int64(len(page)))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	first, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	result, err := first.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"Café", "Data"} {
		if !strings.Contains(result.Text, label) {
			t.Fatalf("missing searchable label %q in %q", label, result.Text)
		}
	}
}
