package legacyppt

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// EarlyMasterFields resolves fields in a copy of an inherited text frame.
// The artwork and text runs can be shared by all slides in the document.
func EarlyMasterFields(e Element, number int, now time.Time) Element {
	if e.TextBox == nil || !hasEarlyMasterField(e.Text) {
		return e
	}
	box := *e.TextBox
	box.Paragraphs = slices.Clone(box.Paragraphs)
	var text strings.Builder
	for i, p := range box.Paragraphs {
		if hasEarlyMasterField(p.Text) {
			p = expandEarlyMasterParagraph(p, strconv.Itoa(number), now)
			box.NoWrap = true
		}
		box.Paragraphs[i] = p
		if i > 0 {
			text.WriteByte('\n')
		}
		text.WriteString(p.Text)
	}
	e.TextBox, e.Text = &box, text.String()
	return e
}

func hasEarlyMasterField(text string) bool {
	return strings.Contains(text, "##") || strings.Contains(text, "//") || strings.Contains(text, "::")
}

func expandEarlyMasterParagraph(p TextParagraph, number string, now time.Time) TextParagraph {
	var text strings.Builder
	runs := make([]TextRun, 0, len(p.Runs))
	run := 0
	for pos := 0; pos < len(p.Text); {
		_, size := utf8.DecodeRuneInString(p.Text[pos:])
		part := p.Text[pos : pos+size]
		if pos+2 <= len(p.Text) {
			switch p.Text[pos : pos+2] {
			case "##":
				part, size = number, 2
			case "//":
				part, size = now.Format("2006-01-02"), 2
			case "::":
				part, size = now.Format("15:04"), 2
			}
		}
		text.WriteString(part)
		pos += size
		for run < len(p.Runs) && p.Runs[run].End <= pos {
			if len(runs) == 0 || runs[len(runs)-1].End < text.Len() {
				styled := p.Runs[run]
				styled.End = text.Len()
				runs = append(runs, styled)
			}
			run++
		}
	}
	p.Text, p.Runs = text.String(), runs
	return p
}
