// Adapted from HoLu-Labs/fuzzy_dirstat/pagination v0.1.1 (MIT). See LICENSE-fuzzy-dirstat.

// Package biff reads Excel 97-2003 workbooks (.xls, the BIFF8 binary format,
// and the BIFF5 format of Excel 5 and 95) and streams their formatted cell
// text to the spreadsheet layout adapter.
//
// A workbook is a compound file whose Workbook stream (Book in BIFF5) is a
// sequence of records: the workbook globals (shared strings, number
// formats, cell styles, the sheet directory) followed by one substream per
// sheet holding cell records. A cell's text is its value put through the
// number format its cell style names, which is what Excel shows for it.
package biff

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"
)

// Sink receives a workbook as it is read: each worksheet in order, then
// that sheet's cells. Rows and columns are zero-based sheet coordinates, so
// a cell keeps its address however sparse the sheet is. Cells arrive in
// record order, which Excel writes row by row but the format does not
// promise. An error from the sink stops the read.
type Sink interface {
	Sheet(name string) error
	Cell(row, col int, text string, format CellFormat) error
}

type CellFormat struct {
	HasAlignment, Wrap bool
	Numeric            bool
	Horizontal         HorizontalAlignment
}

type HorizontalAlignment uint8

const (
	AlignGeneral HorizontalAlignment = iota
	AlignLeft
	AlignCenter
	AlignRight
)

type cellXF struct {
	numberFormat uint16
	hasAlignment bool
	alignment    byte
}

// record identifiers.
const (
	recBOF        = 0x0809
	recEOF        = 0x000A
	recFilePass   = 0x002F
	recCodePage   = 0x0042
	recDateMode   = 0x0022
	recBoundSheet = 0x0085
	recSST        = 0x00FC
	recContinue   = 0x003C
	recFormat8    = 0x041E
	recFormat5    = 0x001E
	recXF         = 0x00E0
	recLabel      = 0x0204
	recRString    = 0x00D6
	recLabelSST   = 0x00FD
	recNumber     = 0x0203
	recRK         = 0x027E
	recMulRK      = 0x00BD
	recFormula    = 0x0006
	recString     = 0x0207
	recBoolErr    = 0x0205
	recShrFmla    = 0x04BC
	recArray      = 0x0221
	recTable      = 0x0236

	bofWorkbookGlobals = 0x0005
	bofWorksheet       = 0x0010
)

// Read streams worksheets from an already-opened BIFF workbook stream.
func Read(ctx context.Context, stream []byte, sink Sink) error {
	wb := &workbook{ctx: ctx, stream: stream, sink: sink, formats: map[uint16]string{}}
	if err := wb.readGlobals(); err != nil {
		return err
	}
	sheets := 0
	for _, bs := range wb.sheets {
		if !bs.worksheet {
			continue
		}
		if err := sink.Sheet(bs.name); err != nil {
			return err
		}
		sheets++
		if err := wb.readSheet(bs); err != nil {
			return fmt.Errorf("sheet %q: %w", bs.name, err)
		}
	}
	if sheets == 0 {
		return fmt.Errorf("%w: workbook has no worksheets", extraction.ErrMalformedDocument)
	}
	return nil
}

type boundSheet struct {
	name      string
	offset    int
	worksheet bool
}

type workbook struct {
	ctx      context.Context
	stream   []byte
	biff5    bool
	codePage uint16
	date1904 bool
	sink     Sink

	sst     []string
	formats map[uint16]string // custom number formats by id
	xfs     []cellXF
	sheets  []boundSheet
}

// record is one BIFF record's payload.
type record struct {
	id   uint16
	data []byte
	next int // offset of the following record
}

