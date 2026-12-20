package docconvert

import (
	"bytes"
	"os"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
)

func TestTextPDFKeepsSearchableChineseAcrossPages(t *testing.T) {
	font, err := os.ReadFile("../cmd/server/assets/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	const first = "第一页中文"
	const second = "第二页中文"
	input := strings.NewReader(first + "\r\n" + strings.Repeat("\r\n", 59) + second)
	ctx := t.Context()
	var output bytes.Buffer
	if err := ConvertTextPDF(ctx, input, &output, font, 297, 210); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if document.NumPages() != 2 {
		t.Fatalf("converted %d pages, want 2", document.NumPages())
	}
	for index, want := range []string{first, second} {
		page, err := document.Page(index)
		if err != nil {
			t.Fatal(err)
		}
		text, err := page.Text(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(text.Text, want) {
			t.Errorf("page %d text = %q, want %q", index+1, text.Text, want)
		}
	}
}
