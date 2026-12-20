package legacyppt

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"testing"
	"time"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb"
	"github.com/hanxi/cups-web/docconvert/internal/officebinary"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/text/encoding/charmap"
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
	windows := testFlatPowerPoint3(binary.LittleEndian)
	mac := testFlatPowerPoint3(binary.BigEndian)
	header := make([]byte, 256) // MacBinary II with a padded secondary header.
	header[1], header[2] = 1, 'x'
	copy(header[65:], "SLD3PPT3")
	binary.BigEndian.PutUint32(header[83:], uint32(len(mac)))
	binary.BigEndian.PutUint16(header[120:], 13)
	header[122] = 129
	wrapped := append(header, mac...)
	for _, test := range []struct {
		name string
		data []byte
	}{
		{"Windows", windows},
		{"Macintosh data fork", mac},
		{"MacBinary", wrapped},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := Read(t.Context(), test.data)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].Width != 720 || got[0].Height != 540 {
				t.Fatalf("flat PowerPoint 3.0 slides = %+v, want one 720x540 page", got)
			}
		})
	}
	if _, err := Read(t.Context(), wrapped[:len(wrapped)-1]); err == nil {
		t.Fatal("truncated MacBinary data fork was accepted")
	}
}

func testFlatPowerPoint3(order binary.ByteOrder) []byte {
	const (
		version = 3
		count   = 7
	)
	zones := make([][]byte, count)
	zones[0] = nil // no text on the single blank slide
	zones[1] = make([]byte, 32)
	zones[2] = make([]byte, 38) // content: text zone, frame zone, remaining metadata
	order.PutUint32(zones[2][4:], 1)
	zones[3] = make([]byte, 32) // slide record
	order.PutUint32(zones[3][8:], 2)
	zones[4] = make([]byte, 32) // slide list
	order.PutUint16(zones[4], 1)
	order.PutUint32(zones[4][28:], 3)
	zones[5] = make([]byte, 10) // document root
	order.PutUint32(zones[5][6:], 4)
	zones[6] = make([]byte, 106) // document
	bounds := [4]int16{-2880, -2160, 2880, 2160}
	if order == binary.BigEndian {
		bounds = [4]int16{-2160, -2880, 2160, 2880}
	}
	for i, value := range bounds {
		order.PutUint16(zones[6][8+i*2:], uint16(value))
	}
	order.PutUint32(zones[6][34:], 5)

	directoryStart := ppt4HeaderSize
	dataStart := directoryStart + count*ppt4DirectoryItem
	stream := make([]byte, dataStart)
	order.PutUint32(stream, 0x0baddeed)
	order.PutUint32(stream[4:], version)
	order.PutUint32(stream[8:], uint32(directoryStart))
	order.PutUint16(stream[12:], count)
	order.PutUint16(stream[22:], 6)
	for i, zone := range zones {
		entry := directoryStart + i*ppt4DirectoryItem
		order.PutUint32(stream[entry:], uint32(len(zone)))
		order.PutUint32(stream[entry+4:], uint32(len(stream)))
		stream = append(stream, zone...)
	}
	order.PutUint32(stream[16:], uint32(len(stream)))
	return stream
}

