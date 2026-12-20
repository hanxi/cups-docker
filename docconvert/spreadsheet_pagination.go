package docconvert

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"github.com/hanxi/cups-web/docconvert/internal/legacyxls"
	"github.com/hanxi/cups-web/docconvert/internal/legacyxls/biff"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"github.com/signintech/gopdf"
	"github.com/xuri/excelize/v2"
)

type sheetPane struct {
	area         cellRange
	firstColumn  int
	gap          sheetBand
	headingWidth float64
	xs           []float64
}

func (l *layout) sheetPanes(book *excelize.File, name string, metadata sheetPrintData, area cellRange, titles sheetBand, centered bool, budget *int) ([]sheetPane, float64, error) {
	var after []int
	for _, brk := range metadata.columnBreaks {
		if brk.After < area.left || brk.After >= area.right ||
			titles.first > 0 && brk.After >= titles.first && brk.After < titles.last {
			continue
		}
		if brk.Max < area.top-1 || brk.Min > area.bottom-1 {
			continue
		}
		if brk.Min > area.top-1 || brk.Max < area.bottom-1 {
			return nil, 0, fmt.Errorf("%w: partial column page break", ErrInvalidOfficeDocument)
		}
		after = append(after, brk.After)
	}
	slices.Sort(after)
	after = append(slices.Compact(after), area.right)

	widths := make(map[int]float64)
	columnWidth := func(column int) (float64, error) {
		if width, ok := widths[column]; ok {
			return width, nil
		}
		width, err := metadata.columnMetrics.points(book, name, column)
		widths[column] = width
		return width, err
	}
	availableWidth := l.width - l.left - l.right
	headingWidth := metadata.headingWidth(area.bottom)
	scale := float64(metadata.printScale) / 100
	if scale > 0 {
		var err error
		bodyWidth := availableWidth/scale - headingWidth
		if bodyWidth <= 0 {
			return nil, 0, ErrOfficeTooLarge
		}
		after, err = scaledColumnEnds(area.left, after, titles, bodyWidth, columnWidth)
		if err != nil {
			return nil, 0, err
		}
	}
	var panes []sheetPane
	widest := 0.0
	left := area.left
	for _, right := range after {
		pane := sheetPane{area: cellRange{left, area.top, right, area.bottom}, firstColumn: left}
		if titles.first > 0 && titles.first < left {
			pane.area.left = titles.first
			if titles.last+1 < left {
				pane.gap = sheetBand{titles.last + 1, left - 1}
			}
		}
		left = right + 1
		cols := pane.area.right - pane.area.left + 1
		cells := int64(cols) * int64(area.bottom-area.top+1)
		if cells > int64(*budget) || len(panes) >= maxPages {
			return nil, 0, ErrOfficeTooLarge
		}
		*budget -= int(cells)
		pane.xs = make([]float64, cols+1)
		for i := range cols {
			column := pane.area.left + i
			width := 0.0
			if pane.gap.first == 0 || column < pane.gap.first || column > pane.gap.last {
				var err error
				width, err = columnWidth(column)
				if err != nil {
					return nil, 0, err
				}
			}
			pane.xs[i+1] = pane.xs[i] + width
		}
		if pane.xs[cols] > 0 {
			widest = max(widest, pane.xs[cols])
			panes = append(panes, pane)
		}
	}
	if len(panes) == 0 {
		return nil, 0, nil
	}
	if scale == 0 {
		scale = min(1, availableWidth/(widest+headingWidth))
		if scale < .25 {
			return nil, 0, ErrOfficeTooLarge
		}
	}
	for i := range panes {
		pane := &panes[i]
		pane.headingWidth = headingWidth * scale
		offset := l.left + pane.headingWidth
		if centered {
			contentWidth := (headingWidth + pane.xs[len(pane.xs)-1]) * scale
			slack := availableWidth - contentWidth
			// An oversized fixed-scale column may be clipped, but its row
			// labels still start within the printable area.
			if headingWidth > 0 {
				slack = max(0, slack)
			}
			offset += slack / 2
		}
		for i := range pane.xs {
			pane.xs[i] = pane.xs[i]*scale + offset
		}
	}
	return panes, scale, nil
}

