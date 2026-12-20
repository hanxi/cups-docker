package legacyxls

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"

	"github.com/xuri/excelize/v2"
)

var le = binary.LittleEndian

// ColumnWidths uses units of 1/256 of a digit in the workbook's Normal font.
// A DEFCOLWIDTH default describes usable characters and needs cell padding.
type ColumnWidths struct {
	Explicit            map[int]uint16 // One-based columns, including explicit zero widths.
	Default             *uint16
	DefaultNeedsPadding bool
}

func (s *sink) readSheetGeometry(offset int) error {
	first, err := nextRecord(s.workbookData, &offset)
	if err != nil {
		return err
	}
	switch first.code {
	case 0x0009, 0x0209, 0x0409:
		if !s.oldBIFF || len(first.data) < 4 || le.Uint16(first.data[2:]) != 0x0010 {
			return errors.New("invalid early BIFF worksheet BOF")
		}
	case 0x0809:
	default:
		return errors.New("invalid worksheet BOF")
	}
	margins, err := s.book.GetPageMargins(s.sheet)
	if err != nil {
		return err
	}
	// These are the legacy Excel normal margins. Saved BIFF margins
	// override each side independently below.
	*margins.Left, *margins.Right = .75, .75
	*margins.Top, *margins.Bottom = 1, 1
	*margins.Header, *margins.Footer = .5, .5
	var drawings []byte
	var objects []sheetObject
	var continuedDrawing bool
	var printNotes bool
	var fitToPage bool
	var printScale int
	fitWidth, fitHeight := 1, 1
	var columns ColumnWidths
	if s.oldBIFF {
		printScale = 100
	}
	var furniture excelize.HeaderFooterOptions
	hasFurniture := false
	for {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		start := offset
		r, err := nextRecord(s.workbookData, &offset)
		if err != nil {
			return err
		}
		isDrawing := r.code == 0x00ec || r.code == 0x003c && continuedDrawing
		if isDrawing {
			continuedDrawing = true
			if len(drawings)+len(r.data) > 8<<20 {
				return ErrUnsupportedLayout
			}
			drawings = append(drawings, r.data...)
			continue
		}
		// Some Excel writers use Continue in place of a new MsoDrawing
		// after a completed Obj or after the text and runs of a TxO.
		if r.code != 0x005d && r.code != 0x01b6 {
			continuedDrawing = false
		}
		switch r.code {
		case 0x000a: // EOF
			if columns.Default != nil || len(columns.Explicit) != 0 {
				s.columnWidths[s.sheet] = columns
			}
			if fitToPage {
				if fitWidth > 32767 || fitHeight > 32767 {
					return errors.New("invalid worksheet fit-to-page limits")
				}
				if err := s.book.SetSheetProps(s.sheet, &excelize.SheetPropsOptions{FitToPage: &fitToPage}); err != nil {
					return err
				}
				if err := s.book.SetPageLayout(s.sheet, &excelize.PageLayoutOptions{FitToWidth: &fitWidth, FitToHeight: &fitHeight}); err != nil {
					return err
				}
			} else if printScale >= 10 && printScale <= 400 {
				s.printScales[s.sheet] = printScale
			}
			if err := s.attachDrawings(drawings, objects, printNotes); err != nil {
				return err
			}
			if hasFurniture {
				if err := s.book.SetHeaderFooter(s.sheet, &furniture); err != nil {
					return err
				}
			}
			return s.book.SetPageMargins(s.sheet, &margins)
		case 0x0031, 0x0231: // FONT in a standalone worksheet; the first is the default.
			if s.oldBIFF && s.earlyFontSize == 0 && len(r.data) >= 2 {
				height := le.Uint16(r.data)
				if height >= 20 && height <= 8180 {
					s.earlyFontSize = float64(height) / 20
					if r.code == 0x0231 && len(r.data) > 6 {
						s.earlyFontDigitWidth = standardFontDigitAdvance(r.data[6:], false) * s.earlyFontSize
					}
				}
			}
		case 0x0042: // CODEPAGE in a standalone worksheet.
			if s.oldBIFF && len(r.data) == 2 {
				s.codePage = le.Uint16(r.data)
			}
		case 0x002f: // FILEPASS precedes encrypted record payloads.
			return fmt.Errorf("%w: password-protected workbook", extraction.ErrEncrypted)
		case 0x0014, 0x0015: // HEADER, FOOTER
			value, err := s.printBand(r.data)
			if err != nil {
				return err
			}
			if r.code == 0x0014 {
				furniture.OddHeader = value
			} else {
				furniture.OddFooter = value
			}
			hasFurniture = hasFurniture || value != ""
		case 0x089c: // HEADERFOOTER
			if err := printBandVariants(r.data, &furniture); err != nil {
				return err
			}
			hasFurniture = hasFurniture || furniture.DifferentFirst || furniture.DifferentOddEven
		case 0x005d:
			if s.oldBIFF {
				continue // Early OBJ records are independent of the cell and print geometry.
			}
			if !s.biff8 {
				return ErrUnsupportedLayout
			}
			obj, err := readSheetObject(r.data)
			if err != nil {
				return err
			}
			if len(objects) >= 2048 {
				return ErrUnsupportedLayout
			}
			objects = append(objects, obj)
			continuedDrawing = continuedDrawing && endsDrawingObject(r.data)
		case 0x01b6: // TXO
			if continuedDrawing {
				i := len(objects) - 1
				keep := i >= 0 && objects[i].print && objects[i].kind != 0x19
				text, err := readDrawingText(s.workbookData, &offset, r.data, keep)
				if err != nil {
					return err
				}
				if text != nil {
					objects[i].text = text
				}
			}
		case 0x0809: // A chart substream starts after the corresponding OBJ.
			if len(objects) == 0 || objects[len(objects)-1].kind != 5 || objects[len(objects)-1].chart != nil {
				return fmt.Errorf("%w: drawing substream without chart object", ErrUnsupportedLayout)
			}
			index := s.metadata[s.next-1].index
			chart, err := readBIFFChart(s.ctx, s.workbookData, &start, index, false)
			if err != nil {
				return err
			}
			offset = start
			objects[len(objects)-1].chart = &chart
		case 0x0024: // BIFF2 COLWIDTH
			if first.code != 0x0009 {
				continue
			}
			if len(r.data) != 4 || r.data[0] > r.data[1] {
				return errors.New("invalid BIFF2 column dimensions")
			}
			columns.setRange(int(r.data[0]), int(r.data[1]), le.Uint16(r.data[2:]))
		case 0x007d: // COLINFO
			if err := s.columnWidth(r.data, &columns); err != nil {
				return err
			}
		case 0x0055: // DEFCOLWIDTH
			if len(r.data) != 2 || le.Uint16(r.data) > 255 {
				return errors.New("invalid default column width")
			}
			if columns.Default == nil || columns.DefaultNeedsPadding {
				width := le.Uint16(r.data) * 256
				columns.Default, columns.DefaultNeedsPadding = &width, true
			}
		case 0x0099: // STANDARDWIDTH (DxGCol)
			if len(r.data) != 2 {
				return errors.New("invalid standard column width")
			}
			width := le.Uint16(r.data)
			columns.Default, columns.DefaultNeedsPadding = &width, false
		case 0x0008, 0x0208: // ROW (BIFF2 and BIFF3+)
			if r.code == 0x0008 && first.code != 0x0009 {
				continue
			}
			if err := s.rowHeight(r.data, r.code == 0x0008); err != nil {
				return err
			}
		case 0x0025, 0x0225: // DEFAULTROWHEIGHT (BIFF2 and BIFF3+)
			if r.code == 0x0025 && first.code == 0x0009 && len(r.data) == 2 ||
				r.code == 0x0225 && len(r.data) == 4 {
				height := float64(le.Uint16(r.data[len(r.data)-2:])&0x7fff) / 20
				if height > 0 && height <= excelize.MaxRowHeight {
					customHeight := true
					if err := s.book.SetSheetProps(s.sheet, &excelize.SheetPropsOptions{DefaultRowHeight: &height, CustomHeight: &customHeight}); err != nil {
						return err
					}
				}
			}
		case 0x00e5: // MERGEDCELLS
			if err := s.mergeRanges(r.data); err != nil {
				return err
			}
		case 0x0081: // WSBOOL
			if len(r.data) >= 2 {
				fitToPage = le.Uint16(r.data)&0x0100 != 0
			}
		case 0x00a1: // SETUP
			if len(r.data) < 12 {
				return errors.New("invalid page setup")
			}
			options := le.Uint16(r.data[10:])
			fitWidth, fitHeight = int(le.Uint16(r.data[6:])), int(le.Uint16(r.data[8:]))
			printNotes = options&0x0020 != 0
			order := "downThenOver"
			if options&1 != 0 {
				order = "overThenDown"
			}
			setup := excelize.PageLayoutOptions{PageOrder: &order}
			if options&0x0080 != 0 && int16(le.Uint16(r.data[4:])) > 0 {
				first := uint(le.Uint16(r.data[4:]))
				setup.FirstPageNumber = &first
			}
			if len(r.data) >= 32 {
				header := math.Float64frombits(le.Uint64(r.data[16:]))
				footer := math.Float64frombits(le.Uint64(r.data[24:]))
				if !validPrintMargin(header) || !validPrintMargin(footer) {
					return errors.New("invalid workbook header or footer margin")
				}
				margins.Header, margins.Footer = &header, &footer
			}
			if options&0x0004 == 0 { // fNoPls makes paper size and orientation undefined.
				printScale = int(le.Uint16(r.data[2:]))
			} else {
				// No saved printer settings: use 100% unless WsBool
				// explicitly selects fit-to-page. The stored iScale is undefined.
				printScale = 100
			}
			var orientation string
			setup.Size, orientation = savedPaperSetup(r.data)
			if orientation != "" {
				setup.Orientation = &orientation
			}
			if err := s.book.SetPageLayout(s.sheet, &setup); err != nil {
				return err
			}
		case 0x0026, 0x0027, 0x0028, 0x0029: // Left, right, top and bottom print margins, in inches.
			if len(r.data) != 8 {
				return errors.New("invalid workbook print margin")
			}
			value := math.Float64frombits(le.Uint64(r.data))
			if !validPrintMargin(value) {
				return errors.New("invalid workbook print margin")
			}
			sides := [...]*float64{margins.Left, margins.Right, margins.Top, margins.Bottom}
			*sides[r.code-0x0026] = value
		case 0x002a: // PrintRowCol
			if len(r.data) != 2 {
				return errors.New("invalid workbook print headings setting")
			}
			s.printHeadings[s.sheet] = le.Uint16(r.data) != 0
		case 0x002b: // PRINTGRIDLINES
			if len(r.data) != 2 {
				return errors.New("invalid workbook gridline setting")
			}
			s.printGrids[s.sheet] = le.Uint16(r.data) != 0
		case 0x0083, 0x0084: // HCENTER, VCENTER
			if len(r.data) != 2 {
				return errors.New("invalid worksheet print centering")
			}
			centered := le.Uint16(r.data) != 0
			if r.code == 0x0083 {
				margins.Horizontally = &centered
			} else {
				margins.Vertically = &centered
			}
		case 0x001b: // HORIZONTALPAGEBREAKS
			if err := s.horizontalBreaks(r.data); err != nil {
				return err
			}
		case 0x001a: // VERTICALPAGEBREAKS
			if err := s.verticalBreaks(r.data); err != nil {
				return err
			}
		case 0x00eb:
			return fmt.Errorf("%w: BIFF record 0x%04x", ErrUnsupportedLayout, r.code)
		}
	}
}