func TestPowerPoint4StructuredTextBlocksKeepEmptySlotsAndPositions(t *testing.T) {
	zone := make([]byte, 12)
	addBlock := func(text string, bounds [4]int16) {
		start := len(zone)
		zone = append(zone, make([]byte, 60)...)
		binary.LittleEndian.PutUint16(zone[start:], 4)
		binary.LittleEndian.PutUint16(zone[start+2:], 3)
		zone[start+4] = 0x80 // Bottom anchored and no automatic wrapping.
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
			if record.kind == 24 && text != "" {
				binary.LittleEndian.PutUint32(header[8:], 1)
				zone = append(zone, header...)
				paragraph := make([]byte, 26)
				binary.LittleEndian.PutUint32(paragraph, uint32(len(text)))
				zone = append(zone, paragraph...)
				continue
			}
			zone = append(zone, header...)
		}
	}
	addBlock("Visible", [4]int16{80, 160, 480, 240})
	addBlock("", [4]int16{240, 320, 240, 400})

	rulers := map[uint16]ppt4Ruler{3: {left: [5]int16{112}, first: [5]int16{96}}}
	got, structured, err := ppt4StructuredTextBlocks(context.Background(), zone, 5, 7, nil, nil, rulers, binary.LittleEndian)
	if err != nil {
		t.Fatal(err)
	}
	if !structured || len(got) != 2 {
		t.Fatalf("structured=%v, got %d blocks, want two parsed slots", structured, len(got))
	}
	want := []ppt4TextBlock{
		{Text: "Visible", Bounds: ppt4TextBox{left: 85, top: 167, width: 400, height: 80}},
		{Text: "", Bounds: ppt4TextBox{left: 245, top: 327, height: 80}},
	}
	for i := range want {
		if got[i].Text != want[i].Text || got[i].Bounds != want[i].Bounds {
			t.Errorf("block %d = %+v, want text and bounds %+v", i, got[i], want[i])
		}
	}
	if p := got[0].Paragraphs[0]; p.LeftMargin != 14 || p.FirstMargin != 12 {
		t.Fatalf("Windows text block uses the wrong ruler: %+v", p)
	}
	if box := ppt4TextElement(got[0]).TextBox; !box.NoWrap || box.Anchor != 2 {
		t.Fatalf("Windows text block uses the wrong layout: %+v", box)
	}
}

func TestPowerPoint4TextStylesDoNotTruncateUncoveredCharacters(t *testing.T) {
	paragraphs := ppt4TextParagraphs(
		[]byte("whole text"), "whole text",
		[]ppt4CharacterStyle{{count: 5, size: 28}},
		[]ppt4ParagraphStyle{{count: 10}},
		charmap.Windows1252,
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
		charmap.Windows1252,
	)
	if len(paragraphs) != 1 || len(paragraphs[0].Runs) != 2 ||
		paragraphs[0].Runs[0].End != 4 || paragraphs[0].Runs[0].Color.RGB != 0xc00000 ||
		paragraphs[0].Runs[1].End != 9 || paragraphs[0].Runs[1].Color.RGB != 0x003366 {
		t.Fatalf("character run colors were not retained: %+v", paragraphs)
	}

	colorRef := make([]byte, 16)
	binary.LittleEndian.PutUint32(colorRef, 5)
	binary.LittleEndian.PutUint16(colorRef[6:], 18)
	binary.LittleEndian.PutUint16(colorRef[10:], 1)
	binary.LittleEndian.PutUint16(colorRef[12:], 12) // Baseline script, separate from the color index.
	palette := []byte{0, 0, 0, 0, 0x56, 0x34, 0x12, 1}
	if got := ppt4CharacterStyleFromRecord(colorRef, palette, nil, binary.LittleEndian).color; got != (TextColor{RGB: 0x123456, Set: true}) {
		t.Fatalf("indexed character color = %+v", got)
	}
}

