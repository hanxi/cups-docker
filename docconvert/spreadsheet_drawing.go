package docconvert

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"fmt"
	"math"

	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/xuri/excelize/v2"
)

const (
	maxSheetDrawings = 128
	maxMarkerWalk    = 8192
)

type sheetDrawingAnchor struct {
	XMLName  xml.Name
	From     drawingMarker `xml:"from"`
	To       drawingMarker `xml:"to"`
	Position struct {
		X int64 `xml:"x,attr"`
		Y int64 `xml:"y,attr"`
	} `xml:"pos"`
	Extent struct {
		Width  int64 `xml:"cx,attr"`
		Height int64 `xml:"cy,attr"`
	} `xml:"ext"`
	Client struct {
		Print *bool `xml:"fPrintsWithSheet,attr"`
	} `xml:"clientData"`
	Frame *struct {
		Graphic struct {
			Data struct {
				Chart *struct {
					Attrs []xml.Attr `xml:",any,attr"`
				} `xml:"chart"`
			} `xml:"graphicData"`
		} `xml:"graphic"`
		Properties struct {
			ID struct {
				Hidden bool `xml:"hidden,attr"`
			} `xml:"cNvPr"`
		} `xml:"nvGraphicFramePr"`
	} `xml:"graphicFrame"`
}

type drawingMarker struct {
	Column    int   `xml:"col"`
	Row       int   `xml:"row"`
	ColumnEMU int64 `xml:"colOff"`
	RowEMU    int64 `xml:"rowOff"`
}

func readSheetDrawings(ctx context.Context, files map[string]*zip.File, book *excelize.File, sheet, part, drawingID string, standalone bool, budget *int) ([]sheetplot.Chart, error) {
	rels, err := packageRelationships(ctx, files, part)
	if err != nil {
		return nil, err
	}
	drawingPart := rels[drawingID].path
	partFile, err := findArchivePart(files, drawingPart)
	if err != nil {
		return nil, err
	}
	raw, err := readFile(ctx, partFile, maxText)
	if err != nil {
		return nil, err
	}
	var drawing struct {
		XMLName xml.Name             `xml:"wsDr"`
		Anchors []sheetDrawingAnchor `xml:",any"`
	}
	if err := xml.Unmarshal(raw, &drawing); err != nil {
		return nil, err
	}
	if len(drawing.Anchors) > maxSheetDrawings {
		return nil, ErrOfficeTooLarge
	}
	targets, err := packageRelationships(ctx, files, drawingPart)
	if err != nil {
		return nil, err
	}
	var result []sheetplot.Chart
	for _, anchor := range drawing.Anchors {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if anchor.XMLName.Local == "extLst" {
			continue
		}
		if anchor.Client.Print != nil && !*anchor.Client.Print ||
			anchor.Frame != nil && anchor.Frame.Properties.ID.Hidden {
			continue
		}
		if anchor.Frame == nil || anchor.Frame.Graphic.Data.Chart == nil {
			return nil, fmt.Errorf("%w: printed worksheet drawing %s", sheetplot.ErrUnsupported, anchor.XMLName.Local)
		}
		chartPath := targets[relatedID(anchor.Frame.Graphic.Data.Chart.Attrs)].path
		chartFile, err := findArchivePart(files, chartPath)
		if err != nil {
			return nil, err
		}
		if chartFile == nil {
			return nil, fmt.Errorf("%w: chart relationship is missing", ErrInvalidOfficeDocument)
		}
		data, err := readFile(ctx, chartFile, maxText)
		if err != nil {
			return nil, err
		}
		chart, err := decodeXLSXChart(ctx, book, sheet, data, budget)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", chartPath, err)
		}
		if standalone {
			chart.Width, chart.Height = float64(anchor.Extent.Width)/emuPerPoint, float64(anchor.Extent.Height)/emuPerPoint
		} else {
			position, err := anchor.worksheetAnchor(book, sheet)
			if err != nil {
				return nil, err
			}
			chart.Anchor = &position
		}
		result = append(result, chart)
	}
	return result, nil
}

