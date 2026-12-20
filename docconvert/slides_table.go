package docconvert

import (
	"cmp"
	"encoding/xml"
	"fmt"
	"math"

	"github.com/signintech/gopdf"
)

type pptGraphicFrame struct {
	Transform pptTransform `xml:"xfrm"`
	Table     *pptTable    `xml:"graphic>graphicData>tbl"`
	Chart     *struct {
		Attrs []xml.Attr `xml:",any,attr"`
	} `xml:"graphic>graphicData>chart"`
}

type pptTable struct {
	Properties pptTableProperties `xml:"tblPr"`
	Columns    []struct {
		Width int64 `xml:"w,attr"`
	} `xml:"tblGrid>gridCol"`
	Rows []struct {
		Height int64          `xml:"h,attr"`
		Cells  []pptTableCell `xml:"tc"`
	} `xml:"tr"`
}

type pptTableCell struct {
	ColumnSpan int                   `xml:"gridSpan,attr"`
	RowSpan    int                   `xml:"rowSpan,attr"`
	LeftMerge  bool                  `xml:"hMerge,attr"`
	AboveMerge bool                  `xml:"vMerge,attr"`
	Body       pptTextBodyProperties `xml:"txBody>bodyPr"`
	ListStyle  *pptListStyle         `xml:"txBody>lstStyle"`
	Paragraphs []pptParagraph        `xml:"txBody>p"`
	Style      pptTableCellStyle     `xml:"tcPr"`
}

func (table *pptTable) bindBulletPictures(find pptPictureLookup) {
	for _, row := range table.Rows {
		for _, cell := range row.Cells {
			if cell.ListStyle != nil {
				cell.ListStyle.bindPictures(find)
			}
			for i := range cell.Paragraphs {
				cell.Paragraphs[i].Style.bindPicture(find)
			}
		}
	}
}

type pptTableCellStyle struct {
	NoFill       *struct{}    `xml:"noFill"`
	Fill         pptPaint     `xml:"solidFill"`
	Left         pptTableLine `xml:"lnL"`
	Top          pptTableLine `xml:"lnT"`
	Right        pptTableLine `xml:"lnR"`
	Bottom       pptTableLine `xml:"lnB"`
	MarginLeft   *int64       `xml:"marL,attr"`
	MarginRight  *int64       `xml:"marR,attr"`
	MarginTop    *int64       `xml:"marT,attr"`
	MarginBottom *int64       `xml:"marB,attr"`
	Anchor       string       `xml:"anchor,attr"`
	Direction    string       `xml:"vert,attr"`
}

type pptTableLine struct {
	Width *int64    `xml:"w,attr"`
	Color pptPaint  `xml:"solidFill"`
	None  *struct{} `xml:"noFill"`
}

func (line pptTableLine) width() float64 {
	if line.Width == nil {
		return 1
	}
	return min(100, float64(*line.Width)/emuPerPoint)
}

type pptDrawingCell struct {
	row, endRow int
	x, width    float64
	frame       *pptTextFrame
	paint       pptTableCellPaint
	anchor      string
	rotation    int
}