// scaledColumnEnds inserts automatic breaks between manual stops using the
// source print scale. Repeated title columns also occupy space on each page.
func scaledColumnEnds(left int, manual []int, titles sheetBand, limit float64, width func(int) (float64, error)) ([]int, error) {
	titleWidth := func(start int) (float64, error) {
		var used float64
		if titles.first != 0 {
			for col := titles.first; col <= min(titles.last, start-1); col++ {
				w, err := width(col)
				if err != nil {
					return 0, err
				}
				used += w
			}
		}
		if used >= limit {
			return 0, fmt.Errorf("%w: repeated print titles fill the available width at the source scale", ErrOfficeTooLarge)
		}
		return used, nil
	}
	var ends []int
	for _, right := range manual {
		used, err := titleWidth(left)
		if err != nil {
			return nil, err
		}
		for col := left; col <= right; col++ {
			w, err := width(col)
			if err != nil {
				return nil, err
			}
			insideTitles := titles.first > 0 && col >= titles.first && col <= titles.last
			if w > 0 && used+w > limit+.001 && col > left && !(insideTitles && col > titles.first) {
				ends = append(ends, col-1)
				left = col
				used, err = titleWidth(left)
				if err != nil {
					return nil, err
				}
			}
			used += w
			if insideTitles && used > limit+.001 {
				return nil, fmt.Errorf("%w: print titles exceed the available width at the source scale", ErrOfficeTooLarge)
			}
		}
		ends = append(ends, right)
		left = right + 1
	}
	return ends, nil
}

type sheetPagination struct {
	l                          *layout
	book                       *excelize.File
	name, label, filename      string
	metadata                   sheetPrintData
	drawings                   []worksheetDrawing
	rows                       [][]string
	centerAcross               []cellRange
	panes                      []sheetPane
	columnOffsets              []float64
	scale, size, lineHeight    float64
	furniture                  *excelize.HeaderFooterOptions
	headerOffset, footerOffset float64
	firstPageNumber            int
	automaticAreaRight         int
	centerVertically           bool
	clipDrawingColumns         bool
	fixedRowGeometry           bool
}

type sheetRegion struct {
	drawings map[int][]worksheetDrawing
	merges   map[int]map[int]sheetMerge
}

type sheetPlacedCell struct {
	r                         cellRange
	lines                     []string
	richLines                 []wordRunLine
	clipRight                 int
	spillToMargin             bool
	wrap                      bool
	alignment                 biff.HorizontalAlignment
	fontSize                  float64
	foreground                [3]uint8
	leftOutside, rightOutside float64
	centerAcross              bool
}

type sheetPaneBlock struct {
	cells    []sheetPlacedCell
	drawings []worksheetDrawing
}

type sheetRowBlock struct {
	row     int
	panes   []sheetPaneBlock
	heights []float64
	height  float64
}

type sheetPage struct {
	row, pane int
	blocks    []sheetRowBlock
}

type sheetPanePagination struct {
	page         int
	used         float64
	pendingBreak bool
	breaks       []int
}

func paneRowBreaks(markers []legacyxls.PageBreak, pane sheetPane, area cellRange, title sheetBand) ([]int, error) {
	var breaks []int
	first, last := pane.firstColumn-1, pane.area.right-1
	for len(markers) > 0 {
		after := markers[0].After
		count := 1
		for count < len(markers) && markers[count].After == after {
			count++
		}
		ranges := markers[:count]
		markers = markers[count:]
		if after < area.top || after >= area.bottom ||
			(title.first > 0 && after >= title.first && after < title.last) {
			continue
		}
		next := first
		for _, marker := range ranges {
			if marker.Max < first || marker.Min > last {
				continue
			}
			if marker.Min > next {
				return nil, fmt.Errorf("%w: horizontal page break cuts across a column pane", ErrInvalidOfficeDocument)
			}
			next = max(next, marker.Max+1)
		}
		if next > last {
			breaks = append(breaks, after+1)
		} else if next > first {
			return nil, fmt.Errorf("%w: horizontal page break cuts across a column pane", ErrInvalidOfficeDocument)
		}
	}
	return breaks, nil
}

func (sheet *sheetPagination) regions(top, bottom int, strictRows bool) ([]sheetRegion, error) {
	regions := make([]sheetRegion, len(sheet.panes))
	for i, pane := range sheet.panes {
		area := pane.area
		area.top, area.bottom = top, bottom
		drawings, err := sheetDrawings(sheet.drawings, area, pane.gap, sheet.clipDrawingColumns)
		if err != nil {
			return nil, err
		}
		merges, err := sheetMerges(sheet.book, sheet.name, area, strictRows, pane.gap, sheet.centerAcross)
		if err != nil {
			return nil, err
		}
		regions[i] = sheetRegion{drawings, merges}
	}
	return regions, nil
}