// recordAt reads the record header at off. A record claiming more bytes
// than the stream has is malformed.
func (wb *workbook) recordAt(off int) (record, error) {
	if err := wb.ctx.Err(); err != nil {
		return record{}, err
	}
	if off < 0 || off > len(wb.stream)-4 {
		return record{}, fmt.Errorf("%w: record header at %d past the end of the stream", extraction.ErrMalformedDocument, off)
	}
	id := binary.LittleEndian.Uint16(wb.stream[off:])
	size := int(binary.LittleEndian.Uint16(wb.stream[off+2:]))
	if off+4+size > len(wb.stream) {
		return record{}, fmt.Errorf("%w: record %#04x at %d runs past the end of the stream", extraction.ErrMalformedDocument, id, off)
	}
	return record{id: id, data: wb.stream[off+4 : off+4+size], next: off + 4 + size}, nil
}

// readGlobals walks the workbook globals substream.
func (wb *workbook) readGlobals() error {
	r, err := wb.recordAt(0)
	if err != nil {
		return err
	}
	if r.id != recBOF || len(r.data) < 4 {
		return fmt.Errorf("%w: Workbook stream does not start with a BOF record", extraction.ErrMalformedDocument)
	}
	version := binary.LittleEndian.Uint16(r.data)
	switch version {
	case 0x0600:
	case 0x0500:
		wb.biff5 = true
	default:
		return fmt.Errorf("%w: BIFF version %#04x is not Excel 5/95 or 97-2003", extraction.ErrRenderFailed, version)
	}
	if binary.LittleEndian.Uint16(r.data[2:]) != bofWorkbookGlobals {
		return fmt.Errorf("%w: first substream is not the workbook globals", extraction.ErrMalformedDocument)
	}
	wb.codePage = 1252
	off := r.next
	for {
		r, err = wb.recordAt(off)
		if err != nil {
			return err
		}
		off = r.next
		switch r.id {
		case recEOF:
			return nil
		case recFilePass:
			return fmt.Errorf("%w: password-protected workbook", extraction.ErrEncrypted)
		case recCodePage:
			if len(r.data) >= 2 {
				wb.codePage = binary.LittleEndian.Uint16(r.data)
			}
		case recDateMode:
			wb.date1904 = len(r.data) >= 2 && binary.LittleEndian.Uint16(r.data) == 1
		case recBoundSheet:
			bs, err := wb.parseBoundSheet(r.data)
			if err != nil {
				return err
			}
			wb.sheets = append(wb.sheets, bs)
		case recSST:
			if wb.biff5 {
				break
			}
			// The shared string table continues across CONTINUE records;
			// gather them before parsing.
			chunks := [][]byte{r.data}
			for {
				nr, err := wb.recordAt(off)
				if err != nil {
					return err
				}
				if nr.id != recContinue {
					break
				}
				chunks = append(chunks, nr.data)
				off = nr.next
			}
			if wb.sst, err = parseSST(chunks); err != nil {
				return err
			}
		case recFormat8, recFormat5:
			if len(r.data) < 3 {
				break
			}
			id := binary.LittleEndian.Uint16(r.data)
			var code string
			if wb.biff5 {
				code, _ = wb.byteString(r.data[2:], 1)
			} else {
				code, _ = unicodeString(r.data[2:], 2)
			}
			wb.formats[id] = code
		case recXF:
			xf := cellXF{}
			if len(r.data) >= 4 {
				xf.numberFormat = binary.LittleEndian.Uint16(r.data[2:])
			}
			if len(r.data) >= 20 && !wb.biff5 {
				xf.hasAlignment, xf.alignment = true, r.data[6]
			}
			wb.xfs = append(wb.xfs, xf)
		}
	}
}

func (wb *workbook) parseBoundSheet(data []byte) (boundSheet, error) {
	if len(data) < 8 {
		return boundSheet{}, fmt.Errorf("%w: short BOUNDSHEET record", extraction.ErrMalformedDocument)
	}
	bs := boundSheet{
		offset:    int(binary.LittleEndian.Uint32(data)),
		worksheet: data[5] == 0,
	}
	if wb.biff5 {
		bs.name, _ = wb.byteString(data[6:], 1)
	} else {
		bs.name, _ = unicodeString(data[6:], 1)
	}
	return bs, nil
}

