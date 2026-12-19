package docconvert

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"testing"
	"unicode/utf16"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"golang.org/x/image/font/gofont/goregular"
)

func TestWordNoteCapacityUsesActualLineHeights(t *testing.T) {
	lines := []wordNoteLine{{height: 10}, {height: 20, after: 1}, {height: 8}, {height: 30}}
	for _, c := range []struct {
		space, notice float64
		want          int
	}{
		{41, 8, 2}, {39, 9, 1}, {69, 15, 4}, {9, 0, 0},
	} {
		if got := noteCapacity(c.space, c.notice, lines); got != c.want {
			t.Errorf("space %g with notice %g fits %d lines, want %d", c.space, c.notice, got, c.want)
		}
	}
}

func TestWordNoteReferenceAndTextPreserveMixedFontSizes(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	const body = "Small Large"
	const footnote = "NoteBig NoteTail"
	section := legacydoc.Section{Width: 220, Height: 200, Left: 20, Right: 20, Top: 20, Bottom: 20, FlushEndnotes: true}
	section.Blocks = []legacydoc.Block{{
		Text: body,
		FontSizes: []legacydoc.FontSizeRun{
			{End: len("Small "), Size: 10}, {End: len(body), Size: 22},
		},
		Notes: []legacydoc.NoteRef{
			{Offset: len(body), Note: &legacydoc.Note{Number: 41, Blocks: []legacydoc.Block{{
				Text: footnote, FontSizes: []legacydoc.FontSizeRun{{End: len("NoteBig "), Size: 20}, {End: len(footnote), Size: 9}},
			}}}},
			{Offset: len(body), Note: &legacydoc.Note{Number: 7, Endnote: true, Blocks: []legacydoc.Block{{Text: "Endnote", FontSize: 15}}}},
		},
	}}
	if err := l.renderLegacyWord([]legacydoc.Section{section}, 1); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := l.write(&out); err != nil {
		t.Fatal(err)
	}
	doc, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	if doc.NumPages() != 1 {
		t.Fatalf("expected the paragraph and its notes on one page, got %d", doc.NumPages())
	}
	page, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	type placement struct{ size, y float64 }
	runs := map[string]placement{}
	for _, item := range list.Items {
		if run, ok := item.(*displaylist.TextRun); ok && len(run.Glyphs) > 0 {
			var text strings.Builder
			for _, glyph := range run.Glyphs {
				text.WriteString(glyph.Text)
			}
			runs[strings.TrimSpace(text.String())] = placement{run.Size, run.Glyphs[0].Origin.Y}
		}
	}
	for text, size := range map[string]float64{
		"Small": 10, "Large": 22, "417": 8, "NoteBig": 20, "NoteTail": 9, "7  Endnote": 15,
	} {
		if got := runs[text].size; got != size {
			t.Errorf("%q uses %g pt, want %g pt", text, got, size)
		}
	}
	if y := runs["Small"].y; math.Abs(runs["Large"].y-y) > .01 || math.Abs(math.Abs(runs["417"].y-y)-2.5) > .01 {
		t.Errorf("body and raised references have the wrong baselines: %v", runs)
	}
	plain, err := page.Text(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var visible strings.Builder
	for _, line := range plain.Lines {
		visible.WriteString(line.Text)
		visible.WriteByte('\n')
	}
	for _, word := range []string{"NoteBig", "NoteTail", "Endnote"} {
		if !strings.Contains(visible.String(), word) {
			t.Errorf("%q is missing from the searchable notes: %s", word, visible.String())
		}
	}
}

func TestWordFootnoteContinuesAtMeasuredLineHeights(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	note := &legacydoc.Note{Number: 1}
	for i := range 6 {
		size := 22.0
		if i%2 == 1 {
			size = 9
		}
		note.Blocks = append(note.Blocks, legacydoc.Block{Text: fmt.Sprintf("Note line %d", i+1), FontSize: size})
	}
	section := legacydoc.Section{Width: 220, Height: 120, Left: 20, Right: 20, Top: 20, Bottom: 20}
	section.Blocks = []legacydoc.Block{{
		Text: "Reference", Notes: []legacydoc.NoteRef{{Offset: len("Reference"), Note: note}},
	}}
	if err := l.renderLegacyWord([]legacydoc.Section{section}, 3); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := l.write(&out); err != nil {
		t.Fatal(err)
	}
	doc, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	if pages := doc.NumPages(); pages != 3 {
		t.Fatalf("expected three pages for mixed-height notes, got %d", pages)
	}
	for i := range 3 {
		page, err := doc.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		content, err := page.Text(ctx)
		if err != nil {
			t.Fatal(err)
		}
		next := 2*i + 1
		for _, line := range content.Lines {
			if !strings.Contains(line.Text, "Note line ") {
				continue
			}
			if !strings.HasSuffix(line.Text, fmt.Sprintf("Note line %d", next)) {
				t.Errorf("unexpected note line on page %d: %s", i+1, line.Text)
			}
			next++
		}
		if next != 2*i+3 {
			t.Errorf("expected two note lines on page %d, got %d", i+1, next-(2*i+1))
		}
	}
}

func TestLegacyWordNotesStayWithReferencePages(t *testing.T) {
	source := wordWithNotes("\x02\tFirst footnote\rFirst continuation\r")
	ctx := t.Context()
	converter := NewOfficeConverter(goregular.TTF, "")
	var output bytes.Buffer
	if _, err := converter.Convert(ctx, bytes.NewReader(source), int64(len(source)), &output, "doc"); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if document.NumPages() != 2 {
		t.Fatalf("expected 2 pages, got %d", document.NumPages())
	}
	for index, expected := range [][]string{
		{"First body", "First footnote", "First continuation"},
		{"Second body", "Second footnote", "Endnote details"},
	} {
		page, err := document.Page(index)
		if err != nil {
			t.Fatal(err)
		}
		extracted, err := page.Text(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var body, footnote, endnote float64
		var printable strings.Builder
		for _, line := range extracted.Lines {
			printable.WriteString(line.Text)
			printable.WriteByte('\n')
			switch {
			case strings.Contains(line.Text, expected[0]):
				body = line.Y
			case strings.Contains(line.Text, expected[1]):
				footnote = line.Y
			case strings.Contains(line.Text, "Endnote details"):
				endnote = line.Y
			}
		}
		for _, label := range expected {
			if !strings.Contains(printable.String(), label) {
				t.Errorf("page %d missing %q in %q", index+1, label, printable.String())
			}
		}
		if index == 0 && (strings.Contains(printable.String(), "Second footnote") || strings.Contains(printable.String(), "Endnote details")) ||
			index == 1 && strings.Contains(printable.String(), "First footnote") {
			t.Errorf("page %d includes a misplaced note in %q", index+1, printable.String())
		}
		if body == 0 || footnote == 0 || footnote-body < 450 {
			t.Errorf("page %d expected footnote near the bottom, body Y=%v footnote Y=%v", index+1, body, footnote)
		}
		if index == 1 && !(body < endnote && endnote < footnote) {
			t.Errorf("expected endnote after the body, body Y=%v endnote Y=%v footnote Y=%v", body, endnote, footnote)
		}
	}
}

func TestLegacyWordFootnoteContinuesAcrossPages(t *testing.T) {
	const lineCount = 150
	var note strings.Builder
	note.WriteString("\x02\t")
	for i := 1; i <= lineCount; i++ {
		fmt.Fprintf(&note, "Footnote line %03d\r", i)
	}
	source := wordWithNotes(note.String())
	ctx := t.Context()
	var out bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.Convert(ctx, bytes.NewReader(source), int64(len(source)), &out, "doc"); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if document.NumPages() != 4 {
		t.Fatalf("expected 4 pages, got %d", document.NumPages())
	}
	next := 1
	for pageIndex := range document.NumPages() {
		page, err := document.Page(pageIndex)
		if err != nil {
			t.Fatal(err)
		}
		content, err := page.Text(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var firstBody, secondBody, secondNote, endnote bool
		for _, line := range content.Lines {
			firstBody = firstBody || strings.Contains(line.Text, "First body")
			secondBody = secondBody || strings.Contains(line.Text, "Second body")
			secondNote = secondNote || strings.Contains(line.Text, "Second footnote")
			endnote = endnote || strings.Contains(line.Text, "Endnote details")
			if _, number, found := strings.Cut(line.Text, "Footnote line "); found {
				if number != fmt.Sprintf("%03d", next) {
					t.Fatalf("page %d: expected footnote line %03d, got %q", pageIndex+1, next, line.Text)
				}
				next++
			}
		}
		last := pageIndex == document.NumPages()-1
		if firstBody != (pageIndex == 0) || secondBody != last || secondNote != last || endnote != last {
			t.Errorf("page %d has misplaced body text or notes: %v", pageIndex+1, content.Lines)
		}
	}
	if next != lineCount+1 {
		t.Errorf("expected all %d lines once, got %d", lineCount, next-1)
	}
}

func TestLegacyWordContinuedFootnotesStayInTheirSection(t *testing.T) {
	ctx := t.Context()
	converter := NewOfficeConverter(goregular.TTF, "")
	l, err := converter.newLayout(ctx, make(map[OfficeWarning]bool))
	if err != nil {
		t.Fatal(err)
	}
	first := legacydoc.Section{Width: 300, Height: 145, Left: 20, Right: 20, Top: 20, Bottom: 20}
	first.Furniture[legacydoc.OddHeader] = []legacydoc.Block{{Text: "Original section"}}
	note := &legacydoc.Note{Number: 1, BeneathText: true,
		Blocks: []legacydoc.Block{{Text: strings.Repeat("Note continues\n", 19) + "Last note line"}},
	}
	const reference = "Reference text"
	first.Blocks = []legacydoc.Block{{Text: reference, Notes: []legacydoc.NoteRef{{Offset: len(reference), Note: note}}}}
	last := legacydoc.Section{Width: 410, Height: 180, Left: 20, Right: 20, Top: 20, Bottom: 20, Break: 3}
	last.Furniture[legacydoc.OddHeader] = []legacydoc.Block{{Text: "Second section"}}
	last.Blocks = []legacydoc.Block{{Text: "New section body"}}
	if err := l.renderLegacyWord([]legacydoc.Section{first, last}, 4); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := l.write(&out); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	if document.NumPages() != 4 {
		t.Fatalf("expected three original-section pages then a new even page, got %d", document.NumPages())
	}
	for i, expected := range [][]string{
		{"Original section", "Reference text", "Note continues"},
		{"Original section", "Note continues"},
		{"Original section", "Last note line"},
		{"Second section", "New section body"},
	} {
		page, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		content, err := page.Text(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var printed strings.Builder
		for _, line := range content.Lines {
			printed.WriteString(line.Text)
			printed.WriteByte('\n')
		}
		for _, fragment := range expected {
			if !strings.Contains(printed.String(), fragment) {
				t.Errorf("page %d missing %q in %q", i+1, fragment, printed.String())
			}
		}
	}
}

func TestLegacyWordCustomNoteDecorations(t *testing.T) {
	longNote := func(prefix string, count int) string {
		var note strings.Builder
		note.WriteString("\x02\t")
		for i := 1; i <= count; i++ {
			fmt.Fprintf(&note, "%s %03d\r", prefix, i)
		}
		return note.String()
	}
	source := wordWithNoteDecorations(longNote("Footnote detail", 100), longNote("Endnote detail", 100), [6]string{
		"Footnotes begin\r", "Footnotes resume\r\r", "Footnotes on next page\r",
		"Endnotes begin\r", "Endnotes resume\r", "Endnotes on next page\r",
	})
	ctx := t.Context()
	var out bytes.Buffer
	converter := NewOfficeConverter(goregular.TTF, "")
	if _, err := converter.Convert(ctx, bytes.NewReader(source), int64(len(source)), &out, "doc"); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	nextFootnote, nextEndnote := 1, 1
	for i := range document.NumPages() {
		page, err := document.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		content, err := page.Text(ctx)
		if err != nil {
			t.Fatal(err)
		}
		check := func(prefix string, next *int) {
			first := *next
			var firstY, lastY float64
			labels := make(map[string]float64)
			for _, line := range content.Lines {
				labels[line.Text] = line.Y
				if _, number, ok := strings.Cut(line.Text, prefix+" detail "); ok {
					if number != fmt.Sprintf("%03d", *next) {
						t.Errorf("page %d: %s line %d missing or repeated in %q", i+1, prefix, *next, line.Text)
					}
					if *next == first {
						firstY = line.Y
					}
					lastY = line.Y
					(*next)++
				}
			}
			if *next == first {
				return
			}
			separator := prefix + "s resume"
			if first == 1 {
				separator = prefix + "s begin"
			}
			if y, exists := labels[separator]; !exists || y >= firstY {
				t.Errorf("page %d: %q must appear above %s text", i+1, separator, prefix)
			}
			notice := prefix + "s on next page"
			y, exists := labels[notice]
			if *next <= 100 && (!exists || y <= lastY) || *next > 100 && exists {
				t.Errorf("page %d: misplaced %q", i+1, notice)
			}
		}
		check("Footnote", &nextFootnote)
		check("Endnote", &nextEndnote)
	}
	if nextFootnote != 101 || nextEndnote != 101 {
		t.Fatalf("expected every note line once, got %d footnote lines and %d endnote lines", nextFootnote-1, nextEndnote-1)
	}
}

func wordWithNotes(firstNote string) []byte {
	return wordWithNoteDecorations(firstNote, "\x02\tEndnote details\r", [6]string{})
}

func wordWithNoteDecorations(firstNote, endnote string, decorations [6]string) []byte {
	const firstBody = "First body\x02\r\f"
	const body = firstBody + "Second body*\x02\r"
	footnotes := firstNote + "*\tSecond footnote\r\r"
	const comment = "\x05Comment text\r\r"
	endnotes := endnote + "\r"
	headers := strings.Join(decorations[:], "")
	if headers != "" {
		headers += "\r"
	}
	const textOffset = 0x800
	text := utf16.Encode([]rune(body + footnotes + headers + comment + endnotes))
	word := make([]byte, max(4096, textOffset+2*len(text)))
	binary.LittleEndian.PutUint16(word, 0xA5EC)
	binary.LittleEndian.PutUint16(word[2:], 0x0101)
	binary.LittleEndian.PutUint32(word[0x4C:], uint32(len(body)))
	binary.LittleEndian.PutUint32(word[0x50:], uint32(len(footnotes)))
	binary.LittleEndian.PutUint32(word[0x54:], uint32(len(headers)))
	binary.LittleEndian.PutUint32(word[0x5C:], uint32(len(comment)))
	binary.LittleEndian.PutUint32(word[0x60:], uint32(len(endnotes)))
	for i, ch := range text {
		binary.LittleEndian.PutUint16(word[textOffset+2*i:], ch)
	}
	var table []byte
	add := func(field int, data []byte) {
		binary.LittleEndian.PutUint32(word[field:], uint32(len(table)))
		binary.LittleEndian.PutUint32(word[field+4:], uint32(len(data)))
		table = append(table, data...)
	}
	clx := []byte{2, 16, 0, 0, 0} // Pcdt with one uncompressed piece.
	clx = append(clx, noteFixturePositions(0, len(text))...)
	clx = append(clx, 0, 0, 0, 8, 0, 0, 0, 0)
	add(0x1A2, clx)
	add(0xAA, append(noteFixturePositions(len("First body"), len(firstBody+"Second body"), len(body)), 1, 0, 0, 0))
	add(0xB2, noteFixturePositions(0, len(firstNote), len(footnotes)-1, len(footnotes)))
	add(0x20A, append(noteFixturePositions(len(body)-2, len(body)), 1, 0))
	add(0x212, noteFixturePositions(0, len(endnotes)-1, len(endnotes)))
	if headers != "" {
		cps := make([]int, 14)
		for i, value := range decorations {
			cps[i+1] = cps[i] + len(value)
		}
		for i := len(decorations) + 1; i < len(cps)-1; i++ {
			cps[i] = len(headers) - 1
		}
		cps[len(cps)-1] = len(headers)
		add(0xF2, noteFixturePositions(cps...))
	}
	return cfbtest.Build([]cfbtest.Entry{{Path: []string{"WordDocument"}, Data: word}, {Path: []string{"0Table"}, Data: table}})
}

func TestWord6And95SectionNotes(t *testing.T) {
	for _, version := range []struct {
		name      string
		nFib      uint16
		fastSaved bool
	}{{"Word 6", 101, false}, {"Word 95 fast save", 104, true}} {
		t.Run(version.name, func(t *testing.T) {
			source := word6WithNotes(version.nFib, version.fastSaved)
			ctx := t.Context()
			converter := NewOfficeConverter(goregular.TTF, "")
			var output bytes.Buffer
			if _, err := converter.Convert(ctx, bytes.NewReader(source), int64(len(source)), &output, "doc"); err != nil {
				t.Fatal(err)
			}
			document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer document.Close()
			if document.NumPages() != 2 {
				t.Fatalf("expected 2 section pages, got %d", document.NumPages())
			}
			for pageIndex, expected := range [][]string{
				{"Inherited header", "First body", "Notes separator", "iv First footnote"},
				{"Inherited header", "Second footer", "Second body", "Notes separator", "iv Second footnote", "iii Document endnote"},
			} {
				page, err := document.Page(pageIndex)
				if err != nil {
					t.Fatal(err)
				}
				content, err := page.Text(ctx)
				if err != nil {
					t.Fatal(err)
				}
				var printed strings.Builder
				for _, line := range content.Lines {
					printed.WriteString(line.Text)
					printed.WriteByte('\n')
				}
				for _, fragment := range expected {
					if !strings.Contains(printed.String(), fragment) {
						t.Errorf("page %d missing %q in %q", pageIndex+1, fragment, printed.String())
					}
				}
				if pageIndex == 0 && strings.Contains(printed.String(), "Document endnote") {
					t.Errorf("endnote appeared before the document ended: %q", printed.String())
				}
			}
		})
	}
}

func word6WithNotes(version uint16, fastSaved bool) []byte {
	const firstBody = "First body\x02\r\f"
	const secondBody = "Second body\x02\x02\r"
	const body = firstBody + secondBody
	const firstNote = "\x02\tFirst footnote\r"
	const notes = firstNote + "\x02\tSecond footnote\r\r"
	const header = "Inherited header\r\r"
	const footer = "Second footer\r\r"
	const separator = "Notes separator\r"
	const headers = separator + header + footer + "\r"
	const macros = "MACRO\r"
	const comment = "Comment\r"
	const endnote = "\x02\tDocument endnote\r"
	const textOffset = 0x800
	word := make([]byte, 4096)
	binary.LittleEndian.PutUint16(word, 0xA5DC)
	binary.LittleEndian.PutUint16(word[2:], version)
	binary.LittleEndian.PutUint32(word[0x18:], textOffset)
	binary.LittleEndian.PutUint32(word[0x34:], uint32(len(body)))
	binary.LittleEndian.PutUint32(word[0x38:], uint32(len(notes)))
	binary.LittleEndian.PutUint32(word[0x3C:], uint32(len(headers)))
	binary.LittleEndian.PutUint32(word[0x40:], uint32(len(macros)))
	binary.LittleEndian.PutUint32(word[0x44:], uint32(len(comment)))
	binary.LittleEndian.PutUint32(word[0x48:], uint32(len(endnote)))
	text := body + notes + headers + macros + comment + endnote
	cursor := 0x300
	add := func(field int, data []byte) {
		binary.LittleEndian.PutUint32(word[field:], uint32(cursor))
		binary.LittleEndian.PutUint32(word[field+4:], uint32(len(data)))
		copy(word[cursor:], data)
		cursor += len(data)
	}
	if fastSaved {
		const secondOffset = textOffset + 512
		binary.LittleEndian.PutUint16(word[0x0A:], 1<<2)
		var clx []byte
		clx = append(clx, 2, 28, 0, 0, 0)
		clx = append(clx, noteFixturePositions(0, len(firstBody), len(text))...)
		for _, offset := range []uint32{textOffset, secondOffset} {
			var pcd [8]byte
			binary.LittleEndian.PutUint32(pcd[2:], offset)
			clx = append(clx, pcd[:]...)
		}
		add(0x160, clx)
		copy(word[textOffset:], firstBody)
		copy(word[secondOffset:], text[len(firstBody):])
		binary.LittleEndian.PutUint32(word[0x1C:], secondOffset+uint32(len(text)-len(firstBody)))
	} else {
		copy(word[textOffset:], text)
		binary.LittleEndian.PutUint32(word[0x1C:], textOffset+uint32(len(text)))
	}
	dop := make([]byte, 84)
	dop[0] = 2 << 5                                // beneath the anchor page's body
	dop[1] = 1                                     // The first packed story is the footnote separator.
	binary.LittleEndian.PutUint16(dop[2:], 4<<2|1) // restart at iv each section
	binary.LittleEndian.PutUint16(dop[52:], 3<<2)
	binary.LittleEndian.PutUint16(dop[54:], 3|2<<2|2<<6) // end of document, lowercase Roman
	add(0x150, dop)
	add(0x68, append(noteFixturePositions(len("First body"), len(body)-3, len(body)), 1, 0, 1, 0))
	add(0x70, noteFixturePositions(0, len(firstNote), len(notes)-1))
	add(0x1D2, append(noteFixturePositions(len(body)-2, len(body)), 1, 0))
	add(0x1DA, noteFixturePositions(0, len(endnote)))
	add(0xB0, noteFixturePositions(0, len(separator), len(separator+header), len(headers)-1, len(headers)))
	sections := noteFixturePositions(0, len(firstBody), len(body))
	for _, flags := range []byte{1 << 1, 1 << 3} {
		var descriptor [12]byte
		binary.LittleEndian.PutUint32(descriptor[2:], uint32(cursor))
		sections = append(sections, descriptor[:]...)
		copy(word[cursor:], []byte{2, 0, 153, flags})
		cursor += 4
	}
	add(0x88, sections)
	return cfbtest.Build([]cfbtest.Entry{{Path: []string{"WordDocument"}, Data: word}})
}

func noteFixturePositions(cps ...int) []byte {
	positions := make([]byte, 4*len(cps))
	for i, cp := range cps {
		binary.LittleEndian.PutUint32(positions[4*i:], uint32(cp))
	}
	return positions
}