func validPrintMargin(value float64) bool { return value >= 0 && value <= 49 }

func savedPaperSetup(data []byte) (*int, string) {
	options := le.Uint16(data[10:])
	if options&0x0004 != 0 { // fNoPls
		return nil, ""
	}
	var paper *int
	if size := int(le.Uint16(data)); size != 0 {
		paper = &size
	}
	switch {
	case options&0x0040 != 0: // fNoOrient
		return paper, ""
	case options&0x0002 != 0: // fPortrait
		return paper, "portrait"
	default:
		return paper, "landscape"
	}
}

func (s *sink) verticalBreaks(data []byte) error {
	if len(data) < 2 {
		return errors.New("truncated vertical page breaks")
	}
	stride := 2
	if s.biff8 {
		stride = 6
	}
	count := int(le.Uint16(data))
	if count > 255 || len(data) != 2+stride*count {
		return errors.New("invalid vertical page break count")
	}
	for i := 0; i < count; i++ {
		entry := data[2+i*stride:]
		after := int(le.Uint16(entry))
		if after < 1 || after > 255 {
			return errors.New("invalid vertical page break column")
		}
		brk := PageBreak{After: after, Max: 65535}
		if s.biff8 {
			brk.Min, brk.Max = int(le.Uint16(entry[2:])), int(le.Uint16(entry[4:]))
			if brk.Max < brk.Min {
				return errors.New("invalid vertical page break row range")
			}
		}
		s.columnBreaks[s.sheet] = append(s.columnBreaks[s.sheet], brk)
	}
	return nil
}