func TestPowerPoint34FontTablesPreserveIDsAndStyles(t *testing.T) {
	for _, version := range []uint32{3, 4} {
		headerSize, countAt := 18, 6
		if version == 3 {
			headerSize, countAt = 16, 4
		}
		const stride = 66
		table := make([]byte, headerSize+2*stride)
		le := binary.LittleEndian
		le.PutUint16(table, 0x8001)
		le.PutUint16(table[countAt:], 2)
		le.PutUint16(table[countAt+6:], 64)
		entry := table[headerSize+stride:]
		le.PutUint16(entry, 1)
		le.PutUint16(entry[10:], 700)
		copy(entry[20:], "Times New Roman")
		fonts := ppt4Fonts(table, nil, le, version)
		record := make([]byte, 16)
		le.PutUint16(record[4:], 1)
		le.PutUint16(record[8:], 2)
		got := ppt4CharacterStyleFromRecord(record, nil, fonts, le)
		if len(fonts) != 2 || fonts[0] != (ppt4Font{}) || got.font != (ppt4Font{name: "Times New Roman", style: 3}) {
			t.Fatalf("PowerPoint %d font table %v and run font %+v", version, fonts, got.font)
		}
	}
	table := make([]byte, 24)
	be := binary.BigEndian
	be.PutUint16(table, 0x8001)
	be.PutUint16(table[6:], 1)
	be.PutUint16(table[12:], 4)
	be.PutUint16(table[18:], 1)
	be.PutUint32(table[20:], 1)
	definition := make([]byte, 12)
	be.PutUint32(definition, 2)
	zones := map[uint32][]byte{1: definition, 2: {9, 'H', 'e', 'l', 'v', 'e', 't', 'i', 'c', 'a'}}
	fonts := ppt4Fonts(table, func(id uint32) []byte { return zones[id] }, be, 4)
	if len(fonts) != 1 || fonts[0].name != "Helvetica" {
		t.Fatalf("Macintosh font table: %v", fonts)
	}
}

func TestPowerPoint4CharacterRunsSpanParagraphsAndKeepSoftBreaks(t *testing.T) {
	raw := []byte("first\r\r\xe9l\xe8ve\vNext\r")
	paragraphs := ppt4TextParagraphs(raw, "first\n\nélève\nNext", []ppt4CharacterStyle{
		{count: 6, size: 32},
		{count: 1, size: 8},
		{count: 5, size: 28},
		{count: 6, size: 22},
	}, []ppt4ParagraphStyle{{count: 6}, {count: 1}, {count: 11}}, charmap.Windows1252)
	if len(paragraphs) != 3 || paragraphs[0].FontSize != 32 || paragraphs[1].FontSize != 8 ||
		paragraphs[2].FontSize != 28 || paragraphs[2].Text != "élève\nNext" {
		t.Fatalf("paragraphs lost their font sizes or breaks: %+v", paragraphs)
	}
	runs := paragraphs[2].Runs
	if len(runs) != 2 || runs[0].End != len("élève") || runs[0].Size != 28 ||
		runs[1].End != len("élève\nNext") || runs[1].Size != 22 {
		t.Fatalf("incorrect UTF-8 run boundaries: %+v", runs)
	}
}

func TestPowerPoint4ColorSchemeMapsTheSelectedSchemeAndRGBSlots(t *testing.T) {
	const schemeID = 1
	table := make([]byte, 18+2*6)
	binary.LittleEndian.PutUint16(table[6:], 2)
	binary.LittleEndian.PutUint16(table[12:], 1) // two scheme entries
	binary.LittleEndian.PutUint16(table[18:], 1)
	binary.LittleEndian.PutUint32(table[20:], 41)
	binary.LittleEndian.PutUint16(table[24:], 1)
	binary.LittleEndian.PutUint32(table[26:], 42)

	colors := make([]byte, 54+8*8)
	colors[54+3*8+3], colors[54+3*8+5], colors[54+3*8+7] = 0x33, 0x44, 0x55
	palette := ppt4SlideColors(table, schemeID, func(id uint32) []byte {
		if id == 42 {
			return colors
		}
		return nil
	}, nil, binary.LittleEndian, 4)
	if len(palette) != 32 || binary.LittleEndian.Uint32(palette[12:16])&0xffffff != 0x554433 {
		t.Fatalf("scheme palette slot 3 = % x", palette)
	}
	if got, ok := ppt4PaletteColor(palette, 3); !ok || got != 0x554433 {
		t.Fatalf("scheme color reference = %#06x, valid %t", got, ok)
	}
}