func (sheet *sheetPagination) centerAcrossRanges() []cellRange {
	formats := sheet.metadata.cellFormats
	var ranges []cellRange
	for index, format := range formats {
		if format.Horizontal != biff.AlignCenterAcross {
			continue
		}
		row, col := (index-1)/excelize.MaxColumns+1, (index-1)%excelize.MaxColumns+1
		if row > len(sheet.rows) {
			continue
		}
		values := sheet.rows[row-1]
		if col > len(values) || values[col-1] == "" {
			continue
		}
		right := col
		for right < excelize.MaxColumns && formats[index+right-col+1].Horizontal == biff.AlignCenterAcross {
			if right < len(values) && values[right] != "" {
				break
			}
			right++
		}
		if right > col {
			ranges = append(ranges, cellRange{col, row, right, row})
		}
	}
	return ranges
}

func (sheet *sheetPagination) measure(row, blockEnd int, regions []sheetRegion) (sheetRowBlock, error) {
	block := sheetRowBlock{row: row, panes: make([]sheetPaneBlock, len(sheet.panes)), heights: make([]float64, blockEnd-row+2)}
	if err := sheet.l.setFont(sheet.size); err != nil {
		return block, err
	}
	heights := block.heights
	for y := row; y <= blockEnd; y++ {
		if err := sheet.l.ctx.Err(); err != nil {
			return block, err
		}
		if sheet.metadata.hiddenRows[y] {
			continue
		}
		height, err := sheet.metadata.rowHeight(sheet.book, sheet.name, y)
		if err != nil {
			return block, err
		}
		heights[y-row+1] = height * sheet.scale
		if !sheet.fixedRowGeometry && !sheet.metadata.xlsx {
			heights[y-row+1] = max(sheet.lineHeight+4*sheet.scale, heights[y-row+1])
		}
	}
	for i, pane := range sheet.panes {
		// Keep the tallest wrapping requirement for each row across all panes
		// so their content and automatic row breaks stay aligned.
		if err := sheet.measurePane(row, blockEnd, pane, regions[i], heights, &block.panes[i]); err != nil {
			return block, err
		}
	}
	for i := 1; i < len(heights); i++ {
		heights[i] += heights[i-1]
	}
	block.height = heights[len(heights)-1]
	if math.IsNaN(block.height) || block.height > sheet.bodyPageHeight() {
		return block, ErrOfficeTooLarge
	}
	return block, nil
}