func (s *sink) columnWidth(data []byte, columns *ColumnWidths) error {
	if len(data) < 10 {
		return errors.New("invalid column dimensions")
	}
	start, end := int(le.Uint16(data)), int(le.Uint16(data[2:]))
	if start > end || start > 255 || end > 256 {
		return errors.New("invalid column range")
	}
	end = min(end, 255) // Excel uses 0x0100 for the final column range.
	first, err := excelize.ColumnNumberToName(start + 1)
	if err != nil {
		return err
	}
	last, err := excelize.ColumnNumberToName(end + 1)
	if err != nil {
		return err
	}
	width := le.Uint16(data[4:])
	if err := s.book.SetColVisible(s.sheet, first+":"+last, le.Uint16(data[8:])&1 == 0); err != nil {
		return err
	}
	columns.setRange(start, end, width)
	return nil
}

func (columns *ColumnWidths) setRange(start, end int, width uint16) {
	if columns.Explicit == nil {
		columns.Explicit = make(map[int]uint16)
	}
	for index := start + 1; index <= end+1; index++ {
		columns.Explicit[index] = width
	}
}

func (s *sink) rowHeight(data []byte, biff2 bool) error {
	if len(data) < 8 || !biff2 && len(data) < 16 {
		return errors.New("invalid row dimensions")
	}
	row := int(le.Uint16(data)) + 1
	if !biff2 && le.Uint16(data[12:])&0x20 != 0 {
		return s.book.SetRowVisible(s.sheet, row, false)
	}
	height := le.Uint16(data[6:])
	if height&0x8000 != 0 {
		return nil // The workbook's default applies.
	}
	return s.book.SetRowHeight(s.sheet, row, float64(height)/20)
}

