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
	xfs      []uint16
	extended int
	date1904 bool
}

func (f *earlyNumberFormats) read(id uint16, data []byte, codePage uint16) (bool, error) {
	switch id {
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
			f.xfs = append(f.xfs, uint16(data[2]&0x3f))
			return true, nil
		}
		if id != 0x0043 && len(data) >= 12 {
			f.xfs = append(f.xfs, uint16(data[1]))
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

func (f *earlyNumberFormats) format(value float64, version uint8, style []byte) string {
	var id uint16
	if version == 2 && len(f.xfs) == 0 {
		id = uint16(style[1] & 0x3f) // Excel 2.0 stores the format in each cell.
	} else {
		index := int(binary.LittleEndian.Uint16(style))
		if version == 2 {
			index = int(style[0] & 0x3f)
			if index == 0x3f {
				index = f.extended
			}
		}
		if index < len(f.xfs) {
			id = f.xfs[index]
		}
	}
	var code string
	if int(id) < len(f.codes) {
		code = f.codes[id]
	} else if id <= 22 {
		code = builtinFormat(id)
	}
	return formatNumber(value, code, f.date1904)
}
