// Adapted from hanxi/pdf-workbench (MIT). See LICENSE-PDF-Workbench.

package docconvert

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacyxls"
	"github.com/hanxi/cups-web/docconvert/internal/legacyxls/biff"
	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/xuri/excelize/v2"
)

const maxCells = 150_000

type cellRange struct{ left, top, right, bottom int }

func readRange(value string) (cellRange, error) {
	start, end, ok := strings.Cut(strings.ReplaceAll(value, "$", ""), ":")
	if !ok {
		end = start
	}
	x1, y1, err := excelize.CellNameToCoordinates(start)
	if err != nil {
		return cellRange{}, err
	}
	x2, y2, err := excelize.CellNameToCoordinates(end)
	if err != nil || x1 > x2 || y1 > y2 {
		return cellRange{}, ErrInvalidOfficeDocument
	}
	return cellRange{x1, y1, x2, y2}, nil
}

func sheetPrintAreas(book *excelize.File, sheet string, rows [][]string, metadata sheetPrintData) (areas []cellRange, automatic bool, err error) {
	quoted := "'" + strings.ReplaceAll(sheet, "'", "''") + "'!"
	unquoted := sheet + "!"
	var formula string
	var local bool
	for _, name := range book.GetDefinedName() {
		if !strings.EqualFold(name.Name, "_xlnm.Print_Area") {
			continue
		}
		expression := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name.RefersTo), "="))
		if name.Scope == sheet {
			formula, local = expression, true
			break
		}
		if name.Scope == "Workbook" && (strings.HasPrefix(expression, quoted) || strings.HasPrefix(expression, unquoted)) {
			formula = expression
		}
	}
	for formula != "" {
		address, scoped := strings.CutPrefix(formula, quoted)
		if !scoped {
			address, scoped = strings.CutPrefix(formula, unquoted)
		}
		if !scoped && !local {
			return nil, false, ErrInvalidOfficeDocument
		}
		ref, next, more := strings.Cut(address, ",")
		formula = strings.TrimSpace(next)
		if more && formula == "" {
			return nil, false, ErrInvalidOfficeDocument
		}
		ref = strings.TrimSpace(ref)
		if ref == "#REF!" {
			continue
		}
		area, err := readRange(ref)
		if err != nil {
			return nil, false, err
		}
		if len(areas) >= maxPages {
			return nil, false, ErrOfficeTooLarge
		}
		areas = append(areas, area)
	}
	if len(areas) != 0 {
		return areas, false, nil
	}
	area := cellRange{left: 1, top: 1, right: max(1, metadata.cols), bottom: max(1, len(rows), metadata.rows)}
	for _, row := range rows {
		area.right = max(area.right, len(row))
	}
	return []cellRange{area}, true, nil
}