func (s *sink) mergeRanges(data []byte) error {
	if len(data) < 2 {
		return errors.New("invalid merged cell record")
	}
	count := int(le.Uint16(data))
	if len(data)-2 != count*8 {
		return errors.New("invalid merged cell range count")
	}
	for i := 0; i < count; i++ {
		r := data[2+i*8:]
		top, bottom, left, right := int(le.Uint16(r)), int(le.Uint16(r[2:])), int(le.Uint16(r[4:])), int(le.Uint16(r[6:]))
		if top > bottom || left > right || right > 255 ||
			int64(bottom-top+1)*int64(right-left+1) > maxCells {
			return errors.New("invalid or excessive merged cell range")
		}
		first, err := excelize.CoordinatesToCellName(left+1, top+1)
		if err != nil {
			return err
		}
		last, err := excelize.CoordinatesToCellName(right+1, bottom+1)
		if err != nil {
			return err
		}
		if err := s.book.MergeCell(s.sheet, first, last); err != nil {
			return err
		}
	}
	return nil
}

func (s *sink) horizontalBreaks(data []byte) error {
	if len(data) < 2 {
		return errors.New("truncated horizontal page breaks")
	}
	stride := 2
	if s.biff8 {
		stride = 6
	}
	count := int(le.Uint16(data))
	if count > 1026 || len(data) != 2+stride*count {
		return errors.New("invalid horizontal page break count")
	}
	for i := 0; i < count; i++ {
		entry := data[2+i*stride:]
		brk := PageBreak{After: int(le.Uint16(entry)), Max: 255}
		if s.biff8 {
			brk.Min, brk.Max = int(le.Uint16(entry[2:])), int(le.Uint16(entry[4:]))
			// Some older XLS exporters write the full BIFF column span as
			// 1 through 256. Column 256 cannot address a BIFF worksheet.
			if brk.Min == 1 && brk.Max == 256 {
				brk.Min, brk.Max = 0, 255
			}
			if brk.Min > brk.Max || brk.Max >= excelize.MaxColumns {
				return errors.New("invalid horizontal page break column range")
			}
		}
		s.rowBreaks[s.sheet] = append(s.rowBreaks[s.sheet], brk)
	}
	return nil
}
