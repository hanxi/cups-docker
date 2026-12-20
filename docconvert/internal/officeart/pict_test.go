package officeart

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/LaPingvino/inquire/metafile/metafiletest"
)

func TestPICTVectorPictureAndSignedBounds(t *testing.T) {
	// A 100-point picture recorded with a negative source origin.
	data := quickDrawBytes(t, `
		0000 0000 0000 0064 0064 0011 02ff 0c00
		fffe 0000 0048 0000 0048 0000 ffec ffec 0050 0050 0000 0000
		0001 000a ffec ffec 0050 0050
		001a ffff 0000 0000
		0074 0016 ffec ffec 0050 0050 ffec ffec ffec 0050 0050 0050
		00ff
	`)
	// Mac Office can place additional data after the primary BLIP payload.
	picture, err := DecodeBLIP(0xf01c, 0x543, append(pictTestBLIP(data), 0xff, 0x00, 0xff, 0x00))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(picture.Vector), "0 100 m\n100 100 l\n100 0 l\nf*") {
		t.Fatalf("expected even-odd PDF path at the translated frame coordinates")
	}
	checkPICTDrawing(t, picture.Vector, 1, 0)
	for i := range len(data) {
		if _, err := pictPDF(data[:i]); err == nil {
			t.Fatalf("truncated picture accepted at %d bytes", i)
		}
	}
}

func TestMacPICTUsesStoredWindowsVectorWhenPrimaryIsUnsupported(t *testing.T) {
	pict := quickDrawBytes(t, "0000 0000 0000 0064 0064 1101 12 ff")
	for _, tc := range []struct {
		name      string
		signature uint16
		image     []byte
		mismatch  uint16
	}{
		{"WMF", 0x0216, metafiletest.WMF(), 0x03d4},
		{"EMF", 0x03d4, metafiletest.EMF(), 0x0216},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var compressed bytes.Buffer
			writer := zlib.NewWriter(&compressed)
			if _, err := writer.Write(tc.image); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			primary := pictTestBLIP(pict)
			body := binary.LittleEndian.AppendUint16(primary, tc.signature)
			header := make([]byte, 34)
			binary.LittleEndian.PutUint32(header, uint32(len(tc.image)))
			binary.LittleEndian.PutUint32(header[28:], uint32(compressed.Len()))
			header[33] = 0xfe
			body = append(append(body, header...), compressed.Bytes()...)
			picture, err := DecodeBLIP(0xf01c, 0x543, body)
			if err != nil {
				t.Fatal(err)
			}
			checkPICTDrawing(t, picture.Vector, 2, 0)
			if _, err := DecodeBLIP(0xf01c, 0x543, body[:len(body)-1]); err == nil {
				t.Fatal("accepted a truncated alternate image")
			}
			binary.LittleEndian.PutUint16(body[len(primary):], tc.mismatch)
			if _, err := DecodeBLIP(0xf01c, 0x543, body); err == nil {
				t.Fatal("accepted an alternate image with a mismatched format")
			}
		})
	}
}

func TestPICTBitmapsPreserveMixedPage(t *testing.T) {
	data := quickDrawBytes(t, `
		0000 0000 0000 0004 0004 0011 02ff 0c00
		fffe 0000 0048 0000 0048 0000 0000 0000 0004 0004 0000 0000
		0034 0000 0000 0004 0004
		0090 0002 0000 0000 0002 0002
		0000 0000 0002 0002  0001 0001 0003 0003 0000
		8000 4000
		00ff
	`)
	page, err := pictPDF(data)
	if err != nil {
		t.Fatal(err)
	}
	checkPICTDrawing(t, page, 2, 1)
	if !bytes.Contains(page, []byte("2.000000 0 0 2.000000 1.000000 1.000000 cm")) {
		t.Fatalf("bitmap was not placed inside the destination rectangle")
	}
}

