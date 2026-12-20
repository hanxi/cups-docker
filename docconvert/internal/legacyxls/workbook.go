// Package legacyxls translates BIFF5/BIFF8 worksheets into the shared
// spreadsheet layout pipeline. It keeps the original cell display strings.
package legacyxls

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb"
	"github.com/hanxi/cups-web/docconvert/internal/legacyxls/biff"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/officebinary"
	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/xuri/excelize/v2"
)

const maxCells = 150_000

// ErrUnsupportedLayout reports features whose printed appearance the adapter
// cannot yet preserve.
var ErrUnsupportedLayout = errors.New("unsupported legacy workbook print feature")

type worksheet struct {
	offset, index int
	hidden        bool
	printAreas    []string
	rowTitles     string
	colTitles     string
	name, label   string
}

type sink struct {
	ctx                 context.Context
	book                *excelize.File
	sheet               string
	next                int
	remaining           int
	metadata            []worksheet
	workbookData        []byte
	biff8               bool
	oldBIFF             bool
	earlyFontSize       float64
	earlyFontDigitWidth float64
	codePage            uint16
	numberFormats       biff.NumberFormats
	charts              map[int][]pendingChart
	pictures            map[string][]Picture
	shapes              map[string][]Shape
	drawingFonts        []drawingFont
	drawingPalette      []uint32
	pictureGroup        []byte
	pictureStore        []artRecord
	pictureCache        map[uint32]officeart.Picture
	printGrids          map[string]bool
	printHeadings       map[string]bool
	printScales         map[string]int
	cellFormats         map[string]map[int]biff.CellFormat
	cellColors          map[string]map[int][3]uint8
	xfColors            [][3]uint8
	rowBreaks           map[string][]PageBreak
	columnBreaks        map[string][]PageBreak
	columnWidths        map[string]ColumnWidths
}

// PageBreak follows After rows or columns and covers the inclusive
// zero-based range Min through Max on the other axis.
type PageBreak struct{ After, Min, Max int }

// ChartPrintSettings describes the saved paper and margins of a chart sheet.
// Margins are left, right, top and bottom in inches. Nil entries use defaults.
type ChartPrintSettings struct {
	Paper       *int
	Orientation string
	Margins     [4]*float64
}

// Workbook carries an in-memory OOXML sheet and BIFF print metadata.
type Workbook struct {
	EarlyBIFF        bool
	Cells            *bytes.Buffer
	BandFontSize     float64
	NormalFontSize   float64
	NormalDigitWidth float64 // Points. Zero when the Normal font's metrics are unavailable.
	Order            []string
	SheetLabels      map[string]string
	Charts           map[string][]sheetplot.Chart
	Pictures         map[string][]Picture
	Shapes           map[string][]Shape
	ChartSheets      map[string]ChartPrintSettings
	PrintGrids       map[string]bool
	PrintHeadings    map[string]bool
	PrintScales      map[string]int
	CellFormats      map[string]map[int]biff.CellFormat
	CellColors       map[string]map[int][3]uint8
	RowBreaks        map[string][]PageBreak
	ColumnBreaks     map[string][]PageBreak
	ColumnWidths     map[string]ColumnWidths
}

type workbookCatalog struct {
	sheets, chartSheets []worksheet
	references          []sheetReference
	localBooks          []bool
	biff8               bool
	date1904            bool
	codePage            uint16
	pictureGroup        []byte
	bandFontSize        float64
	normalFontSize      float64
	normalDigitWidth    float64
	drawingFonts        []drawingFont
	drawingPalette      []uint32
	xfColors            [][3]uint8
}