// cell is a parsed cell before formatting.
type cell struct {
	row, col int
	text     string // for string cells
	num      float64
	isNum    bool
	xf       uint16
}

// readSheet walks one worksheet substream and sends its cells to the sink.
func (wb *workbook) readSheet(bs boundSheet) error {
	r, err := wb.recordAt(bs.offset)
	if err != nil {
		return err
	}
	if r.id != recBOF || len(r.data) < 4 {
		return fmt.Errorf("%w: sheet substream does not start with a BOF record", extraction.ErrMalformedDocument)
	}
	if binary.LittleEndian.Uint16(r.data[2:]) != bofWorksheet {
		return nil // a chart or macro sheet advertised as a worksheet
	}
	add := func(c cell) error { return wb.sink.Cell(c.row, c.col, wb.format(c), wb.cellFormat(c)) }
	off := r.next
	// A FORMULA whose string result is in the next STRING record is held
	// until that record says what it shows; without one it shows nothing.
	var pending cell
	hasPending := false
	for {
		r, err = wb.recordAt(off)
		if err != nil {
			return err
		}
		off = r.next
		// A formula's STRING result may be preceded by the shared-formula,
		// array or data-table record the formula belongs to.
		if hasPending && r.id != recString && r.id != recShrFmla && r.id != recArray && r.id != recTable {
			hasPending = false
			if err := add(pending); err != nil {
				return err
			}
		}
		if r.id == recEOF {
			break
		}
		switch r.id {
		case recBOF:
			// A nested substream (a chart embedded in the sheet): skip to
			// its EOF.
			depth := 1
			for depth > 0 {
				nr, err := wb.recordAt(off)
				if err != nil {
					return err
				}
				off = nr.next
				switch nr.id {
				case recBOF:
					depth++
				case recEOF:
					depth--
				}
			}
		case recLabel, recRString:
			if len(r.data) < 8 {
				break
			}
			var text string
			if wb.biff5 {
				text, _ = wb.byteString(r.data[6:], 2)
			} else {
				text, _ = unicodeString(r.data[6:], 2)
			}
			if err := add(cell{row: rc(r.data, 0), col: rc(r.data, 2), xf: binary.LittleEndian.Uint16(r.data[4:]), text: text}); err != nil {
				return err
			}
		case recLabelSST:
			if len(r.data) < 10 {
				break
			}
			idx := int(binary.LittleEndian.Uint32(r.data[6:]))
			if idx < 0 || idx >= len(wb.sst) {
				return fmt.Errorf("%w: shared string %d of %d", extraction.ErrMalformedDocument, idx, len(wb.sst))
			}
			if err := add(cell{row: rc(r.data, 0), col: rc(r.data, 2), xf: binary.LittleEndian.Uint16(r.data[4:]), text: wb.sst[idx]}); err != nil {
				return err
			}
		case recNumber:
			if len(r.data) < 14 {
				break
			}
			v := math.Float64frombits(binary.LittleEndian.Uint64(r.data[6:]))
			if err := add(cell{row: rc(r.data, 0), col: rc(r.data, 2), xf: binary.LittleEndian.Uint16(r.data[4:]), num: v, isNum: true}); err != nil {
				return err
			}
		case recRK:
			if len(r.data) < 10 {
				break
			}
			if err := add(cell{row: rc(r.data, 0), col: rc(r.data, 2), xf: binary.LittleEndian.Uint16(r.data[4:]), num: decodeRK(binary.LittleEndian.Uint32(r.data[6:])), isNum: true}); err != nil {
				return err
			}
		case recMulRK:
			if len(r.data) < 12 {
				break
			}
			row, first := rc(r.data, 0), rc(r.data, 2)
			n := (len(r.data) - 6) / 6
			for i := 0; i < n; i++ {
				p := 4 + 6*i
				if err := add(cell{row: row, col: first + i, xf: binary.LittleEndian.Uint16(r.data[p:]), num: decodeRK(binary.LittleEndian.Uint32(r.data[p+2:])), isNum: true}); err != nil {
					return err
				}
			}
		case recFormula:
			if len(r.data) < 14 {
				break
			}
			c := cell{row: rc(r.data, 0), col: rc(r.data, 2), xf: binary.LittleEndian.Uint16(r.data[4:])}
			val := r.data[6:14]
			if binary.LittleEndian.Uint16(val[6:]) == 0xFFFF {
				switch val[0] {
				case 0: // string: the value follows in a STRING record
					pending, hasPending = c, true
					continue
				case 1:
					c.text = boolText(val[2] != 0)
				case 2:
					c.text = errorText(val[2])
				case 3: // empty string
				}
			} else {
				c.num, c.isNum = math.Float64frombits(binary.LittleEndian.Uint64(val)), true
			}
			if err := add(c); err != nil {
				return err
			}
		case recString:
			if !hasPending || len(r.data) < 3 {
				break
			}
			if wb.biff5 {
				pending.text, _ = wb.byteString(r.data, 2)
			} else {
				pending.text, _ = unicodeString(r.data, 2)
			}
			hasPending = false
			if err := add(pending); err != nil {
				return err
			}
		case recBoolErr:
			if len(r.data) < 8 {
				break
			}
			c := cell{row: rc(r.data, 0), col: rc(r.data, 2), xf: binary.LittleEndian.Uint16(r.data[4:])}
			if r.data[7] == 0 {
				c.text = boolText(r.data[6] != 0)
			} else {
				c.text = errorText(r.data[6])
			}
			if err := add(c); err != nil {
				return err
			}
		}
	}
	return nil
}

