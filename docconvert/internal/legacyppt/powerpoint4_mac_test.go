package legacyppt

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestMacintoshPowerPoint4RetainsSlideGeometryAndText(t *testing.T) {
	be := binary.BigEndian
	textZone := make([]byte, 14+58)
	textZone[16] = 0x41 // Macintosh encoding for wrap and vertical center.
	for i, coord := range []uint16{160, 240, 640, 1040} {
		be.PutUint16(textZone[22+i*2:], coord)
	}
	be.PutUint32(textZone[68:], 4)
	textZone = append(textZone, 'C', 'a', 'f', 0x8e) // MacRoman é.
	font := make([]byte, 12+16)
	be.PutUint16(font, 12)
	be.PutUint16(font[6:], 16)
	be.PutUint32(font[8:], 1)
	be.PutUint32(font[12:], 4)
	be.PutUint16(font[18:], 24)
	be.PutUint16(font[22:], 1)
	textZone = append(textZone, font...)
	paragraph := make([]byte, 12+28)
	be.PutUint16(paragraph, 24)
	be.PutUint16(paragraph[6:], 28)
	be.PutUint32(paragraph[8:], 1)
	be.PutUint32(paragraph[12:], 4)
	be.PutUint16(paragraph[30:], AlignCenter)
	textZone = append(textZone, paragraph...)

	frame := make([]byte, 32)
	be.PutUint16(frame, 1<<13|1<<10)
	frame[2], frame[13] = 0x80, 2
	copy(frame[4:12], textZone[22:30])
	pictureFrame := append([]byte(nil), frame...)
	pictureFrame[2] = 0x40
	be.PutUint16(pictureFrame, 1<<13)
	frame = append(frame, pictureFrame...)
	be.PutUint16(frame[24:], 0xfffd) // Rectangle.
	content := make([]byte, 38)
	be.PutUint32(content, 1)
	be.PutUint32(content[4:], 2)
	slide := make([]byte, 34)
	be.PutUint32(slide[8:], 3)
	list := make([]byte, 32)
	be.PutUint16(list, 1)
	be.PutUint32(list[28:], 4)
	root := make([]byte, 22)
	be.PutUint32(root[6:], 5)
	doc := make([]byte, 146)
	be.PutUint16(doc[12:], 4320)
	be.PutUint16(doc[14:], 5760)
	be.PutUint32(doc[34:], 6)
	be.PutUint32(doc[74:], 10)
	be.PutUint32(doc[82:], 8)
	schemeList := make([]byte, 24)
	be.PutUint16(schemeList[6:], 1)
	be.PutUint16(schemeList[12:], 4)
	be.PutUint16(schemeList[18:], 1)
	be.PutUint32(schemeList[20:], 9)
	scheme := make([]byte, 118)
	scheme[56], scheme[58], scheme[60] = 255, 255, 255
	scheme[64], scheme[66], scheme[68] = 0x12, 0x34, 0x56
	scheme[72], scheme[74], scheme[76] = 0xab, 0xcd, 0xef

	pictureMain := make([]byte, 16)
	be.PutUint32(pictureMain, 11)
	pictureList := make([]byte, 24)
	be.PutUint16(pictureList[6:], 1)
	be.PutUint16(pictureList[12:], 4)
	be.PutUint16(pictureList[18:], 1)
	be.PutUint32(pictureList[20:], 12)
	definition := make([]byte, 24)
	be.PutUint32(definition[20:], 13)
	pictureContent := make([]byte, 60)
	copy(pictureContent[2:], "PICT")
	be.PutUint32(pictureContent[10:], 14)
	// QuickDraw 1 frame, version opcode, filled rectangle, end.
	quickDraw, err := hex.DecodeString("000000000000006400641101310000000000640064ff")
	if err != nil {
		t.Fatal(err)
	}
	zones := [][]byte{nil, textZone, frame, content, slide, list, root, doc, schemeList, scheme,
		pictureMain, pictureList, definition, pictureContent, quickDraw}
	stream := make([]byte, ppt4HeaderSize+len(zones)*ppt4DirectoryItem)
	copy(stream, ppt4MacMagic)
	be.PutUint32(stream[4:], 4)
	be.PutUint32(stream[8:], ppt4HeaderSize)
	be.PutUint16(stream[12:], uint16(len(zones)))
	be.PutUint16(stream[22:], 7)
	for i, zone := range zones {
		entry := ppt4HeaderSize + i*ppt4DirectoryItem
		be.PutUint32(stream[entry:], uint32(len(zone)))
		be.PutUint32(stream[entry+4:], uint32(len(stream)))
		stream = append(stream, zone...)
	}
	be.PutUint32(stream[16:], uint32(len(stream)))

	slides, err := readPowerPoint4(context.Background(), stream)
	if err != nil {
		t.Fatal(err)
	}
	if len(slides) != 1 || slides[0].Width != 720 || slides[0].Height != 540 ||
		slides[0].Background == nil || slides[0].Background.Color != 0xffffff {
		t.Fatalf("Macintosh slide geometry or background = %+v", slides)
	}
	elements := slides[0].Elements
	if len(elements) != 3 || elements[0].Kind != Rectangle || !elements[0].Style.Filled ||
		elements[0].Style.Fill != 0xefcdab || elements[0].Width != 100 || elements[0].Height != 60 {
		t.Fatalf("Macintosh shape and text = %+v", elements)
	}
	if elements[1].Text != "Café" || elements[1].TextBox == nil {
		t.Fatalf("Macintosh text = %+v", elements[1])
	}
	if box := elements[1].TextBox; box.NoWrap || box.Anchor != 1 {
		t.Fatalf("Macintosh text block uses the wrong layout: %+v", box)
	}
	if len(elements[2].Image.Vector) == 0 || len(elements[2].Image.Raster) != 0 {
		t.Fatalf("Macintosh QuickDraw picture did not produce vector PDF")
	}
	p := elements[1].TextBox.Paragraphs[0]
	if p.Alignment != AlignCenter || p.FontSize != 24 || len(p.Runs) != 1 ||
		p.Runs[0].End != len("Café") || p.Runs[0].Color != (TextColor{RGB: 0x563412, Set: true}) {
		t.Fatalf("Macintosh text style = %+v", p)
	}
}
