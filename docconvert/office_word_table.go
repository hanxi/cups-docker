package docconvert

import (
	"math"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

const wordItemFontSize = 10.0
const wordItemLineHeight = 13.5

type wordItem struct {
	text, alignment string
	image           localImage
	style           legacydoc.PictureStyle
	placement       wordPicturePlacement
	width, height   float64
	row             *wordRow
}

type wordCell struct {
	x, width float64
	items    []wordItem
}

type wordRow struct {
	cells  []wordCell
	height float64
}

func (l *layout) measureWordBlock(block legacydoc.Block, width float64, replaceField func(string) (string, error)) ([]wordItem, float64, error) {
	if len(block.Cells) > 0 {
		row, err := l.prepareWordRow(block, width, replaceField)
		if err != nil {
			return nil, 0, err
		}
		return []wordItem{{row: &row, height: row.height}}, row.height, nil
	}
	if !block.Image.Empty() {
		img, err := decodeOfficePicture(block.Image)
		if err != nil {
			return nil, 0, err
		}
		placement, err := measureWordPicture(block, width, math.Inf(1))
		if err != nil {
			return nil, 0, err
		}
		return []wordItem{{
			alignment: block.Alignment, image: img, style: block.ImageStyle, placement: placement,
			width: placement.box.W, height: placement.box.H,
		}}, placement.box.H, nil
	}
	text := block.Text
	if replaceField != nil {
		var err error
		text, err = replaceField(text)
		if err != nil {
			return nil, 0, err
		}
	}
	lines, err := l.lines(text, wordItemFontSize, width)
	if err != nil {
		return nil, 0, err
	}
	items := make([]wordItem, 0, len(lines))
	for _, line := range lines {
		w, err := l.pdf.MeasureTextWidth(line)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, wordItem{text: line, alignment: block.Alignment, width: w, height: wordItemLineHeight})
	}
	return items, float64(len(items)) * wordItemLineHeight, nil
}

func (l *layout) drawWordItems(items []wordItem, left, y, width float64) (float64, error) {
	if err := l.setFont(wordItemFontSize); err != nil {
		return 0, err
	}
	for _, item := range items {
		x := left
		if item.alignment == "center" {
			x += max(0, (width-item.width)/2)
		} else if item.alignment == "right" {
			x += max(0, width-item.width)
		}
		if item.row != nil {
			if err := l.drawWordRow(*item.row, x, y); err != nil {
				return 0, err
			}
		} else if item.image.Image != nil || len(item.image.vector) != 0 {
			m := slidegeom.Translate(x, y).Then(item.placement.transform)
			if err := l.drawWordPicture(item.image, item.style, m, item.placement.frame.W, item.placement.frame.H); err != nil {
				return 0, err
			}
		} else if err := l.line(item.text, x, y, item.height); err != nil {
			return 0, err
		}
		y += item.height
	}
	return y, nil
}

const wordCellPadding = 3.0

func (l *layout) prepareWordRow(block legacydoc.Block, available float64, replaceField func(string) (string, error)) (wordRow, error) {
	edges := block.CellEdges
	indent := max(0, float64(edges[0])/20)
	width := float64(edges[len(edges)-1]-edges[0]) / 20
	scale := min(1, (available-indent)/width)
	if scale < .4 {
		return wordRow{}, legacydoc.ErrUnsupportedLayout
	}
	row := wordRow{cells: make([]wordCell, len(block.Cells))}
	for i, contents := range block.Cells {
		cell := &row.cells[i]
		cell.x = indent + float64(edges[i]-edges[0])*scale/20
		cell.width = float64(edges[i+1]-edges[i]) * scale / 20
		inner := cell.width - 2*wordCellPadding
		if inner <= 0 {
			return wordRow{}, legacydoc.ErrUnsupportedLayout
		}
		height := 2 * wordCellPadding
		for _, content := range contents {
			items, itemHeight, err := l.measureWordBlock(content, inner, replaceField)
			if err != nil {
				return wordRow{}, err
			}
			cell.items = append(cell.items, items...)
			height += itemHeight
		}
		row.height = max(row.height, height)
	}
	return row, nil
}

func (l *layout) drawWordRow(row wordRow, left, y float64) error {
	for _, cell := range row.cells {
		x := left + cell.x
		l.pdf.RectFromUpperLeft(x, y, cell.width, row.height)
		if _, err := l.drawWordItems(cell.items, x+wordCellPadding, y+wordCellPadding, cell.width-2*wordCellPadding); err != nil {
			return err
		}
	}
	return nil
}

func (l *layout) drawWordBodyRow(block legacydoc.Block) error {
	row, err := l.prepareWordRow(block, l.width-l.left-l.right, nil)
	if err != nil {
		return err
	}
	if row.height > l.height-l.top-l.bottom {
		return legacydoc.ErrUnsupportedLayout
	}
	if err := l.ensureSpace(row.height); err != nil {
		return err
	}
	if err := l.drawWordRow(row, l.left, l.y); err != nil {
		return err
	}
	l.y += row.height
	return nil
}
