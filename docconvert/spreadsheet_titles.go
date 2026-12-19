package docconvert

import (
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

type sheetBand struct{ first, last int }

// sheetPrintTitles reads the same scoped names from XLSX and from the BIFF
// adapter. Strip the quoted sheet name before looking for the union delimiter.
func sheetPrintTitles(book *excelize.File, sheet string) (rows, cols sheetBand, err error) {
	quoted := "'" + strings.ReplaceAll(sheet, "'", "''") + "'!"
	unquoted := sheet + "!"
	for _, name := range book.GetDefinedName() {
		if !strings.EqualFold(name.Name, "_xlnm.Print_Titles") {
			continue
		}
		formula := strings.TrimPrefix(strings.TrimSpace(name.RefersTo), "=")
		if name.Scope != sheet && !strings.HasPrefix(formula, quoted) && !strings.HasPrefix(formula, unquoted) {
			continue
		}
		for formula != "" {
			expression, ok := strings.CutPrefix(formula, quoted)
			if !ok {
				expression, ok = strings.CutPrefix(formula, unquoted)
			}
			if !ok && name.Scope != sheet {
				return rows, cols, ErrInvalidOfficeDocument
			}
			address, next, more := strings.Cut(expression, ",")
			formula = strings.TrimSpace(next)
			if more && formula == "" {
				return rows, cols, ErrInvalidOfficeDocument
			}
			address = strings.ReplaceAll(strings.TrimSpace(address), "$", "")
			if address == "#REF!" {
				continue
			}
			start, end, valid := strings.Cut(address, ":")
			if !valid {
				return rows, cols, ErrInvalidOfficeDocument
			}
			first, startErr := strconv.Atoi(start)
			last, endErr := strconv.Atoi(end)
			if startErr == nil && endErr == nil {
				if rows.first != 0 || first < 1 || last < first || last > excelize.TotalRows {
					return rows, cols, ErrInvalidOfficeDocument
				}
				rows = sheetBand{first, last}
			} else {
				first, startErr = excelize.ColumnNameToNumber(start)
				last, endErr = excelize.ColumnNameToNumber(end)
				if cols.first != 0 || startErr != nil || endErr != nil || last < first || last > excelize.MaxColumns {
					return rows, cols, ErrInvalidOfficeDocument
				}
				cols = sheetBand{first, last}
			}
		}
	}
	return rows, cols, nil
}
