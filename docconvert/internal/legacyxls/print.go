package legacyxls

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

type sheetReference struct {
	book, first, last int
}

type printReferences struct {
	biff8         bool
	early         bool
	sheets        []sheetReference
	internalBooks []bool
}

func readEarlyPrintNames(ctx context.Context, data []byte, sheet *worksheet) error {
	refs := printReferences{early: true}
	for offset := 0; ; {
		if err := ctx.Err(); err != nil {
			return err
		}
		record, err := nextRecord(data, &offset)
		if err != nil {
			return err
		}
		if record.code == 0x000a {
			return nil
		}
		if record.code != 0x0218 || len(record.data) < 6 {
			continue
		}
		name := record.data
		end := 6 + int(name[3])
		if end > len(name) {
			continue
		}
		kind := byte(0)
		if end == 7 && le.Uint16(name)&0x20 != 0 {
			kind = name[6]
		} else {
			text := string(name[6:end])
			switch {
			case strings.EqualFold(text, "Print_Area_MI"):
				kind = 0x06
			case strings.EqualFold(text, "Print_Titles_MI"):
				kind = 0x07
			}
		}
		if kind != 0x06 && kind != 0x07 {
			continue
		}
		length := int(le.Uint16(name[4:]))
		if length == 0 || end+length > len(name) {
			return fmt.Errorf("%w: invalid early Excel print name formula", ErrUnsupportedLayout)
		}
		_, ranges, err := refs.ranges(name[end:end+length], 1)
		if err != nil {
			return err
		}
		if kind == 0x06 {
			err = sheet.setPrintAreas(ranges)
		} else {
			err = sheet.setPrintTitles(ranges, false)
		}
		if err != nil {
			return err
		}
	}
}

type printCellRange struct {
	rowFrom, rowTo, colFrom, colTo int
}

func applyPrintNames(sheets []worksheet, names [][]byte, refs printReferences) error {
	for _, name := range names {
		if len(name) < 15 {
			return errors.New("truncated built-in workbook name")
		}
		characters := int(name[3])
		offset := 14
		charWidth := 1
		if refs.biff8 {
			charWidth += int(name[offset] & 1)
			offset++
		}
		end := offset + characters*charWidth
		if end > len(name) || characters == 0 {
			return errors.New("invalid built-in workbook name")
		}
		if characters > 1 {
			continue // Named macro hooks and filters do not affect page geometry.
		}
		kind := name[offset]
		if kind != 0x06 && kind != 0x07 {
			continue
		}
		length := int(le.Uint16(name[4:]))
		if length == 0 || end+length > len(name) {
			return fmt.Errorf("%w: invalid print name formula", ErrUnsupportedLayout)
		}
		scope := int(le.Uint16(name[8:]))
		target, ranges, err := refs.ranges(name[end:end+length], scope)
		if err != nil {
			return err
		}
		for i := range sheets {
			sheet := &sheets[i]
			if sheet.index != target {
				continue
			}
			if kind == 0x07 {
				if err := sheet.setPrintTitles(ranges, refs.biff8); err != nil {
					return err
				}
			} else {
				if err := sheet.setPrintAreas(ranges); err != nil {
					return err
				}
			}
			break
		}
	}
	return nil
}

// Print areas and titles use absolute cell references and unions. Keep the
// ranges in formula order so the output follows the workbook's print order.
func (refs printReferences) ranges(formula []byte, scope int) (int, []printCellRange, error) {
	invalid := fmt.Errorf("%w: invalid print name formula", ErrUnsupportedLayout)
	target, operands := -1, 0
	var ranges []printCellRange
	for len(formula) > 0 {
		token := formula[0]
		switch token {
		case 0x10: // PtgUnion.
			if operands < 2 {
				return -1, nil, invalid
			}
			operands--
			formula = formula[1:]
			continue
		case 0x15: // PtgParen.
			if operands == 0 {
				return -1, nil, invalid
			}
			formula = formula[1:]
			continue
		}
		if token < 0x20 || token >= 0x80 {
			return -1, nil, invalid
		}
		kind := token & 0x1f
		if kind == 0x09 { // PtgMemFunc precedes the union expression.
			if len(formula) < 4 {
				return -1, nil, invalid
			}
			length := int(le.Uint16(formula[1:]))
			if length == 0 || length > len(formula)-3 {
				return -1, nil, invalid
			}
			formula = formula[3:]
			continue
		}
		size, offset, single, deleted := refs.referenceToken(kind)
		if size == 0 || len(formula) < size {
			return -1, nil, invalid
		}
		reference := formula[:size]
		formula = formula[size:]
		operands++
		if deleted {
			continue
		}
		index, ok := refs.sheetIndex(reference, offset, scope)
		if !ok || scope != 0 && scope != index+1 || target != -1 && target != index {
			return -1, nil, invalid
		}
		target = index
		area, ok := refs.coordinates(reference[offset:], single)
		if !ok {
			return -1, nil, invalid
		}
		ranges = append(ranges, area)
	}
	if operands != 1 {
		return -1, nil, invalid
	}
	return target, ranges, nil
}

