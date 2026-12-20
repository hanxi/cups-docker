//go:build !web_lite

package main

import (
	"context"
	"errors"
	"os"

	"github.com/hanxi/cups-web/docconvert"
)

func applyWatermarkToPDF(ctx context.Context, inputPath, text string) (string, func(), error) {
	input, err := os.Open(inputPath)
	if err != nil {
		return "", nil, err
	}
	defer input.Close()
	output, err := os.CreateTemp("", "cups-web-watermarked-*.pdf")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.Remove(output.Name()) }
	prepareErr := docconvert.WatermarkPDF(ctx, input, output, text, printFontBytes())
	if err := errors.Join(prepareErr, output.Close()); err != nil {
		cleanup()
		return "", nil, err
	}
	return output.Name(), cleanup, nil
}
