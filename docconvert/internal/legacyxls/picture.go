package legacyxls

import (
	"errors"
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

// Picture describes the printable crop of an embedded worksheet image.
type Picture struct {
	Anchor    sheetplot.ChartAnchor
	Image     officeart.Picture
	Crop      slidegeom.Crop
	DrawOrder int
}

type artRecord struct {
	flags, kind uint16
	body        []byte
}

func readArtRecord(data []byte) (artRecord, []byte, error) {
	if len(data) < 8 {
		return artRecord{}, nil, errors.New("truncated Excel OfficeArt header")
	}
	size := le.Uint32(data[4:])
	if uint64(size) > uint64(len(data)-8) {
		return artRecord{}, nil, errors.New("truncated Excel OfficeArt data")
	}
	return artRecord{le.Uint16(data), le.Uint16(data[2:]), data[8 : 8+size]}, data[8+size:], nil
}

func collectWorkbookDrawingGroup(data, first []byte, pos int) ([]byte, int, error) {
	group := first[:len(first):len(first)]
	for pos < len(data) {
		end := pos
		rec, err := nextRecord(data, &end)
		if err != nil {
			return nil, pos, err
		}
		if rec.code != 0x003c && rec.code != 0x00eb {
			break
		}
		if len(rec.data) > 32<<20-len(group) {
			return nil, pos, fmt.Errorf("%w: workbook drawing group is too large", ErrUnsupportedLayout)
		}
		group = append(group, rec.data...)
		pos = end
	}
	return group, pos, nil
}

func workbookPictureStore(group []byte) ([]artRecord, error) {
	root, _, err := readArtRecord(group)
	if err != nil || root.kind != 0xf000 {
		return nil, errors.New("invalid workbook drawing group")
	}
	for children := root.body; len(children) != 0; {
		child, rest, err := readArtRecord(children)
		if err != nil {
			return nil, err
		}
		children = rest
		if child.kind != 0xf001 {
			continue
		}
		var store []artRecord
		for entries := child.body; len(entries) != 0; {
			entry, tail, err := readArtRecord(entries)
			if err != nil {
				return nil, err
			}
			if len(store) >= 2048 {
				return nil, fmt.Errorf("%w: too many workbook picture entries", ErrUnsupportedLayout)
			}
			store = append(store, entry)
			entries = tail
		}
		return store, nil
	}
	return nil, nil
}

func (s *sink) resolvePicture(id uint32) (officeart.Picture, error) {
	if len(s.pictureGroup) != 0 {
		store, err := workbookPictureStore(s.pictureGroup)
		if err != nil {
			return officeart.Picture{}, err
		}
		s.pictureStore, s.pictureGroup = store, nil
	}
	if id == 0 || uint64(id) > uint64(len(s.pictureStore)) {
		return officeart.Picture{}, fmt.Errorf("%w: unresolved workbook picture index %d", ErrUnsupportedLayout, id)
	}
	if picture, ok := s.pictureCache[id]; ok {
		return picture, nil
	}
	image := s.pictureStore[id-1]
	if image.kind == 0xf007 { // OfficeArtFBSE
		if len(image.body) < 36 {
			return officeart.Picture{}, errors.New("truncated workbook picture entry")
		}
		start := 36 + int(image.body[33])
		if start >= len(image.body) {
			return officeart.Picture{}, fmt.Errorf("%w: workbook picture has no embedded BLIP", ErrUnsupportedLayout)
		}
		var err error
		image, _, err = readArtRecord(image.body[start:])
		if err != nil {
			return officeart.Picture{}, err
		}
	}
	picture, err := officeart.DecodeBLIP(image.kind, image.flags>>4, image.body)
	if err != nil {
		return officeart.Picture{}, fmt.Errorf("%w: workbook picture %d: %w", ErrUnsupportedLayout, id, err)
	}
	s.pictureCache[id] = picture
	return picture, nil
}