func (sheet *sheetPagination) measurePane(row, blockEnd int, pane sheetPane, region sheetRegion, heights []float64, paint *sheetPaneBlock) error {
	for y := row; y <= blockEnd; y++ {
		for col := pane.area.left; col <= pane.area.right; {
			cell := cellRange{col, y, col, y}
			source := cell
			merge, merged := region.merges[y][col]
			if merged {
				cell, source = merge.visible, merge.source
				col = cell.right + 1
				if y != cell.top {
					continue
				}
				source.top = cell.top // Keep the existing vertical print boundaries.
			} else {
				col++
			}
			width := pane.xs[cell.right-pane.area.left+1] - pane.xs[cell.left-pane.area.left]
			if width == 0 || cell.top == cell.bottom && sheet.metadata.hiddenRows[y] {
				continue
			}
			displayRow := cell.top
			for displayRow <= cell.bottom && sheet.metadata.hiddenRows[displayRow] {
				displayRow++
			}
			if displayRow > cell.bottom {
				continue
			}
			value := ""
			if source.top <= len(sheet.rows) && source.left <= len(sheet.rows[source.top-1]) {
				value = sheet.rows[source.top-1][source.left-1]
			}
			index := source.left + excelize.MaxColumns*(source.top-1)
			if value == "" && sheet.metadata.missing[index] {
				ref, _ := excelize.CoordinatesToCellName(source.left, source.top)
				formula, err := sheet.book.GetCellFormula(sheet.name, ref)
				if err != nil {
					return err
				}
				sheet.l.warnings[OfficeMissingFormulaResult] = true
				value = "=" + formula
			}
			placement := sheetPlacedCell{r: cell, centerAcross: merge.centerAcross}
			cutMerge := source.left != cell.left || source.right != cell.right
			if cutMerge && value != "" {
				var err error
				placement.leftOutside, err = sheet.columnSpanWidth(source.left, cell.left)
				if err != nil {
					return err
				}
				placement.rightOutside, err = sheet.columnSpanWidth(cell.right+1, source.right+1)
				if err != nil {
					return err
				}
				width += placement.leftOutside + placement.rightOutside
			}
			format, known := sheet.metadata.cellFormats[index]
			placement.foreground = sheet.metadata.cellColors[index]
			placement.wrap = format.Wrap
			wrapWidth := width - 4*sheet.scale
			var textHeight float64
			if rich := sheet.metadata.richCells[index]; len(rich.runs) > 0 && value != "" {
				richWidth := max(1, wrapWidth)
				if !format.Wrap {
					richWidth = math.Inf(1)
				}
				var err error
				placement.richLines, textHeight, err = sheet.measureXLSXRichText(rich, value, richWidth)
				if err != nil {
					return err
				}
			}
			placement.alignment = format.Horizontal
			if placement.alignment == biff.AlignCenterAcross {
				placement.alignment = biff.AlignCenter
			}
			size, lineHeight := sheet.size, sheet.lineHeight
			if format.FontSize > 0 {
				size = format.FontSize * sheet.scale
				lineHeight = size * 1.35
				placement.fontSize = size
			}
			if placement.alignment == biff.AlignGeneral && format.Numeric {
				placement.alignment = biff.AlignRight
			}
			if len(placement.richLines) == 0 {
				if (known || sheet.fixedRowGeometry) && !format.Wrap {
					if value != "" {
						placement.lines = strings.Split(sheet.l.printableOfficeText(value), "\n")
					}
				} else {
					lines, err := sheet.l.lines(value, size, wrapWidth)
					if err != nil {
						return err
					}
					placement.lines = lines
				}
				textHeight = float64(len(placement.lines)) * lineHeight
			}
			savedHeight := sheet.metadata.rowHeights[displayRow] > 0
			if !sheet.fixedRowGeometry && !savedHeight {
				requiredHeight := textHeight
				if !sheet.metadata.xlsx || format.Wrap {
					requiredHeight += 4 * sheet.scale
				}
				delta := max(0, requiredHeight-heights[displayRow-row+1])
				heights[displayRow-row+1] += delta
			}
			if len(placement.lines)+len(placement.richLines) > 0 && (cutMerge || sheet.fixedRowGeometry || sheet.metadata.xlsx && (!format.Wrap || savedHeight)) {
				placement.clipRight = cell.right
				if !format.Wrap && !format.Numeric &&
					(placement.alignment == biff.AlignGeneral || placement.alignment == biff.AlignLeft) &&
					!merged {
					for next := cell.right + 1; next <= pane.area.right; next++ {
						if sheet.metadata.formulaCells[next+excelize.MaxColumns*(y-1)] ||
							(pane.gap.first > 0 && next >= pane.gap.first && next <= pane.gap.last) ||
							region.merges[y][next] != (sheetMerge{}) ||
							(y <= len(sheet.rows) && next <= len(sheet.rows[y-1]) && sheet.rows[y-1][next-1] != "") {
							break
						}
						placement.clipRight = next
					}
					// Unwrapped text can extend past the last used column into
					// blank cells on this page without creating another page.
					placement.spillToMargin = placement.clipRight == pane.area.right && pane.area.right == sheet.automaticAreaRight
				}
			}
			paint.cells = append(paint.cells, placement)
		}
	}
	for y := row; y <= blockEnd; y++ {
		paint.drawings = append(paint.drawings, region.drawings[y]...)
	}
	slices.SortStableFunc(paint.drawings, func(a, b worksheetDrawing) int { return cmp.Compare(a.order, b.order) })
	return nil
}

func (sheet *sheetPagination) columnSpanWidth(first, end int) (float64, error) {
	if first == end {
		return 0, nil
	}
	if len(sheet.columnOffsets) == 0 {
		sheet.columnOffsets = []float64{0}
	}
	for col := len(sheet.columnOffsets); col < end; col++ {
		points, err := sheet.metadata.columnMetrics.points(sheet.book, sheet.name, col)
		if err != nil {
			return 0, err
		}
		sheet.columnOffsets = append(sheet.columnOffsets, sheet.columnOffsets[col-1]+points)
	}
	return (sheet.columnOffsets[end-1] - sheet.columnOffsets[first-1]) * sheet.scale, nil
}

