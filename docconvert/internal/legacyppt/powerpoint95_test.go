package legacyppt

import (
	"encoding/binary"
	"errors"
	"testing"
)

func ppt95TestRecord(kind, tag uint32, parts ...[]byte) []byte {
	out := make([]byte, 16)
	for _, part := range parts {
		out = append(out, part...)
	}
	le := binary.LittleEndian
	le.PutUint32(out, kind)
	le.PutUint32(out[4:], 0xffff)
	le.PutUint32(out[8:], uint32(len(out)-16))
	le.PutUint32(out[12:], tag)
	return out
}

func ppt95TestWords(values ...int32) []byte {
	var out []byte
	for _, value := range values {
		out = binary.LittleEndian.AppendUint32(out, uint32(value))
	}
	return out
}

func TestPowerPoint95SlideTree(t *testing.T) {
	le := binary.LittleEndian
	geometry := ppt95TestRecord(ppt95Geometry, 0, ppt95TestWords(-3, 0, 0, -1200, -800, 1200, -160, 0))
	shapeFormat := make([]byte, 56)
	shapeFormat[0], shapeFormat[12], shapeFormat[13], shapeFormat[23], shapeFormat[28] = 1, 0, 1, 0xfe, 1
	copy(shapeFormat[20:], []byte{10, 20, 30})
	shape := ppt95TestRecord(ppt95Shape, 0, geometry, ppt95TestRecord(ppt95Format, 0, shapeFormat))
	chars := []byte("Caf\xe9")
	charStyle := make([]byte, 44)
	le.PutUint32(charStyle, uint32(len(chars)))
	le.PutUint16(charStyle[24:], 28)
	charStyle[33] = 1
	paraStyle := make([]byte, 72)
	le.PutUint32(paraStyle, uint32(len(chars)))
	paraStyle[20], paraStyle[26], paraStyle[48] = 5, 'z', AlignCenter
	le.PutUint16(paraStyle[28:], 1)
	runs := ppt95TestRecord(4064, 0,
		ppt95TestRecord(2030, 0x35, chars),
		ppt95TestRecord(2028, 0x2f, ppt95TestRecord(2030, 0, charStyle)),
		ppt95TestRecord(2028, 0x30, ppt95TestRecord(2030, 0, paraStyle)))
	textAtom := ppt95TestRecord(4003, 0, ppt95TestWords(0, 4, 0x23, 0, 0, -1184, -784, 1184, -176))
	text := ppt95TestRecord(ppt95Text, 0, ppt95TestRecord(4002, 0, textAtom, runs))
	placeholder := ppt95TestRecord(ppt95Placeholder, 0, geometry, text)
	font := func(name string, charset byte) []byte {
		body := make([]byte, 60)
		body[23] = charset
		copy(body[28:], name)
		return ppt95TestRecord(4022, 0, ppt95TestRecord(4023, 0, body))
	}
	fonts := ppt95TestRecord(2005, 0,
		font("Arial", 0), ppt95TestRecord(2017, 0),
		font("Monotype Sorts", 2), ppt95TestRecord(2017, 0))
	master := ppt95TestRecord(rtMainMaster, 0,
		ppt95TestRecord(rtSlideAtom, 0, ppt95TestWords(12, 0)),
		ppt95TestRecord(ppt95Objects, 0, shape))
	titleMaster := ppt95TestRecord(rtSlide, 0, ppt95TestRecord(rtSlideAtom, 0, ppt95TestWords(13, 0)))
	atom := ppt95TestRecord(ppt95DocumentAtom, 0, ppt95TestWords(5760, 4320, 0, 0, 0, 0, 0, 0, 1))
	stream := func(objects ...[]byte) []byte {
		page := ppt95TestRecord(rtSlide, 0,
			ppt95TestRecord(rtSlideAtom, 0, ppt95TestWords(100, 12)),
			ppt95TestRecord(ppt95Objects, 0, objects...))
		return ppt95TestRecord(ppt95Root, 0, ppt95TestRecord(rtDocument, 0, atom,
			ppt95TestRecord(ppt95Environment, 0, fonts),
			ppt95TestRecord(ppt95List, ppt95MasterList, master, titleMaster),
			ppt95TestRecord(ppt95List, ppt95SlideList, page)))
	}
	data := stream(placeholder)
	if !isPowerPoint95(data) {
		t.Fatal("failed to detect the PowerPoint 95 record tree")
	}
	slides, err := readPowerPoint95(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	if len(slides) != 1 || slides[0].Width != 720 || slides[0].Height != 540 || len(slides[0].Elements) != 2 {
		t.Fatalf("unexpected slide dimensions, order or master art: %+v", slides)
	}
	art, item := slides[0].Elements[0], slides[0].Elements[1]
	if art.Kind != Rectangle || !art.Style.Filled || art.Style.Fill != 0x1e140a || art.Style.Stroked {
		t.Fatalf("unexpected master artwork: %+v", art)
	}
	if item.Text != "Café" || item.Transform.X != 210 || item.Transform.Y != 170 || item.TextBox == nil {
		t.Fatalf("unexpected text or placement: %+v", item)
	}
	paragraph := item.TextBox.Paragraphs[0]
	if paragraph.FontSize != 28 || paragraph.Alignment != AlignCenter || paragraph.Bullet != '❚' ||
		paragraph.Runs[0].End != len("Café") {
		t.Fatalf("unexpected text formatting: %+v", paragraph)
	}
	if _, err := readPowerPoint95(t.Context(), data[:len(data)-1]); err == nil {
		t.Fatal("truncated PowerPoint 95 records were accepted")
	}
	if _, err := readPowerPoint95(t.Context(), stream(ppt95TestRecord(9999, 0))); !errors.Is(err, ErrUnsupportedLayout) {
		t.Fatalf("unsupported art silently omitted: %v", err)
	}
}