func (refs printReferences) referenceToken(kind byte) (size, offset int, single, deleted bool) {
	if refs.early {
		switch kind {
		case 0x04, 0x0a, 0x0c: // PtgRef, PtgRefErr, PtgRefN.
			return 4, 1, true, kind == 0x0a
		case 0x05, 0x0b, 0x0d: // PtgArea, PtgAreaErr, PtgAreaN.
			return 7, 1, false, kind == 0x0b
		default:
			return 0, 0, false, false
		}
	}
	wide := 0
	if refs.biff8 {
		wide = 1
	}
	switch kind {
	case 0x04, 0x0a: // PtgRef and PtgRefErr.
		return 4 + wide, 1, true, kind == 0x0a
	case 0x05, 0x0b: // PtgArea and PtgAreaErr.
		return 7 + 2*wide, 1, false, kind == 0x0b
	case 0x1a, 0x1c: // PtgRef3d and PtgRefErr3d.
		if refs.biff8 {
			return 7, 3, true, kind == 0x1c
		}
		return 18, 15, true, kind == 0x1c
	case 0x1b, 0x1d: // PtgArea3d and PtgAreaErr3d.
		if refs.biff8 {
			return 11, 3, false, kind == 0x1d
		}
		return 21, 15, false, kind == 0x1d
	}
	return 0, 0, false, false
}

func (refs printReferences) sheetIndex(token []byte, offset, scope int) (int, bool) {
	if offset == 1 {
		return scope - 1, scope > 0
	}
	link := le.Uint16(token[1:])
	if !refs.biff8 {
		// A negative EXTERNSHEET index denotes an internal reference.
		// The 3D token also carries the zero-based first and last tabs.
		first, last := le.Uint16(token[11:]), le.Uint16(token[13:])
		return int(first), int16(link) < 0 && first == last && first != 0xffff
	}
	if int(link) >= len(refs.sheets) {
		return 0, false
	}
	ref := refs.sheets[link]
	return ref.first, ref.book < len(refs.internalBooks) && refs.internalBooks[ref.book] && ref.first == ref.last && ref.first != 0xffff
}

func (refs printReferences) coordinates(data []byte, single bool) (printCellRange, bool) {
	r := printCellRange{rowFrom: int(le.Uint16(data))}
	colOffset := 2
	r.rowTo = r.rowFrom
	if !single {
		r.rowTo = int(le.Uint16(data[2:]))
		colOffset = 4
	}
	if refs.biff8 {
		r.colFrom = int(le.Uint16(data[colOffset:]))
		r.colTo = r.colFrom
		if !single {
			r.colTo = int(le.Uint16(data[colOffset+2:]))
		}
	} else {
		r.colFrom = int(data[colOffset])
		r.colTo = r.colFrom
		if !single {
			r.colTo = int(data[colOffset+1])
		}
		// BIFF5 stores the relative flags in the high bits of the row.
		if r.rowFrom > 0x3fff || r.rowTo > 0x3fff {
			return r, false
		}
	}
	return r, r.rowFrom <= r.rowTo && r.colFrom <= r.colTo && r.colTo <= 255
}

func (sheet *worksheet) setPrintAreas(ranges []printCellRange) error {
	areas := make([]string, 0, len(ranges))
	for _, area := range ranges {
		first, err := excelize.CoordinatesToCellName(area.colFrom+1, area.rowFrom+1, true)
		if err != nil {
			return err
		}
		last, err := excelize.CoordinatesToCellName(area.colTo+1, area.rowTo+1, true)
		if err != nil {
			return err
		}
		areas = append(areas, first+":"+last)
	}
	sheet.printAreas = areas
	return nil
}

func (sheet *worksheet) setPrintTitles(ranges []printCellRange, biff8 bool) error {
	var rowTitles, colTitles string
	lastRow := 0x3fff
	if biff8 {
		lastRow = 0xffff
	}
	for _, area := range ranges {
		switch {
		case area.colFrom == 0 && area.colTo == 255 && rowTitles == "":
			rowTitles = fmt.Sprintf("$%d:$%d", area.rowFrom+1, area.rowTo+1)
		case area.rowFrom == 0 && area.rowTo == lastRow && colTitles == "":
			first, err := excelize.ColumnNumberToName(area.colFrom + 1)
			if err != nil {
				return err
			}
			last, err := excelize.ColumnNumberToName(area.colTo + 1)
			if err != nil {
				return err
			}
			colTitles = "$" + first + ":$" + last
		default:
			return fmt.Errorf("%w: invalid repeated print titles", ErrUnsupportedLayout)
		}
	}
	sheet.rowTitles, sheet.colTitles = rowTitles, colTitles
	return nil
}
