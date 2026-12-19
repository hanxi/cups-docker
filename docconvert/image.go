package docconvert

import (
	"context"
	"errors"
	"image/png"
	"io"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// ScanPNGToPDF embeds a scanned PNG at its physical size without resampling it.
func ScanPNGToPDF(ctx context.Context, src io.ReaderAt, size int64, dst io.Writer, dpi int) error {
	if size <= 0 || dpi <= 0 {
		return errors.New("scan image requires a positive input size and resolution")
	}
	input := io.NewSectionReader(src, 0, size)
	config, err := png.DecodeConfig(contextReader{ctx, input})
	if err != nil {
		return err
	}
	if _, err := input.Seek(0, io.SeekStart); err != nil {
		return err
	}

	pointsPerPixel := 72.0 / float64(dpi)
	options := pdfcpu.DefaultImportConfig()
	options.PageDim = &types.Dim{
		Width:  float64(config.Width) * pointsPerPixel,
		Height: float64(config.Height) * pointsPerPixel,
	}
	options.Pos = types.Center
	options.DPI = dpi
	options.Scale = 1
	options.ScaleAbs = true
	return api.ImportImages(ctx, nil, contextWriter{ctx, dst}, []io.Reader{contextReader{ctx, input}}, options, nil)
}

type contextReader struct {
	context.Context
	io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

type contextWriter struct {
	context.Context
	io.Writer
}

func (w contextWriter) Write(p []byte) (int, error) {
	if err := w.Err(); err != nil {
		return 0, err
	}
	return w.Writer.Write(p)
}
