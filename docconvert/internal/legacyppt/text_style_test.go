package legacyppt

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"
)

func TestSlideTextStylesUseUTF16Offsets(t *testing.T) {
	var record bytes.Buffer
	for _, run := range []struct {
		count    uint32
		align    uint16
		spacings [3]int16
	}{
		{4, 1, [3]int16{100, 50, -16}},
		{2, 2, [3]int16{-160, 0, 0}},
	} {
		binary.Write(&record, binary.LittleEndian, run.count)
		binary.Write(&record, binary.LittleEndian, uint16(0))
		binary.Write(&record, binary.LittleEndian, uint32(0x7800))
		binary.Write(&record, binary.LittleEndian, run.align)
		binary.Write(&record, binary.LittleEndian, run.spacings)
	}
	for _, run := range []struct {
		count uint32
		size  uint16
	}{{4, 18}, {2, 12}} {
		binary.Write(&record, binary.LittleEndian, run.count)
		binary.Write(&record, binary.LittleEndian, uint32(1<<17))
		binary.Write(&record, binary.LittleEndian, run.size)
	}
	source := text{chars: "A\U0001f4c4\rB", style: record.Bytes()}
	got, err := slideTextParagraphs(source, nil, slideTextStyles{}, nil, slideFieldValues{})
	want := []TextParagraph{
		{Text: "A\U0001f4c4", FontSize: 18, Alignment: 1, LineSpacing: 100, Before: 50, After: -16},
		{Text: "B", FontSize: 12, Alignment: 2, LineSpacing: -160},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("paragraphs = %+v, err = %v", got, err)
	}
	source.style = source.style[:len(source.style)-1]
	got, err = slideTextParagraphs(source, nil, slideTextStyles{}, nil, slideFieldValues{})
	if err != nil || !reflect.DeepEqual(got, []TextParagraph{{Text: want[0].Text}, {Text: "B"}}) {
		t.Fatalf("paragraphs after truncated style = %+v, err = %v", got, err)
	}
}

func TestSlideTextBulletAndLevelRuler(t *testing.T) {
	// A level-2 Wingdings marker followed by a paragraph that explicitly
	// turns the bullet off. The ruler overrides the direct text margin.
	var style bytes.Buffer
	binary.Write(&style, binary.LittleEndian, uint32(5))
	binary.Write(&style, binary.LittleEndian, uint16(2))
	binary.Write(&style, binary.LittleEndian, uint32(0x1db))
	binary.Write(&style, binary.LittleEndian, []uint16{0xb, 'n', 1, 80, 100})
	binary.Write(&style, binary.LittleEndian, uint32(5))
	binary.Write(&style, binary.LittleEndian, uint16(0))
	binary.Write(&style, binary.LittleEndian, uint32(1))
	binary.Write(&style, binary.LittleEndian, uint16(0))
	binary.Write(&style, binary.LittleEndian, []uint32{10, 0})
	ruler := []byte{0x20, 0x04, 0, 0, 0x20, 0x01, 0x80, 0}
	paragraphs, err := slideTextParagraphs(text{chars: "List\rBody", style: style.Bytes(), ruler: ruler}, map[uint16]string{1: "Wingdings"}, slideTextStyles{}, nil, slideFieldValues{})
	if err != nil || len(paragraphs) != 2 {
		t.Fatalf("paragraphs = %+v, err = %v", paragraphs, err)
	}
	if got := paragraphs[0]; !reflect.DeepEqual(got, TextParagraph{Text: "List", Bullet: '■', BulletSize: 80, LeftMargin: 36, FirstMargin: 16}) {
		t.Errorf("list format = %+v", got)
	}
	if got := paragraphs[1]; !reflect.DeepEqual(got, TextParagraph{Text: "Body"}) {
		t.Errorf("body format = %+v", got)
	}
}

func TestSlideTextSizeRunsKeepSurrogatePairsTogether(t *testing.T) {
	line := "A\U0001f4c4漢B"
	runs := []characterRun{
		{end: 8, characterProperties: characterProperties{size: 24}}, // Ends inside the surrogate pair.
		{end: 10}, // The inherited size applies to 漢.
		{end: 12, characterProperties: characterProperties{size: 18}},
	}
	first, styles := paragraphTextRuns(line, 6, 11, runs, characterProperties{size: 14}, nil)
	want := []TextRun{{End: len("A\U0001f4c4"), Size: 24}, {End: len("A\U0001f4c4漢"), Size: 14}, {End: len(line), Size: 18}}
	if first.Size != 24 || !reflect.DeepEqual(styles, want) {
		t.Fatalf("first size = %f, runs = %+v", first.Size, styles)
	}
}

