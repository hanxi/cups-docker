//go:build !web_lite

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/hanxi/docconvert"
)

const webLite = false

func convertOFDWithGo(ctx context.Context, inputPath, outputPath string) error {
	input, err := os.Open(inputPath)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}

	output, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	_, convertErr := docconvert.ConvertOFDWithFallbackFont(ctx, input, info.Size(), output, printFontBytes())
	return errors.Join(convertErr, output.Close())
}

func writeScanPDF(ctx context.Context, pngPaths []string, pdfPath string, dpi int) error {
	inputs := make([]io.ReadSeeker, 0, len(pngPaths))
	for _, path := range pngPaths {
		if err := ctx.Err(); err != nil {
			return err
		}
		input, err := os.Open(path)
		if err != nil {
			return err
		}
		defer input.Close()
		inputs = append(inputs, input)
	}
	output, err := os.Create(pdfPath)
	if err != nil {
		return err
	}
	convertErr := docconvert.ScanPNGsToPDF(ctx, inputs, output, dpi)
	if err := errors.Join(convertErr, output.Close()); err != nil {
		return fmt.Errorf("合成扫描 PDF 失败: %w", err)
	}
	return nil
}

func renderPDFPageWithGo(ctx context.Context, path string, page int) ([]byte, int, error) {
	input, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer input.Close()
	fi, err := input.Stat()
	if err != nil {
		return nil, 0, err
	}
	var png bytes.Buffer
	pages, err := docconvert.RenderPDFPagePNG(ctx, input, fi.Size(), &png, page, previewRenderDPI)
	if err != nil {
		return nil, pages, err
	}
	return png.Bytes(), pages, nil
}

// convertOfficeWithGo converts an Office document and reports the font
// families the document declared but no resolver could supply. A PDF is
// produced either way — the renderer falls back to its own faces — so the
// caller can show the user what to install instead of refusing to print.
func convertOfficeWithGo(ctx context.Context, inputPath, outputPath, format, filename string) ([]string, error) {
	input, err := os.Open(inputPath)
	if err != nil {
		return nil, err
	}
	defer input.Close()

	info, err := input.Stat()
	if err != nil {
		return nil, err
	}
	output, err := os.Create(outputPath)
	if err != nil {
		return nil, err
	}
	fonts := currentFonts()
	converter := docconvert.NewOfficeConverter(fonts.regular(), "")
	if format == "docx" {
		converter.WithDOCXFonts(fonts.resolver())
	}
	warnings, missingFonts, convertErr := converter.ConvertNamedReport(ctx, input, info.Size(), output, format, filename)
	if err := errors.Join(convertErr, output.Close()); err != nil {
		return nil, err
	}
	for _, warning := range warnings {
		switch warning {
		case docconvert.OfficeLayoutChanged, docconvert.OfficeMissingGlyphs, docconvert.OfficeMissingFonts:
			// Known fidelity limits: the PDF is still printable. Missing
			// fonts reach the caller as names so the UI can offer an install.
			continue
		}
		return nil, fmt.Errorf("office conversion requires review: %s", warning)
	}
	return missingFonts, nil
}

func scalePDFWithGo(ctx context.Context, inputPath, outputPath string, percent int) error {
	input, err := os.Open(inputPath)
	if err != nil {
		return err
	}
	defer input.Close()

	output, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	scaleErr := docconvert.ScalePDF(ctx, input, output, percent)
	return errors.Join(scaleErr, output.Close())
}

func repairPDFWithGo(ctx context.Context, inputPath, outputPath string, allowFontFallback bool) error {
	input, err := os.Open(inputPath)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	output, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	var repairErr error
	if allowFontFallback {
		repairErr = docconvert.RepairPDFWithFontFallback(ctx, input, info.Size(), output, printFontBytes())
	} else {
		repairErr = docconvert.RepairPDF(ctx, input, output)
	}
	return errors.Join(repairErr, output.Close())
}
