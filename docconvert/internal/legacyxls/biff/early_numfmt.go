package biff

import (
	"encoding/binary"
	"fmt"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"
)

// BIFF2–4 FORMAT indices follow record order. BIFF4's two-byte prefix
// is not a format ID. See https://www.openoffice.org/sc/excelfileformat.pdf.
type earlyNumberFormats struct {
	codes    []string
	xfs      []earlyXF
	fonts    []uint16
	extended int
	date1904 bool
}

type earlyXF struct {
	numberFormat uint16
	alignment    byte
	font         byte
	hasAlignment bool
	hasFont      bool
	style        bool
	parent       int
}

func (f *earlyNumberFormats) read(id uint16, data []byte, codePage uint16) (bool, error) {
	switch id {
	case 0x0031, 0x0231: // FONT.
		if len(data) >= 2 && len(f.fonts) < 256 {
			f.fonts = append(f.fonts, binary.LittleEndian.Uint16(data))
			return true, nil
		}
	case recFormat5, recFormat8:
		offset := 0
		if id == recFormat8 {
			offset = 2
		}
		if len(data) <= offset || int(data[offset]) > len(data)-offset-1 || len(f.codes) >= 65536 {
			break
		}
		n := int(data[offset])
		f.codes = append(f.codes, decodeOldText(data[offset+1:offset+1+n], codePage))
		return true, nil
	case 0x0043, 0x0243, 0x0443: // XF in BIFF2, BIFF3, and BIFF4.
		if len(f.xfs) >= 65536 {
			break
		}
		if id == 0x0043 && len(data) >= 4 {
			f.xfs = append(f.xfs, earlyXF{
				numberFormat: uint16(data[2] & 0x3f), alignment: data[3] & 7,
				font: data[0], hasAlignment: true, hasFont: true,
			})
			return true, nil
		}
		if id != 0x0043 && len(data) >= 12 {
			flags, align, parent := data[2], data[4], int(binary.LittleEndian.Uint16(data[4:])>>4)
			used := data[3]
			if id == 0x0443 {
				parent, used = int(binary.LittleEndian.Uint16(data[2:])>>4), data[5]
			}
			f.xfs = append(f.xfs, earlyXF{
				numberFormat: uint16(data[1]), alignment: align,
				font: data[0], hasAlignment: used&0x10 != 0, hasFont: used&8 != 0,
				style: flags&4 != 0, parent: parent,
			})
			return true, nil
		}
	case 0x0044: // IXFE extends BIFF2's six-bit XF index.
		if len(data) == 2 {
			f.extended = int(binary.LittleEndian.Uint16(data))
			return true, nil
		}
	case recDateMode:
		if len(data) == 2 {
			f.date1904 = binary.LittleEndian.Uint16(data) == 1
			return true, nil
		}
	default:
		return false, nil
	}
	return true, fmt.Errorf("%w: invalid early Excel format record %#04x", extraction.ErrMalformedDocument, id)
}

func (f *earlyNumberFormats) cellStyle(version uint8, style []byte) earlyXF {
	index := int(binary.LittleEndian.Uint16(style))
	if version == 2 {
		if len(f.xfs) == 0 {
			return earlyXF{
				numberFormat: uint16(style[1] & 0x3f), alignment: style[2] & 7,
				font: style[1] >> 6, hasAlignment: true, hasFont: true,
			}
		}
		index = int(style[0] & 0x3f)
		if index == 0x3f {
			index = f.extended
		}
	}
	if index >= len(f.xfs) {
		return earlyXF{}
	}
	xf := f.xfs[index]
	if !xf.style && xf.parent < len(f.xfs) {
		parent := f.xfs[xf.parent]
		if parent.style {
			if !xf.hasAlignment && !parent.hasAlignment {
				xf.alignment = parent.alignment
			}
			if !xf.hasFont && !parent.hasFont {
				xf.font = parent.font
			}
		}
	}
	xf.hasAlignment = true
	return xf
}

func (f *earlyNumberFormats) fontSize(id byte) float64 {
	if id == 4 {
		return 0 // BIFF reserves this index.
	}
	if id > 4 {
		id--
	}
	if int(id) >= len(f.fonts) || f.fonts[id] < 20 || f.fonts[id] > 8180 {
		return 0
	}
	return float64(f.fonts[id]) / 20
}

func (f *earlyNumberFormats) format(value float64, id uint16) string {
	var code string
	if int(id) < len(f.codes) {
		code = f.codes[id]
	} else if id <= 22 {
		code = builtinFormat(id)
	}
	return formatNumber(value, code, f.date1904)
}
