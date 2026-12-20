package docconvert

import (
	"github.com/hanxi/cups-web/docconvert/internal/legacyxls/biff"
	"github.com/xuri/excelize/v2"
)

type xlsxCellPrintStyle struct {
	layout biff.CellFormat
	font   *excelize.Font
	color  [3]uint8
}

func xlsxPrintFormat(book *excelize.File, cache map[int]xlsxCellPrintStyle, id int, valueType string, missing bool) (xlsxCellPrintStyle, error) {
	format, found := cache[id]
	if !found {
		style, err := book.GetStyle(id)
		if err != nil {
			return format, err
		}
		format.font = style.Font
		if style.Font != nil {
			format.layout.FontSize = style.Font.Size
			foreground := (xlsxRichRun{}).foreground(book, style.Font)
			format.color = [3]uint8{foreground.R, foreground.G, foreground.B}
		}
		if alignment := style.Alignment; alignment != nil {
			format.layout.HasAlignment = true
			format.layout.Wrap = alignment.WrapText
			switch alignment.Horizontal {
			case "left":
				format.layout.Horizontal = biff.AlignLeft
			case "center":
				format.layout.Horizontal = biff.AlignCenter
			case "right":
				format.layout.Horizontal = biff.AlignRight
			}
		}
		cache[id] = format
	}
	if missing {
		return format, nil
	}
	switch valueType {
	case "", "n", "d":
		format.layout.Numeric = true
	case "b", "e":
		if format.layout.Horizontal == biff.AlignGeneral {
			format.layout.Horizontal = biff.AlignCenter
		}
	}
	return format, nil
}
