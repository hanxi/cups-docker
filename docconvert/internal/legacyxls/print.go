package legacyxls

import (
	"errors"
	"fmt"

	"github.com/xuri/excelize/v2"
)

type sheetReference struct {
	book, first, last int
}

func applyPrintNames(sheets []worksheet, names [][]byte, refs []sheetReference, internalBooks []bool, biff8 bool) error {
	for _, name := range names {
		if len(name) < 15 {
			return errors.New("truncated built-in workbook name")
		}
		characters := int(name[3])
		offset := 14
		charWidth := 1
		if biff8 {
			charWidth += int(name[offset] & 1)
			offset++
		}
		end := offset + characters*charWidth
		if end > len(name) || characters == 0 {
			return errors.New("invalid built-in workbook name")
		}
		if characters > 1 {
			continue // named macro hooks and filters do not affect page geometry
		}
		kind := name[offset]
		if kind != 0x06 && kind != 0x07 {
			continue
		}
		length := int(le.Uint16(name[4:]))
		if !biff8 || length == 0 || end+length > len(name) {
			return fmt.Errorf("%w: invalid print name formula", ErrUnsupportedLayout)
		}
		formula := name[end : end+length]
		scope := int(le.Uint16(name[8:]))
		if kind == 0x07 {
			if err := applyPrintTitles(sheets, formula, scope, refs, internalBooks); err != nil {
				return err
			}
			continue
		}
		target, areas, err := printAreaRanges(formula, scope, refs, internalBooks)
		if err != nil {
			return err
		}
		for i := range sheets {
			if sheets[i].index == target {
				sheets[i].printAreas = areas
				break
			}
		}
	}
	return nil
}

// A BIFF8 print area can be a single absolute reference or a union of
// references. Read the reference tokens in their original order.
func printAreaRanges(formula []byte, scope int, refs []sheetReference, internalBooks []bool) (int, []string, error) {
	invalid := fmt.Errorf("%w: invalid print area formula", ErrUnsupportedLayout)
	target, operands := -1, 0
	var areas []string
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
		var size int
		switch kind {
		case 0x1a, 0x1c: // PtgRef3d, PtgRefErr3d.
			size = 7
		case 0x1b, 0x1d: // PtgArea3d, PtgAreaErr3d.
			size = 11
		default:
			return -1, nil, invalid
		}
		if len(formula) < size {
			return -1, nil, invalid
		}
		reference := formula[:size]
		formula = formula[size:]
		operands++
		if kind == 0x1c || kind == 0x1d {
			continue // Deleted cells do not print.
		}
		id := int(le.Uint16(reference[1:]))
		if id >= len(refs) {
			return -1, nil, invalid
		}
		ref := refs[id]
		if ref.book >= len(internalBooks) || !internalBooks[ref.book] || ref.first != ref.last ||
			scope != 0 && scope != ref.first+1 || target != -1 && target != ref.first {
			return -1, nil, invalid
		}
		target = ref.first
		rowFrom := int(le.Uint16(reference[3:]))
		rowTo := rowFrom
		colFrom := int(le.Uint16(reference[5:]))
		colTo := colFrom
		if size == 11 {
			rowTo = int(le.Uint16(reference[5:]))
			colFrom, colTo = int(le.Uint16(reference[7:])), int(le.Uint16(reference[9:]))
		}
		if rowFrom > rowTo || colFrom > colTo || colTo > 255 {
			return -1, nil, invalid
		}
		first, err := excelize.CoordinatesToCellName(colFrom+1, rowFrom+1, true)
		if err != nil {
			return -1, nil, err
		}
		last, err := excelize.CoordinatesToCellName(colTo+1, rowTo+1, true)
		if err != nil {
			return -1, nil, err
		}
		areas = append(areas, first+":"+last)
	}
	if operands != 1 {
		return -1, nil, invalid
	}
	return target, areas, nil
}

func applyPrintTitles(sheets []worksheet, formula []byte, scope int, refs []sheetReference, internalBooks []bool) error {
	invalid := fmt.Errorf("%w: invalid repeated print titles", ErrUnsupportedLayout)
	if formula[0] >= 0x20 && formula[0]&0x1f == 0x09 { // PtgMemFunc.
		if len(formula) < 4 || int(le.Uint16(formula[1:])) != len(formula)-3 {
			return invalid
		}
		formula = formula[3:]
	}
	if len(formula) != 11 && !(len(formula) == 23 && formula[22] == 0x10) { // PtgUnion.
		return invalid
	}
	var rowTitles, colTitles string
	target := -1
	for len(formula) >= 11 {
		area := formula[:11]
		formula = formula[11:]
		if area[0] >= 0x20 && area[0]&0x1f == 0x1d { // Deleted range.
			continue
		}
		id := int(le.Uint16(area[1:]))
		if area[0] < 0x20 || area[0]&0x1f != 0x1b || id >= len(refs) {
			return invalid
		}
		ref := refs[id]
		if ref.book >= len(internalBooks) || !internalBooks[ref.book] || ref.first != ref.last ||
			scope != 0 && scope != ref.first+1 || target != -1 && target != ref.first {
			return invalid
		}
		target = ref.first
		rowFrom, rowTo := int(le.Uint16(area[3:])), int(le.Uint16(area[5:]))
		colFrom, colTo := int(le.Uint16(area[7:])), int(le.Uint16(area[9:]))
		if rowFrom > rowTo || colFrom > colTo || colTo > 255 {
			return invalid
		}
		switch {
		case colFrom == 0 && colTo == 255 && rowTitles == "":
			rowTitles = fmt.Sprintf("$%d:$%d", rowFrom+1, rowTo+1)
		case rowFrom == 0 && rowTo == 65535 && colTitles == "":
			first, err := excelize.ColumnNumberToName(colFrom + 1)
			if err != nil {
				return err
			}
			last, err := excelize.ColumnNumberToName(colTo + 1)
			if err != nil {
				return err
			}
			colTitles = "$" + first + ":$" + last
		default:
			return invalid
		}
	}
	for i := range sheets {
		if sheets[i].index == target {
			sheets[i].rowTitles, sheets[i].colTitles = rowTitles, colTitles
			break
		}
	}
	return nil
}