func (sheet *sheetPagination) plan(area cellRange, title sheetBand, budget *int) ([]sheetPage, error) {
	regions, err := sheet.regions(area.top, area.bottom, false)
	if err != nil {
		return nil, err
	}
	var pages []sheetPage
	var repeatedTitle *sheetRowBlock
	pageHeight := sheet.bodyPageHeight()
	states := make([]sheetPanePagination, len(sheet.panes))
	markers := slices.Clone(sheet.metadata.rowBreaks)
	slices.SortFunc(markers, func(a, b legacyxls.PageBreak) int {
		return cmp.Or(cmp.Compare(a.After, b.After), cmp.Compare(a.Min, b.Min))
	})
	for i, pane := range sheet.panes {
		breaks, err := paneRowBreaks(markers, pane, area, title)
		if err != nil {
			return nil, err
		}
		states[i] = sheetPanePagination{page: -1, breaks: breaks}
	}
	for row := area.top; row <= area.bottom; {
		if err := sheet.l.ctx.Err(); err != nil {
			return nil, err
		}
		blockEnd := row
		for y := row; y <= blockEnd; y++ {
			if title.first > 0 && y >= title.first && y <= title.last {
				blockEnd = max(blockEnd, min(area.bottom, title.last))
			}
			for _, region := range regions {
				for _, drawing := range region.drawings[y] {
					blockEnd = max(blockEnd, drawingCells(drawing.anchor).bottom)
				}
				for _, merge := range region.merges[y] {
					blockEnd = max(blockEnd, merge.visible.bottom)
				}
			}
		}
		block, err := sheet.measure(row, blockEnd, regions)
		if err != nil {
			return nil, err
		}
		for i, pane := range sheet.panes {
			state := &states[i]
			if len(state.breaks) > 0 && state.breaks[0] == row {
				state.pendingBreak = true
				state.breaks = state.breaks[1:]
			}
			if len(state.breaks) > 0 && state.breaks[0] <= blockEnd {
				return nil, fmt.Errorf("%w: horizontal page break intersects merged cells or a drawing", ErrInvalidOfficeDocument)
			}
			if block.height == 0 {
				continue
			}
			if state.page < 0 || state.pendingBreak || state.used+block.height > pageHeight {
				if len(pages) >= maxPages {
					return nil, ErrOfficeTooLarge
				}
				state.page, state.used, state.pendingBreak = len(pages), 0, false
				pages = append(pages, sheetPage{row: row, pane: i})
				if title.first > 0 && row > title.last {
					titleCells := int64(title.last-title.first+1) * int64(pane.area.right-pane.area.left+1)
					if titleCells > int64(*budget) {
						return nil, ErrOfficeTooLarge
					}
					*budget -= int(titleCells)
					if repeatedTitle == nil {
						titleRegions, err := sheet.regions(title.first, title.last, true)
						if err != nil {
							return nil, err
						}
						measured, err := sheet.measure(title.first, title.last, titleRegions)
						if err != nil {
							return nil, err
						}
						repeatedTitle = &measured
					}
					if repeatedTitle.height+block.height > pageHeight {
						return nil, fmt.Errorf("%w: repeated title rows leave insufficient space for worksheet data", ErrOfficeTooLarge)
					}
					pages[state.page].blocks = append(pages[state.page].blocks, *repeatedTitle)
					state.used = repeatedTitle.height
				}
			}
			pages[state.page].blocks = append(pages[state.page].blocks, block)
			state.used += block.height
		}
		row = blockEnd + 1
	}
	return pages, nil
}

func (sheet *sheetPagination) draw(pages []sheetPage, overThenDown bool, printed, total int) error {
	slices.SortFunc(pages, func(a, b sheetPage) int {
		byRow, byPane := cmp.Compare(a.row, b.row), cmp.Compare(a.pane, b.pane)
		if overThenDown {
			return cmp.Or(byRow, byPane)
		}
		return cmp.Or(byPane, byRow)
	})
	for i, page := range pages {
		if err := sheet.l.page(); err != nil {
			return err
		}
		// A single column can be wider than the printable page at the
		// source scale. Keep its cell geometry and clip the printed body.
		l := sheet.l
		right := l.width - l.right
		bottom := l.height - l.bottom
		if sheet.centerVertically {
			contentHeight := sheet.columnHeadingHeight()
			for _, block := range page.blocks {
				contentHeight += block.height
			}
			l.y += (bottom - l.top - contentHeight) / 2
		}
		pane := sheet.panes[page.pane]
		clipped := pane.xs[0]-pane.headingWidth < l.left-.001 || pane.xs[len(pane.xs)-1] > right+.001
		if clipped {
			l.pdf.SaveGraphicsState()
			l.pdf.ClipPolygon([]gopdf.Point{
				{X: l.left, Y: l.top}, {X: right, Y: l.top},
				{X: right, Y: bottom}, {X: l.left, Y: bottom},
			})
		}
		if sheet.metadata.printHeadings {
			if err := sheet.drawColumnHeadings(pane); err != nil {
				return err
			}
		}
		for _, block := range page.blocks {
			if sheet.metadata.printHeadings {
				if err := sheet.drawRowHeadings(pane, block); err != nil {
					return err
				}
			}
			if err := sheet.drawBlock(block, page.pane); err != nil {
				return err
			}
		}
		if clipped {
			l.pdf.RestoreGraphicsState()
		}
		if sheet.furniture != nil {
			if err := sheet.drawFurniture(printed+i+1, total); err != nil {
				return err
			}
		}
	}
	return nil
}