func (c *OfficeConverter) renderXLSX(ctx context.Context, src io.ReaderAt, length int64, files map[string]*zip.File, chosen, filename string, dst io.Writer, warnings map[OfficeWarning]bool, legacy *legacyxls.Workbook) error {
	book, err := excelize.OpenReader(contextReader{ctx, io.NewSectionReader(src, 0, length)}, excelize.Options{
		UnzipSizeLimit: maxExpanded, UnzipXMLSizeLimit: maxExpanded,
	})
	if err != nil {
		return err
	}
	defer book.Close()
	names := book.GetSheetList()
	if chosen != "" {
		if !slices.Contains(names, chosen) {
			return ErrInvalidOfficeDocument
		}
		names = []string{chosen}
	} else if legacy != nil {
		names = legacy.Order
	} else {
		names = slices.DeleteFunc(names, func(sheet string) bool {
			visible, err := book.GetSheetVisible(sheet)
			return err == nil && !visible
		})
	}
	if len(names) == 0 {
		return ErrInvalidOfficeDocument
	}
	paths, err := workbookParts(ctx, files)
	if err != nil {
		return err
	}
	l, err := c.newLayout(ctx, warnings)
	if err != nil {
		return err
	}
	var legacyDigitWidth, legacyDefaultPadding float64
	if legacy != nil && len(legacy.ColumnWidths) > 0 {
		legacyDigitWidth = legacy.NormalDigitWidth
		if legacyDigitWidth == 0 {
			legacyDigitWidth, err = l.sheetDigitWidth(legacy.NormalFontSize)
			if err != nil {
				return err
			}
		} else {
			// Reproduce Calc's font-size-dependent expansion of BIFF's
			// integer default column width. Explicit widths already encode it.
			paddingInDigitUnits := (40960/max(legacy.NormalFontSize*20-15, 60) + 50) / 256
			legacyDefaultPadding = paddingInDigitUnits * legacyDigitWidth
		}
	}
	warnings[OfficeLayoutChanged] = true
	budget := maxCells
	chartBudget := maxCells
	var styles map[int]xlsxCellPrintStyle
	var sharedRich map[int][]xlsxRichRun
	if legacy == nil {
		styles = make(map[int]xlsxCellPrintStyle)
		sharedRich, err = readXLSXRichStrings(ctx, files)
		if err != nil {
			return err
		}
	}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return err
		}
		label := name
		if legacy != nil {
			label = legacy.SheetLabels[name]
		}
		if legacy != nil {
			if settings, ok := legacy.ChartSheets[name]; ok {
				if err := l.standaloneChartWithPage(legacy.Charts[name][0], legacyChartPage(settings)); err != nil {
					return fmt.Errorf("chart sheet %q: %w", label, err)
				}
				continue
			}
		}
		metadata, err := readSheetPrintData(ctx, files[paths[name]], book, styles, sharedRich)
		if err != nil {
			return fmt.Errorf("worksheet %q: %w", label, err)
		}
		if legacy == nil && metadata.printerSettingsID != "" {
			metadata.printerPaper = worksheetPrinterPaper(ctx, files, paths[name], metadata.printerSettingsID)
		}
		if legacy == nil && metadata.drawingID != "" {
			err = readSheetDrawings(ctx, files, book, name, paths[name], metadata.drawingID, &metadata, &chartBudget)
			if err != nil {
				return fmt.Errorf("worksheet %q: %w", name, err)
			}
		}
		if metadata.chartSheet {
			switch len(metadata.charts) {
			case 0:
				continue
			case 1:
				if metadata.printerPaper != nil {
					metadata.chartPage.Paper = metadata.printerPaper
				}
				if err := l.standaloneChartWithPage(metadata.charts[0], &metadata.chartPage); err != nil {
					return fmt.Errorf("chart sheet %q: %w", name, err)
				}
			default:
				return fmt.Errorf("%w: multiple drawings on chart sheet %q", sheetplot.ErrUnsupported, name)
			}
			continue
		}
		if legacy != nil {
			metadata.charts = legacy.Charts[name]
			metadata.pictures = legacy.Pictures[name]
			metadata.shapes = legacy.Shapes[name]
			metadata.printGridlines = legacy.PrintGrids[name]
			metadata.printHeadings = legacy.PrintHeadings[name]
			metadata.printScale = legacy.PrintScales[name]
			metadata.earlyBIFF = legacy.EarlyBIFF
			metadata.legacyBandFontSize = legacy.BandFontSize
			metadata.cellFormats = legacy.CellFormats[name]
			metadata.cellColors = legacy.CellColors[name]
			metadata.rowBreaks = legacy.RowBreaks[name]
			metadata.columnBreaks = legacy.ColumnBreaks[name]
			metadata.columnMetrics = sheetColumnMetrics{
				legacy: legacy.ColumnWidths[name], digitWidth: legacyDigitWidth, defaultPadding: legacyDefaultPadding,
			}
		}
		if metadata.cols == 0 && metadata.rows == 0 && len(metadata.charts)+len(metadata.pictures)+len(metadata.shapes)+len(metadata.markupDrawings) == 0 {
			continue
		}
		if err := l.sheet(book, name, label, filename, metadata, &budget); err != nil {
			return fmt.Errorf("worksheet %q: %w", label, err)
		}
	}
	return l.write(dst)
}

