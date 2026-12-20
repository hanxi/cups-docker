package legacyppt

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode"

	"golang.org/x/text/encoding/charmap"
)

type ppt4Font struct {
	name  string
	style uint16
}

// Font IDs are zero-based slots in the document's font list. Windows stores
// the face, weight and slant inline. Macintosh stores a zone ID per slot.
func ppt4Fonts(table []byte, zone func(uint32) []byte, order binary.ByteOrder, version uint32) []ppt4Font {
	mac := order == binary.BigEndian
	header, countAt, fieldSize := 18, 6, 64
	if mac {
		fieldSize = 4
	} else if version <= 3 {
		header, countAt = 16, 4
	}
	if len(table) < header || order.Uint16(table) != 0x8001 ||
		int(order.Uint16(table[countAt+6:])) != fieldSize {
		return nil
	}
	count, stride := int(order.Uint16(table[countAt:])), fieldSize+2
	if count == 0 || count > ppt4MaxZones || count > (len(table)-header)/stride {
		return nil
	}
	fonts := make([]ppt4Font, count)
	for i := range fonts {
		entry := table[header+i*stride : header+(i+1)*stride]
		if order.Uint16(entry) == 0 {
			continue
		}
		var name []byte
		encoding := charmap.Windows1252
		if mac {
			definition := zone(order.Uint32(entry[2:]))
			if len(definition) != 12 || order.Uint32(definition) == 0 {
				continue
			}
			label := zone(order.Uint32(definition))
			if len(label) < 1 || int(label[0]) > len(label)-1 {
				continue
			}
			name, encoding = label[1:1+int(label[0])], charmap.Macintosh
		} else {
			name, _, _ = bytes.Cut(entry[20:52], []byte{0})
			if weight := order.Uint16(entry[10:]); weight >= 700 && weight <= 1000 {
				fonts[i].style |= 1
			}
			if entry[12] == 1 || entry[12] == 0xff {
				fonts[i].style |= 2
			}
		}
		if decoded, err := encoding.NewDecoder().Bytes(name); err == nil {
			family := strings.TrimSpace(string(decoded))
			if !strings.ContainsFunc(family, unicode.IsControl) {
				fonts[i].name = family
			}
		}
	}
	return fonts
}
