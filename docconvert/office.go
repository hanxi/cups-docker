package docconvert

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"sync"

	"github.com/go-fonts/dejavu/dejavusans"
	"github.com/hanxi/cups-web/docconvert/internal/legacyxls"
	"github.com/signintech/gopdf"
)

const (
	maxOfficeInput = 64 << 20
	maxExpanded    = 128 << 20
	maxText        = 4 << 20
)

var (
	ErrOfficeTooLarge        = errors.New("office document exceeds conversion limits")
	ErrOfficeImageTooLarge   = errors.New("office image exceeds conversion limits")
	ErrInvalidOfficeDocument = errors.New("invalid office document")
	ErrInvalidOfficeImage    = errors.New("invalid office image")
	ErrUnsupportedOffice     = errors.New("unsupported office format")
)

type OfficeWarning string

const (
	OfficeLayoutChanged        OfficeWarning = "layout_changed"
	OfficeMissingFormulaResult OfficeWarning = "missing_formula_result"
	OfficeExternalImages       OfficeWarning = "external_images"
	OfficeMissingGlyphs        OfficeWarning = "missing_glyphs"
)

// OfficeConverter shares font data across PDF conversions. Keep font immutable.
// For DOCX, fontPath names the same font when the caller already has a file or
// has exposed a read-only font in a browser worker's filesystem.
type OfficeConverter struct {
	font             []byte
	fontPath         string
	fontFallback     []byte
	fontFallbackPath string
	loadFont         func() (*gopdf.FontContainer, error)
}

func NewOfficeConverter(font []byte, fontPath string) *OfficeConverter {
	return &OfficeConverter{
		font:         font,
		fontPath:     fontPath,
		fontFallback: dejavusans.TTF,
		loadFont: sync.OnceValues(func() (*gopdf.FontContainer, error) {
			container := new(gopdf.FontContainer)
			if err := container.AddTTFFontData("workbench", font); err != nil {
				return nil, fmt.Errorf("load office font: %w", err)
			}
			return container, nil
		}),
	}
}

// NewOfficeConverterWithFallbackFontPath configures the path where the
// bundled fallback font is available to the DOCX renderer. Native callers can
// use NewOfficeConverter, which creates a temporary font file as needed.
func NewOfficeConverterWithFallbackFontPath(font []byte, fontPath, fallbackPath string) *OfficeConverter {
	converter := NewOfficeConverter(font, fontPath)
	converter.fontFallbackPath = fallbackPath
	return converter
}

// Convert writes an Office document as PDF. It reports known layout or
// content changes so callers can preview the result before printing. On error
// discard the destination, which may contain a partial PDF.
func (c *OfficeConverter) Convert(ctx context.Context, src io.ReaderAt, size int64, dst io.Writer, format string) ([]OfficeWarning, error) {
	return c.ConvertNamed(ctx, src, size, dst, format, "")
}

// ConvertNamed also makes the original file name available to printable fields.
// Only the base name is used. filename is never used to open a file.
func (c *OfficeConverter) ConvertNamed(ctx context.Context, src io.ReaderAt, size int64, dst io.Writer, format, filename string) ([]OfficeWarning, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if size <= 0 {
		return nil, ErrInvalidOfficeDocument
	}
	if size > maxOfficeInput {
		return nil, ErrOfficeTooLarge
	}

	format = strings.ToLower(strings.TrimPrefix(format, "."))
	if format != "docx" && format != "xlsx" && format != "pptx" && format != "xls" && format != "doc" && format != "ppt" {
		return nil, ErrUnsupportedOffice
	}
	var legacyWorkbook *legacyxls.Workbook
	if format == "xls" || format == "doc" || format == "ppt" {
		content, err := io.ReadAll(contextReader{ctx, io.NewSectionReader(src, 0, size)})
		if err != nil {
			return nil, err
		}
		if format == "doc" || format == "ppt" {
			return c.convertLegacyDocument(ctx, content, dst, format, filename)
		}
		legacyWorkbook, err = legacyxls.Convert(ctx, content)
		if err != nil {
			return nil, err
		}
		size = int64(legacyWorkbook.Cells.Len())
		src = bytes.NewReader(legacyWorkbook.Cells.Bytes())
		format = "xlsx"
	}
	files, err := checkedArchive(src, size)
	if err != nil {
		return nil, err
	}
	warnings := make(map[OfficeWarning]bool)
	switch format {
	case "docx":
		if files["word/document.xml"] == nil {
			return nil, ErrInvalidOfficeDocument
		}
		err = renderDOCX(ctx, src, size, files, dst, c.font, c.fontPath, c.fontFallback, c.fontFallbackPath, warnings)
	case "xlsx":
		filename = path.Base(strings.ReplaceAll(filename, "\\", "/"))
		if filename == "." || filename == "/" || filename == ".." {
			filename = ""
		}
		err = c.renderXLSX(ctx, src, size, files, "", filename, dst, warnings, legacyWorkbook)
	case "pptx":
		err = c.renderPPTX(ctx, src, size, files, dst, warnings)
	}
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var result []OfficeWarning
	for _, warning := range []OfficeWarning{OfficeLayoutChanged, OfficeMissingFormulaResult, OfficeExternalImages, OfficeMissingGlyphs} {
		if warnings[warning] {
			result = append(result, warning)
		}
	}
	return result, nil
}