func TestPowerPoint4CorpusColorSchemeDirectoryResolves(t *testing.T) {
	data, err := os.ReadFile("../../testdata/legacy/PowerPoint4.pp40.ppt")
	if err != nil {
		t.Fatal(err)
	}
	compound, err := cfb.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	stream, ok := officebinary.RootStream(compound, "PP40")
	if !ok {
		t.Fatal("PP40 stream is missing")
	}
	streamData, err := stream.Read(maxStreamBytes, "PP40")
	if err != nil {
		t.Fatal(err)
	}
	file, err := parsePowerPoint34Stream(streamData, 4)
	if err != nil {
		t.Fatal(err)
	}
	zone := func(id uint32) []byte {
		if id >= uint32(len(file.zones)) {
			return nil
		}
		entry := file.zones[id]
		return streamData[entry.start : entry.start+entry.length]
	}
	document := zone(uint32(file.docZoneID))
	if len(document) < 86 {
		t.Fatalf("short document zone: %d bytes", len(document))
	}
	table := zone(binary.LittleEndian.Uint32(document[82:86]))
	palette := ppt4SlideColors(table, 4, zone, nil, binary.LittleEndian, 4)
	if len(palette) != 32 {
		t.Fatalf("PP40 document color scheme was not resolved: table % x", table)
	}
}

func TestWindowsPowerPoint3PaintUsesSchemeAndSequentialFormatRecords(t *testing.T) {
	le := binary.LittleEndian
	table := make([]byte, 22)
	le.PutUint16(table[4:], 1)
	le.PutUint16(table[16:], 1)
	le.PutUint32(table[18:], 1)
	scheme := make([]byte, 94)
	scheme[33], scheme[35], scheme[37] = 0x20, 0x60, 0xa0
	palette := ppt4SlideColors(table, 0, func(uint32) []byte { return scheme }, nil, le, 3)
	frames := make([]byte, 3*ppt4FrameSize)
	for i := range 3 {
		frame := frames[i*ppt4FrameSize:]
		frame[0], frame[2] = 0x41, 4 // Shape with gradient and a format record.
		le.PutUint16(frame[8:], 800)
		le.PutUint16(frame[10:], 800)
		le.PutUint16(frame[24:], 0xfffd) // Rectangle.
	}
	frames[0] = 4 // An unsupported group still consumes its format record.
	frames[ppt4FrameSize+12] = 0x22
	frames[2*ppt4FrameSize+12] = 0x51
	formats := make([]byte, 60)
	le.PutUint16(formats[30:], 0xfffb) // -5, halfway to black.
	le.PutUint16(formats[50:], 10)     // +10, white.
	got := ppt4FrameAndTextElements(frames, formats, nil, nil, 0, 0, palette, le, 3, nil, nil)
	if len(got) != 2 || got[0].Gradient == nil || got[1].Rectangular == nil {
		t.Fatalf("expected linear and rectangular fills, got %+v", got)
	}
	linear := got[0].Gradient
	if linear.Angle != 90 || len(linear.Stops) != 3 || linear.Stops[0].Color != 0xa06020 ||
		linear.Stops[1] != (GradientStop{Position: .5, Color: 0x503010}) || linear.Stops[2].Color != 0xa06020 {
		t.Fatalf("unexpected reflected ramp %+v", linear)
	}
	rect := got[1].Rectangular
	if rect.FocusX != 1 || rect.FocusY != 0 || len(rect.Stops) != 2 ||
		rect.Stops[0].Color != 0xa06020 || rect.Stops[1].Color != 0xffffff {
		t.Fatalf("unexpected corner gradient %+v", rect)
	}
}