func (sheet *sheetPagination) drawBlock(block sheetRowBlock, paneIndex int) error {
	if err := sheet.l.ctx.Err(); err != nil {
		return err
	}
	if err := sheet.l.setFont(sheet.size); err != nil {
		return err
	}
	sheet.l.pdf.SetLineWidth(.25)
	pane := sheet.panes[paneIndex]
	row, heights := block.row, block.heights
	for _, cell := range block.panes[paneIndex].cells {
		x := pane.xs[cell.r.left-pane.area.left]
		right := pane.xs[cell.r.right-pane.area.left+1]
		textLeft, textRight := x-cell.leftOutside, right+cell.rightOutside
		cutMerge := cell.leftOutside > 0 || cell.rightOutside > 0
		y := sheet.l.y + heights[cell.r.top-row]
		if sheet.metadata.printGridlines {
			height := heights[cell.r.bottom-row+1] - heights[cell.r.top-row]
			if cell.centerAcross {
				for col := cell.r.left - pane.area.left; col <= cell.r.right-pane.area.left; col++ {
					sheet.l.pdf.RectFromUpperLeft(pane.xs[col], y, pane.xs[col+1]-pane.xs[col], height)
				}
			} else {
				sheet.l.pdf.RectFromUpperLeft(x, y, right-x, height)
			}
		}
		padding := 2 * sheet.scale
		lineHeight := sheet.lineHeight
		if len(cell.lines) > 0 {
			size := sheet.size
			if cell.fontSize > 0 {
				size, lineHeight = cell.fontSize, cell.fontSize*1.35
			}
			if err := sheet.l.setFont(size); err != nil {
				return err
			}
		}
		if cell.clipRight != 0 {
			right := pane.xs[cell.clipRight-pane.area.left+1]
			if cell.spillToMargin {
				right = max(right, sheet.l.width-sheet.l.right)
			}
			bottom := sheet.l.y + heights[cell.r.bottom-row+1]
			sheet.l.pdf.SaveGraphicsState()
			sheet.l.pdf.ClipPolygon([]gopdf.Point{{X: x, Y: y}, {X: right, Y: y}, {X: right, Y: bottom}, {X: x, Y: bottom}})
			if !sheet.metadata.xlsx || !cell.wrap {
				padding = 0
				lineHeight = min(lineHeight, bottom-y)
			}
		}
		if len(cell.richLines) > 0 {
			if err := sheet.drawXLSXRichCell(cell, textLeft, textRight, y+padding); err != nil {
				return err
			}
		}
		colored := len(cell.lines) > 0 && cell.foreground != ([3]uint8{})
		if colored {
			sheet.l.pdf.SetTextColor(cell.foreground[0], cell.foreground[1], cell.foreground[2])
		}
		for i, line := range cell.lines {
			left := textLeft + 2*sheet.scale
			if cutMerge || cell.alignment == biff.AlignCenter || cell.alignment == biff.AlignRight {
				width, err := sheet.l.pdf.MeasureTextWidth(line)
				if err != nil {
					return err
				}
				switch cell.alignment {
				case biff.AlignCenter:
					left = (textLeft + textRight - width) / 2
				case biff.AlignRight:
					left = textRight - 2*sheet.scale - width
				}
				if cutMerge && (left >= right || left+width <= x) {
					continue
				}
			}
			if err := sheet.l.line(line, left, y+padding+float64(i)*lineHeight, lineHeight); err != nil {
				return err
			}
		}
		if cell.clipRight != 0 {
			sheet.l.pdf.RestoreGraphicsState()
		}
		if colored {
			sheet.l.pdf.SetTextColor(0, 0, 0)
		}
	}
	for _, drawing := range block.panes[paneIndex].drawings {
		anchor := drawing.anchor
		x0, err := sheet.drawingColumnX(pane, anchor.Left, anchor.LeftFraction)
		if err != nil {
			return err
		}
		x1, err := sheet.drawingColumnX(pane, anchor.Right, anchor.RightFraction)
		if err != nil {
			return err
		}
		y0 := sheet.l.y + interpolateCell(heights, anchor.Top-row, anchor.TopFraction, 256)
		y1 := sheet.l.y + interpolateCell(heights, anchor.Bottom-row, anchor.BottomFraction, 256)
		if x1 <= x0 || y1 <= y0 {
			continue
		}
		left, right := pane.xs[0], pane.xs[len(pane.xs)-1]
		clipped := x0 < left || x1 > right
		if clipped {
			sheet.l.pdf.SaveGraphicsState()
			sheet.l.pdf.ClipPolygon([]gopdf.Point{
				{X: left, Y: y0}, {X: right, Y: y0}, {X: right, Y: y1}, {X: left, Y: y1},
			})
		}
		labels := chartLabelBounds{max(left, sheet.l.left, x0), min(right, sheet.l.width-sheet.l.right, x1)}
		err = sheet.l.drawWorksheetObject(drawing, chartRect{x0, y0, x1 - x0, y1 - y0}, sheet.scale, labels)
		if clipped {
			sheet.l.pdf.RestoreGraphicsState()
		}
		if err != nil {
			return err
		}
	}
	sheet.l.y += block.height
	return nil
}

