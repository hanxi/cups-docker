package docconvert

import (
	"github.com/hanxi/cups-web/docconvert/internal/legacyxls/biff"
	"github.com/xuri/excelize/v2"
)

func xlsxPrintFormat(book *excelize.File, cache map[int]biff.CellFormat, id int, valueType string, missing bool) (biff.CellFormat, error) {
	format, found := cache[id]
	if !found {
		style, err := book.GetStyle(id)
		if err != nil {
			return format, err
		}
		if alignment := style.Alignment; alignment != nil {
			format.HasAlignment = true
			format.Wrap = alignment.WrapText
			switch alignment.Horizontal {
			case "left":
				format.Horizontal = biff.AlignLeft
			case "center":
				format.Horizontal = biff.AlignCenter
			case "right":
				format.Horizontal = biff.AlignRight
			}
		}
		cache[id] = format
	}
	if missing {
		return format, nil
	}
	switch valueType {
	case "", "n", "d":
		format.Numeric = true
	case "b", "e":
		if format.Horizontal == biff.AlignGeneral {
			format.Horizontal = biff.AlignCenter
		}
	}
	return format, nil
}
