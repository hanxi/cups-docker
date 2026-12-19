package docconvert

import (
	"strconv"

	"github.com/xuri/excelize/v2"
)

func (data sheetPrintData) headingWidth(lastRow int) float64 {
	if !data.printHeadings {
		return 0
	}
	// Allow the widest printed row number plus padding with the 10 pt font.
	return max(72/2.54, 8+6*float64(len(strconv.Itoa(lastRow))))
}

func (sheet *sheetPagination) columnHeadingHeight() float64 {
	if !sheet.metadata.printHeadings {
		return 0
	}
	return 12.8 * sheet.scale
}

func (sheet *sheetPagination) bodyPageHeight() float64 {
	return sheet.l.height - sheet.l.top - sheet.l.bottom - sheet.columnHeadingHeight()
}

func (sheet *sheetPagination) drawColumnHeadings(pane sheetPane) error {
	l := sheet.l
	height := sheet.columnHeadingHeight()
	if err := sheet.drawHeading("", pane.xs[0]-pane.headingWidth, l.y, pane.headingWidth, height); err != nil {
		return err
	}
	for i := 0; i < len(pane.xs)-1; i++ {
		left, right := pane.xs[i], pane.xs[i+1]
		if right <= left {
			continue
		}
		label, err := excelize.ColumnNumberToName(pane.area.left + i)
		if err != nil {
			return err
		}
		if err := sheet.drawHeading(label, left, l.y, right-left, height); err != nil {
			return err
		}
	}
	l.y += height
	return nil
}

func (sheet *sheetPagination) drawRowHeadings(pane sheetPane, block sheetRowBlock) error {
	left := pane.xs[0] - pane.headingWidth
	for i := 0; i < len(block.heights)-1; i++ {
		top, bottom := block.heights[i], block.heights[i+1]
		if bottom <= top {
			continue
		}
		if err := sheet.drawHeading(strconv.Itoa(block.row+i), left, sheet.l.y+top, pane.headingWidth, bottom-top); err != nil {
			return err
		}
	}
	return nil
}

func (sheet *sheetPagination) drawHeading(label string, x, y, width, height float64) error {
	l := sheet.l
	l.pdf.SetStrokeColor(0, 0, 0)
	l.pdf.SetLineWidth(.1)
	l.pdf.RectFromUpperLeft(x, y, width, height)
	if label == "" || width <= 2*sheet.scale {
		return nil
	}
	l.pdf.SetTextColor(0, 0, 0)
	size := min(10*sheet.scale, .8*height)
	if err := l.setFont(size); err != nil {
		return err
	}
	advance, err := l.pdf.MeasureTextWidth(label)
	if err != nil {
		return err
	}
	if available := width - 2*sheet.scale; advance > available {
		if err := l.setFont(size * available / advance); err != nil {
			return err
		}
		advance = available
	}
	return l.line(label, x+(width-advance)/2, y, height)
}