func TestPICTRegionExpandsVerticalInversions(t *testing.T) {
	data := quickDrawBytes(t, `
		0024 0000 0000 0006 0004
		0000 0000 0004 7fff
		0002 0002 0004 7fff
		0006 0000 0002 7fff
		7fff
	`)
	p := pictDecoder{data: data}
	rects, err := p.region()
	if err != nil {
		t.Fatal(err)
	}
	if len(rects) != 2 || rects[0].Dx() != 4 || rects[0].Dy() != 2 ||
		rects[1].Dx() != 2 || rects[1].Dy() != 4 {
		t.Fatalf("unexpected region %#v", rects)
	}
}

func TestPICTIndexedPixMapWithUnspecifiedComponentFields(t *testing.T) {
	data := quickDrawBytes(t, `
		0000 0000 0000 0001 0002 0011 02ff 0c00
		ffff ffff 0000 0000 0000 0000 0002 0000 0001 0000 0000 0000
		0098 8002 0000 0000 0001 0002
		0000 0000 00000000 00480000 00480000 0000 0008 0000 0000 00000000 00000000 00000000
		00000000 0000 0001
		0000 ffff 0000 0000
		0001 0000 0000 ffff
		0000 0000 0001 0002 0000 0000 0001 0002 0000
		0001 00ff
	`)
	page, err := pictPDF(data)
	if err != nil {
		t.Fatal(err)
	}
	checkPICTDrawing(t, page, 1, 1)
}

func TestPICTPackBitsAndPlanarColor(t *testing.T) {
	var decoded [8]byte
	if err := unpackPICTRow(decoded[:], []byte{0xff, 0x7c, 0, 1, 1, 0, 0x80, 0x80}, 2); err != nil {
		t.Fatal(err)
	}
	if decoded != [8]byte{0x7c, 0, 0x7c, 0, 1, 0, 0x80, 0x80} {
		t.Fatalf("unexpected 16-bit PackBits row %x", decoded)
	}
	if err := unpackPICTRow(decoded[:], []byte{0x81, 0}, 1); err == nil {
		t.Fatal("expected an error for a PackBits run outside the destination")
	}
	bitmap := pictBitmap{rowSize: 8, depth: 32, packing: 4}
	var rgb [6]byte
	if err := bitmap.rgbRow(rgb[:], []byte{255, 0, 0, 255, 63, 127}); err != nil {
		t.Fatal(err)
	}
	if rgb != [6]byte{255, 0, 63, 0, 255, 127} {
		t.Fatalf("unexpected direct color row %x", rgb)
	}
}

func pictTestBLIP(data []byte) []byte {
	body := make([]byte, 32+34)
	header := body[32:]
	binary.LittleEndian.PutUint32(header, uint32(len(data)))
	binary.LittleEndian.PutUint32(header[28:], uint32(len(data)))
	header[32], header[33] = 0xfe, 0xfe
	return append(body, data...)
}

func quickDrawBytes(t *testing.T, text string) []byte {
	t.Helper()
	data, err := hex.DecodeString(strings.Join(strings.Fields(text), ""))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func checkPICTDrawing(t *testing.T, data []byte, items, expectedImages int) {
	t.Helper()
	ctx := t.Context()
	d, err := pdf.Open(ctx, bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	dl, err := p.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	images, err := p.Images(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(dl.Items) != items || len(images) != expectedImages {
		t.Fatalf("got %d drawing items and %d raster images", len(dl.Items), len(images))
	}
}

func TestPICTRectangularPenAndInvisibleMove(t *testing.T) {
	data := quickDrawBytes(t, `
		0000 0000 0000 0064 0064 0011 02ff 0c00
		ffff ffff 0000 0000 0000 0000 0064 0000 0064 0000 0000 0000
		0007 0000 0001
		0022 000a 000a 0a0a
		0007 0004 0001
		0023 0a0a
		0023 05fb
		00ff
	`)
	page, err := pictPDF(data)
	if err != nil {
		t.Fatal(err)
	}
	ops := string(page)
	if !strings.Contains(ops, "20 80 m\n21 80 l\n31 70 l\n31 66 l\n30 66 l\n20 76 l\nf*\n") ||
		!strings.Contains(ops, "30 70 m\n35 75 l\n36 75 l\n36 71 l\n31 66 l\n30 66 l\nf*\n") {
		t.Fatal("missing rectangular pen paths or incorrect pen position")
	}
	checkPICTDrawing(t, page, 2, 0)
}