func (l *layout) sheet(book *excelize.File, name, label, filename string, metadata sheetPrintData, budget *int) error {
	iter, err := book.Rows(name)
	if err != nil {
		return err
	}
	defer iter.Close()
	var rows [][]string
	for iter.Next() {
		if err := l.ctx.Err(); err != nil {
			return err
		}
		columns, err := iter.Columns()
		if err != nil {
			return err
		}
		rows = append(rows, columns)
		if len(rows) > maxCells {
			return ErrOfficeTooLarge
		}
	}
	if err := iter.Error(); err != nil {
		return err
	}
	otherDrawings := len(metadata.pictures) + len(metadata.shapes) + len(metadata.markupDrawings)
	drawings := make([]worksheetDrawing, 0, len(metadata.charts)+otherDrawings)
	drawings = append(drawings, metadata.markupDrawings...)
	for i := range metadata.charts {
		chart := &metadata.charts[i]
		order := i
		if otherDrawings != 0 {
			order = chart.DrawOrder
		}
		drawings = append(drawings, worksheetDrawing{anchor: chart.Anchor, chart: chart, order: order})
	}
	for i := range metadata.pictures {
		picture := &metadata.pictures[i]
		drawings = append(drawings, worksheetDrawing{anchor: &picture.Anchor, picture: picture, order: picture.DrawOrder})
	}
	for i := range metadata.shapes {
		shape := &metadata.shapes[i]
		drawings = append(drawings, worksheetDrawing{anchor: &shape.Anchor, shape: shape, order: shape.DrawOrder})
	}
	for _, drawing := range drawings {
		cells := drawingCells(drawing.anchor)
		metadata.cols, metadata.rows = max(metadata.cols, cells.right), max(metadata.rows, cells.bottom)
	}
	areas, automaticArea, err := sheetPrintAreas(book, name, rows, metadata)
	if err != nil {
		return err
	}
	titleRows, titleCols, err := sheetPrintTitles(book, name)
	if err != nil {
		return err
	}
	print, err := book.GetPageLayout(name)
	if err != nil {
		return err
	}
	if metadata.xlsx && print.AdjustTo != nil {
		metadata.printScale = int(*print.AdjustTo)
	}
	paper := print.Size
	if metadata.printerPaper != nil {
		paper = metadata.printerPaper
	}
	l.width, l.height, err = spreadsheetPaper(paper)
	if err != nil {
		return err
	}
	if print.Orientation != nil && *print.Orientation == "landscape" {
		l.width, l.height = l.height, l.width
	}
	margins, err := book.GetPageMargins(name)
	if err != nil {
		return err
	}
	l.left, l.right, l.top, l.bottom = *margins.Left*72, *margins.Right*72, *margins.Top*72, *margins.Bottom*72
	if l.left+l.right >= l.width || l.top+l.bottom >= l.height {
		return ErrInvalidOfficeDocument
	}
	centerHorizontally := margins.Horizontally != nil && *margins.Horizontally
	sheet := sheetPagination{l: l, book: book, name: name, label: label, filename: filename, metadata: metadata, rows: rows, drawings: drawings}
	if metadata.earlyBIFF {
		sheet.centerAcross = sheet.centerAcrossRanges()
	}
	sheet.centerVertically = margins.Vertically != nil && *margins.Vertically
	sheet.furniture, err = book.GetHeaderFooter(name)
	if err != nil {
		return err
	}
	sheet.headerOffset, sheet.footerOffset = *margins.Header*72, *margins.Footer*72
	sheet.firstPageNumber = 1
	if print.FirstPageNumber != nil && *print.FirstPageNumber > 0 {
		sheet.firstPageNumber = int(*print.FirstPageNumber)
	}
	props, err := book.GetSheetProps(name)
	if err != nil {
		return err
	}
	fitToPage := props.FitToPage != nil && *props.FitToPage
	fit := sheetFitPages{width: 1, height: 1}
	if print.FitToWidth != nil {
		fit.width = *print.FitToWidth
	}
	if print.FitToHeight != nil {
		fit.height = *print.FitToHeight
	}
	type areaPlan struct {
		layout      sheetPagination
		pages       []sheetPage
		top, bottom float64
	}
	top, bottom := l.top, l.bottom
	plans := make([]areaPlan, 0, len(areas))
	total := 0
	for _, area := range areas {
		if titleRows.first > 0 && titleRows.first < area.top && area.top <= titleRows.last {
			area.top = titleRows.first
		}
		l.top, l.bottom = top, bottom
		part := sheet
		if automaticArea && area.right < excelize.MaxColumns {
			part.automaticAreaRight = area.right
		}
		var pages []sheetPage
		if fitToPage {
			pages, err = part.fitPages(area, titleRows, titleCols, centerHorizontally, fit, budget)
		} else {
			pages, err = part.preparePages(area, titleRows, titleCols, centerHorizontally, 0, budget)
		}
		if err != nil {
			return err
		}
		total += len(pages)
		if total > maxPages-l.pdf.GetNumberOfPages() {
			return ErrOfficeTooLarge
		}
		plans = append(plans, areaPlan{layout: part, pages: pages, top: l.top, bottom: l.bottom})
	}
	overThenDown := print.PageOrder != nil && *print.PageOrder == "overThenDown"
	printed := 0
	for _, plan := range plans {
		l.top, l.bottom = plan.top, plan.bottom
		if err := plan.layout.draw(plan.pages, overThenDown, printed, total); err != nil {
			return err
		}
		printed += len(plan.pages)
	}
	return nil
}