// Reconstruct an object's full width even when the print pane shows only part
// of it. Each page clips the same object geometry to its own column range.
func (sheet *sheetPagination) drawingColumnX(pane sheetPane, column, fraction int) (float64, error) {
	if column >= pane.area.left && column <= pane.area.right+1 &&
		(column <= pane.area.right || fraction == 0) {
		return interpolateCell(pane.xs, column-pane.area.left, fraction, 1024), nil
	}
	first, last := pane.area.left, pane.area.right+1
	start := pane.xs[len(pane.xs)-1]
	if column < first {
		start = pane.xs[0]
		for c := column; c < first; c++ {
			width, err := sheet.metadata.columnMetrics.points(sheet.book, sheet.name, c)
			if err != nil {
				return 0, err
			}
			start -= width * sheet.scale
		}
	} else {
		for c := last; c < column; c++ {
			width, err := sheet.metadata.columnMetrics.points(sheet.book, sheet.name, c)
			if err != nil {
				return 0, err
			}
			start += width * sheet.scale
		}
	}
	if fraction != 0 {
		width, err := sheet.metadata.columnMetrics.points(sheet.book, sheet.name, column)
		if err != nil {
			return 0, err
		}
		start += width * sheet.scale * float64(fraction) / 1024
	}
	return start, nil
}

func (l *layout) drawWorksheetObject(drawing worksheetDrawing, rect chartRect, scale float64, labels chartLabelBounds) error {
	if drawing.chart != nil {
		return l.sheetChart(*drawing.chart, rect, scale, labels)
	}
	if drawing.markup != nil {
		return l.drawWorksheetMarkup(*drawing.markup, rect, scale)
	}
	if drawing.shape != nil {
		return l.drawWorksheetShape(*drawing.shape, rect, scale)
	}
	img, err := decodeOfficePicture(drawing.picture.Image)
	if err != nil {
		return err
	}
	return l.drawOfficePicture(img, drawing.picture.Crop, rect.x, rect.y, rect.w, rect.h)
}

func (l *layout) drawWorksheetShape(shape legacyxls.Shape, rect chartRect, scale float64) error {
	frame := slidegeom.Rect{X: rect.x, Y: rect.y, W: rect.w, H: rect.h}
	frame, matrix := worksheetShapePlacement(shape, frame)
	return l.drawWorksheetShapeInGroup(shape, frame.W, frame.H, scale, matrix)
}

func worksheetShapePlacement(shape legacyxls.Shape, frame slidegeom.Rect) (slidegeom.Rect, slidegeom.Matrix) {
	rotation := math.Mod(shape.Rotation, 180)
	if rotation < 0 {
		rotation += 180
	}
	// OfficeArt interchanges the anchor axes near a quarter turn. Recover
	// the unrotated dimensions around the same center before drawing.
	if rotation >= 45 && rotation < 135 {
		offset := (frame.W - frame.H) / 2
		frame.X, frame.Y = frame.X+offset, frame.Y-offset
		frame.W, frame.H = frame.H, frame.W
	}
	degrees := shape.Rotation
	// An OfficeArt flip is in the containing drawing's axes. Moving one
	// reflection before rotation reverses the angle to preserve that order.
	if shape.FlipH != shape.FlipV {
		degrees = -degrees
	}
	return frame, slidegeom.Shape(frame, degrees, shape.FlipH, shape.FlipV)
}