func (l *layout) pptTable(frame pptGraphicFrame, placement pptPlacement, style *pptTableStyle, theme pptTableThemeContext) error {
	table := frame.Table
	rowCount, colCount := len(table.Rows), len(table.Columns)
	if rowCount == 0 || colCount == 0 {
		return fmt.Errorf("%w: empty PowerPoint table grid", ErrInvalidOfficeDocument)
	}
	if rowCount > 8192/colCount {
		return ErrOfficeTooLarge
	}
	box := frame.Transform.box()
	if box.W < 0 || box.H < 0 {
		return ErrInvalidOfficeDocument
	}
	columns := make([]float64, colCount+1)
	for i, col := range table.Columns {
		if col.Width <= 0 {
			return fmt.Errorf("%w: PowerPoint table column has no width", ErrInvalidOfficeDocument)
		}
		columns[i+1] = columns[i] + float64(col.Width)/emuPerPoint
	}
	intrinsicWidth := columns[colCount]
	if box.W == 0 {
		box.W = intrinsicWidth
	}
	for i := range columns {
		columns[i] *= box.W / intrinsicWidth
	}
	heights := make([]float64, rowCount)
	var sourceHeight float64
	emptyRows := 0
	for i, row := range table.Rows {
		if row.Height < 0 || len(row.Cells) != colCount {
			return fmt.Errorf("%w: inconsistent PowerPoint table row %d", ErrInvalidOfficeDocument, i+1)
		}
		heights[i] = float64(row.Height) / emuPerPoint
		sourceHeight += heights[i]
		if row.Height == 0 {
			emptyRows++
		}
	}
	if emptyRows > 0 {
		extra := max(0, box.H-sourceHeight) / float64(emptyRows)
		for i := range heights {
			if heights[i] == 0 {
				heights[i] = extra
			}
		}
	}
	cells, err := l.measurePPTTableCells(table, columns, heights, style, theme)
	if err != nil {
		return err
	}
	rows := make([]float64, rowCount+1)
	for i, height := range heights {
		rows[i+1] = rows[i] + height
	}
	box.H = max(box.H, rows[rowCount], .05)
	stroke := 1.0
	for _, cell := range cells {
		s := cell.paint
		stroke = max(stroke, s.Left.Width, s.Top.Width, s.Right.Width, s.Bottom.Width)
	}
	return l.drawSlideShape(placement.shapeMatrix(box, frame.Transform), box.W, box.H, stroke, func(layer *layout, x, y float64) error {
		background := theme.background(table.Properties, style, box.W, rows[rowCount])
		if background.Gradient != nil && rows[rowCount] > 0 {
			if err := layer.drawLinearFill(background.Gradient, x, y, box.W, rows[rowCount]); err != nil {
				return err
			}
		} else if err := layer.drawPPTTableFill(background.Solid, x, y, box.W, rows[rowCount]); err != nil {
			return err
		}
		return layer.drawPPTTableCells(cells, rows, x, y)
	})
}

func (l *layout) measurePPTTableCells(table *pptTable, columns, heights []float64, style *pptTableStyle, theme pptTableThemeContext) ([]pptDrawingCell, error) {
	colCount := len(columns) - 1
	covered := make([]bool, len(heights)*colCount)
	var drawing []pptDrawingCell
	for row, source := range table.Rows {
		for col, cell := range source.Cells {
			if err := l.ctx.Err(); err != nil {
				return nil, err
			}
			merged := cell.LeftMerge || cell.AboveMerge
			if merged != covered[row*colCount+col] {
				return nil, fmt.Errorf("%w: invalid PowerPoint table merge at row %d, column %d", ErrInvalidOfficeDocument, row+1, col+1)
			}
			if merged {
				continue
			}
			rowSpan, colSpan := max(1, cell.RowSpan), max(1, cell.ColumnSpan)
			if cell.RowSpan < 0 || cell.ColumnSpan < 0 || rowSpan > len(heights)-row || colSpan > colCount-col {
				return nil, fmt.Errorf("%w: PowerPoint table cell extends outside the grid", ErrInvalidOfficeDocument)
			}
			for r := row; r < row+rowSpan; r++ {
				for c := col; c < col+colSpan; c++ {
					if covered[r*colCount+c] {
						return nil, fmt.Errorf("%w: overlapping PowerPoint table merges", ErrInvalidOfficeDocument)
					}
					covered[r*colCount+c] = true
				}
			}
			width := columns[col+colSpan] - columns[col]
			paint := theme.cellPaint(table.Properties, style, cell.Style, row, col, row+rowSpan, col+colSpan, len(heights), colCount)
			entry, err := l.measurePPTTableCell(cell, row, row+rowSpan, columns[col], width, heights, theme, paint)
			if err != nil {
				return nil, err
			}
			drawing = append(drawing, entry)
			if rowSpan == 1 {
				heights[row] = max(heights[row], entry.requiredHeight())
			}
		}
	}
	// Give spanning cells space after measuring the ordinary cells in each row.
	for _, cell := range drawing {
		if cell.endRow-cell.row == 1 {
			continue
		}
		extra := cell.requiredHeight()
		for _, height := range heights[cell.row:cell.endRow] {
			extra -= height
		}
		heights[cell.endRow-1] += max(0, extra)
	}
	return drawing, nil
}

