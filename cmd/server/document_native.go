//go:build !web_lite

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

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
	_, convertErr := docconvert.ConvertOFDWithFallbackFont(ctx, input, info.Size(), output, notoSansSCFont)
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

func convertOfficeWithGo(ctx context.Context, inputPath, outputPath, format, filename string) error {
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
	converter := docconvert.NewOfficeConverter(notoSansSCFont, "")
	if format == "docx" {
		if root, err := os.OpenRoot(fontDir); err == nil {
			defer root.Close()
			if fonts, err := documentFontCatalog(root); err == nil {
				cache := make(map[string][]byte)
				remaining := docconvert.MaxDOCXFontBytes
				converter.WithDOCXFonts(func(family, style string) []byte {
					for _, variant := range []string{style, "Regular"} {
						for _, entry := range fonts {
							if !slices.Contains(entry.Families, family) || docconvert.DOCXFontStyle(entry.Style) != variant {
								continue
							}
							if data, ok := cache[entry.Name]; ok {
								return data
							}
							if entry.Size <= int64(remaining) {
								data := readDocumentFont(root, entry.Name)
								if len(data) > 0 && len(data) <= remaining {
									remaining -= len(data)
									cache[entry.Name] = data
									return data
								}
							}
						}
						if variant == "Regular" {
							break
						}
					}
					return nil
				})
			}
		}
	}
	warnings, convertErr := converter.ConvertNamed(ctx, input, info.Size(), output, format, filename)
	if err := errors.Join(convertErr, output.Close()); err != nil {
		return err
	}
	for _, warning := range warnings {
		if warning != docconvert.OfficeLayoutChanged {
			return fmt.Errorf("office conversion requires review: %s", warning)
		}
	}
	return nil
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
		repairErr = docconvert.RepairPDFWithFontFallback(ctx, input, info.Size(), output, notoSansSCFont)
	} else {
		repairErr = docconvert.RepairPDF(ctx, input, output)
	}
	return errors.Join(repairErr, output.Close())
}
