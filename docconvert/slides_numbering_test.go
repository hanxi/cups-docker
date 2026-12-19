package docconvert

import (
	"slices"
	"testing"
)

func TestPPTXNumberingSequence(t *testing.T) {
	numbered := func(level int, scheme string, start int) pptParagraphStyle {
		return pptParagraphStyle{Level: level, Numbered: &pptNumberedBullet{Scheme: scheme, StartAt: start}}
	}
	outer := numbered(0, "arabicPeriod", 2)
	inner := numbered(1, "alphaLcParenR", 1)
	plain := pptParagraphStyle{}
	for _, tc := range []struct {
		name  string
		input []pptParagraphStyle
		want  []string
	}{
		{"same start on every item", []pptParagraphStyle{outer, outer, outer}, []string{"2.", "3.", "4."}},
		{"start changes", []pptParagraphStyle{outer, outer, numbered(0, "arabicPeriod", 5)}, []string{"2.", "3.", "5."}},
		{"explicit default start", []pptParagraphStyle{numbered(0, "arabicPeriod", 0), numbered(0, "arabicPeriod", 1)}, []string{"1.", "2."}},
		{"scheme changes", []pptParagraphStyle{outer, numbered(0, "romanUcParenBoth", 4)}, []string{"2.", "(IV)"}},
		{"nested list", []pptParagraphStyle{outer, inner, inner, outer, inner}, []string{"2.", "a)", "b)", "3.", "a)"}},
		{"plain after nested list", []pptParagraphStyle{outer, inner, plain, outer}, []string{"2.", "a)", "", "3."}},
		{"plain ends list", []pptParagraphStyle{outer, inner, plain, plain, outer}, []string{"2.", "a)", "", "", "2."}},
		{"letter sequence after Z", []pptParagraphStyle{numbered(0, "alphaUcPeriod", 26), numbered(0, "alphaUcPeriod", 26), numbered(0, "alphaUcPeriod", 26)}, []string{"Z.", "AA.", "BB."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var state pptListNumbering
			var labels []string
			for _, paragraph := range tc.input {
				labels = append(labels, state.label(paragraph))
			}
			if !slices.Equal(labels, tc.want) {
				t.Fatalf("labels = %q, want %q", labels, tc.want)
			}
		})
	}
}

func TestPPTXNumberingFormats(t *testing.T) {
	for _, tc := range []struct {
		scheme string
		number int
		want   string
	}{
		{"arabicPlain", 12, "12"},
		{"arabicParenBoth", 12, "(12)"},
		{"arabicDbPeriod", 12, "１２．"},
		{"circleNumDbPlain", 10, "⑩"},
		{"circleNumDbPlain", 11, "11"},
		{"thaiNumParenBoth", 12, "(๑๒)"},
		{"hindiNumParenR", 12, "१२)"},
	} {
		if got := pptNumberLabel(tc.scheme, tc.number); got != tc.want {
			t.Errorf("%s(%d) = %q, want %q", tc.scheme, tc.number, got, tc.want)
		}
	}
}