func (l *layout) sheetDigitWidth(size float64) (float64, error) {
	if err := l.setFont(size); err != nil {
		return 0, err
	}
	var widest float64
	for digit := '0'; digit <= '9'; digit++ {
		if ok, _ := l.pdf.IsCurrFontContainGlyph(digit); !ok {
			return 0, fmt.Errorf("%w: Office fallback font cannot measure decimal digits", ErrInvalidOfficeDocument)
		}
		width, err := l.pdf.MeasureTextWidth(string(digit))
		if err != nil {
			return 0, err
		}
		widest = max(widest, width)
	}
	return widest, nil
}

type sheetColumnMetrics struct {
	legacy         legacyxls.ColumnWidths
	digitWidth     float64
	defaultPadding float64
}

func (m sheetColumnMetrics) points(book *excelize.File, sheet string, column int) (float64, error) {
	name, err := excelize.ColumnNumberToName(column)
	if err != nil {
		return 0, err
	}
	visible, err := book.GetColVisible(sheet, name)
	if err != nil || !visible {
		return 0, err
	}
	if width, ok := m.legacy.Explicit[column]; ok {
		return float64(width) * m.digitWidth / 256, nil
	}
	if m.legacy.Default != nil {
		width := float64(*m.legacy.Default) * m.digitWidth / 256
		if m.legacy.DefaultNeedsPadding {
			padding := m.defaultPadding
			if padding == 0 {
				padding = 5 * 72.0 / 96 // Fallback for unknown font metrics.
			}
			width += padding
		}
		return width, nil
	}
	width, err := book.GetColWidth(sheet, name)
	if err != nil {
		return 0, err
	}
	return max(20, width*5.25+4), nil
}

func spreadsheetPaper(code *int) (width, height float64, err error) {
	if code == nil {
		return pageWidth, pageHeight, nil
	}
	const mm = 72.0 / 25.4
	switch *code {
	case 0, 9, 10: // Default, A4, A4 Small.
		return pageWidth, pageHeight, nil
	case 1, 2: // Letter, Letter Small.
		return 612, 792, nil
	case 3, 17: // Tabloid, 11 × 17 in.
		return 792, 1224, nil
	case 4: // Ledger.
		return 1224, 792, nil
	case 5: // Legal.
		return 612, 1008, nil
	case 6: // Statement.
		return 396, 612, nil
	case 7: // Executive.
		return 522, 756, nil
	case 8: // A3.
		return 297 * mm, 420 * mm, nil
	case 11: // A5.
		return 148 * mm, 210 * mm, nil
	case 12: // JIS B4.
		return 257 * mm, 364 * mm, nil
	case 13: // JIS B5.
		return 182 * mm, 257 * mm, nil
	default:
		return 0, 0, fmt.Errorf("unsupported worksheet paper size %d", *code)
	}
}

type worksheetDrawing struct {
	anchor  *sheetplot.ChartAnchor
	chart   *sheetplot.Chart
	picture *legacyxls.Picture
	shape   *legacyxls.Shape
	markup  *worksheetMarkupDrawing
	order   int
}

func sheetDrawings(embedded []worksheetDrawing, area cellRange, gap sheetBand, clipColumns bool) (map[int][]worksheetDrawing, error) {
	drawings := make(map[int][]worksheetDrawing)
	for _, drawing := range embedded {
		cells := drawingCells(drawing.anchor)
		if cells.right < area.left || cells.bottom < area.top || cells.left > area.right || cells.top > area.bottom {
			continue
		}
		if gap.first > 0 && cells.left >= gap.first && cells.right <= gap.last {
			continue
		}
		if !clipColumns && (cells.left < area.left || cells.right > area.right) || cells.top < area.top || cells.bottom > area.bottom ||
			gap.first > 0 && cells.left <= gap.last && cells.right >= gap.first {
			if drawing.chart != nil {
				return nil, fmt.Errorf("%w: print area or titles cut across an embedded chart", sheetplot.ErrUnsupported)
			}
			if drawing.markup != nil {
				return nil, fmt.Errorf("%w: print area or titles cut across a worksheet drawing", ErrUnsupportedOffice)
			}
			if drawing.shape != nil {
				return nil, fmt.Errorf("%w: print area or titles cut across an embedded shape", legacyxls.ErrUnsupportedLayout)
			}
			return nil, fmt.Errorf("%w: print area or titles cut across an embedded picture", ErrUnsupportedOffice)
		}
		drawings[cells.top] = append(drawings[cells.top], drawing)
	}
	return drawings, nil
}