func (l *layout) drawWorksheetShapeInGroup(shape legacyxls.Shape, width, height, scale float64, matrix slidegeom.Matrix) error {
	if shape.GroupBounds.W > 0 {
		bounds := shape.GroupBounds
		sx, sy := width/bounds.W, height/bounds.H
		group := matrix.Then(slidegeom.Matrix{A: sx, D: sy})
		for _, child := range shape.Children {
			frame, placement := worksheetShapePlacement(*child, child.ChildFrame)
			// Rotate in the group's coordinate space before stretching to the sheet.
			childMatrix := group.Then(placement).Then(slidegeom.Matrix{A: 1 / sx, D: 1 / sy})
			if err := l.drawWorksheetShapeInGroup(*child, frame.W*sx, frame.H*sy, scale, childMatrix); err != nil {
				return err
			}
		}
		return nil
	}
	if !shape.Image.Empty() {
		img, err := decodeOfficePicture(shape.Image)
		if err != nil {
			return err
		}
		return l.drawSlideShape(matrix, width, height, 0, func(layer *layout, x, y float64) error {
			return layer.drawOfficePicture(img, shape.Crop, x, y, width, height)
		})
	}
	paths := shape.Paths
	if len(paths) == 0 {
		kind := shape.Kind
		if kind == officeart.TextBox {
			kind = officeart.Rectangle
		}
		points := legacyPrimitivePoints(kind, 0, 0, 1, 1)
		path := slidegeom.Path{Segments: make([]slidegeom.Segment, 0, len(points)+1)}
		for i, point := range points {
			op := slidegeom.LineTo
			if i == 0 {
				op = slidegeom.MoveTo
			}
			path.Segments = append(path.Segments, slidegeom.Segment{Op: op, Points: [3]slidegeom.Point{{X: point.X, Y: point.Y}}})
		}
		path.Segments = append(path.Segments, slidegeom.Segment{Op: slidegeom.ClosePath})
		paths = []slidegeom.Path{path}
	}
	style := slidePathStyle{width: shape.StrokeWidth * scale, join: shape.LineJoin, cap: shape.LineCap}
	if shape.Filled {
		style.fill = legacyPathColor(shape.Fill)
	}
	if shape.Stroked {
		style.stroke = legacyPathColor(shape.Stroke)
		style.dashes = shape.Dashes
	}
	return l.drawSlideShape(matrix, width, height, style.width, func(layer *layout, x, y float64) error {
		if err := layer.drawSlidePaths(paths, style, x, y, width, height); err != nil {
			return err
		}
		if shape.Text == nil {
			return nil
		}
		return layer.drawWorksheetShapeText(*shape.Text, chartRect{x, y, width, height}, scale)
	})
}

func (l *layout) drawWorksheetShapeText(text legacyxls.ShapeText, rect chartRect, scale float64) error {
	paragraph := legacyppt.TextParagraph{Text: text.Text, Alignment: (text.Horizontal + 2) % 3}
	if len(text.Runs) > 0 {
		paragraph.FontSize = text.Runs[0].Size
	}
	for _, run := range text.Runs {
		paragraph.Runs = append(paragraph.Runs, legacyppt.TextRun{
			End: run.End, Size: run.Size, Color: legacyppt.TextColor{RGB: run.Color, Set: true},
		})
	}
	box := legacyppt.TextBox{
		Left: text.Left, Top: text.Top, Right: text.Right, Bottom: text.Bottom, NoWrap: text.NoWrap,
		Paragraphs: []legacyppt.TextParagraph{paragraph},
	}
	lines, height, err := l.measureLegacySlideText(legacyppt.Element{
		Text: text.Text, TextBox: &box, Width: rect.w, Height: rect.h,
	}, scale)
	if err != nil {
		return fmt.Errorf("%w: worksheet drawing text: %v", legacyxls.ErrUnsupportedLayout, err)
	}
	// Keep lines inside their OfficeArt frame when Excel leaves text in a
	// box that is smaller than its content.
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	defer l.pdf.SetTextColor(0, 0, 0)
	l.pdf.ClipPolygon([]gopdf.Point{
		{X: rect.x, Y: rect.y}, {X: rect.x + rect.w, Y: rect.y},
		{X: rect.x + rect.w, Y: rect.y + rect.h}, {X: rect.x, Y: rect.y + rect.h},
	})
	offset := max(0, rect.h-height) * float64(text.Vertical-1) / 2
	return l.drawLegacyTextLines(lines, 0, rect.x, rect.y+offset)
}
