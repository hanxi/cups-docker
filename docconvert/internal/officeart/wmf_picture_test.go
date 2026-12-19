package officeart

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func TestPowerPointWMFPreservesPixelsAndHalftone(t *testing.T) {
	le := binary.LittleEndian
	record := func(kind uint16, body []byte) []byte {
		header := le.AppendUint32(nil, uint32(3+len(body)/2))
		return append(le.AppendUint16(header, kind), body...)
	}
	dib := make([]byte, 44)
	le.PutUint32(dib, 40)
	le.PutUint32(dib[4:], 1)
	le.PutUint32(dib[8:], 1)
	le.PutUint16(dib[12:], 1)
	le.PutUint16(dib[14:], 24)
	dib[42] = 255
	blit := le.AppendUint32(nil, 0x00cc0020)
	for _, v := range []uint16{1, 1, 0, 0, 48, 48, 0, 0} {
		blit = le.AppendUint16(blit, v)
	}
	blit = append(blit, dib...)
	wmf := make([]byte, 18)
	le.PutUint16(wmf, 1)
	le.PutUint16(wmf[2:], 9)
	le.PutUint16(wmf[4:], 0x300)
	wmf = append(wmf, record(0x020c, []byte{48, 0, 48, 0})...)
	wmf = append(wmf, record(wmfSetRelAbs, []byte{1, 0})...)
	stretchModeOffset := len(wmf) + 6
	wmf = append(wmf, record(wmfSetStretchMode, []byte{wmfHalftone, 0, 0, 0})...)
	wmf = append(wmf, record(0x0b41, blit)...)
	wmf = append(wmf, record(wmfSetStretchMode, []byte{1, 0})...)
	wmf = append(wmf, record(0, nil)...)
	le.PutUint32(wmf[6:], uint32(len(wmf)/2))
	le.PutUint32(wmf[12:], uint32(3+len(blit)/2))
	picture, err := DecodePowerPointWMF(t.Context(), wmf)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(picture.Vector, []byte("/Interpolate true")) || !bytes.Contains(picture.Vector, []byte("/Width 1")) {
		t.Fatal("WMF image lost interpolation or its original pixel width")
	}
	header := make([]byte, 50)
	le.PutUint32(header[16:], uint32(len(wmf)))
	le.PutUint32(header[44:], uint32(len(wmf)))
	header[48], header[49] = 0xfe, 0xfe
	picture, err = DecodeBLIP(0xf01b, 0x216, append(header, wmf...))
	if err != nil || !bytes.Contains(picture.Vector, []byte("/Interpolate true")) {
		t.Fatalf("OfficeArt WMF lost the stretch mode: %v", err)
	}
	wmf[stretchModeOffset] = 1
	if _, err := DecodePowerPointWMF(t.Context(), wmf); !errors.Is(err, ErrUnsupportedImage) {
		t.Fatalf("an unsupported stretch mode was ignored: %v", err)
	}
}