type sheetMerge struct {
	source, visible cellRange
	centerAcross    bool
}

func sheetMerges(book *excelize.File, name string, area cellRange, strictRows bool, gap sheetBand, centerAcross []cellRange) (map[int]map[int]sheetMerge, error) {
	merges, err := book.GetMergeCells(name, true)
	if err != nil {
		return nil, err
	}
	ranges := make([]cellRange, 0, len(merges)+len(centerAcross))
	for _, item := range merges {
		r, err := readRange(item.GetStartAxis() + ":" + item.GetEndAxis())
		if err != nil {
			return nil, err
		}
		ranges = append(ranges, r)
	}
	ranges = append(ranges, centerAcross...)
	rows := make(map[int]map[int]sheetMerge)
	for i, r := range ranges {
		across := i >= len(merges)
		if r.bottom < area.top || r.right < area.left || r.top > area.bottom || r.left > area.right {
			continue
		}
		if gap.first > 0 && r.left >= gap.first && r.right <= gap.last {
			continue
		}
		if strictRows && (r.top < area.top || r.bottom > area.bottom) ||
			gap.first > 0 && r.left <= gap.last && r.right >= gap.first {
			if across {
				continue
			}
			return nil, fmt.Errorf("%w: print boundaries cut across a merged cell", ErrInvalidOfficeDocument)
		}
		visible := cellRange{max(r.left, area.left), max(r.top, area.top), min(r.right, area.right), min(r.bottom, area.bottom)}
		if across {
			overlap := false
			for col := visible.left; col <= visible.right; col++ {
				if _, exists := rows[visible.top][col]; exists {
					overlap = true
					break
				}
			}
			if overlap {
				continue // An explicit merge takes precedence over a cell style.
			}
		}
		merge := sheetMerge{source: r, visible: visible, centerAcross: across}
		for y := visible.top; y <= visible.bottom; y++ {
			if rows[y] == nil {
				rows[y] = make(map[int]sheetMerge)
			}
			for x := visible.left; x <= visible.right; x++ {
				if _, duplicate := rows[y][x]; duplicate {
					return nil, ErrInvalidOfficeDocument
				}
				rows[y][x] = merge
			}
		}
	}
	return rows, nil
}

type sheetPrintData struct {
	cols, rows         int
	hiddenRows         map[int]bool
	rowHeights         map[int]float64
	defaultRowHeight   float64
	missing            map[int]bool
	formulaCells       map[int]bool
	richCells          map[int]xlsxRichCell
	rowBreaks          []legacyxls.PageBreak
	columnBreaks       []legacyxls.PageBreak
	columnMetrics      sheetColumnMetrics
	charts             []sheetplot.Chart
	pictures           []legacyxls.Picture
	shapes             []legacyxls.Shape
	markupDrawings     []worksheetDrawing
	printGridlines     bool
	printHeadings      bool
	xlsx               bool
	printScale         int
	earlyBIFF          bool
	legacyBandFontSize float64
	cellFormats        map[int]biff.CellFormat
	cellColors         map[int][3]uint8
	drawingID          string
	printerSettingsID  string
	printerPaper       *int
	chartSheet         bool
	chartPage          sheetChartPage
}

func (data *sheetPrintData) rowHeight(book *excelize.File, sheet string, row int) (float64, error) {
	if height := data.rowHeights[row]; height > 0 {
		return height, nil
	}
	if data.defaultRowHeight > 0 {
		return data.defaultRowHeight, nil
	}
	return book.GetRowHeight(sheet, row)
}