func Convert(ctx context.Context, data []byte) (*Workbook, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	workbookData := data
	oldBIFF, oldErr := biff.ReadOld(ctx, data, nil)
	// ReadOld is also the format detector. It is run again below with the
	// rendering sink when it recognizes a raw BIFF2–4 file.
	if oldErr != nil {
		return nil, oldErr
	}
	var catalog workbookCatalog
	if oldBIFF {
		catalog = workbookCatalog{codePage: 1252, sheets: []worksheet{{name: "Sheet1"}}}
		if err := readEarlyPrintNames(ctx, data, &catalog.sheets[0]); err != nil {
			return nil, err
		}
	} else {
		container, err := cfb.Open(data)
		if err != nil {
			return nil, err
		}
		stream, ok := officebinary.RootStream(container, "Workbook")
		if !ok {
			stream, ok = officebinary.RootStream(container, "Book")
		}
		if !ok {
			return nil, errors.New("legacy Excel workbook stream is missing")
		}
		workbookData, err = stream.Read(64<<20, "Workbook")
		if err != nil {
			return nil, err
		}
		catalog, err = workbookSheets(workbookData)
		if err != nil {
			return nil, err
		}
	}
	book := excelize.NewFile()
	defer book.Close()
	adapter := &sink{
		ctx: ctx, book: book, remaining: maxCells, metadata: catalog.sheets, workbookData: workbookData,
		biff8: catalog.biff8, oldBIFF: oldBIFF, codePage: catalog.codePage, charts: make(map[int][]pendingChart),
		pictures: make(map[string][]Picture), pictureGroup: catalog.pictureGroup, pictureCache: make(map[uint32]officeart.Picture),
		shapes: make(map[string][]Shape), drawingFonts: catalog.drawingFonts, drawingPalette: catalog.drawingPalette,
		printGrids: make(map[string]bool), printHeadings: make(map[string]bool), printScales: make(map[string]int),
		cellFormats: make(map[string]map[int]biff.CellFormat),
		cellColors:  make(map[string]map[int][3]uint8), xfColors: catalog.xfColors,
		rowBreaks: make(map[string][]PageBreak), columnBreaks: make(map[string][]PageBreak),
		columnWidths: make(map[string]ColumnWidths),
	}
	if len(catalog.sheets) != 0 {
		var err error
		if oldBIFF {
			_, err = biff.ReadOld(ctx, workbookData, adapter)
		} else {
			err = biff.Read(ctx, workbookData, adapter)
		}
		if err != nil {
			return nil, err
		}
	}
	if adapter.next != len(catalog.sheets) {
		return nil, errors.New("legacy workbook sheet count changed during import")
	}
	rendered, err := adapter.finishCharts(catalog)
	if err != nil {
		return nil, err
	}
	rendered.EarlyBIFF = oldBIFF
	rendered.ColumnBreaks = adapter.columnBreaks
	rendered.BandFontSize = catalog.bandFontSize
	rendered.NormalFontSize = catalog.normalFontSize
	rendered.NormalDigitWidth = catalog.normalDigitWidth
	if oldBIFF {
		rendered.NormalFontSize = adapter.earlyFontSize
		if rendered.NormalFontSize == 0 {
			rendered.NormalFontSize = 10
		}
		rendered.BandFontSize = rendered.NormalFontSize
		rendered.NormalDigitWidth = adapter.earlyFontDigitWidth
	}
	rendered.ColumnWidths = adapter.columnWidths
	rendered.RowBreaks = adapter.rowBreaks
	rendered.PrintScales = adapter.printScales
	rendered.PrintHeadings = adapter.printHeadings
	rendered.CellFormats = adapter.cellFormats
	rendered.CellColors = adapter.cellColors
	rendered.Pictures = adapter.pictures
	rendered.Shapes = adapter.shapes
	rendered.Cells, err = book.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return rendered, nil
}

func (s *sink) Sheet(label string) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if s.next >= len(s.metadata) {
		return errors.New("workbook worksheet metadata does not match workbook content")
	}
	sheet := &s.metadata[s.next]
	sheet.label = label
	name := sheet.name
	if s.next == 0 {
		if err := s.book.SetSheetName("Sheet1", name); err != nil {
			return err
		}
	} else if _, err := s.book.NewSheet(name); err != nil {
		return err
	}
	s.sheet = name
	s.next++
	if sheet.hidden {
		return nil
	}
	quotedSheet := "'" + strings.ReplaceAll(name, "'", "''") + "'!"
	if len(sheet.printAreas) > 0 {
		areas := make([]string, 0, len(sheet.printAreas))
		for _, area := range sheet.printAreas {
			areas = append(areas, quotedSheet+area)
		}
		if err := s.book.SetDefinedName(&excelize.DefinedName{
			Name: "_xlnm.Print_Area", Scope: name, RefersTo: strings.Join(areas, ","),
		}); err != nil {
			return err
		}
	}
	var titles []string
	for _, band := range []string{sheet.rowTitles, sheet.colTitles} {
		if band != "" {
			titles = append(titles, quotedSheet+band)
		}
	}
	if len(titles) != 0 {
		if err := s.book.SetDefinedName(&excelize.DefinedName{
			Name: "_xlnm.Print_Titles", Scope: name, RefersTo: strings.Join(titles, ","),
		}); err != nil {
			return err
		}
	}
	return s.readSheetGeometry(sheet.offset)
}

func (s *sink) WorkbookNumberFormats(formats biff.NumberFormats) {
	s.numberFormats = formats
}

