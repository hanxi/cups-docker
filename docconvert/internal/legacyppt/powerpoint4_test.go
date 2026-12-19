package legacyppt

import (
	"context"
	"encoding/binary"
	"os"
	"testing"
)

func TestParsePowerPoint4StreamUsesHeaderZoneDirectory(t *testing.T) {
	const (
		directoryStart = 32
		zoneCount      = 2
		dataStart      = directoryStart + zoneCount*ppt4DirectoryItem
	)
	stream := make([]byte, 96)
	copy(stream, ppt4Magic)
	binary.LittleEndian.PutUint32(stream[4:8], 4)
	binary.LittleEndian.PutUint32(stream[8:12], directoryStart)
	binary.LittleEndian.PutUint16(stream[12:14], zoneCount)
	binary.LittleEndian.PutUint16(stream[14:16], ppt4DirectoryItem)
	binary.LittleEndian.PutUint32(stream[16:20], uint32(len(stream)))
	binary.LittleEndian.PutUint16(stream[22:24], 1)
	// The high bits are flags; the low 29 bits carry the zone length.
	binary.LittleEndian.PutUint32(stream[directoryStart:directoryStart+4], 0xe0000010)
	binary.LittleEndian.PutUint32(stream[directoryStart+4:directoryStart+8], dataStart)
	binary.LittleEndian.PutUint32(stream[directoryStart+8:directoryStart+12], 0x20)
	binary.LittleEndian.PutUint32(stream[directoryStart+12:directoryStart+16], dataStart+16)

	got, err := parsePowerPoint4Stream(stream)
	if err != nil {
		t.Fatal(err)
	}
	if got.dataStart != dataStart || got.docZoneID != 1 || got.end != len(stream) {
		t.Fatalf("header fields = dataStart %d, docZoneID %d, end %d", got.dataStart, got.docZoneID, got.end)
	}
	if len(got.zones) != zoneCount || got.zones[0].start != dataStart || got.zones[0].length != 16 {
		t.Fatalf("first zone = %+v; all zones: %+v", got.zones[0], got.zones)
	}
	if got.zones[1].start != dataStart+16 || got.zones[1].length != 32 {
		t.Fatalf("second zone = %+v", got.zones[1])
	}
}

func TestParsePowerPoint4StreamRejectsInvalidDirectoryAndDocumentZone(t *testing.T) {
	newStream := func() []byte {
		stream := make([]byte, 64)
		copy(stream, ppt4Magic)
		binary.LittleEndian.PutUint32(stream[4:8], 4)
		binary.LittleEndian.PutUint32(stream[8:12], 24)
		binary.LittleEndian.PutUint16(stream[12:14], 1)
		binary.LittleEndian.PutUint16(stream[14:16], ppt4DirectoryItem)
		binary.LittleEndian.PutUint32(stream[16:20], uint32(len(stream)))
		return stream
	}
	t.Run("directory past end", func(t *testing.T) {
		stream := newStream()
		binary.LittleEndian.PutUint32(stream[8:12], uint32(len(stream)-4))
		if _, err := parsePowerPoint4Stream(stream); err == nil {
			t.Fatal("expected malformed directory error")
		}
	})
	t.Run("document zone outside directory", func(t *testing.T) {
		stream := newStream()
		binary.LittleEndian.PutUint16(stream[22:24], 1)
		if _, err := parsePowerPoint4Stream(stream); err == nil {
			t.Fatal("expected invalid document zone error")
		}
	})
}

func TestReadFlatPowerPoint3ZoneGraph(t *testing.T) {
	const (
		version = 3
		count   = 7
	)
	zones := make([][]byte, count)
	zones[0] = nil // no text on the single blank slide
	zones[1] = make([]byte, 32)
	zones[2] = make([]byte, 38) // content: text zone, frame zone, remaining metadata
	binary.LittleEndian.PutUint32(zones[2][4:], 1)
	zones[3] = make([]byte, 32) // slide record
	binary.LittleEndian.PutUint32(zones[3][8:], 2)
	zones[4] = make([]byte, 32) // slide list
	binary.LittleEndian.PutUint16(zones[4], 1)
	binary.LittleEndian.PutUint32(zones[4][28:], 3)
	zones[5] = make([]byte, 10) // document root
	binary.LittleEndian.PutUint32(zones[5][6:], 4)
	zones[6] = make([]byte, 106) // document
	for offset, value := range map[int]int16{8: -2880, 10: -2160, 12: 2880, 14: 2160} {
		binary.LittleEndian.PutUint16(zones[6][offset:], uint16(value))
	}
	binary.LittleEndian.PutUint32(zones[6][34:], 5)

	directoryStart := ppt4HeaderSize
	dataStart := directoryStart + count*ppt4DirectoryItem
	stream := make([]byte, dataStart)
	copy(stream, ppt4Magic)
	binary.LittleEndian.PutUint32(stream[4:], version)
	binary.LittleEndian.PutUint32(stream[8:], uint32(directoryStart))
	binary.LittleEndian.PutUint16(stream[12:], count)
	binary.LittleEndian.PutUint16(stream[22:], 6)
	for i, zone := range zones {
		entry := directoryStart + i*ppt4DirectoryItem
		binary.LittleEndian.PutUint32(stream[entry:], uint32(len(zone)))
		binary.LittleEndian.PutUint32(stream[entry+4:], uint32(len(stream)))
		stream = append(stream, zone...)
	}
	binary.LittleEndian.PutUint32(stream[16:], uint32(len(stream)))

	got, err := Read(context.Background(), stream)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Width != 720 || got[0].Height != 540 {
		t.Fatalf("flat PowerPoint 3.0 slides = %+v, want one 720x540 page", got)
	}
}

