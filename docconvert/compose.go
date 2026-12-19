package docconvert

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	"io"
	"unicode"

	"github.com/signintech/gopdf"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
	rscpdf "rsc.io/pdf"
)

const InvoiceSparsePageThreshold = 30

type PDFPageRef struct{ Source, Page int }

// PrintCompositionSheets lays out invoices or both sides of an identity card.
func PrintCompositionSheets(order []PDFPageRef, wMM, hMM float64, invoice bool) []PDFSheet {
	const ptPerMM = 72 / 25.4
	const margin = 10.0
	sheets := make([]PDFSheet, 0, (len(order)+1)/2)
	for i, page := range order {
		if i%2 == 0 {
			sheet := PDFSheet{Width: wMM * ptPerMM, Height: hMM * ptPerMM}
			if invoice {
				sheet.CutLine = &PDFCutLine{Left: margin * ptPerMM, Right: (wMM - margin) * ptPerMM, Y: hMM / 2 * ptPerMM}
			}
			sheets = append(sheets, sheet)
		}
		x, y, w, h := margin, margin, wMM-2*margin, hMM/2-2*margin
		if !invoice {
			w, h = 85.6, 54
			x, y = (wMM-w)/2, (hMM/2-h)/2
		}
		y += float64(i%2) * hMM / 2
		sheet := &sheets[len(sheets)-1]
		sheet.Pages = append(sheet.Pages, PDFPlacement{Source: page.Source, Page: page.Page, X: x * ptPerMM, Y: y * ptPerMM, Width: w * ptPerMM, Height: h * ptPerMM})
	}
	return sheets
}

// PDFPageTextRuneCount counts non-whitespace runes for invoice appendix
// detection. A parser failure leaves the page's text length unknown.
func PDFPageTextRuneCount(source io.ReaderAt, length int64, pageNo int) (n int, err error) {
	defer func() {
		if r := recover(); r != nil {
			n, err = -1, fmt.Errorf("cannot extract PDF page text: %v", r)
		}
	}()
	document, err := rscpdf.NewReader(source, length)
	if err != nil {
		return -1, err
	}
	return pdfTextRuneCount(document, pageNo)
}

func pdfTextRuneCount(document *rscpdf.Reader, pageNo int) (n int, err error) {
	defer func() {
		if r := recover(); r != nil {
			n, err = -1, fmt.Errorf("cannot extract PDF page text: %v", r)
		}
	}()
	if pageNo < 1 || pageNo > document.NumPage() {
		return -1, fmt.Errorf("page %d out of range", pageNo)
	}
	page := document.Page(pageNo)
	if page.V.IsNull() {
		return -1, fmt.Errorf("page %d is null", pageNo)
	}
	for _, text := range page.Content().Text {
		for _, r := range text.S {
			if !unicode.IsSpace(r) {
				n++
			}
		}
	}
	return n, nil
}

// CompositionInput contains PDF bytes, an image, or an original OFD/Office file.
type CompositionInput struct {
	Format   string
	Data     []byte
	Filename string // Optional original file name for printed Office fields.
}

// ComposeDocuments prepares input documents in memory and produces print
// sheets. It reports Office layout changes for review before printing.
func (c *OfficeConverter) ComposeDocuments(ctx context.Context, inputs []CompositionInput, mode, paper string, dst io.Writer) (bool, error) {
	invoice := mode == "invoice"
	if (!invoice && mode != "id_card") || len(inputs) == 0 || len(inputs) > 100 || (!invoice && len(inputs) != 2) {
		return false, errors.New("invalid print composition inputs")
	}
	w, h := 210.0, 297.0
	if !invoice && paper == "A5" {
		w, h = 148, 210
	}
	var readers []io.ReadSeeker
	var order []PDFPageRef
	layoutChanged := false
	for i, input := range inputs {
		data, changed, err := c.composeSourcePDF(ctx, input, !invoice)
		if err != nil {
			return false, fmt.Errorf("source %d: %w", i+1, err)
		}
		layoutChanged = layoutChanged || changed
		reader := bytes.NewReader(data)
		count, err := PDFPageCount(ctx, reader)
		if err != nil {
			return false, fmt.Errorf("source %d: %w", i+1, err)
		}
		if count < 1 || count > 1000 {
			return false, errors.New("PDF imposition supports 1 to 1000 pages per input")
		}
		_, _ = reader.Seek(0, io.SeekStart)
		readers = append(readers, reader)
		if !invoice {
			// Each side of an identity card uses one page from its own file.
			order = append(order, PDFPageRef{Source: i, Page: 1})
			continue
		}
		textDocument := openPDFText(reader, int64(len(data)))
		for page := 1; page <= count; page++ {
			if err := ctx.Err(); err != nil {
				return false, err
			}
			if page > 1 && textDocument != nil {
				n, err := pdfTextRuneCount(textDocument, page)
				if err == nil && n < InvoiceSparsePageThreshold {
					continue
				}
			}
			order = append(order, PDFPageRef{Source: i, Page: page})
		}
	}
	return layoutChanged, ImposePDF(ctx, readers, PrintCompositionSheets(order, w, h, invoice), dst)
}

func openPDFText(reader io.ReaderAt, size int64) (result *rscpdf.Reader) {
	defer func() {
		if recover() != nil {
			result = nil
		}
	}()
	result, _ = rscpdf.NewReader(reader, size)
	return result
}

func (c *OfficeConverter) composeSourcePDF(ctx context.Context, input CompositionInput, card bool) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if len(input.Data) == 0 || len(input.Data) > 64<<20 {
		return nil, false, ErrOfficeTooLarge
	}
	var output bytes.Buffer
	reader := bytes.NewReader(input.Data)
	switch input.Format {
	case "pdf":
		return input.Data, false, nil
	case "ofd":
		_, err := ConvertOFDWithFallbackFont(ctx, reader, int64(len(input.Data)), &output, c.font)
		return output.Bytes(), false, err
	case "image":
		err := ComposeImagePDF(ctx, input.Data, card, &output)
		return output.Bytes(), false, err
	case "doc", "docx", "xls", "xlsx", "ppt", "pptx":
		warnings, err := c.ConvertNamed(ctx, reader, int64(len(input.Data)), &output, input.Format, input.Filename)
		if err != nil {
			return nil, false, err
		}
		for _, warning := range warnings {
			if warning != OfficeLayoutChanged {
				return nil, false, fmt.Errorf("Office conversion requires review: %s", warning)
			}
		}
		return output.Bytes(), len(warnings) > 0, nil
	default:
		return nil, false, errors.New("unsupported print composition format")
	}
}

// ComposeImagePDF places an image on a source page at its aspect ratio.
func ComposeImagePDF(ctx context.Context, data []byte, card bool, output io.Writer) error {
	img, err := decodeLocalImage(data)
	if err != nil {
		return err
	}
	if card {
		bounds := CardCropBounds(img.Image)
		if bounds != img.Bounds() {
			cropped := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
			draw.Draw(cropped, cropped.Bounds(), img.Image, bounds.Min, draw.Src)
			img = localImage{Image: cropped}
		}
	}
	w, h := float64(img.Bounds().Dx()), float64(img.Bounds().Dy())
	scale := min(1, 14400/max(w, h))
	size := gopdf.Rect{W: w * scale, H: h * scale}
	l := &layout{ctx: ctx, width: size.W, height: size.H}
	l.pdf.Start(gopdf.Config{PageSize: size})
	if err := l.page(); err != nil {
		return err
	}
	if err := l.drawImage(img, 0, 0, &size); err != nil {
		return err
	}
	return l.write(output)
}