func (l *layout) measurePPTTableCell(cell pptTableCell, row, endRow int, x, width float64, heights []float64, theme pptTableThemeContext, paint pptTableCellPaint) (pptDrawingCell, error) {
	body := cell.Body
	horizontal, vertical := int64(91440), int64(45720)
	body.Left = cmp.Or(cell.Style.MarginLeft, body.Left, &horizontal)
	body.Right = cmp.Or(cell.Style.MarginRight, body.Right, &horizontal)
	body.Top = cmp.Or(cell.Style.MarginTop, body.Top, &vertical)
	body.Bottom = cmp.Or(cell.Style.MarginBottom, body.Bottom, &vertical)
	textWidth := width
	rotation := 0
	switch cell.Style.Direction {
	case "vert":
		rotation = -90
		body.Left, body.Right, body.Top, body.Bottom = body.Top, body.Bottom, body.Right, body.Left
	case "vert270":
		rotation = 90
		body.Left, body.Right, body.Top, body.Bottom = body.Bottom, body.Top, body.Left, body.Right
	}
	if rotation != 0 {
		textWidth = 0
		for _, height := range heights[row:endRow] {
			textWidth += height
		}
		if textWidth <= pptInset(body.Left, 0)+pptInset(body.Right, 0) {
			textWidth = math.Inf(1)
		}
	}
	paragraphs := cell.Paragraphs
	if cell.ListStyle != nil {
		paragraphs = append([]pptParagraph(nil), paragraphs...)
		for i := range paragraphs {
			style := &paragraphs[i].Style
			style.inherit(cell.ListStyle.paragraph(style.Level))
		}
	}
	frame, err := l.measurePPTTextFrame(body, paragraphs, textWidth, theme, paint.Text)
	return pptDrawingCell{row: row, endRow: endRow, x: x, width: width, frame: frame,
		anchor: cmp.Or(cell.Style.Anchor, body.Anchor), rotation: rotation, paint: paint}, err
}

func (cell pptDrawingCell) requiredHeight() float64 {
	if cell.rotation != 0 {
		return cell.frame.left + cell.frame.width + cell.frame.right
	}
	return cell.frame.top + cell.frame.height + cell.frame.bottom
}

func (l *layout) drawPPTTableCells(cells []pptDrawingCell, rows []float64, x, y float64) error {
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	for _, cell := range cells {
		if err := l.drawPPTTableFill(cell.paint.Fill, x+cell.x, y+rows[cell.row], cell.width, rows[cell.endRow]-rows[cell.row]); err != nil {
			return err
		}
	}
	for _, cell := range cells {
		left, right := x+cell.x, x+cell.x+cell.width
		top, bottom := y+rows[cell.row], y+rows[cell.endRow]
		l.drawPPTTableLine(cell.paint.Left, left, top, left, bottom)
		l.drawPPTTableLine(cell.paint.Top, left, top, right, top)
		l.drawPPTTableLine(cell.paint.Right, right, top, right, bottom)
		l.drawPPTTableLine(cell.paint.Bottom, left, bottom, right, bottom)
		if err := l.drawPPTTableText(cell, left, top, right, bottom); err != nil {
			return err
		}
	}
	return nil
}

func (l *layout) drawPPTTableFill(c pptTableRGB, x, y, width, height float64) error {
	if !c.ok || c.transparency >= 1 || width <= 0 || height <= 0 {
		return nil
	}
	if c.transparency > 0 {
		if err := l.pdf.SetTransparency(gopdf.Transparency{Alpha: 1 - c.transparency, BlendModeType: gopdf.NormalBlendMode}); err != nil {
			return err
		}
		defer l.pdf.ClearTransparency()
	}
	l.pdf.SetFillColor(c.r, c.g, c.b)
	l.pdf.RectFromUpperLeftWithStyle(x, y, width, height, "F")
	return nil
}

func (l *layout) drawPPTTableText(cell pptDrawingCell, left, top, right, bottom float64) error {
	if cell.rotation == 0 {
		return l.drawPPTTextFrame(cell.frame, left, top, right-left, bottom-top, cell.anchor)
	}
	x, y := left, bottom
	if cell.rotation < 0 {
		x, y = right, top
	}
	l.pdf.Rotate(float64(cell.rotation), x, y)
	defer l.pdf.RotateReset()
	return l.drawPPTTextFrame(cell.frame, x, y, bottom-top, right-left, cell.anchor)
}

func (l *layout) drawPPTTableLine(line pptTableStroke, x1, y1, x2, y2 float64) {
	if c := line.Color; c.ok && line.Width >= 0 {
		l.pdf.SetStrokeColor(c.r, c.g, c.b)
		l.pdf.SetLineWidth(line.Width)
		l.pdf.Line(x1, y1, x2, y2)
	}
}
