//go:build !web_lite

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/hanxi/cups-web/docconvert"
)

func convertTextToPDF(inputPath string, orientation string, paperSize string) (string, func(), error) {
	input, err := os.Open(inputPath)
	if err != nil {
		return "", nil, err
	}
	defer input.Close()

	dir, err := os.MkdirTemp("", "convert-text-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	outputPath := filepath.Join(dir, "text.pdf")
	output, err := os.Create(outputPath)
	if err != nil {
		cleanup()
		return "", nil, err
	}

	_, size := paperSizeToGofpdf(paperSize)
	if orientation == "landscape" {
		size.Wd, size.Ht = size.Ht, size.Wd
	}
	convertErr := docconvert.ConvertTextPDF(context.Background(), input, output, notoSansSCFont, size.Wd, size.Ht)
	if err := errors.Join(convertErr, output.Close()); err != nil {
		cleanup()
		return "", nil, err
	}
	return outputPath, cleanup, nil
}