func TestSlideTextColorUsesLiteralSchemeAndInheritedColors(t *testing.T) {
	const value = "prefix RED black"
	le := binary.LittleEndian
	style := le.AppendUint32(nil, uint32(len(value)+1))
	style = le.AppendUint16(style, 0)
	style = le.AppendUint32(style, 1|4|1<<5)
	style = le.AppendUint16(style, 1|4)
	style = le.AppendUint32(style, 0xfeff0000) // Blue bullet.
	for _, run := range []struct {
		count, color uint32
	}{
		{7, 5 << 24},
		{3, 0xfe0000ff},
		{7, 0xff123456}, // Undefined color inherits the master's text color.
	} {
		style = le.AppendUint32(style, run.count)
		style = le.AppendUint32(style, 1<<18)
		style = le.AppendUint32(style, run.color)
	}
	scheme := make([]byte, 32)
	le.PutUint32(scheme[5*4:], 0x0033aa00)
	master := slideTextStyles{document: []masterTextLevel{
		{character: characterProperties{size: 18, color: colorIndex{value: 1 << 24, set: true}}},
	}}
	got, err := slideTextParagraphs(text{chars: value, style: style}, nil, master, scheme, slideFieldValues{})
	green := TextColor{RGB: 0x0033aa00, Set: true}
	want := []TextParagraph{{
		Text: value, FontSize: 18, Color: green, Bullet: '•', BulletColor: TextColor{RGB: 0xff0000, Set: true},
		Runs: []TextRun{
			{End: 7, Size: 18, Color: green},
			{End: 10, Size: 18, Color: TextColor{RGB: 0x0000ff, Set: true}},
			{End: len(value), Size: 18, Color: TextColor{RGB: 0, Set: true}},
		},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("paragraphs = %+v, err = %v", got, err)
	}
}

func TestSlideTextTabStopsUseParagraphAndRulerOrigins(t *testing.T) {
	const value = "Left\tRight"
	le := binary.LittleEndian
	style := le.AppendUint32(nil, uint32(len(value)+1))
	style = le.AppendUint16(style, 0)
	style = le.AppendUint32(style, 1<<8|1<<15|1<<20)
	style = le.AppendUint16(style, 80)  // 10 pt paragraph margin.
	style = le.AppendUint16(style, 320) // 40 pt default interval.
	style = le.AppendUint16(style, 1)
	style = le.AppendUint16(style, 480) // 60 pt relative to the paragraph margin.
	style = le.AppendUint16(style, TabRight)
	style = le.AppendUint32(style, uint32(len(value)+1))
	style = le.AppendUint32(style, 0)
	source := text{chars: value, style: style}
	paragraphs, err := slideTextParagraphs(source, nil, slideTextStyles{}, nil, slideFieldValues{})
	if err != nil || len(paragraphs) != 1 || paragraphs[0].DefaultTab != 40 ||
		!reflect.DeepEqual(paragraphs[0].TabStops, []TextTabStop{{Position: 70, Kind: TabRight}}) {
		t.Fatalf("paragraph tabs = %+v, err = %v", paragraphs, err)
	}
	source.ruler = le.AppendUint32(nil, 1|1<<2)
	source.ruler = le.AppendUint16(source.ruler, 400)
	source.ruler = le.AppendUint16(source.ruler, 1)
	source.ruler = le.AppendUint16(source.ruler, 480)
	source.ruler = le.AppendUint16(source.ruler, TabDecimal)
	paragraphs, err = slideTextParagraphs(source, nil, slideTextStyles{}, nil, slideFieldValues{})
	if err != nil || len(paragraphs) != 1 || paragraphs[0].DefaultTab != 50 ||
		!reflect.DeepEqual(paragraphs[0].TabStops, []TextTabStop{{Position: 60, Kind: TabDecimal}}) {
		t.Fatalf("ruler tabs = %+v, err = %v", paragraphs, err)
	}
}

func TestSlideTextMapsLegacySymbolFontToUnicode(t *testing.T) {
	le := binary.LittleEndian
	style := le.AppendUint32(nil, 2) // Text plus implicit paragraph mark.
	style = le.AppendUint16(style, 0)
	style = le.AppendUint32(style, 0) // Paragraph properties.
	style = le.AppendUint32(style, 2)
	style = le.AppendUint32(style, 1<<23) // Symbol font reference.
	style = le.AppendUint16(style, 1)
	paragraphs, err := slideTextParagraphs(text{chars: "\uf0b3", style: style}, map[uint16]string{1: "Symbol"}, slideTextStyles{}, nil, slideFieldValues{})
	if err != nil || len(paragraphs) != 1 || paragraphs[0].Text != "≥" || paragraphs[0].Runs != nil {
		t.Fatalf("paragraphs = %+v, err = %v", paragraphs, err)
	}
}

func TestSlideTextInheritsMasterFontAndOverridesBold(t *testing.T) {
	fonts := map[uint16]string{0: "Book Antiqua"}
	var master bytes.Buffer
	binary.Write(&master, binary.LittleEndian, uint16(1))
	binary.Write(&master, binary.LittleEndian, uint32(0))
	binary.Write(&master, binary.LittleEndian, uint32(1<<16|1<<17|3))
	binary.Write(&master, binary.LittleEndian, []uint16{3, 0, 32})
	levels := readMasterTextStyle(record{instance: txTitle, body: master.Bytes()}, fonts)
	if len(levels) != 1 {
		t.Fatalf("master levels = %+v", levels)
	}
	var style bytes.Buffer
	binary.Write(&style, binary.LittleEndian, uint32(5))
	binary.Write(&style, binary.LittleEndian, uint16(0))
	binary.Write(&style, binary.LittleEndian, uint32(0))
	binary.Write(&style, binary.LittleEndian, []uint32{2, 0, 3, 1})
	binary.Write(&style, binary.LittleEndian, uint16(0))
	p, err := slideTextParagraphs(text{kind: txTitle, chars: "Text", style: style.Bytes()}, fonts,
		slideTextStyles{master: masterTextKinds{txTitle: levels}}, nil, slideFieldValues{})
	if err != nil || len(p) != 1 || p[0].FontFamily != "Book Antiqua" || p[0].FontSize != 32 || p[0].FontStyle != 3 ||
		!reflect.DeepEqual(p[0].Runs, []TextRun{
			{End: 2, Size: 32, FontFamily: "Book Antiqua", FontStyle: 3},
			{End: 4, Size: 32, FontFamily: "Book Antiqua", FontStyle: 2},
		}) {
		t.Fatalf("inherited and explicit fonts = %+v, err = %v", p, err)
	}
}
