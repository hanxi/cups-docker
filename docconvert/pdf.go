package docconvert

import (
	"bytes"
	"context"
	"fmt"
	"io"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/render"
)

// RenderPDFPagePNG renders a one-based PDF page and returns the document page count.
func RenderPDFPagePNG(ctx context.Context, src io.ReaderAt, size int64, dst io.Writer, page, dpi int) (int, error) {
	doc, err := pdf.Open(ctx, src, size)
	if err != nil {
		return 0, err
	}
	defer doc.Close()
	if page < 1 || page > doc.NumPages() {
		return doc.NumPages(), fmt.Errorf("page %d outside PDF page range", page)
	}
	p, err := doc.Page(page - 1)
	if err != nil {
		return 0, err
	}
	renderer, err := render.NewRenderer(render.Options{})
	if err != nil {
		return 0, err
	}
	options := render.PageOptions{DPI: dpi, Background: "white", MaxPixels: 16_000_000}
	if err := renderer.EncodeTo(ctx, contextWriter{ctx, dst}, p, options, "png", 0); err != nil {
		return 0, err
	}
	return doc.NumPages(), nil
}

// RenderPDFPNGPages renders the first pageCount pages of a PDF sequentially.
// PNG bytes are valid until emit returns.
func RenderPDFPNGPages(ctx context.Context, src io.ReaderAt, size int64, pageCount, dpi int, emit func(page int, data []byte) error) error {
	doc, err := pdf.Open(ctx, src, size)
	if err != nil {
		return err
	}
	defer doc.Close()
	if pageCount < 1 || pageCount > doc.NumPages() {
		return fmt.Errorf("invalid PDF render page count: %d", pageCount)
	}
	renderer, err := render.NewRenderer(render.Options{})
	if err != nil {
		return err
	}
	var output bytes.Buffer
	options := render.PageOptions{DPI: dpi, Background: "white", MaxPixels: 16_000_000}
	for i := range pageCount {
		page, err := doc.Page(i)
		if err != nil {
			return err
		}
		output.Reset()
		if err := renderer.EncodeTo(ctx, contextWriter{ctx, &output}, page, options, "png", 0); err != nil {
			return fmt.Errorf("render page %d: %w", i+1, err)
		}
		if err := emit(i+1, output.Bytes()); err != nil {
			return err
		}
	}
	return nil
}
