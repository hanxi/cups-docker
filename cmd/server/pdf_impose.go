//go:build !web_lite

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/hanxi/cups-web/docconvert"
)

func isUnsupportedComposeAppearance(err error) bool {
	return errors.Is(err, docconvert.ErrUnsupportedPrintAppearance)
}

func countComposePDFPages(ctx context.Context, path string) (int, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	return docconvert.PDFPageCount(ctx, file)
}

func imposeComposePages(ctx context.Context, pages []composePage, tmpDir, target string, wMM, hMM float64, invoice bool) error {
	var sources []io.ReadSeeker
	indices := make(map[string]int)
	var files []*os.File
	defer func() {
		for _, f := range files {
			f.Close()
		}
	}()
	order := make([]docconvert.PDFPageRef, 0, len(pages))
	for i, page := range pages {
		if err := ctx.Err(); err != nil {
			return err
		}
		if page.imgPath != "" {
			// Keep the existing image downsampling and card cropping, and
			// wrap the resulting image at its own aspect ratio for fitting.
			path := filepath.Join(tmpDir, fmt.Sprintf("compose_image_%d.pdf", i))
			if err := writeComposeImagePDF(ctx, page.imgPath, path, !invoice); err != nil {
				return err
			}
			page.pdfPath, page.pageNo = path, 1
		}
		source, ok := indices[page.pdfPath]
		if !ok {
			f, err := os.Open(page.pdfPath)
			if err != nil {
				return err
			}
			files = append(files, f)
			source = len(sources)
			sources = append(sources, f)
			indices[page.pdfPath] = source
		}
		order = append(order, docconvert.PDFPageRef{Source: source, Page: page.pageNo})
	}
	sheets := docconvert.PrintCompositionSheets(order, wMM, hMM, invoice)
	file, err := os.Create(target)
	if err != nil {
		return err
	}
	imposeErr := docconvert.ImposePDF(ctx, sources, sheets, file)
	return errors.Join(imposeErr, file.Close())
}

func writeComposeImagePDF(ctx context.Context, inputPath, outputPath string, card bool) error {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return err
	}
	file, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	drawErr := docconvert.ComposeImagePDF(ctx, data, card, file)
	return errors.Join(drawErr, file.Close())
}

const invoiceSparsePageThreshold = docconvert.InvoiceSparsePageThreshold

func pdfPageTextRuneCount(path string, pageNo int) (int, error) {
	file, err := os.Open(path)
	if err != nil {
		return -1, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return -1, err
	}
	return docconvert.PDFPageTextRuneCount(file, info.Size(), pageNo)
}
