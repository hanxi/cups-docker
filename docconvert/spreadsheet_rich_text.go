package docconvert

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"errors"
	"image/color"
	"io"
	"math"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/legacyxls/biff"
	"github.com/xuri/excelize/v2"
)

type xlsxRichCell struct {
	runs []xlsxRichRun
	font *excelize.Font
}

type xlsxRichString struct {
	Runs []xlsxRichRun `xml:"r"`
}

type xlsxRichRun struct {
	Text  string `xml:"t"`
	Style struct {
		Size struct {
			Points float64 `xml:"val,attr"`
		} `xml:"sz"`
		Bold      *xlsxRunFlag `xml:"b"`
		Italic    *xlsxRunFlag `xml:"i"`
		Underline *xlsxRunFlag `xml:"u"`
		Family    struct {
			Name string `xml:"val,attr"`
		} `xml:"rFont"`
		Strike *xlsxRunFlag `xml:"strike"`
		Color  *struct {
			RGB     string  `xml:"rgb,attr"`
			Indexed *int    `xml:"indexed,attr"`
			Theme   *int    `xml:"theme,attr"`
			Tint    float64 `xml:"tint,attr"`
		} `xml:"color"`
	} `xml:"rPr"`
}

type xlsxRunFlag struct {
	Value string `xml:"val,attr"`
}

func (f *xlsxRunFlag) enabled(inherited bool) bool {
	if f == nil {
		return inherited
	}
	return f.Value != "false" && f.Value != "0" && f.Value != "none"
}

func readXLSXRichStrings(ctx context.Context, files map[string]*zip.File) (map[int][]xlsxRichRun, error) {
	targets, err := packageRelationships(ctx, files, "xl/workbook.xml")
	if err != nil {
		return nil, err
	}
	var name string
	for _, target := range targets {
		switch target.kind {
		case "http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings",
			"http://purl.oclc.org/ooxml/officeDocument/relationships/sharedStrings":
			if name != "" && name != target.path {
				return nil, ErrInvalidOfficeDocument
			}
			name = target.path
		}
	}
	if name == "" {
		name = "xl/sharedStrings.xml"
	}
	part, err := findArchivePart(files, name)
	if err != nil || part == nil {
		return nil, err
	}
	stream, err := part.Open()
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	decoder := xml.NewDecoder(contextReader{ctx, stream})
	result := make(map[int][]xlsxRichRun)
	index := 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return result, nil
		}
		if err != nil {
			return nil, err
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "si" {
			continue
		}
		var item xlsxRichString
		if err := decoder.DecodeElement(&item, &start); err != nil {
			return nil, err
		}
		if len(item.Runs) > 0 {
			result[index] = item.Runs
		}
		index++
	}
}

func (run xlsxRichRun) face(base *excelize.Font) legacydoc.FontFace {
	bold, italic := run.Style.Bold.enabled(base.Bold), run.Style.Italic.enabled(base.Italic)
	family := run.Style.Family.Name
	if family == "" {
		family = base.Family
	}
	switch {
	case bold && italic:
		return legacydoc.DejaVuSansBoldOblique
	case bold:
		return legacydoc.DejaVuSansBold
	case italic:
		return legacydoc.DejaVuSansOblique
	case strings.HasPrefix(strings.ToLower(family), "courier"):
		return legacydoc.DejaVuSansMono
	default:
		return legacydoc.DefaultFont
	}
}

func (run xlsxRichRun) foreground(book *excelize.File, font *excelize.Font) color.NRGBA {
	raw, indexed, theme, tint := font.Color, font.ColorIndexed, font.ColorTheme, font.ColorTint
	if c := run.Style.Color; c != nil {
		raw, indexed, theme, tint = c.RGB, 64, c.Theme, c.Tint
		if c.Indexed != nil {
			indexed = max(0, *c.Indexed)
		}
	}
	if len(raw) == 8 {
		raw = raw[2:]
	}
	if theme != nil || (raw == "" && indexed > 0) {
		raw = book.GetBaseColor(raw, max(0, indexed), theme)
	}
	if r, g, b, ok := rgbColor(raw); ok {
		if tint != 0 && !math.IsNaN(tint) {
			tinted := excelize.ThemeColor(raw, max(-1, min(1, tint)))
			r, g, b, _ = rgbColor(tinted[2:])
		}
		return color.NRGBA{R: r, G: g, B: b, A: 255}
	}
	return color.NRGBA{A: 255}
}

func (sheet *sheetPagination) measureXLSXRichText(cell xlsxRichCell, original string, width float64) ([]wordRunLine, float64, error) {
	// Excelize already reads the displayed text, including escaped OOXML
	// characters. Keep that text through the ordinary path if the run text
	// cannot be matched without changing the decoded value.
	remainder := original
	for _, run := range cell.runs {
		var found bool
		if remainder, found = strings.CutPrefix(remainder, run.Text); !found {
			return nil, 0, nil
		}
	}
	if remainder != "" {
		return nil, 0, nil
	}
	var styled wordRunBuilder
	base := cell.font
	if base == nil {
		base = &excelize.Font{}
	}
	for _, run := range cell.runs {
		styled.foreground = run.foreground(sheet.book, base)
		styled.underline = run.Style.Underline.enabled(base.Underline != "" && base.Underline != "none")
		styled.strike = run.Style.Strike.enabled(base.Strike)
		size := sheet.size
		points := run.Style.Size.Points
		if points <= 0 {
			points = base.Size
		}
		if points > 0 {
			size = min(points, 409) * sheet.scale
		}
		if err := sheet.l.appendWordText(&styled, run.Text, size, run.face(base)); err != nil {
			return nil, 0, err
		}
	}
	lines, err := sheet.l.wordRunLines(styled.text(sheet.size), width)
	var height float64
	for _, line := range lines {
		height += max(sheet.lineHeight, line.size*1.25)
	}
	return lines, height, err
}

func (sheet *sheetPagination) drawXLSXRichCell(cell sheetPlacedCell, left, right, y float64) error {
	l := sheet.l
	defer func() {
		l.pdf.SetTextColor(0, 0, 0)
		l.pdf.SetStrokeColor(0, 0, 0)
		l.pdf.SetLineWidth(.25)
	}()
	padding := 2 * sheet.scale
	cutMerge := cell.leftOutside > 0 || cell.rightOutside > 0
	visibleLeft, visibleRight := left+cell.leftOutside, right-cell.rightOutside
	for _, line := range cell.richLines {
		x := left + padding
		switch cell.alignment {
		case biff.AlignCenter:
			x = (left + right - line.width) / 2
		case biff.AlignRight:
			x = right - padding - line.width
		}
		height := max(sheet.lineHeight, line.size*1.25)
		if !cutMerge || x < visibleRight && x+line.width > visibleLeft {
			if err := l.drawWordRunLine(line, x, y, right-x, height, ""); err != nil {
				return err
			}
		}
		y += height
	}
	return l.setFont(sheet.size)
}