func (a sheetDrawingAnchor) worksheetAnchor(book *excelize.File, sheet string) (sheetplot.ChartAnchor, error) {
	from, to := a.From, a.To
	switch a.XMLName.Local {
	case "twoCellAnchor":
	case "absoluteAnchor":
		from = drawingMarker{ColumnEMU: a.Position.X, RowEMU: a.Position.Y}
		fallthrough
	case "oneCellAnchor":
		if a.Extent.Width <= 0 || a.Extent.Height <= 0 ||
			a.Extent.Width > 1<<42 || a.Extent.Height > 1<<42 {
			return sheetplot.ChartAnchor{}, ErrInvalidOfficeDocument
		}
		to = from
		to.ColumnEMU += a.Extent.Width
		to.RowEMU += a.Extent.Height
	default:
		return sheetplot.ChartAnchor{}, fmt.Errorf("%w: drawing anchor %s", sheetplot.ErrUnsupported, a.XMLName.Local)
	}
	for _, marker := range []drawingMarker{from, to} {
		if marker.Column < 0 || marker.Column >= excelize.MaxColumns ||
			marker.Row < 0 || marker.Row >= excelize.TotalRows ||
			marker.ColumnEMU < 0 || marker.ColumnEMU > 1<<43 ||
			marker.RowEMU < 0 || marker.RowEMU > 1<<43 {
			return sheetplot.ChartAnchor{}, ErrInvalidOfficeDocument
		}
	}
	columnSize := func(index int) (float64, error) { return (sheetColumnMetrics{}).points(book, sheet, index) }
	rowSize := func(index int) (float64, error) { return book.GetRowHeight(sheet, index) }
	var result sheetplot.ChartAnchor
	var err error
	result.Left, result.LeftFraction, err = anchorCell(from.Column+1, from.ColumnEMU, 1024, excelize.MaxColumns, columnSize)
	if err != nil {
		return result, err
	}
	result.Right, result.RightFraction, err = anchorCell(to.Column+1, to.ColumnEMU, 1024, excelize.MaxColumns, columnSize)
	if err != nil {
		return result, err
	}
	result.Top, result.TopFraction, err = anchorCell(from.Row+1, from.RowEMU, 256, excelize.TotalRows, rowSize)
	if err != nil {
		return result, err
	}
	result.Bottom, result.BottomFraction, err = anchorCell(to.Row+1, to.RowEMU, 256, excelize.TotalRows, rowSize)
	if err != nil {
		return result, err
	}
	if (result.Right-result.Left)*1024+result.RightFraction-result.LeftFraction <= 0 ||
		(result.Bottom-result.Top)*256+result.BottomFraction-result.TopFraction <= 0 {
		return result, fmt.Errorf("%w: invalid chart anchor extent", ErrInvalidOfficeDocument)
	}
	return result, nil
}

func anchorCell(index int, emu int64, resolution, limit int, size func(int) (float64, error)) (int, int, error) {
	offset := float64(emu) / emuPerPoint
	for span := 0; index <= limit && span < maxMarkerWalk; span++ {
		if offset <= 0 {
			return index, 0, nil
		}
		extent, err := size(index)
		if err != nil {
			return 0, 0, err
		}
		if math.IsNaN(extent) || math.IsInf(extent, 0) || extent < 0 {
			return 0, 0, ErrInvalidOfficeDocument
		}
		if offset < extent {
			fraction := int(math.Round(offset / extent * float64(resolution)))
			if fraction == resolution {
				return index + 1, 0, nil
			}
			return index, fraction, nil
		}
		offset -= extent
		index++
	}
	if offset == 0 && index == limit+1 {
		return index, 0, nil
	}
	return 0, 0, ErrOfficeTooLarge
}