func (s *sink) Cell(row, column int, value string, format biff.CellFormat) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if s.remaining <= 0 {
		return errors.New("legacy workbook exceeds cell budget")
	}
	s.remaining--
	cell, err := excelize.CoordinatesToCellName(column+1, row+1)
	if err != nil {
		return err
	}
	index := column + 1 + excelize.MaxColumns*row
	if value != "" && int(format.XFIndex) < len(s.xfColors) {
		if rgb := s.xfColors[format.XFIndex]; rgb != ([3]uint8{}) {
			if s.cellColors[s.sheet] == nil {
				s.cellColors[s.sheet] = make(map[int][3]uint8)
			}
			s.cellColors[s.sheet][index] = rgb
		}
	}
	if format.HasAlignment && (s.printScales[s.sheet] > 0 || s.oldBIFF && format.Horizontal == biff.AlignCenterAcross) {
		formats := s.cellFormats[s.sheet]
		if formats == nil {
			formats = make(map[int]biff.CellFormat)
			s.cellFormats[s.sheet] = formats
		}
		formats[index] = format
	}
	if s.oldBIFF && value == "" && format.Horizontal == biff.AlignCenterAcross {
		return nil // Retain the style without adding a printable blank cell.
	}
	return s.book.SetCellStr(s.sheet, cell, value)
}

type record struct {
	code int
	data []byte
}

func nextRecord(data []byte, pos *int) (record, error) {
	if *pos < 0 || *pos > len(data)-4 {
		return record{}, errors.New("truncated BIFF record header")
	}
	start := *pos + 4
	size := int(binary.LittleEndian.Uint16(data[*pos+2:]))
	if size > len(data)-start {
		return record{}, errors.New("truncated BIFF record data")
	}
	r := record{code: int(binary.LittleEndian.Uint16(data[*pos:])), data: data[start : start+size]}
	*pos = start + size
	return r, nil
}

