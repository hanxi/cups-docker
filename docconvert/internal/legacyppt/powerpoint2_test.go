package legacyppt

import (
	"context"
	"encoding/binary"
	"math/bits"
	"testing"
)

func TestReadPowerPoint2WindowsSlideChainAndSearchableText(t *testing.T) {
	data := testPowerPoint2Deck(ppt2SlideRecordSize, "Classic presentation")
	slides, err := readPowerPoint2(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	if len(slides) != 1 {
		t.Fatalf("got %d slides, want 1", len(slides))
	}
	slide := slides[0]
	if slide.Width != 720 || slide.Height != 540 {
		t.Fatalf("page size = %.1f×%.1f, want 720×540 points", slide.Width, slide.Height)
	}
	if len(slide.Elements) != 1 || slide.Elements[0].Text != "Classic presentation" {
		t.Fatalf("slide elements = %#v", slide.Elements)
	}
	if slide.Elements[0].TextBox == nil || len(slide.Elements[0].TextBox.Paragraphs) != 1 {
		t.Fatalf("PowerPoint 2.0 text was not retained as searchable text: %#v", slide.Elements[0])
	}
}

func TestReadPowerPoint2RejectsCyclicSlideChain(t *testing.T) {
	data := testPowerPoint2Deck(ppt2SlideRecordSize, "Cycle")
	// Slide zone 2 points back to itself instead of to master zone 1.
	directoryStart := int(binary.LittleEndian.Uint32(data[8:]))
	zone2Offset := int(binary.LittleEndian.Uint32(data[directoryStart+2*8+4:]))
	binary.LittleEndian.PutUint32(data[zone2Offset:], 2)
	if _, err := readPowerPoint2(context.Background(), data); err == nil {
		t.Fatal("cyclic PowerPoint 2.0 slide chain was accepted")
	}
}

func TestPowerPoint2FollowsTheSavedPresentationOrder(t *testing.T) {
	slides, err := readPowerPoint2(t.Context(), testPowerPoint2Deck(ppt2LongSlideRecordSize, "Opening", "Closing"))
	if err != nil {
		t.Fatal(err)
	}
	if len(slides) != 2 || len(slides[0].Elements) != 1 || len(slides[1].Elements) != 1 ||
		slides[0].Elements[0].Text != "Opening" || slides[1].Elements[0].Text != "Closing" {
		t.Fatalf("slide chain = %+v", slides)
	}
}

func TestReadMacPowerPoint2TextFrame(t *testing.T) {
	be := binary.BigEndian
	document, master, slide, frame := make([]byte, 164), make([]byte, 58), make([]byte, 58), make([]byte, 28)
	be.PutUint16(document[34:], 1)
	be.PutUint16(document[48:], 540)
	be.PutUint16(document[50:], 720)
	be.PutUint32(master, 2)
	be.PutUint16(master[20:], 5) // The master references an empty text zone.
	be.PutUint16(master[26:], 0xffff)
	be.PutUint32(slide, 0xffffffff)
	be.PutUint16(slide[20:], 4)
	be.PutUint16(slide[26:], 3)
	be.PutUint16(slide[28:], 1)
	slide[30] = 1
	be.PutUint16(frame[4:], 100)
	be.PutUint16(frame[6:], 200)
	frame[8] = 2
	be.PutUint16(frame[22:], 2)
	// Each paragraph stores alignment, outline level, MacRoman text and absolute style offsets.
	text := []byte{1, 0, 0, 4, 'C', 'a', 'f', 0x8e, 0, 8, 0, 0, 20, 2, 0, 21, 0, 0}
	text = append(text, 0, 1, 0, 4, 'N', 'e', 'x', 't', 0, 0)
	data := testPowerPoint2File(be, [][]byte{document, master, slide, frame, text, nil})
	header := make([]byte, 128)
	header[1], header[2] = 1, 'x'
	copy(header[65:], "SLDSPPNT")
	be.PutUint32(header[83:], uint32(len(data)))
	for _, input := range [][]byte{data, append(header, data...)} {
		slides, err := Read(t.Context(), input)
		if err != nil {
			t.Fatal(err)
		}
		if len(slides) != 1 || slides[0].Width != 720 || slides[0].Height != 540 || len(slides[0].Elements) != 1 {
			t.Fatalf("unexpected Macintosh page: %+v", slides)
		}
		item := slides[0].Elements[0]
		if item.Width != 200 || item.Height != 100 || item.Text != "Café\nNext" || item.TextBox == nil {
			t.Fatalf("unexpected Macintosh text frame: %+v", item)
		}
		paragraphs := item.TextBox.Paragraphs
		if len(paragraphs) != 2 || paragraphs[0].Alignment != AlignCenter ||
			paragraphs[0].FontFamily != "Helvetica" || paragraphs[0].FontStyle != 2 || paragraphs[0].FontSize != 20 {
			t.Fatalf("unexpected Macintosh paragraphs: %+v", paragraphs)
		}
	}
}

func TestPowerPoint2KeepsSavedSchemeAndCharacterRuns(t *testing.T) {
	le := binary.LittleEndian
	scheme := make([]byte, 96)
	le.PutUint16(scheme[23:], 7)
	scheme[28] = 0x80 // Red background in this scheme.
	scheme[38] = 0x88 // Green text.
	index := make([]byte, 20)
	le.PutUint16(index, 0x8001)
	le.PutUint16(index[4:], 1)
	le.PutUint16(index[10:], 2)
	le.PutUint16(index[16:], 1)
	zone := testPowerPoint2TextZone("Title")
	le.PutUint16(zone[26:], AlignCenter)
	boundary := 42 + len("Title") + 8
	le.PutUint16(zone[boundary-2:], 1)
	record := make([]byte, 14)
	le.PutUint16(record, uint16(len("Title")))
	le.PutUint16(record[4:], 36)
	le.PutUint16(record[6:], 3)
	record[8] = 1
	zone = append(zone[:boundary], append(record, zone[boundary:]...)...)
	d := ppt2Deck{
		data: append(scheme, zone...),
		zones: []ppt2Zone{
			{start: 0, length: len(scheme)},
			{start: len(scheme), length: len(zone)},
		},
		fonts: []ppt4Font{{name: "Helv"}},
	}
	palette := d.palette(index, 0)
	if background := ppt2Color(palette, 0); background != 0x000080 {
		t.Fatalf("scheme background = %#x", background)
	}
	blocks, err := d.textBlocks(1, palette)
	if err != nil {
		t.Fatal(err)
	}
	p := blocks[0].paragraphs[0]
	if p.Text != "Title" || p.Alignment != AlignCenter || p.FontSize != 36 || p.FontFamily != "Helv" ||
		p.FontStyle != 3 || len(p.Runs) != 1 || p.Runs[0].Color != (TextColor{RGB: 0x008800, Set: true}) {
		t.Errorf("character formatting = %+v", p)
	}
}

func TestPowerPoint2PatternMasks(t *testing.T) {
	for _, tc := range []struct {
		id        byte
		wantWhite int
	}{
		{id: 1, wantWhite: 64},
		{id: 2, wantWhite: 0},
		{id: 3, wantWhite: 56},
	} {
		mask, err := ppt2Pattern(tc.id)
		if err != nil {
			t.Fatalf("ppt2Pattern(%d): %v", tc.id, err)
		}
		white := 0
		for _, row := range mask {
			white += bits.OnesCount8(row)
		}
		if white != tc.wantWhite {
			t.Errorf("pattern %d white pixels = %d, want %d", tc.id, white, tc.wantWhite)
		}
	}
	if _, err := ppt2Pattern(40); err == nil {
		t.Fatal("pattern outside the PowerPoint 2.0 table was accepted")
	}
}

func TestPowerPoint2KeepsRulerIndentsAndDecimalTabs(t *testing.T) {
	le := binary.LittleEndian
	table := make([]byte, 20)
	le.PutUint16(table, 0x8001)
	le.PutUint16(table[4:], 1)
	le.PutUint16(table[10:], 2)
	le.PutUint16(table[16:], 1)
	le.PutUint16(table[18:], 1)
	ruler := make([]byte, 58)
	le.PutUint16(ruler[10:], 550)
	le.PutUint16(ruler[12:], 350)
	le.PutUint16(ruler[14:], 100)
	le.PutUint16(ruler[16:], 150)
	le.PutUint16(ruler[52:], 1)
	le.PutUint16(ruler[54:], 2932)
	text := testPowerPoint2TextZone("Budget\t10.25\rDetails")
	le.PutUint16(text[len(text)-2:], 2)
	runs := make([]byte, 12)
	le.PutUint16(runs, uint16(len("Budget\t10.25\r")))
	le.PutUint16(runs[6:], uint16(len("Details")))
	le.PutUint16(runs[8:], 1)
	le.PutUint16(runs[10:], AlignRight)
	text = append(text, runs...)
	frame := make([]byte, ppt2FrameRecordSize)
	le.PutUint16(frame[4:], 4320)
	le.PutUint16(frame[6:], 5760)
	frame[8] = 2
	deck := &ppt2Deck{data: append(append(frame, ruler...), text...), zones: []ppt2Zone{
		{start: 0, length: len(frame)},
		{start: len(frame), length: len(ruler)},
		{start: len(frame) + len(ruler), length: len(text)},
	}}
	deck.rulers = deck.readRulers(table)
	elements, err := deck.elements(ppt2SlideRef{frameID: 0, textID: 2}, 0, 0, 1, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(elements) != 1 || elements[0].TextBox == nil {
		t.Fatalf("expected one budget text box, got %+v", elements)
	}
	paragraphs := elements[0].TextBox.Paragraphs
	if len(paragraphs) != 2 || paragraphs[0].Text != "Budget\t10.25" ||
		len(paragraphs[0].TabStops) != 1 || paragraphs[0].TabStops[0] != (TextTabStop{Position: 366.5, Kind: TabDecimal}) {
		t.Fatalf("budget ruler = %+v", paragraphs)
	}
	p := paragraphs[1]
	if p.Text != "Details" || p.LeftMargin != 68.75 || p.FirstMargin != 43.75 ||
		p.Alignment != AlignRight || p.LineSpacing != 100 || p.After != -48 {
		t.Fatalf("outline paragraph = %+v", p)
	}
}

func TestPowerPoint2PatternFrameProducesVectorTile(t *testing.T) {
	frame := make([]byte, ppt2FrameRecordSize)
	binary.LittleEndian.PutUint16(frame[4:], 400)
	binary.LittleEndian.PutUint16(frame[6:], 640)
	frame[8] = 1  // Rectangle.
	frame[10] = 1 // Filled.
	frame[13] = 4 // Foreground palette entry.
	frame[15] = 0 // Background palette entry.
	frame[17] = 3 // 8×8 hatch pattern.
	deck := &ppt2Deck{data: frame, zones: []ppt2Zone{{start: 0, length: len(frame)}}}
	elements, err := deck.elements(ppt2SlideRef{frameID: 0, textID: 0xffff}, 0, 0, 1, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(elements) != 1 {
		t.Fatalf("got %d elements, want one pattern-filled rectangle", len(elements))
	}
	if elements[0].Tile == nil || !elements[0].Tile.Pattern || elements[0].Tile.Mask == nil || !elements[0].Image.Empty() {
		t.Fatalf("PowerPoint 2.0 pattern frame did not produce a vector tile: %#v", elements[0])
	}
	if elements[0].Style.Filled {
		t.Fatal("pattern frame kept a solid-color fill that would cover its vector tile")
	}
}

func testPowerPoint2Deck(slideSize int, text string, additional ...string) []byte {
	zoneCount := 2 + 3*(1+len(additional))
	zones := make([][]byte, zoneCount)
	zones[0] = make([]byte, 192) // Document zone.
	// The printable page is 720 × 540 points, in eighth-point units.
	binary.LittleEndian.PutUint16(zones[0][40:], 5760)
	binary.LittleEndian.PutUint16(zones[0][42:], 4320)
	binary.LittleEndian.PutUint16(zones[0][30:], 1) // Master at the head of the linked list.
	zones[1] = testPowerPoint2Slide(slideSize, 2, 0xffff, 0xffff, 0, false)
	for i, label := range append([]string{text}, additional...) {
		id := 2 + i*3
		next := uint32(id + 3)
		if int(next) >= zoneCount {
			next = 0xffffffff
		}
		zones[id] = testPowerPoint2Slide(slideSize, next, uint16(id+2), uint16(id+1), 1, true)
		zones[id+1] = make([]byte, ppt2FrameRecordSize)
		binary.LittleEndian.PutUint16(zones[id+1][4:], 5760)
		binary.LittleEndian.PutUint16(zones[id+1][6:], 4320)
		zones[id+1][8] = 2 // Text frame.
		zones[id+2] = testPowerPoint2TextZone(label)
	}

	return testPowerPoint2File(binary.LittleEndian, zones)
}

func testPowerPoint2File(order binary.ByteOrder, zones [][]byte) []byte {
	directoryEnd := ppt2HeaderSize + len(zones)*ppt2ZoneEntrySize
	total := directoryEnd
	for _, zone := range zones {
		total += len(zone)
	}
	data := make([]byte, total+4)
	order.PutUint32(data, 0x0baddeed)
	order.PutUint32(data[4:], 2)
	order.PutUint32(data[8:], ppt2HeaderSize)
	order.PutUint16(data[12:], uint16(len(zones)))
	order.PutUint16(data[14:], 4)
	order.PutUint32(data[16:], uint32(total))
	cursor := directoryEnd
	for id, zone := range zones {
		entry := ppt2HeaderSize + id*ppt2ZoneEntrySize
		order.PutUint32(data[entry:], uint32(len(zone)))
		order.PutUint32(data[entry+4:], uint32(cursor))
		copy(data[cursor:], zone)
		cursor += len(zone)
	}
	copy(data[total:], data[:4])
	return data
}

func testPowerPoint2Slide(size int, next uint32, textID, frameID, frameCount uint16, useMaster bool) []byte {
	data := make([]byte, size)
	binary.LittleEndian.PutUint32(data, next)
	binary.LittleEndian.PutUint16(data[12:], textID)
	binary.LittleEndian.PutUint16(data[16:], frameID)
	binary.LittleEndian.PutUint16(data[18:], frameCount)
	if useMaster {
		data[20] = 1
	}
	return data
}

func testPowerPoint2TextZone(text string) []byte {
	data := make([]byte, 40+2+len(text)+8+8)
	binary.LittleEndian.PutUint16(data[40:], uint16(len(text)))
	copy(data[42:], text)
	// Zero character-format and ruler entries follow the 8-byte headers.
	return data
}