func TestPowerPoint4MasterUsesInsetFramesAndExpandsPrintableFields(t *testing.T) {
	be := binary.BigEndian
	frames := make([]byte, 2*ppt4FrameSize)
	for i := range 2 {
		f := frames[i*ppt4FrameSize:]
		be.PutUint16(f, 1<<13)
		f[2] = 0x80
		be.PutUint16(f[4:], uint16(i*240))
		be.PutUint16(f[8:], uint16(i*240+160))
		be.PutUint16(f[10:], 800)
	}
	const footerText = "Édité ## // ::"
	blocks := []ppt4TextBlock{
		{Text: "Master title prompt", Bounds: ppt4TextBox{left: 5, top: 5, width: 90, height: 10}},
		{
			Text: footerText, Bounds: ppt4TextBox{left: 5, top: 35, width: 90, height: 10},
			Paragraphs: []TextParagraph{{
				Text: footerText, Runs: []TextRun{{End: len("Édité ##"), FontFamily: "Times"}, {End: len(footerText), FontFamily: "Arial"}},
			}},
		},
		{Text: "Unowned prompt", Bounds: ppt4TextBox{left: 5, top: 55, width: 90, height: 10}},
	}
	elements := ppt4FrameAndTextElements(frames, nil, nil, blocks, 0, 0, nil, be, 4, nil, &[2]uint16{0, 0xffff})
	if len(elements) != 1 || elements[0].Text != footerText {
		t.Fatalf("expected the inset footer by itself, got %+v", elements)
	}
	got := EarlyMasterFields(elements[0], 123, time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC))
	const printed = "Édité 123 2026-12-20 09:30"
	runs := got.TextBox.Paragraphs[0].Runs
	if got.Text != printed || !got.TextBox.NoWrap || len(runs) != 2 ||
		runs[0].End != len("Édité 123") || runs[0].FontFamily != "Times" || runs[1].End != len(printed) {
		t.Fatalf("unexpected expanded footer: %q, runs %+v", got.Text, runs)
	}
	if elements[0].TextBox.Paragraphs[0].Text != footerText {
		t.Fatal("expansion changed the shared master")
	}
}

func TestPowerPoint3WindowsLineUsesItsPenAndStoredEndpoints(t *testing.T) {
	frame := make([]byte, ppt4FrameSize)
	frame[1], frame[2] = 1, 0x10 // Solid stroke, arrow at the second endpoint.
	frame[15], frame[17] = 3, 1
	for i, value := range []uint16{800, 640, 400, 640} {
		binary.LittleEndian.PutUint16(frame[4+2*i:], value)
	}
	lines := ppt4FrameAndTextElements(frame, nil, nil, nil, 10, 20,
		[]byte{0, 0, 0, 0, 0x90, 0x40, 0x20, 1}, binary.LittleEndian, 3, nil, nil)
	if len(lines) != 1 || lines[0].Line == nil {
		t.Fatalf("expected a Windows PowerPoint 3 line, got %+v", lines)
	}
	item := lines[0]
	if item.Transform.X != 60 || item.Transform.Y != 100 || item.Width != 50 ||
		item.Style.StrokeWidth != 3 || item.Style.Stroke != 0x204090 ||
		!item.Line.Horizontal || !item.Line.ReverseX || item.Line.Start.Kind != NoArrowhead || item.Line.End.Kind != TriangleArrowhead {
		t.Fatalf("incorrect line geometry or paint: %+v, %+v", item, item.Line)
	}
}

func TestPP40ArrowPresetKeepsNormalizedQuarterTurn(t *testing.T) {
	_, paths, angle, flip, ok := ppt4FrameShape(0x500a)
	if !ok || angle != 0 || flip || len(paths) != 1 || len(paths[0].Segments) != 8 {
		t.Fatalf("got wrong geometry for the rotated and flipped wide arrow: %+v", paths)
	}
	check := func(point slidegeom.Point, x, y float64) {
		t.Helper()
		if math.Abs(point.X-x) > 1e-9 || math.Abs(point.Y-y) > 1e-9 {
			t.Errorf("arrow point = %+v, want (%g, %g)", point, x, y)
		}
	}
	check(paths[0].Segments[0].Points[0], .8, 1)
	check(paths[0].Segments[3].Points[0], .5, 0)
}