func (wb *workbook) cellFormat(c cell) CellFormat {
	result := CellFormat{Numeric: c.isNum}
	if int(c.xf) < len(wb.xfs) {
		xf := wb.xfs[c.xf]
		result.HasAlignment = xf.hasAlignment
		result.Wrap = xf.alignment&8 != 0
		result.Horizontal = HorizontalAlignment(xf.alignment & 7)
	}
	return result
}

// format renders a cell as Excel would show it: strings as they are,
// numbers through the number format of their cell style.
func (wb *workbook) format(c cell) string {
	if !c.isNum {
		return c.text
	}
	code := ""
	if int(c.xf) < len(wb.xfs) {
		id := wb.xfs[c.xf].numberFormat
		if custom, ok := wb.formats[id]; ok {
			code = custom
		} else {
			code = builtinFormat(id)
		}
	}
	return formatNumber(c.num, code, wb.date1904)
}

// rc reads a 16-bit row or column index.
func rc(data []byte, off int) int { return int(binary.LittleEndian.Uint16(data[off:])) }

// decodeRK unpacks an RK number: a 30-bit integer or the top 30 bits of a
// double, either optionally divided by 100.
func decodeRK(rk uint32) float64 {
	var v float64
	if rk&2 != 0 {
		v = float64(int32(rk) >> 2)
	} else {
		v = math.Float64frombits(uint64(rk&0xFFFFFFFC) << 32)
	}
	if rk&1 != 0 {
		v /= 100
	}
	return v
}

func boolText(b bool) string {
	if b {
		return "TRUE"
	}
	return "FALSE"
}

// errorText names a cell error the way Excel shows it.
func errorText(code byte) string {
	switch code {
	case 0x00:
		return "#NULL!"
	case 0x07:
		return "#DIV/0!"
	case 0x0F:
		return "#VALUE!"
	case 0x17:
		return "#REF!"
	case 0x1D:
		return "#NAME?"
	case 0x24:
		return "#NUM!"
	case 0x2A:
		return "#N/A"
	}
	return "#ERR"
}
