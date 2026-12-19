package legacyppt

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func TestEmbeddedObjectUsesCachedPrintPicture(t *testing.T) {
	// The display image and print image have distinct payloads. The BLIP
	// validator reads their format signatures before any separate image decoding.
	blip := func(mark byte) []byte {
		return append(make([]byte, 17), append([]byte("\x89PNG\r\n\x1a\n"), mark)...)
	}
	display, printable := blip(1), blip(2)
	deck := &deck{blips: []record{
		{typ: 0xf01e, instance: 0x6e0, body: display},
		{typ: 0xf01e, instance: 0x6e0, body: printable},
	}}
	property := func(id uint16, value uint32) []byte {
		return binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint16(nil, id), value)
	}
	indexedDisplay := property(0x4000|pictureBLIP, 1)
	inlinePrint := pptRecord(0xf01e, 0x6e0<<4, printable)
	printIndex := property(0x4000|printPictureBLIP, 2)
	for _, tc := range []struct {
		name       string
		count      uint16
		properties []byte
		want       []byte
	}{
		{"original display BLIP", 1, indexedDisplay, display},
		{"indexed print BLIP", 2, bytes.Join([][]byte{indexedDisplay, printIndex}, nil), printable},
		{"inline print BLIP", 2, bytes.Join([][]byte{
			indexedDisplay, property(0x8000|printPictureBLIP, uint32(len(inlinePrint))), inlinePrint,
		}, nil), printable},
		{"print BLIP only", 1, printIndex, printable},
		{"missing cached picture", 0, nil, nil},
		{"missing indexed print picture", 2, bytes.Join([][]byte{
			indexedDisplay, property(0x4000|printPictureBLIP, 8),
		}, nil), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			frame := shape{kind: shapePictureFrame, flags: flagOLE, box: slidegeom.Rect{W: 40, H: 30}}
			if err := frame.readProperties(record{instance: tc.count, body: tc.properties}); err != nil {
				t.Fatal(err)
			}
			element, err := deck.element(frame, nil, slideTextStyles{}, slideFieldValues{})
			if tc.want == nil {
				if !errors.Is(err, ErrUnsupportedLayout) {
					t.Fatalf("expected an explicit unsupported layout error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(element.Image.Raster, tc.want[17:]) || element.Width != 40 || element.Height != 30 {
				t.Fatalf("unexpected printed artwork: %+v", element)
			}
		})
	}
}

func TestLegacyRectanglePictureFills(t *testing.T) {
	raster := []byte("\x89PNG\r\n\x1a\n")
	payload := append(make([]byte, 17), raster...)
	blip := pptRecord(0xf01e, 0x6e0<<4, payload)
	deck := &deck{blips: []record{{typ: 0xf01e, instance: 0x6e0, body: payload}}}
	for _, tc := range []struct {
		name     string
		fillType uint32
		id       uint16
		value    uint32
		inline   []byte
	}{
		{"inline stretched picture", 3, 0xc000 | fillPictureBLIP, uint32(len(blip)), blip},
		{"indexed texture", 2, 0x4000 | fillPictureBLIP, 1, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			le := binary.LittleEndian
			body := le.AppendUint32(le.AppendUint16(nil, 0x0180), tc.fillType)
			body = le.AppendUint32(le.AppendUint16(body, tc.id), tc.value)
			shapeBody := pptRecord(rtArtFSP, Rectangle<<4|2, le.AppendUint64(nil, 1025))
			shapeBody = append(shapeBody, pptRecord(0xf00b, 2<<4|3, append(body, tc.inline...))...)
			entry, err := readRecord(pptRecord(rtArtSpContainer, 15, shapeBody), 0)
			if err != nil {
				t.Fatal(err)
			}
			rectangle, err := parseShape(entry, nil)
			if err != nil {
				t.Fatal(err)
			}
			rectangle.box = slidegeom.Rect{W: 40, H: 30}
			item, err := deck.element(rectangle, nil, slideTextStyles{}, slideFieldValues{})
			if err != nil {
				t.Fatal(err)
			}
			if item.Style.Filled || (item.Tile != nil) != (tc.fillType == 2) || !bytes.Equal(item.Image.Raster, raster) {
				t.Fatalf("unexpected picture fill: %+v", item)
			}
		})
	}
}
