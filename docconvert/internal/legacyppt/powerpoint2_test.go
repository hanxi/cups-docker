package legacyppt

import (
	"bytes"
	"context"
	"encoding/binary"
	"image/png"
	"testing"
)

func TestReadPowerPoint2WindowsSlideChainAndSearchableText(t *testing.T) {
	data := testPowerPoint2Deck("Classic presentation")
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
	data := testPowerPoint2Deck("Cycle")
	// Slide zone 2 points back to itself instead of to master zone 1.
	directoryStart := int(binary.LittleEndian.Uint32(data[8:]))
	zone2Offset := int(binary.LittleEndian.Uint32(data[directoryStart+2*8+4:]))
	binary.LittleEndian.PutUint32(data[zone2Offset:], 2)
	if _, err := readPowerPoint2(context.Background(), data); err == nil {
		t.Fatal("cyclic PowerPoint 2.0 slide chain was accepted")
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
		picture, err := ppt2Pattern(tc.id)
		if err != nil {
			t.Fatalf("ppt2Pattern(%d): %v", tc.id, err)
		}
		img, err := png.Decode(bytes.NewReader(picture.Raster))
		if err != nil {
			t.Fatal(err)
		}
		white := 0
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if r == 0xffff && g == 0xffff && b == 0xffff {
					white++
				}
			}
		}
		if white != tc.wantWhite {
			t.Errorf("pattern %d white pixels = %d, want %d", tc.id, white, tc.wantWhite)
		}
	}
	if _, err := ppt2Pattern(40); err == nil {
		t.Fatal("pattern outside the PowerPoint 2.0 table was accepted")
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
	elements, err := deck.elements(ppt2SlideRef{frameID: 0, textID: 0xffff}, 0, 0, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(elements) != 1 {
		t.Fatalf("got %d elements, want one pattern-filled rectangle", len(elements))
	}
	if elements[0].Tile == nil || !elements[0].Tile.Pattern || len(elements[0].Image.Raster) == 0 {
		t.Fatalf("PowerPoint 2.0 pattern frame did not produce a raster mask and vector tile: %#v", elements[0])
	}
	if elements[0].Style.Filled {
		t.Fatal("pattern frame kept a solid-color fill that would cover its vector tile")
	}
}

func testPowerPoint2Deck(text string) []byte {
	const zoneCount = 5
	zones := make([][]byte, zoneCount)
	zones[0] = make([]byte, 192) // Document zone.
	// The printable page is 720 × 540 points, in eighth-point units.
	binary.LittleEndian.PutUint16(zones[0][40:], 4320)
	binary.LittleEndian.PutUint16(zones[0][42:], 5760)
	binary.LittleEndian.PutUint16(zones[0][30:], 2) // Last slide in the linked list.
	zones[1] = testPowerPoint2Slide(0xffffffff, 0xffff, 0xffff, 0, false)
	zones[2] = testPowerPoint2Slide(1, 4, 3, 1, true)
	zones[3] = make([]byte, ppt2FrameRecordSize)
	binary.LittleEndian.PutUint16(zones[3][4:], 4320)
	binary.LittleEndian.PutUint16(zones[3][6:], 5760)
	zones[3][8] = 2 // Text frame.
	zones[4] = testPowerPoint2TextZone(text)

	directoryEnd := ppt2HeaderSize + zoneCount*ppt2ZoneEntrySize
	total := directoryEnd
	for _, zone := range zones {
		total += len(zone)
	}
	data := make([]byte, total+4)
	copy(data, ppt4Magic)
	binary.LittleEndian.PutUint32(data[4:], 2)
	binary.LittleEndian.PutUint32(data[8:], ppt2HeaderSize)
	binary.LittleEndian.PutUint16(data[12:], zoneCount)
	binary.LittleEndian.PutUint16(data[14:], 4)
	binary.LittleEndian.PutUint32(data[16:], uint32(total))
	binary.LittleEndian.PutUint16(data[22:], 0) // Document zone ID.
	cursor := directoryEnd
	for id, zone := range zones {
		entry := ppt2HeaderSize + id*ppt2ZoneEntrySize
		binary.LittleEndian.PutUint32(data[entry:], uint32(len(zone)))
		binary.LittleEndian.PutUint32(data[entry+4:], uint32(cursor))
		copy(data[cursor:], zone)
		cursor += len(zone)
	}
	copy(data[total:], ppt4Magic)
	return data
}

func testPowerPoint2Slide(previous uint32, textID, frameID, frameCount uint16, useMaster bool) []byte {
	data := make([]byte, ppt2SlideRecordSize)
	binary.LittleEndian.PutUint32(data, previous)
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