func TestMacPowerPoint4CorpusKeepsLineFrames(t *testing.T) {
	data, err := os.ReadFile("../../testdata/legacy/unc-oxford.ppt")
	if err != nil {
		t.Fatal(err)
	}
	slides, err := Read(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	if len(slides) != 38 {
		t.Fatalf("got %d slides, want 38", len(slides))
	}
	// The arrow is stored at frame 38, but its group is frame 11.
	// It must paint before the ellipse at frame 12.
	arrow, ellipse := -1, -1
	for index, item := range slides[25].Elements {
		x, y := item.Transform.X, item.Transform.Y
		if item.Kind == Line && x == 154.875 && y == 136 {
			arrow = index
		}
		if item.Kind == Ellipse && x == 289.375 && y == 223.875 {
			ellipse = index
		}
	}
	if arrow < 0 || ellipse < 0 || arrow >= ellipse {
		t.Fatalf("group arrow and following ellipse painted at positions %d and %d", arrow, ellipse)
	}
	wantArrowTips := map[[2]float64]float64{
		{220.25, 89.25}: 325.875, {220.25, 173.25}: 325.875,
		{220.25, 251.25}: 325.875, {220.25, 323.25}: 220.25,
		{441.25, 89.25}: 546.875, {441.25, 173.25}: 546.875,
		{441.25, 245.25}: 546.875, {441.25, 323.25}: 441.25,
	}
	for _, item := range slides[26].Elements {
		key := [2]float64{item.Transform.X, item.Transform.Y}
		tipX, found := wantArrowTips[key]
		if !found || len(item.Paths) != 1 || len(item.Paths[0].Segments) != 8 {
			continue
		}
		segments := item.Paths[0].Segments
		tip := segments[3].Points[0]
		x, y := item.Transform.Apply(tip.X*item.Width, tip.Y*item.Height)
		if x != tipX || y != key[1]+15.75 || segments[7].Op != slidegeom.ClosePath ||
			!item.Style.Filled || item.Style.Fill != 0xffffff || !item.Style.Stroked || item.Style.Stroke != 0 {
			t.Errorf("incorrect filled arrow at %v ending at (%g, %g): %+v", key, x, y, item)
		}
		delete(wantArrowTips, key)
	}
	if len(wantArrowTips) != 0 {
		t.Errorf("missing filled arrows at %v", wantArrowTips)
	}
	for offset, expected := range []int{12, 9, 23, 15} {
		slide := slides[25+offset]
		count := 0
		for _, item := range slide.Elements {
			if item.Kind != Line || item.Line == nil {
				continue
			}
			count++
			if offset == 1 && (len(item.Line.Dashes) != 2 || item.Line.Dashes[0] != 1 || item.Line.Dashes[1] != 1 || !item.Line.Vertical) {
				t.Fatalf("slide %d has an incorrect dotted line: %+v", slide.Number, item.Line)
			}
		}
		if count != expected {
			t.Errorf("slide %d has %d line frames, want %d", slide.Number, count, expected)
		}
	}
}

func TestPowerPoint34PolygonRecordsStayAlignedWithFrames(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		t.Run(order.String(), func(t *testing.T) {
			words := func(values ...int16) []byte {
				data := make([]byte, 2*len(values))
				for i, value := range values {
					order.PutUint16(data[2*i:], uint16(value))
				}
				return data
			}
			record := func(kind int16) []byte {
				coordinates := []int16{-20, -30, 180, 70, 0, -30, 180, 20, 0, 70}
				if order == binary.BigEndian {
					for i := 0; i < len(coordinates); i += 2 {
						coordinates[i], coordinates[i+1] = coordinates[i+1], coordinates[i]
					}
				}
				return append(words(3, kind), words(coordinates...)...)
			}
			data := append(record(1), record(0)...)
			frames := make([]byte, 2*ppt4FrameSize)
			for i := range 2 {
				frame := frames[i*ppt4FrameSize:]
				if order == binary.BigEndian {
					order.PutUint16(frame, 2<<13|3<<10|1<<6)
					copy(frame[4:], words(160, 80, 480, 720)) // Top, left, bottom, right.
				} else {
					order.PutUint16(frame, 2|3<<3|1<<6)
					copy(frame[4:], words(80, 160, 720, 480))
				}
				frame[12], frame[13], frame[14] = 9, 1, 2
				frame[15], frame[17] = 2, 2
			}
			palette := []byte{0, 0, 0, 0, 255, 0, 0, 1, 0, 0, 255, 1}
			elements := ppt4FrameAndTextElements(frames, nil, data, nil, 5, 10, palette, order, 4, nil, nil)
			if len(elements) != 2 || len(elements[0].Paths) != 1 || len(elements[1].Paths) != 1 {
				t.Fatalf("expected two vector paths, got %+v", elements)
			}
			closed, open := elements[0], elements[1]
			if closed.Width != 80 || closed.Height != 40 || closed.Transform.X != 15 || closed.Transform.Y != 30 ||
				closed.Paths[0].Segments[0].Points[0].X != .1 || len(closed.Paths[0].Segments) != 4 ||
				closed.Tile == nil || closed.Tile.Mask == nil || (*closed.Tile.Mask)[0] != 0x11 {
				t.Fatalf("incorrect pattern or closed polygon geometry: %+v", closed)
			}
			if !open.Paths[0].NoFill || len(open.Paths[0].Segments) != 3 || open.Tile != nil ||
				!open.Style.Stroked || open.Style.StrokeWidth != 2 || open.Style.Stroke != 0xff0000 {
				t.Fatalf("incorrect open polygon geometry or paint: %+v", open)
			}
			visible := ppt4FrameAndTextElements(frames, nil, data, nil, 5, 10, palette, order, 4, nil, &[2]uint16{0, 0xffff})
			if len(visible) != 1 || len(visible[0].Paths) != 1 || !visible[0].Paths[0].NoFill {
				t.Fatalf("skipping a frame shifted its following polygon: %+v", visible)
			}
			truncated := ppt4FrameAndTextElements(frames, nil, data[:len(data)-1], nil, 5, 10, palette, order, 4, nil, nil)
			if len(truncated) != 1 || len(truncated[0].Paths) != 1 || truncated[0].Paths[0].NoFill {
				t.Fatalf("truncated polygon affected the complete record: %+v", truncated)
			}
		})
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
	var withMaster int
	for _, slide := range slides {
		if len(slide.MasterElements) != 0 {
			withMaster++
		}
		for _, element := range slide.MasterElements {
			if element.Text != "" {
				t.Fatalf("slide %d includes a master prompt %q", slide.Number, element.Text)
			}
		}
	}
	if withMaster != 86 {
		t.Fatalf("got %d slides with master artwork, want 86", withMaster)
	}
	positionedText := false
	vectorArtwork := 0
	for _, slide := range slides {
		for _, element := range slide.Elements {
			if element.TextBox == nil && element.Kind != 0 || len(element.Paths) != 0 {
				vectorArtwork++
			}
			if element.Text != "" && (element.Transform.X != 36 || element.Transform.Y != 36 || element.Width != slide.Width-72 || element.Height != slide.Height-72) {
				positionedText = true
			}
		}
	}
	if !positionedText {
		t.Fatal("the PP40 corpus did not exercise recorded text-block geometry")
	}
	if vectorArtwork == 0 {
		t.Fatal("the PP40 corpus did not render any supported basic vector frames")
	}
	paragraphStyles := false
	for _, element := range slides[0].Elements {
		if element.TextBox != nil && len(element.TextBox.Paragraphs) == 2 && element.TextBox.Paragraphs[0].FontSize == 28 &&
			element.TextBox.Paragraphs[0].Alignment == AlignRight && element.TextBox.Paragraphs[0].LineSpacing == 100 &&
			element.TextBox.Paragraphs[0].Before == 20 && element.TextBox.Paragraphs[0].After == 0 {
			paragraphStyles = true
		}
	}
	if !paragraphStyles {
		t.Fatal("the PP40 corpus did not exercise recorded character and paragraph styles")
	}
	paletteTextColor := false
	for _, slide := range slides {
		for _, element := range slide.Elements {
			if element.TextBox == nil {
				continue
			}
			for _, paragraph := range element.TextBox.Paragraphs {
				paletteTextColor = paletteTextColor || paragraph.Color.Set
				for _, run := range paragraph.Runs {
					paletteTextColor = paletteTextColor || run.Color.Set
				}
			}
		}
	}
	if !paletteTextColor {
		t.Fatal("the PP40 corpus did not apply slide palette colors to any text run")
	}
	slide := slides[18]
	if slide.Background == nil || slide.Background.Color != 0x66ccff {
		t.Fatalf("Answer 9 background = %+v, want the saved slide scheme", slide.Background)
	}
	want := map[string]uint32{"A": 0xccffff, "Answer 9": 0x000099, "Adjustments will occur if:": 0}
	wantFont := map[string]string{"A": "Times New Roman", "Answer 9": "Arial Black", "Adjustments will occur if:": "Arial Black"}
	for _, element := range slide.Elements {
		if element.TextBox == nil {
			continue
		}
		for _, paragraph := range element.TextBox.Paragraphs {
			if expected, ok := want[paragraph.Text]; ok && len(paragraph.Runs) > 0 &&
				paragraph.Runs[0].Color == (TextColor{RGB: expected, Set: true}) {
				if paragraph.Runs[0].Shadow != (paragraph.Text == "Answer 9") {
					t.Errorf("unexpected shadow flag on %q", paragraph.Text)
				}
				if run := paragraph.Runs[0]; run.FontFamily != wantFont[paragraph.Text] {
					t.Errorf("%q font = %q, want %q", paragraph.Text, run.FontFamily, wantFont[paragraph.Text])
				}
				delete(want, paragraph.Text)
			}
		}
	}
	if len(want) != 0 {
		t.Fatalf("Answer 9 did not resolve these text colors: %v", want)
	}
}

func TestPowerPoint4FramesKeepTextOrderAndRenderBasicShapes(t *testing.T) {
	frames := make([]byte, 2*ppt4FrameSize)
	putFrame := func(frame []byte, flags uint16, left, top, right, bottom int16, shape int16) {
		binary.LittleEndian.PutUint16(frame, 1)
		binary.LittleEndian.PutUint16(frame[2:], flags)
		for offset, value := range map[int]int16{4: left, 6: top, 8: right, 10: bottom, 24: shape} {
			binary.LittleEndian.PutUint16(frame[offset:], uint16(value))
		}
	}
	putFrame(frames[:ppt4FrameSize], 1, 80, 160, 800, 480, 0)
	putFrame(frames[ppt4FrameSize:], 3, 880, 160, 1680, 960, 3)
	frames[ppt4FrameSize+12], frames[ppt4FrameSize+14] = 1, 2
	frames[ppt4FrameSize+16], frames[ppt4FrameSize+18] = 1, 3
	palette := make([]byte, 32)
	binary.LittleEndian.PutUint32(palette[8:], 0x01123456)
	binary.LittleEndian.PutUint32(palette[12:], 0x01abcdef)
	blocks := []ppt4TextBlock{
		{Text: "title", Bounds: ppt4TextBox{left: 10, top: 20, width: 90, height: 40}},
		{Text: "shape label", Bounds: ppt4TextBox{left: 110, top: 20, width: 100, height: 100}},
	}
	got := ppt4FrameAndTextElements(frames, nil, nil, blocks, 0, 0, palette, binary.LittleEndian, 4, nil, nil)
	if len(got) != 3 || got[0].Text != "title" || got[1].TextBox != nil || got[2].Text != "shape label" {
		t.Fatalf("frame elements = %#v, want the title followed by the shape and its label", got)
	}
	shape := got[1]
	if len(shape.Paths) != 1 || !shape.Style.Filled || !shape.Style.Stroked ||
		shape.Style.Fill != 0x123456 || shape.Style.Stroke != 0xabcdef ||
		shape.Width != 100 || shape.Height != 100 {
		t.Fatalf("basic PP40 shape = %#v", shape)
	}
}
