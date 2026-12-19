package legacydoc

import (
	"encoding/binary"
	"testing"
)

func TestEmbeddedPictureThroughCharacterProperties(t *testing.T) {
	le := binary.LittleEndian
	doc := document{
		stream:  make([]byte, fkpSize),
		pieces:  []piece{{cpStart: 0, cpEnd: 1, fc: 100, compressed: true}},
		bteChpx: []byte{100, 0, 0, 0, 101, 0, 0, 0, 0, 0, 0, 0},
	}
	le.PutUint32(doc.stream, 100)
	le.PutUint32(doc.stream[4:], 101)
	doc.stream[8] = 10 // CHPX starts at byte 20.
	doc.stream[20] = 6
	le.PutUint16(doc.stream[21:], 0x6A03)
	le.PutUint32(doc.stream[23:], 2)
	doc.stream[fkpSize-1] = 1

	const png = "\x89PNG\r\n\x1a\n"
	blip := make([]byte, 8+17+len(png))
	le.PutUint16(blip[2:], 0xF01E)
	le.PutUint32(blip[4:], uint32(len(blip)-8))
	copy(blip[25:], png)
	shape := make([]byte, 8+16+20)
	le.PutUint16(shape, 0x000f)
	le.PutUint16(shape[2:], 0xf004)
	le.PutUint32(shape[4:], uint32(len(shape)-8))
	fsp := shape[8:24]
	le.PutUint16(fsp, 0x04b2)
	le.PutUint16(fsp[2:], 0xf00a)
	le.PutUint32(fsp[4:], 8)
	le.PutUint32(fsp[8:], 1025)
	le.PutUint32(fsp[12:], 0x0a00|wordFlipV)
	fopt := shape[24:]
	le.PutUint16(fopt, 0x0023)
	le.PutUint16(fopt[2:], 0xf00b)
	le.PutUint32(fopt[4:], 12)
	le.PutUint16(fopt[8:], 0x0102)
	le.PutUint32(fopt[10:], 0xffffc000) // A negative left crop extends the frame.
	le.PutUint16(fopt[14:], 0x0004)
	le.PutUint32(fopt[16:], 90*65536)
	pic := make([]byte, 68)
	le.PutUint32(pic, uint32(len(pic)+len(shape)+len(blip)))
	le.PutUint16(pic[4:], 68)
	le.PutUint16(pic[6:], 0x0064)
	le.PutUint16(pic[28:], 1440)
	le.PutUint16(pic[30:], 1440)
	le.PutUint16(pic[32:], 1000)
	le.PutUint16(pic[34:], 500)
	doc.data = append([]byte{0, 0}, pic...)
	doc.data = append(doc.data, shape...)
	doc.data = append(doc.data, blip...)

	image, err := doc.pictureAt(0)
	if err != nil {
		t.Fatal(err)
	}
	if image.width != 72 || image.height != 36 || string(image.data.Raster) != png ||
		image.style.Crop.Left != -.25 || image.style.Rotation != 90 || !image.style.FlipV || image.style.FlipH {
		t.Fatalf("unexpected inline picture %#v", image)
	}

	doc.data = doc.data[:len(doc.data)-1]
	if _, err := doc.pictureAt(0); err == nil {
		t.Fatal("expected an error for a truncated embedded picture")
	}
}