func workbookParts(ctx context.Context, files map[string]*zip.File) (map[string]string, error) {
	const part = "xl/workbook.xml"
	data, err := readFile(ctx, files[part], maxText)
	if err != nil {
		return nil, err
	}
	targets, err := packageRelationships(ctx, files, part)
	if err != nil {
		return nil, err
	}
	var workbook struct {
		Sheets []struct {
			Name  string     `xml:"name,attr"`
			Attrs []xml.Attr `xml:",any,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(data, &workbook); err != nil {
		return nil, err
	}
	result := make(map[string]string, len(workbook.Sheets))
	for _, sheet := range workbook.Sheets {
		result[sheet.Name] = targets[relatedID(sheet.Attrs)].path
	}
	return result, nil
}

func readSheetPrintData(ctx context.Context, file *zip.File, book *excelize.File, styles map[int]xlsxCellPrintStyle, sharedRich map[int][]xlsxRichRun) (sheetPrintData, error) {
	data := sheetPrintData{missing: make(map[int]bool), hiddenRows: make(map[int]bool), xlsx: styles != nil}
	if data.xlsx {
		data.rowHeights = make(map[int]float64)
		data.cellFormats = make(map[int]biff.CellFormat)
		data.cellColors = make(map[int][3]uint8)
		data.formulaCells = make(map[int]bool)
		data.richCells = make(map[int]xlsxRichCell)
	}
	if file == nil {
		return data, ErrInvalidOfficeDocument
	}
	reader, err := file.Open()
	if err != nil {
		return data, err
	}
	defer reader.Close()
	decoder := xml.NewDecoder(contextReader{ctx, reader})
	var cells int
	rowStyle := -1
	var columnStyles []int
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return data, nil
		}
		if err != nil {
			return data, err
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "chartsheet":
			data.chartSheet = true
		case "drawing":
			data.drawingID = relatedID(start.Attr)
			if data.drawingID == "" {
				return data, fmt.Errorf("%w: missing worksheet drawing relationship", ErrInvalidOfficeDocument)
			}
		case "pageSetup":
			id := relatedID(start.Attr)
			for _, attr := range start.Attr {
				switch attr.Name.Local {
				case "paperSize", "paperWidth", "paperHeight":
					id = ""
				}
			}
			data.printerSettingsID = id
			if data.chartSheet {
				if err := decoder.DecodeElement(&data.chartPage, &start); err != nil {
					return data, err
				}
			}
		case "pageMargins":
			if data.chartSheet {
				var margins sheetChartMargins
				if err := decoder.DecodeElement(&margins, &start); err != nil {
					return data, err
				}
				data.chartPage.Margins = &margins
			}
		case "customSheetViews":
			// These are saved alternatives to the worksheet's active settings.
			if err := decoder.Skip(); err != nil {
				return data, err
			}
		case "printOptions":
			var options struct {
				Headings     bool  `xml:"headings,attr"`
				GridLines    bool  `xml:"gridLines,attr"`
				GridLinesSet *bool `xml:"gridLinesSet,attr"`
			}
			if err := decoder.DecodeElement(&options, &start); err != nil {
				return data, err
			}
			data.printHeadings = options.Headings
			data.printGridlines = options.GridLines && (options.GridLinesSet == nil || *options.GridLinesSet)
		case "sheetFormatPr":
			if data.xlsx {
				for _, attr := range start.Attr {
					if attr.Name.Local == "defaultRowHeight" {
						data.defaultRowHeight, _ = strconv.ParseFloat(attr.Value, 64)
						break
					}
				}
			}
		case "col":
			if data.xlsx {
				var column struct {
					First int  `xml:"min,attr"`
					Last  int  `xml:"max,attr"`
					Style *int `xml:"style,attr"`
				}
				if err := decoder.DecodeElement(&column, &start); err != nil {
					return data, err
				}
				if column.Style != nil && column.First >= 1 && column.Last >= column.First && column.Last <= excelize.MaxColumns {
					if columnStyles == nil {
						columnStyles = make([]int, excelize.MaxColumns+1)
					}
					for i := column.First; i <= column.Last; i++ {
						columnStyles[i] = *column.Style
					}
				}
			}
		case "row":
			var row, style int
			var hidden, customFormat bool
			var height float64
			for _, attr := range start.Attr {
				switch attr.Name.Local {
				case "r":
					row, _ = strconv.Atoi(attr.Value)
				case "hidden":
					hidden, _ = strconv.ParseBool(attr.Value)
				case "ht":
					height, _ = strconv.ParseFloat(attr.Value, 64)
				case "s":
					style, _ = strconv.Atoi(attr.Value)
				case "customFormat":
					customFormat, _ = strconv.ParseBool(attr.Value)
				}
			}
			rowStyle = -1
			if customFormat {
				rowStyle = style
			}
			if row > 0 && row <= excelize.TotalRows {
				if hidden {
					data.hiddenRows[row] = true
				}
				if data.xlsx && height > 0 {
					data.rowHeights[row] = height
				}
			}
		case "c":
			cells++
			if cells > maxCells {
				return data, ErrOfficeTooLarge
			}
			var cell struct {
				Address string          `xml:"r,attr"`
				Type    string          `xml:"t,attr"`
				Style   *int            `xml:"s,attr"`
				Value   *string         `xml:"v"`
				Formula *struct{}       `xml:"f"`
				Inline  *xlsxRichString `xml:"is"`
			}
			if err := decoder.DecodeElement(&cell, &start); err != nil {
				return data, err
			}
			if cell.Address == "" || (cell.Value == nil && cell.Formula == nil && cell.Inline == nil) {
				continue
			}
			col, row, err := excelize.CellNameToCoordinates(cell.Address)
			if err != nil {
				return data, err
			}
			data.cols, data.rows = max(data.cols, col), max(data.rows, row)
			index := col + excelize.MaxColumns*(row-1)
			if cell.Formula != nil && (cell.Value == nil || (*cell.Value == "" && cell.Type != "str")) {
				data.missing[index] = true
			}
			if data.xlsx {
				if cell.Formula != nil {
					data.formulaCells[index] = true
				}
				style := max(0, rowStyle)
				if cell.Style != nil {
					style = *cell.Style
				} else if rowStyle < 0 && columnStyles != nil {
					style = columnStyles[col]
				}
				format, err := xlsxPrintFormat(book, styles, style, cell.Type, data.missing[index])
				if err != nil {
					return data, err
				}
				data.cellFormats[index] = format.layout
				if format.color != ([3]uint8{}) {
					data.cellColors[index] = format.color
				}
				switch cell.Type {
				case "s":
					if cell.Value != nil {
						if sharedID, err := strconv.Atoi(*cell.Value); err == nil && len(sharedRich[sharedID]) > 0 {
							data.richCells[index] = xlsxRichCell{runs: sharedRich[sharedID], font: format.font}
						}
					}
				case "inlineStr":
					if cell.Inline != nil && len(cell.Inline.Runs) > 0 {
						data.richCells[index] = xlsxRichCell{runs: cell.Inline.Runs, font: format.font}
					}
				}
			}
		case "rowBreaks":
			var breaks struct {
				Rows []struct {
					After  int  `xml:"id,attr"`
					Min    int  `xml:"min,attr"`
					Max    *int `xml:"max,attr"`
					Manual bool `xml:"man,attr"`
				} `xml:"brk"`
			}
			if err := decoder.DecodeElement(&breaks, &start); err != nil {
				return data, err
			}
			for _, marker := range breaks.Rows {
				if marker.Manual {
					last := excelize.MaxColumns - 1
					if marker.Max != nil {
						last = *marker.Max
					}
					if marker.After < 0 || marker.After >= excelize.TotalRows ||
						marker.Min < 0 || last < marker.Min || last >= excelize.MaxColumns {
						return data, fmt.Errorf("%w: invalid row break", ErrInvalidOfficeDocument)
					}
					data.rowBreaks = append(data.rowBreaks, legacyxls.PageBreak{After: marker.After, Min: marker.Min, Max: last})
				}
			}
		case "colBreaks":
			var breaks struct {
				Columns []struct {
					After  int  `xml:"id,attr"`
					Min    int  `xml:"min,attr"`
					Max    int  `xml:"max,attr"`
					Manual bool `xml:"man,attr"`
				} `xml:"brk"`
			}
			if err := decoder.DecodeElement(&breaks, &start); err != nil {
				return data, err
			}
			for _, marker := range breaks.Columns {
				if marker.Manual {
					if marker.After < 0 || marker.After >= excelize.MaxColumns ||
						marker.Min < 0 || marker.Max < marker.Min || marker.Max >= excelize.TotalRows {
						return data, fmt.Errorf("%w: invalid column break", ErrInvalidOfficeDocument)
					}
					data.columnBreaks = append(data.columnBreaks, legacyxls.PageBreak{After: marker.After, Min: marker.Min, Max: marker.Max})
				}
			}
		}
	}
}