func TestPowerPoint4StructuredTextBlocksKeepEmptySlotsAndPositions(t *testing.T) {
	zone := make([]byte, 12)
	addBlock := func(text string, bounds [4]int16) {
		start := len(zone)
		zone = append(zone, make([]byte, 60)...)
		for i, value := range bounds {
			binary.LittleEndian.PutUint16(zone[start+10+i*2:], uint16(value*8))
		}
		binary.LittleEndian.PutUint32(zone[start+56:], uint32(len(text)))
		zone = append(zone, text...)
		if len(text)%2 != 0 {
			zone = append(zone, 0)
		}
		for _, record := range []struct {
			kind   uint16
			stride uint16
		}{{kind: 12, stride: 16}, {kind: 24, stride: 28}} {
			header := make([]byte, 12)
			binary.LittleEndian.PutUint16(header, record.kind)
			binary.LittleEndian.PutUint16(header[6:], record.stride)
			zone = append(zone, header...)
		}
	}
	addBlock("Visible", [4]int16{80, 160, 480, 240})
	addBlock("", [4]int16{240, 320, 560, 400})

	got, structured, err := ppt4StructuredTextBlocks(context.Background(), zone, 5, 7)
	if err != nil {
		t.Fatal(err)
	}
	if !structured || len(got) != 2 {
		t.Fatalf("structured=%v, got %d blocks, want two parsed slots", structured, len(got))
	}
	want := []ppt4TextBlock{
		{Text: "Visible", Bounds: ppt4TextBox{left: 85, top: 167, width: 400, height: 80}},
		{Text: "", Bounds: ppt4TextBox{left: 245, top: 327, width: 320, height: 80}},
	}
	for i := range want {
		if got[i].Text != want[i].Text || got[i].Bounds != want[i].Bounds {
			t.Errorf("block %d = %+v, want text and bounds %+v", i, got[i], want[i])
		}
	}
}

func TestPowerPoint4TextStylesDoNotTruncateUncoveredCharacters(t *testing.T) {
	paragraphs := ppt4TextParagraphs(
		[]byte("whole text"), "whole text",
		[]ppt4CharacterStyle{{count: 5, size: 28}},
		[]ppt4ParagraphStyle{{count: 10}},
	)
	if len(paragraphs) != 1 || paragraphs[0].Text != "whole text" || len(paragraphs[0].Runs) != 0 || paragraphs[0].FontSize != 18 {
		t.Fatalf("incomplete character-style coverage changed the text: %+v", paragraphs)
	}

	paragraphs = ppt4TextParagraphs(
		[]byte("red!blue!"), "red!blue!",
		[]ppt4CharacterStyle{
			{count: 4, size: 18, color: TextColor{RGB: 0xc00000, Set: true}},
			{count: 5, size: 18, color: TextColor{RGB: 0x003366, Set: true}},
		},
		[]ppt4ParagraphStyle{{count: 9}},
	)
	if len(paragraphs) != 1 || len(paragraphs[0].Runs) != 2 ||
		paragraphs[0].Runs[0].End != 4 || paragraphs[0].Runs[0].Color.RGB != 0xc00000 ||
		paragraphs[0].Runs[1].End != 9 || paragraphs[0].Runs[1].Color.RGB != 0x003366 {
		t.Fatalf("character run colors were not retained: %+v", paragraphs)
	}

	colorRef := make([]byte, 16)
	binary.LittleEndian.PutUint32(colorRef, 5)
	binary.LittleEndian.PutUint16(colorRef[6:], 18)
	binary.LittleEndian.PutUint32(colorRef[10:], 0xfe123456)
	if got := ppt4CharacterStyleFromRecord(colorRef).color; got != (TextColor{RGB: 0x123456, Set: true}) {
		t.Fatalf("literal character color = %+v", got)
	}
}

func TestPowerPoint4CorpusFollowsSlideListAndTextFrames(t *testing.T) {
	data, err := os.ReadFile("../../testdata/legacy/PowerPoint4.pp40.ppt")
	if err != nil {
		t.Fatal(err)
	}
	slides, err := Read(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	if len(slides) != 87 {
		t.Fatalf("got %d slides from the PP40 slide list, want 87", len(slides))
	}
	positionedText := false
	for _, slide := range slides {
		for _, element := range slide.Elements {
			if element.Text != "" && (element.Transform.X != 36 || element.Transform.Y != 36 || element.Width != slide.Width-72 || element.Height != slide.Height-72) {
				positionedText = true
			}
		}
	}
	if !positionedText {
		t.Fatal("the PP40 corpus did not exercise recorded text-block geometry")
	}
	paragraphStyles := false
	for _, element := range slides[0].Elements {
		if len(element.TextBox.Paragraphs) == 2 && element.TextBox.Paragraphs[0].FontSize == 28 &&
			element.TextBox.Paragraphs[0].Alignment == AlignRight && element.TextBox.Paragraphs[0].LineSpacing == 100 &&
			element.TextBox.Paragraphs[0].After == 20 {
			paragraphStyles = true
		}
	}
	if !paragraphStyles {
		t.Fatal("the PP40 corpus did not exercise recorded character and paragraph styles")
	}
}
