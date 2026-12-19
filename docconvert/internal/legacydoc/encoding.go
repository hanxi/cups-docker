package legacydoc

import (
	"encoding/binary"
	"fmt"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/transform"
)

type oldTextEncoding struct {
	codePage encoding.Encoding
	packed   bool
}

func word6Encoding(charset, lid uint16, packed bool) (oldTextEncoding, error) {
	var page encoding.Encoding
	switch charset {
	case 0, 1: // ANSI/default; the localized Word build is recorded in lid.
		page = word6LocaleEncoding(lid)
	case 0x100: // Mac Roman uses a 16-bit charset marker in the FIB.
		page = charmap.Macintosh
	case 77:
		page = charmap.Macintosh
	case 128:
		page = japanese.ShiftJIS
	case 129:
		page = korean.EUCKR // includes the Windows-949 Hangul extensions
	case 134:
		page = simplifiedchinese.GBK
	case 136:
		page = traditionalchinese.Big5
	case 161:
		page = charmap.Windows1253
	case 162:
		page = charmap.Windows1254
	case 163:
		page = charmap.Windows1258
	case 177:
		page = charmap.Windows1255
	case 178:
		page = charmap.Windows1256
	case 186:
		page = charmap.Windows1257
	case 204:
		page = charmap.Windows1251
	case 222:
		page = charmap.Windows874
	case 238:
		page = charmap.Windows1250
	default:
		return oldTextEncoding{}, fmt.Errorf("%w: Word 6/95 character set %d", ErrUnsupportedLayout, charset)
	}
	return oldTextEncoding{codePage: page, packed: packed}, nil
}

func word6LocaleEncoding(lid uint16) encoding.Encoding {
	switch lid {
	case 0x0404, 0x0C04, 0x1404: // Traditional Chinese
		return traditionalchinese.Big5
	case 0x0804, 0x1004: // Simplified Chinese
		return simplifiedchinese.GBK
	case 0x082C, 0x0843, 0x0C1A, 0x1C1A, 0x201A, 0x281A, 0x301A:
		// Cyrillic script variants of Azerbaijani, Uzbek, Serbian and Bosnian.
		return charmap.Windows1251
	}
	switch lid & 0x03FF {
	case 0x01, 0x20, 0x29: // Arabic, Urdu, Persian
		return charmap.Windows1256
	case 0x02, 0x19, 0x22, 0x23, 0x2F, 0x3F, 0x40, 0x44: // Cyrillic
		return charmap.Windows1251
	case 0x05, 0x0E, 0x15, 0x18, 0x1A, 0x1B, 0x1C, 0x24: // Central European
		return charmap.Windows1250
	case 0x08:
		return charmap.Windows1253
	case 0x0D:
		return charmap.Windows1255
	case 0x11:
		return japanese.ShiftJIS
	case 0x12:
		return korean.EUCKR
	case 0x1E:
		return charmap.Windows874
	case 0x1F, 0x2C, 0x43:
		return charmap.Windows1254
	case 0x25, 0x26, 0x27:
		return charmap.Windows1257
	case 0x2A:
		return charmap.Windows1258
	}
	return charmap.Windows1252
}

// appendRunes keeps one slice element for each file CP used by sections and
// note references. Two-byte code pages may represent a glyph in two CPs
// in a byte stream, or in one little-endian word when fExtChar is set.
func (e oldTextEncoding) appendRunes(dst []rune, src []byte) ([]rune, error) {
	if single, ok := e.codePage.(*charmap.Charmap); ok && !e.packed {
		for _, b := range src {
			dst = append(dst, single.DecodeByte(b))
		}
		return dst, nil
	}

	decoder := e.codePage.NewDecoder()
	var decoded [utf8.UTFMax]byte
	for i := 0; i < len(src); {
		size := 1
		code := src[i : i+1]
		packedBytes := [2]byte{}
		if e.packed {
			size = 2
			unit := binary.LittleEndian.Uint16(src[i:])
			packedBytes[0], packedBytes[1] = byte(unit>>8), byte(unit)
			code = packedBytes[1:]
			if unit > 0xff {
				code = packedBytes[:]
			}
		}
		n, read, err := decoder.Transform(decoded[:], code, e.packed)
		if !e.packed && err == transform.ErrShortSrc && read == 0 && i+1 < len(src) {
			size = 2
			code = src[i : i+size]
			n, read, err = decoder.Transform(decoded[:], code, false)
		}
		glyph, width := utf8.DecodeRune(decoded[:n])
		if err != nil || glyph == utf8.RuneError || width != n || read != len(code) {
			return nil, fmt.Errorf("%w: invalid character code %x for %s", ErrUnsupportedLayout, code, e.codePage)
		}
		dst = append(dst, glyph)
		if !e.packed && size == 2 {
			dst = append(dst, 0)
		}
		i += size
	}
	return dst, nil
}