func workbookSheets(data []byte) (workbookCatalog, error) {
	catalog := workbookCatalog{codePage: 1252}
	var names [][]byte
	var references []sheetReference
	var internalBooks []bool
	var xfFonts []uint16
	normalXF := -1
	pos := 0
	first, err := nextRecord(data, &pos)
	if err != nil || first.code != 0x0809 || len(first.data) < 4 {
		return workbookCatalog{}, errors.New("invalid workbook BOF")
	}
	catalog.biff8 = le.Uint16(first.data) == 0x0600
	sheetIndex := 0
	for {
		rec, err := nextRecord(data, &pos)
		if err != nil {
			return workbookCatalog{}, err
		}
		switch rec.code {
		case 0x000a: // EOF
			catalog.references, catalog.localBooks = references, internalBooks
			if catalog.bandFontSize == 0 {
				catalog.bandFontSize = 10
			}
			catalog.normalFontSize = catalog.bandFontSize
			normal, _ := drawingFontForID(catalog.drawingFonts, 0)
			if normalXF >= 0 && normalXF < len(xfFonts) {
				if font, ok := drawingFontForID(catalog.drawingFonts, xfFonts[normalXF]); ok {
					normal = font
				}
			}
			if normal.size > 0 && normal.size <= 409 {
				catalog.normalFontSize = normal.size
				catalog.normalDigitWidth = normal.digitAdvance * normal.size
			}
			catalog.xfColors = make([][3]uint8, len(xfFonts))
			for i, id := range xfFonts {
				font, ok := drawingFontForID(catalog.drawingFonts, id)
				if !ok {
					continue
				}
				if rgb, ok := drawingTextColor(font.color, catalog.drawingPalette); ok {
					catalog.xfColors[i] = [3]uint8{uint8(rgb), uint8(rgb >> 8), uint8(rgb >> 16)}
				}
			}
			return catalog, applyPrintNames(catalog.sheets, names, printReferences{
				biff8: catalog.biff8, sheets: references, internalBooks: internalBooks,
			})
		case 0x002f:
			return workbookCatalog{}, errors.New("encrypted Excel workbook")
		case 0x0022: // Date1904.
			catalog.date1904 = len(rec.data) >= 2 && le.Uint16(rec.data) == 1
		case 0x0042: // CODEPAGE
			if len(rec.data) == 2 {
				catalog.codePage = le.Uint16(rec.data)
			}
		case 0x0031: // FONT. The first font supplies the default header/footer size.
			if len(catalog.drawingFonts) < 1022 {
				var font drawingFont
				if len(rec.data) >= 6 {
					font.size, font.color = float64(le.Uint16(rec.data))/20, le.Uint16(rec.data[4:])
				}
				if len(rec.data) > 14 {
					font.digitAdvance = standardFontDigitAdvance(rec.data[14:], catalog.biff8)
				}
				catalog.drawingFonts = append(catalog.drawingFonts, font)
			}
			if catalog.bandFontSize == 0 && len(rec.data) >= 2 {
				size := float64(le.Uint16(rec.data)) / 20
				if size >= 1 && size <= 409 {
					catalog.bandFontSize = size
				}
			}
		case 0x00e0: // XF. Preserve the index even for a truncated font reference.
			if len(xfFonts) < 4096 {
				id := ^uint16(0)
				if len(rec.data) >= 2 {
					id = le.Uint16(rec.data)
				}
				xfFonts = append(xfFonts, id)
			}
		case 0x0293: // STYLE. Built-in style 0 is Normal.
			if len(rec.data) >= 4 && le.Uint16(rec.data)&0x8000 != 0 && rec.data[2] == 0 {
				normalXF = int(le.Uint16(rec.data) & 0x0fff)
			}
		case 0x0092: // PALETTE
			if len(rec.data) >= 2 {
				count := int(le.Uint16(rec.data))
				if count <= len(defaultDrawingPalette) && len(rec.data) == 2+count*4 {
					catalog.drawingPalette = make([]uint32, count)
					for i := range count {
						catalog.drawingPalette[i] = le.Uint32(rec.data[2+i*4:]) & 0xffffff
					}
				}
			}
		case 0x00eb: // MSODRAWINGGROUP
			catalog.pictureGroup, pos, err = collectWorkbookDrawingGroup(data, rec.data, pos)
			if err != nil {
				return workbookCatalog{}, err
			}
		case 0x0085: // BOUNDSHEET
			if len(rec.data) < 6 {
				return workbookCatalog{}, errors.New("invalid BOUNDSHEET")
			}
			// The intermediate XLSX requires unique, short worksheet names.
			// Retain the source name separately for printed fields.
			sheet := worksheet{offset: int(le.Uint32(rec.data)), hidden: rec.data[4] != 0,
				index: sheetIndex, name: "Sheet" + strconv.Itoa(sheetIndex+1)}
			switch rec.data[5] {
			case 0:
				catalog.sheets = append(catalog.sheets, sheet)
			case 2:
				if !sheet.hidden {
					if !catalog.biff8 || len(rec.data) < 8 {
						return workbookCatalog{}, ErrUnsupportedLayout
					}
					sheet.label, err = chartUnicode(rec.data[7:], int(rec.data[6]))
					if err != nil {
						return workbookCatalog{}, err
					}
					catalog.chartSheets = append(catalog.chartSheets, sheet)
				}
			}
			sheetIndex++
		case 0x0018: // NAME
			if len(rec.data) >= 2 && rec.data[0]&0x20 != 0 {
				names = append(names, rec.data)
			}
		case 0x01ae: // SUPBOOK
			internalBooks = append(internalBooks, len(rec.data) == 4 && le.Uint16(rec.data[2:]) == 0x0401)
		case 0x0017: // EXTERNSHEET
			if !catalog.biff8 || len(rec.data) < 2 {
				continue
			}
			for i, count := 0, int(le.Uint16(rec.data)); i < count && 2+6*(i+1) <= len(rec.data); i++ {
				ref := rec.data[2+6*i:]
				references = append(references, sheetReference{
					book: int(le.Uint16(ref)), first: int(le.Uint16(ref[2:])), last: int(le.Uint16(ref[4:])),
				})
			}
		}
	}
}

// standardFontDigitAdvance uses known digit metrics for legacy workbook
// fonts and their substitutes, independent of the font used to draw the PDF.
func standardFontDigitAdvance(data []byte, biff8 bool) float64 {
	count := int(data[0])
	data = data[1:]
	wide := false
	if biff8 {
		if len(data) == 0 {
			return 0
		}
		wide, data = data[0]&1 != 0, data[1:]
	}
	var name string
	if wide {
		if len(data) < 2*count {
			return 0
		}
		units := make([]uint16, count)
		for i := range units {
			units[i] = le.Uint16(data[i*2:])
		}
		name = string(utf16.Decode(units))
	} else if len(data) >= count {
		// The font names with known metrics are all ASCII.
		name = string(data[:count])
	}
	switch strings.ToLower(name) {
	case "arial", "arial mt", "liberation sans":
		return 1139.0 / 2048
	case "times new roman", "liberation serif":
		return 1024.0 / 2048
	case "courier new", "liberation mono":
		return 1229.0 / 2048
	case "ms sans serif", "dejavu sans":
		// Use DejaVu Sans metrics for the legacy Windows bitmap font.
		return 1303.0 / 2048
	default:
		return 0
	}
}
