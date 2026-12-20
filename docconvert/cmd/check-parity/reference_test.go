package main

import (
	"bytes"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phpdave11/gofpdf"
)

func TestReferenceComparisonReportsPaginationWithoutLosingText(t *testing.T) {
	reference := []pdfPage{{width: 595, height: 842, text: "ﬁle 甲"}, {width: 595, height: 842, text: "乙丙"}}
	native := []pdfPage{{width: 612, height: 792, text: "file\n甲 乙丙", png: [32]byte{1}}}
	var report strings.Builder
	writeReferenceComparison(&report, "source.doc.pdf", reference, native)
	for _, want := range []string{
		"pages 2 -> 1 (searchable 2 -> 1)",
		"missing visible characters 0, extra 0, same text sequence true",
		"page 1 differs: size 595.00 x 842.00 -> 612.00 x 792.00 pt, text sequence, 72 DPI render",
		"1 paired pages compared; 1 size, 1 text, 1 render differences",
	} {
		if !strings.Contains(report.String(), want) {
			t.Errorf("reference report missing %q:\n%s", want, report.String())
		}
	}
}

func TestReferenceComparisonReportsLostAndExtraCharacters(t *testing.T) {
	if missing, extra := countDifferentCharacters("甲甲乙", "甲乙丙丙"); missing != 1 || extra != 2 {
		t.Errorf("got %d missing, %d extra", missing, extra)
	}
}

func TestReferenceComparisonAcceptsPageBoxRounding(t *testing.T) {
	reference := []pdfPage{{width: 595.28, height: 841.89}, {width: 595.28, height: 841.89}}
	native := []pdfPage{{width: 595.2756, height: 841.8898}, {width: 595.26, height: 841.89}}
	var report strings.Builder
	writeReferenceComparison(&report, "source.ofd.pdf", reference, native)
	if strings.Contains(report.String(), "page 1 differs") ||
		!strings.Contains(report.String(), "page 2 differs: size 595.28 x 841.89 -> 595.26 x 841.89 pt") ||
		!strings.Contains(report.String(), "2 paired pages compared; 1 size, 0 text, 0 render differences") {
		t.Fatalf("unexpected page-box comparison:\n%s", report.String())
	}
}

func TestReferenceMatchRequiresEachPageToMatch(t *testing.T) {
	page := pdfPage{width: 595.28, height: 841.89, text: "ﬁle 甲"}
	reference := []pdfPage{page}
	for _, tt := range []struct {
		name   string
		native []pdfPage
		match  bool
	}{
		{"same output", []pdfPage{page}, true},
		{"rounding and normalized text", []pdfPage{{width: 595.2756, height: 841.8898, text: "file\n甲"}}, true},
		{"extra page", []pdfPage{page, page}, false},
		{"missing page", nil, false},
		{"page size", []pdfPage{{width: 612, height: 841.89, text: page.text}}, false},
		{"text order", []pdfPage{{width: page.width, height: page.height, text: "甲 file"}}, false},
		{"render", []pdfPage{{width: page.width, height: page.height, text: page.text, png: [32]byte{1}}}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result := writeReferenceComparison(io.Discard, "source.pdf", reference, tt.native)
			if result.matches() != tt.match {
				t.Fatalf("comparison %+v, expected reference match %t", result, tt.match)
			}
		})
	}
}

func TestRequiredReferenceMatchNeedsDirectory(t *testing.T) {
	err := check(options{requireReferenceMatch: true}, []string{"sample.doc"})
	if err == nil || !strings.Contains(err.Error(), "-require-reference-match requires -reference-dir") {
		t.Fatalf("expected a missing reference directory error, got %v", err)
	}
}

func TestReferenceImagesContainRenderedPages(t *testing.T) {
	dir := t.TempDir()
	var data bytes.Buffer
	pdf := gofpdf.New("P", "pt", "A4", "")
	pdf.AddPage()
	pdf.SetFont("Helvetica", "", 12)
	pdf.Text(36, 48, "Sample page")
	if err := pdf.Output(&data); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sample.doc.pdf"), data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	pages, err := describePDF(t.Context(), bytes.NewReader(data.Bytes()), int64(data.Len()), pagePNGWriter(dir, "go"))
	if err != nil || len(pages) != 1 {
		t.Fatalf("rendered %d pages, err = %v", len(pages), err)
	}
	comparison, err := checkReference(t.Context(), io.Discard, dir, "sample.doc", pages, pagePNGWriter(dir, "reference"))
	if err != nil || !comparison.matches() {
		t.Fatalf("identical reference and candidate: comparison %+v, err %v", comparison, err)
	}
	for _, name := range []string{"page-0001-go.png", "page-0001-reference.png"} {
		png, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.HasPrefix(png, []byte("\x89PNG\r\n\x1a\n")) || sha256.Sum256(png) != pages[0].png {
			t.Fatalf("%s did not contain the rendered page, err = %v", name, err)
		}
	}
}
