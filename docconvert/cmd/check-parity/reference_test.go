package main

import (
	"strings"
	"testing"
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
