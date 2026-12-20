package legacydoc

import (
	"encoding/binary"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestWord2CorpusKeepsBodyTabStops(t *testing.T) {
	data, err := os.ReadFile("../../testdata/legacy/word2.doc")
	if err != nil {
		t.Fatal(err)
	}
	sections, err := Read(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	for _, section := range sections {
		for _, block := range section.Blocks {
			if !strings.Contains(block.Text, "\t3GPPMEMBER") {
				continue
			}
			want := []TabStop{{2948, TabLeft}, {6275, TabLeft}, {8745, TabLeft},
				{9195, TabLeft}, {10865, TabLeft}, {14010, TabLeft}}
			if block.DefaultTab != 36 || !slices.Equal(block.Tabs, want) {
				t.Fatalf("got tab interval %v and stops %v", block.DefaultTab, block.Tabs)
			}
			return
		}
	}
	t.Fatal("participant row with tabs was not found")
}

func TestFlatWordBodyAndPageBreak(t *testing.T) {
	const body = "Caf\xe9\r\nSecond\fNext page\r\n"
	for _, format := range []struct {
		name           string
		magic, version uint16
	}{{"Word 1", flatWord1Signature, 33}, {"Word 2", flatWord2Signature, 45}} {
		t.Run(format.name, func(t *testing.T) {
			data := make([]byte, 0x180)
			le := binary.LittleEndian
			le.PutUint16(data, format.magic)
			le.PutUint16(data[2:], format.version)
			le.PutUint32(data[fib6FcMin:], 0x180)
			le.PutUint32(data[fib6FcMac:], 0x180+uint32(len(body)))
			le.PutUint32(data[fib6CcpText:], uint32(len(body)))
			pages, err := Read(t.Context(), append(data, body...))
			if err != nil {
				t.Fatal(err)
			}
			if len(pages) != 1 || len(pages[0].Blocks) != 3 {
				t.Fatalf("unexpected sections: %+v", pages)
			}
			blocks := pages[0].Blocks
			if blocks[0].Text != "Café" || blocks[1].Text != "Second" || blocks[2].Text != "Next page" || !blocks[2].PageBreakBefore {
				t.Fatalf("unexpected paragraphs: %+v", blocks)
			}
		})
	}
}

func TestFlatWordFastSavePieceOrder(t *testing.T) {
	const first, second = "First ", "second\r\n"
	const fc = 0x180
	data := append(make([]byte, fc), second+first...)
	le := binary.LittleEndian
	le.PutUint16(data, flatWord2Signature)
	le.PutUint16(data[2:], 45)
	le.PutUint16(data[fibFlags:], flagComplex)
	le.PutUint32(data[fib6FcMin:], fc)
	le.PutUint32(data[fib6FcMac:], uint32(len(data)))
	le.PutUint32(data[fib6CcpText:], uint32(len(first)+len(second)))
	pieces := make([]byte, 28)
	le.PutUint32(pieces[4:], uint32(len(first)))
	le.PutUint32(pieces[8:], uint32(len(first)+len(second)))
	le.PutUint32(pieces[14:], fc+uint32(len(second)))
	le.PutUint32(pieces[22:], fc)
	le.PutUint32(data[0x11e:], uint32(len(data)))
	le.PutUint16(data[0x122:], uint16(3+len(pieces)))
	data = append(data, 2, byte(len(pieces)), 0)
	data = append(data, pieces...)
	pages, err := Read(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || len(pages[0].Blocks) != 1 || pages[0].Blocks[0].Text != "First second" {
		t.Fatalf("unexpected sections: %+v", pages)
	}
}

func TestFlatWord2SectionPageGeometry(t *testing.T) {
	const body = "First\fSecond\r\n"
	const fc = 0x180
	le := binary.LittleEndian
	data := append(make([]byte, fc), body...)
	le.PutUint16(data, flatWord2Signature)
	le.PutUint16(data[2:], 45)
	le.PutUint32(data[fib6FcMin:], fc)
	le.PutUint32(data[fib6FcMac:], uint32(len(data)))
	le.PutUint32(data[fib6CcpText:], uint32(len(body)))
	first := uint32(len(data))
	props := []byte{137, 2}
	for _, item := range []struct {
		code  byte
		twips uint16
	}{{139, 10000}, {140, 14000}, {141, 720}, {142, 800}, {143, 1000}, {144, 1200}, {145, 180}} {
		props = binary.LittleEndian.AppendUint16(append(props, item.code), item.twips)
	}
	data = append(data, byte(len(props)))
	data = append(data, props...)
	second := uint32(len(data))
	data = append(data, 2, 117, 2) // A new page with default paper.
	le.PutUint32(data[0x7c:], uint32(len(data)))
	le.PutUint16(data[0x80:], 24)
	plc := make([]byte, 24)
	le.PutUint32(plc[4:], 6)
	le.PutUint32(plc[8:], uint32(len(body)+2))
	le.PutUint32(plc[14:], first)
	le.PutUint32(plc[20:], second)
	sections, err := Read(t.Context(), append(data, plc...))
	if err != nil {
		t.Fatal(err)
	}
	if len(sections) != 2 {
		t.Fatalf("got %d sections", len(sections))
	}
	a, b := sections[0], sections[1]
	if a.Width != 700 || a.Height != 500 || a.Left != 45 || a.Right != 40 || a.Top != 50 || a.Bottom != 60 {
		t.Fatalf("unexpected first-section geometry: %+v", a)
	}
	if b.Width != 612 || b.Height != 792 || b.Break != 2 || len(a.Blocks) != 1 ||
		a.Blocks[0].Text != "First" || len(b.Blocks) != 1 || b.Blocks[0].Text != "Second" {
		t.Fatalf("unexpected section split: %+v", sections)
	}
}

func TestFlatWord1PrintGeometryFromDocumentProperties(t *testing.T) {
	le := binary.LittleEndian
	data := make([]byte, flatWordHeaderSize+66)
	dop := data[flatWordHeaderSize:]
	for i, twips := range []uint16{6480, 13320, 360, 720, 400, 800, 180} {
		le.PutUint16(dop[10+2*i:], twips)
	}
	ranges, err := flatWordSections(data, dop, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	p := ranges[0].page
	if p.Height != 324 || p.Width != 666 || p.Top != 18 || p.Left != 45 || p.Bottom != 20 || p.Right != 40 {
		t.Fatalf("unexpected Word 1 geometry: %+v", p)
	}
}

func TestFlatWord2ReadsHeaderAndFooterAfterFootnotes(t *testing.T) {
	const body, notes = "Body\r\n", "Footnote story\r\n"
	const header, footer = "Running title\r\n\r\n", "Page \x13PAGE\x149\x15\r\n\r\n"
	const stories = header + footer + "\r\n"
	le := binary.LittleEndian
	data := append(make([]byte, flatWordHeaderSize), body+notes+stories...)
	le.PutUint16(data, flatWord2Signature)
	le.PutUint16(data[2:], 45)
	le.PutUint32(data[fib6FcMin:], flatWordHeaderSize)
	le.PutUint32(data[fib6FcMac:], uint32(len(data)))
	le.PutUint32(data[fib6CcpText:], uint32(len(body)))
	le.PutUint32(data[fib6CcpFtn:], uint32(len(notes)))
	le.PutUint32(data[fib6CcpHdd:], uint32(len(stories)))

	offset := uint32(len(data))
	data = append(data, 4, 128, 0x0a, 125, 1) // Normal header/footer and page restart.
	le.PutUint32(data[0x7c:], uint32(len(data)))
	le.PutUint16(data[0x80:], 14)
	sectionTable := make([]byte, 14)
	le.PutUint32(sectionTable[4:], uint32(len(body)))
	le.PutUint32(sectionTable[10:], offset)
	data = append(data, sectionTable...)

	le.PutUint32(data[0x9a:], uint32(len(data)))
	le.PutUint16(data[0x9e:], 16)
	for _, cp := range []uint32{0, uint32(len(header)), uint32(len(header) + len(footer)), uint32(len(stories) + 4)} {
		data = le.AppendUint32(data, cp)
	}
	sections, err := Read(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	if sections[0].StartingNumber != 0 || !sections[0].RestartNumber {
		t.Fatalf("unexpected page restart: %+v", sections[0])
	}
	h, f := sections[0].Furniture[OddHeader], sections[0].Furniture[OddFooter]
	if len(h) != 1 || h[0].Text != "Running title" || len(f) != 1 || f[0].Text != "Page "+string(PageNumberMarker) {
		t.Fatalf("header=%+v footer=%+v", h, f)
	}
	if blocks := sections[0].Blocks; len(blocks) != 1 || blocks[0].Text != "Body" {
		t.Fatalf("unexpected body: %+v", blocks)
	}
}

func TestFlatWordParagraphPropertiesFromFormattingPage(t *testing.T) {
	const body = "Centered\r\nRight\r\n"
	le := binary.LittleEndian
	data := make([]byte, 2*fkpSize)
	copy(data[flatWordHeaderSize:], body)
	le.PutUint16(data, flatWord2Signature)
	le.PutUint16(data[2:], 45)
	le.PutUint32(data[fib6FcMin:], flatWordHeaderSize)
	le.PutUint32(data[fib6FcMac:], flatWordHeaderSize+uint32(len(body)))
	le.PutUint32(data[fib6CcpText:], uint32(len(body)))
	fkp := data[fkpSize:]
	le.PutUint32(fkp, flatWordHeaderSize)
	le.PutUint32(fkp[4:], flatWordHeaderSize+uint32(len("Centered\r\n")))
	le.PutUint32(fkp[8:], flatWordHeaderSize+uint32(len(body)))
	fkp[12], fkp[13], fkp[511] = 200, 220, 2
	copy(fkp[400:], []byte{7, 0, 0, 0, 0, 0, 0, 0, 5, 1, 21, 120, 0, 8, 1})
	copy(fkp[440:], []byte{6, 0, 0, 0, 0, 0, 0, 0, 5, 2, 9, 1, 0})
	le.PutUint32(data[0xa6:], uint32(len(data)))
	le.PutUint16(data[0xaa:], 10)
	bins := make([]byte, 10)
	le.PutUint32(bins, flatWordHeaderSize)
	le.PutUint32(bins[4:], flatWordHeaderSize+uint32(len(body)))
	le.PutUint16(bins[8:], 1)

	sections, err := Read(t.Context(), append(data, bins...))
	if err != nil {
		t.Fatal(err)
	}
	blocks := sections[0].Blocks
	if len(blocks) != 2 || blocks[0].Alignment != "center" || blocks[0].BeforeSpacing != 6 ||
		!blocks[0].KeepWithNext || blocks[1].Alignment != "right" || !blocks[1].PageBreakBefore {
		t.Fatalf("unexpected styles: %+v", blocks)
	}
}

func TestFlatWordParagraphStyleInheritance(t *testing.T) {
	sheet := []byte{0, 0, 2, 0, 2, 0} // No standard prefix, names, or character styles.
	normal := []byte{10, 0, 0, 0, 0, 0, 0, 0, 22, 100, 0}
	child := []byte{9, 1, 0, 0, 0, 0, 0, 0, 5, 2}
	sheet = binary.LittleEndian.AppendUint16(sheet, uint16(2+len(normal)+len(child)))
	sheet = append(sheet, normal...)
	sheet = append(sheet, child...)
	sheet = append(sheet, 2, 0, 0, 222, 1, 0) // Style 1 is based on Normal.
	styles, err := flatWordParaStyles(sheet, false)
	if err != nil {
		t.Fatal(err)
	}
	if p := styles[1]; p.alignment != "right" || p.spacing.after != 100 || !p.spacing.hasAfter {
		t.Fatalf("unexpected inherited style: %+v", p)
	}
}

func TestFlatWordCharacterRunsKeepFontSizeAndEmphasis(t *testing.T) {
	const body = "Bold plain\r\n"
	le := binary.LittleEndian
	data := make([]byte, 2*fkpSize)
	copy(data[flatWordHeaderSize:], body)
	le.PutUint16(data, flatWord2Signature)
	le.PutUint16(data[2:], 45)
	le.PutUint32(data[fib6FcMin:], flatWordHeaderSize)
	le.PutUint32(data[fib6FcMac:], flatWordHeaderSize+uint32(len(body)))
	le.PutUint32(data[fib6CcpText:], uint32(len(body)))

	fkp := data[fkpSize:]
	le.PutUint32(fkp, flatWordHeaderSize)
	le.PutUint32(fkp[4:], flatWordHeaderSize+4)
	le.PutUint32(fkp[8:], flatWordHeaderSize+uint32(len(body)))
	fkp[12], fkp[511] = 200, 2
	copy(fkp[400:], []byte{8, 1, 0, 4, 0, 0, 0, 40, 0})
	le.PutUint32(data[0xa0:], uint32(len(data)))
	le.PutUint16(data[0xa4:], 10)
	bins := make([]byte, 10)
	le.PutUint32(bins, flatWordHeaderSize)
	le.PutUint32(bins[4:], flatWordHeaderSize+uint32(len(body)))
	le.PutUint16(bins[8:], 1)

	sections, err := Read(t.Context(), append(data, bins...))
	if err != nil {
		t.Fatal(err)
	}
	block := sections[0].Blocks[0]
	if block.Text != "Bold plain" || len(block.FontSizes) != 2 ||
		block.FontSizes[0] != (FontSizeRun{End: 4, Size: 20, Face: LiberationSerifBold}) ||
		block.FontSizes[1].Face != LiberationSerif {
		t.Fatalf("unexpected runs: %+v", block)
	}
}

func TestFlatWord1CharacterPropertiesToggleInheritedEmphasis(t *testing.T) {
	base := wordCharacterProperties{size: 24, font: 1, emphasis: 3}
	delta := []byte{1, 0x18, 2, 0, 36}
	want := wordCharacterProperties{size: 36, font: 3, emphasis: 2}
	if got := applyFlatWordCharacter(delta, true, base); got != want {
		t.Fatalf("character properties = %+v, want %+v", got, want)
	}
}

func TestFlatWord2CorpusRetainsStyleSizesAndUncachedSymbolFields(t *testing.T) {
	data, err := os.ReadFile("../../testdata/legacy/newsslid.doc")
	if err != nil {
		t.Fatal(err)
	}
	sections, err := Read(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	if len(sections) != 1 || len(sections[0].Blocks) < 6 {
		t.Fatalf("unexpected structure: %d sections", len(sections))
	}
	blocks := sections[0].Blocks
	if blocks[0].FontSize != 48 || blocks[1].FontSize != 24 || blocks[3].FontSize != 36 {
		t.Fatalf("unexpected title sizes: %v, %v, %v", blocks[0].FontSize, blocks[1].FontSize, blocks[3].FontSize)
	}
	if len(blocks[0].FontSizes) != 1 || blocks[0].FontSizes[0].Face != HerosCondensedBold {
		t.Fatalf("Helvetica Narrow title lost its condensed face: %+v", blocks[0].FontSizes)
	}
	if !sections[0].RestartNumber || sections[0].StartingNumber != 0 {
		t.Fatalf("unexpected saved numbering: restart=%t start=%d", sections[0].RestartNumber, sections[0].StartingNumber)
	}
	bullet := blocks[5]
	if bullet.Text != "•\tWhat is USENET NEWS" || len(bullet.FontSizes) != 2 ||
		bullet.FontSizes[0] != (FontSizeRun{End: len("•"), Size: 10, IgnoreLineHeight: true}) {
		t.Fatalf("unexpected SYMBOL result: %q, runs %+v", bullet.Text, bullet.FontSizes)
	}
	if bullet.LeftIndent != 54 || bullet.FirstIndent != 36 || bullet.RightIndent != 12.25 {
		t.Fatalf("unexpected paragraph indents: %v, %v, %v", bullet.LeftIndent, bullet.FirstIndent, bullet.RightIndent)
	}
}
