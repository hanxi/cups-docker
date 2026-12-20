//go:build !web_lite

package main

import (
	"context"
	"errors"
	"os"

	"github.com/hanxi/cups-web/docconvert"
)

func reorderPDFForManualDuplex(ctx context.Context, inputPath, paperSize, orientation string) (string, func(), error) {
	input, err := os.Open(inputPath)
	if err != nil {
		return "", nil, err
	}
	defer input.Close()
	output, err := os.CreateTemp("", "cups-web-reorder-*.pdf")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.Remove(output.Name()) }
	_, size := paperSizeToGofpdf(paperSize)
	if orientation == "landscape" {
		size.Wd, size.Ht = size.Ht, size.Wd
	}
	prepareErr := docconvert.ReverseEvenPDF(ctx, input, output, size.Wd, size.Ht)
	if err := errors.Join(prepareErr, output.Close()); err != nil {
		cleanup()
		return "", nil, err
	}
	return output.Name(), cleanup, nil
}
