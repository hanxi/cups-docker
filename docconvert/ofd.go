package docconvert

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/zc310/ofd/pkg/reader"
)

// ConvertOFD renders all pages, retaining vector graphics and selectable text.
// Discard the destination if conversion returns an error.
func ConvertOFD(ctx context.Context, src io.ReaderAt, size int64, dst io.Writer) (int, error) {
	return ConvertOFDWithFallbackFont(ctx, src, size, dst, nil)
}

// ConvertOFDWithFallbackFont lets both native and browser renderers supply a
// font for OFD documents that reference fonts without embedding their data.
func ConvertOFDWithFallbackFont(ctx context.Context, src io.ReaderAt, size int64, dst io.Writer, font []byte) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if size <= 0 {
		return 0, errors.New("empty OFD input")
	}

	input := contextReader{ctx, io.NewSectionReader(src, 0, size)}
	doc, err := reader.Open(input)
	if err != nil {
		repaired := repairOFDMetadata(ctx, src, size)
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if len(repaired) == 0 {
			return 0, err
		}
		doc, err = reader.Open(repaired)
		if err != nil {
			return 0, err
		}
	}
	defer doc.Close()
	if len(font) != 0 {
		if err := useOFDFallback(ctx, doc, font); err != nil {
			return 0, err
		}
	}

	pages := make([]int, doc.PageCount())
	for index := range pages {
		pages[index] = index
	}
	if err := doc.RenderPDF(ctx, dst, pages, reader.RenderOptions{}); err != nil {
		return 0, err
	}
	return len(pages), nil
}

// The OFD library keeps a global registry and retains a source for every
// active reader. Serialize handoffs so another conversion cannot unregister
// the family between its registration and the reader acquiring it.
var ofdFallbackMu sync.Mutex

func useOFDFallback(ctx context.Context, doc *reader.Reader, font []byte) error {
	family := fmt.Sprintf("cups-web-print-%x", sha256.Sum256(font))
	if err := registerOFDFallback(doc, family, font); err != nil {
		return err
	}
	return useOFDKaiFallback(ctx, doc)
}

func registerOFDFallback(doc *reader.Reader, family string, font []byte) error {
	ofdFallbackMu.Lock()
	defer ofdFallbackMu.Unlock()
	if err := reader.RegisterFallbackFont(reader.FontSource{Family: family, Data: font}); err != nil {
		return err
	}
	useErr := doc.UseFallbackFont(family)
	return errors.Join(useErr, reader.UnregisterFallbackFont(family))
}
