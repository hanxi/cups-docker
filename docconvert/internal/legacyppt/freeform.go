package legacyppt

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

const (
	geometryPath     = 0x0144
	geometryVertices = 0x0145
	geometrySegments = 0x0146
)

func (s *shape) readProperties(record record) error {
	table := int(record.instance) * 6
	if table > len(record.body) {
		return malformed("truncated OfficeArt property table")
	}
	lastNeededComplex := -1
	for i := 0; i < table; i += 6 {
		entry := record.body[i:]
		flags := binary.LittleEndian.Uint16(entry)
		id := flags & 0x3fff
		value := binary.LittleEndian.Uint32(entry[2:])
		switch id {
		case pictureBLIP, printPictureBLIP, fillPictureBLIP:
			ref := s.pictureProperty(id)
			*ref = pictureRef{}
			if flags&0x8000 != 0 {
				lastNeededComplex = i
			} else if id == pictureBLIP || flags&0x4000 != 0 {
				ref.index = value
			}
		case geometryVertices, geometrySegments, fillShadeColors:
			if flags&0x8000 != 0 {
				lastNeededComplex = i
			}
		}
		if flags&0x8000 == 0 {
			s.setProperty(id, value)
		}
	}
	complexData := record.body[table:]
	for i := 0; i <= lastNeededComplex; i += 6 {
		entry := record.body[i:]
		flags := binary.LittleEndian.Uint16(entry)
		id := flags & 0x3fff
		value := binary.LittleEndian.Uint32(entry[2:])
		if flags&0x8000 == 0 {
			continue
		}
		payload, rest, err := officeArtComplexProperty(id, value, complexData)
		if err != nil {
			return err
		}
		switch id {
		case pictureBLIP, printPictureBLIP, fillPictureBLIP:
			s.pictureProperty(id).inline = payload
		case geometryVertices:
			s.path.Vertices = payload
		case geometrySegments:
			s.path.Segments = payload
		case fillShadeColors:
			s.gradient.colors = payload
		}
		complexData = rest
	}
	return nil
}

func (s *shape) freeformPaths() ([]slidegeom.Path, error) {
	paths, err := s.path.Paths()
	if errors.Is(err, officeart.ErrUnsupportedPath) {
		return nil, fmt.Errorf("%w: %w", ErrUnsupportedLayout, err)
	}
	if err != nil {
		return nil, malformed("%s", err)
	}
	return paths, nil
}
