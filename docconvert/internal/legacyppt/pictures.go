package legacyppt

import (
	"encoding/binary"
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
)

const (
	pictureBLIP      = 0x0104
	printPictureBLIP = 0x010f
	fillPictureBLIP  = 0x0186
)

type pictureRef struct {
	index  uint32
	inline []byte
}

func (ref pictureRef) empty() bool { return ref.index == 0 && ref.inline == nil }

func (s *shape) pictureProperty(id uint16) *pictureRef {
	switch id {
	case printPictureBLIP:
		return &s.printPicture
	case fillPictureBLIP:
		return &s.fillPicture
	default:
		return &s.picture
	}
}

func (d *deck) framePicture(s shape) (officeart.Picture, error) {
	ref := s.printPicture
	if ref.empty() {
		ref = s.picture
	}
	return d.resolvePicture(ref)
}

func (d *deck) resolvePicture(ref pictureRef) (officeart.Picture, error) {
	if ref.inline == nil {
		return d.image(ref.index)
	}
	entry, err := readRecord(ref.inline, 0)
	if err != nil {
		return officeart.Picture{}, err
	}
	if len(ref.inline) != 8+len(entry.body) {
		return officeart.Picture{}, malformed("extra data after inline picture")
	}
	return decodePicture(entry)
}

// image resolves a one-based OfficeArt BLIP index. The raw compressed image
// can live in an inline FBSE record or in the separate Pictures stream.
func (d *deck) image(id uint32) (officeart.Picture, error) {
	if id == 0 || uint64(id) > uint64(len(d.blips)) {
		return officeart.Picture{}, fmt.Errorf("%w: unresolved image index", ErrUnsupportedLayout)
	}
	if picture, ok := d.imageCache[id]; ok {
		return picture, nil
	}
	entry := d.blips[id-1]
	if entry.typ == 0xF007 { // OfficeArtFBSE
		if len(entry.body) < 36 {
			return officeart.Picture{}, malformed("truncated picture entry")
		}
		start := 36 + int(entry.body[33])
		if start > len(entry.body) {
			return officeart.Picture{}, malformed("truncated picture name")
		}
		var err error
		if start < len(entry.body) {
			entry, err = readRecord(entry.body, start)
		} else {
			offset := binary.LittleEndian.Uint32(entry.body[28:])
			if uint64(offset) >= uint64(len(d.pictures)) {
				return officeart.Picture{}, malformed("invalid picture stream offset")
			}
			entry, err = readRecord(d.pictures, int(offset))
		}
		if err != nil {
			return officeart.Picture{}, err
		}
	}
	data, err := decodePicture(entry)
	if err != nil {
		return officeart.Picture{}, err
	}
	if d.imageCache == nil {
		d.imageCache = make(map[uint32]officeart.Picture)
	}
	d.imageCache[id] = data
	return data, nil
}

func decodePicture(entry record) (officeart.Picture, error) {
	data, err := officeart.DecodeBLIP(entry.typ, entry.instance, entry.body)
	if err != nil {
		return officeart.Picture{}, fmt.Errorf("%w: %w", ErrUnsupportedLayout, err)
	}
	return data, nil
}
