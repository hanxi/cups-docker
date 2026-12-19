package legacyppt

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"testing"
)

func TestBackgroundFollowsMasterAndUsesItsScheme(t *testing.T) {
	le := binary.LittleEndian
	makeSlide := func(kind uint16, masterID, flags, schemeColor, fillType uint32) []byte {
		atom := make([]byte, 24)
		le.PutUint32(atom[12:], masterID)
		le.PutUint16(atom[20:], uint16(flags))
		shape := testAnchor(rtArtFSP, 123, flagShapeBackground)
		properties := le.AppendUint16(nil, 0x0180)
		properties = le.AppendUint32(properties, fillType)
		properties = le.AppendUint16(properties, 0x0181)
		properties = le.AppendUint32(properties, 0x08000000)
		background := pptContainer(rtArtSpContainer, shape, pptRecord(0xf00b, 2<<4|3, properties))
		scheme := make([]byte, 32)
		le.PutUint32(scheme, schemeColor)
		return pptContainer(kind, pptRecord(rtSlideAtom, 0, atom), pptRecord(rtColorScheme, 0, scheme),
			pptContainer(rtPPDrawing, pptContainer(rtArtDgContainer, background)))
	}

	mainMaster := makeSlide(rtMainMaster, 0, 0, 0xcc8844, 0)
	titleMaster := makeSlide(rtSlide, 9, flagMasterBackground, 0x333333, 0)
	d := &deck{
		data:    append(mainMaster, titleMaster...),
		dir:     map[uint32]int{2: 0, 3: len(mainMaster)},
		masters: map[uint32]uint32{9: 2, 10: 3},
	}
	for _, tc := range []struct {
		name     string
		flags    uint32
		fillType uint32
		want     uint32
	}{
		{name: "local", want: 0x117733},
		{name: "inherited through title master", flags: flagMasterBackground, want: 0xcc8844},
		{name: "outline gradient needs compatibility renderer", fillType: 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := makeSlide(rtSlide, 10, tc.flags, 0x117733, tc.fillType)
			slide, err := readRecord(data, 0)
			if err != nil {
				t.Fatal(err)
			}
			bg, err := d.background(slide)
			if tc.fillType != 0 {
				if !errors.Is(err, ErrUnsupportedLayout) {
					t.Fatalf("unsupported fill error = %v", err)
				}
				return
			}
			if err != nil || bg == nil || bg.Color != tc.want || !bg.Image.Empty() {
				t.Fatalf("background = %+v, err = %v, want color %06x", bg, err, tc.want)
			}
		})
	}
}

func TestPictureBackgroundPreservesSourceImage(t *testing.T) {
	var original bytes.Buffer
	if err := png.Encode(&original, image.NewRGBA(image.Rect(0, 0, 2, 1))); err != nil {
		t.Fatal(err)
	}
	d := &deck{blips: []record{{typ: 0xf01e, body: append(make([]byte, 17), original.Bytes()...)}}}
	le := binary.LittleEndian
	properties := le.AppendUint16(nil, 0x0180)
	properties = le.AppendUint32(properties, 3)
	properties = le.AppendUint16(properties, 0x4186)
	properties = le.AppendUint32(properties, 1)
	shape := pptContainer(rtArtSpContainer, pptRecord(0xf00b, 2<<4|3, properties))
	container, err := readRecord(shape, 0)
	if err != nil {
		t.Fatal(err)
	}
	background, err := d.backgroundFill(container, nil)
	if err != nil || background == nil || !bytes.Equal(background.Image.Raster, original.Bytes()) {
		t.Fatalf("picture background did not preserve the source image: %v", err)
	}
}
func TestRecoverDefaultMasterFromPersistDirectory(t *testing.T) {
	first := pptContainer(rtMainMaster)
	d := deck{
		data:    append(first, pptContainer(rtMainMaster)...),
		dir:     map[uint32]int{2: 0},
		masters: map[uint32]uint32{0x80000000: 99},
	}
	d.recoverDefaultMaster()
	if got := d.masters[0x80000000]; got != 2 {
		t.Fatalf("default master = %d, want 2", got)
	}
	delete(d.masters, 0x80000000)
	d.dir[3] = len(first)
	d.recoverDefaultMaster()
	if _, ok := d.masters[0x80000000]; ok {
		t.Fatal("ambiguous default master was accepted")
	}
}
