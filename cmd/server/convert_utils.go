package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func validateConvertedPDF(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("output is not a non-empty regular file")
	}
	return nil
}

// convertOfficeToPDF converts modern and legacy Office documents with the
// shared pure Go document library.
func convertOfficeToPDF(ctx context.Context, inputPath, filename string) (string, func(), error) {
	path, cleanup, _, err := convertOfficeToPDFWithFonts(ctx, inputPath, filename)
	return path, cleanup, err
}

// convertOfficeToPDFWithFonts also returns the document font families the
// renderer had to substitute, so the caller can offer an install.
func convertOfficeToPDFWithFonts(ctx context.Context, inputPath, filename string) (string, func(), []string, error) {
	ext := strings.ToLower(filepath.Ext(inputPath))
	dir, err := os.MkdirTemp("", "convert-office-")
	if err != nil {
		return "", nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	target := filepath.Join(dir, "output.pdf")
	missingFonts, err := convertOfficeWithGo(ctx, inputPath, target, ext, filename)
	if err != nil {
		cleanup()
		return "", nil, nil, err
	}
	if err := validateConvertedPDF(target); err != nil {
		cleanup()
		return "", nil, nil, err
	}
	return target, cleanup, missingFonts, nil
}

func convertOFDToPDF(ctx context.Context, inputPath string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "convert-ofd-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	outPath := filepath.Join(dir, "output.pdf")
	if err := convertOFDWithGo(ctx, inputPath, outPath); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("OFD to PDF conversion failed: %w", err)
	}
	if err := validateConvertedPDF(outPath); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("OFD to PDF conversion produced invalid output: %w", err)
	}
	return outPath, cleanup, nil
}

func convertTimeoutContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, 60*time.Second)
}
