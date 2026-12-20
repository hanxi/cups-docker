package docconvert

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"github.com/phpdave11/gofpdf"
)

// ReverseEvenPDF copies even pages in reverse order for manual duplex.
// With an odd source page count it starts with a blank sheet back. Width
// and height specify the blank sheet in millimeters.
func ReverseEvenPDF(ctx context.Context, src io.ReadSeeker, dst io.Writer, width, height float64) error {
	if !(width > 0 && height > 0) || math.IsInf(width, 0) || math.IsInf(height, 0) {
		return errors.New("invalid paper size for reverse page order")
	}
	conf := model.NewStatelessConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	document, err := api.ReadValidateAndOptimize(ctx, src, conf, nil)
	if err != nil {
		return fmt.Errorf("read PDF for reverse page order: %w", err)
	}
	if document.SignatureExist {
		return errors.New("reordering the PDF would invalidate its signature")
	}
	if document.PageCount < 1 {
		return errors.New("PDF contains no pages")
	}
	if document.PageCount == 1 {
		blank := gofpdf.NewCustom(&gofpdf.InitType{UnitStr: "mm", Size: gofpdf.SizeType{Wd: width, Ht: height}})
		blank.AddPage()
		return blank.Output(contextWriter{ctx, dst})
	}
	pages := make([]int, 0, document.PageCount/2)
	for page := document.PageCount &^ 1; page >= 2; page -= 2 {
		pages = append(pages, page)
	}
	result, err := pdfcpu.ExtractPages(ctx, document, pages, false)
	if err != nil {
		return fmt.Errorf("copy even PDF pages: %w", err)
	}
	if document.PageCount%2 != 0 {
		dimensions := &types.Dim{Width: width * 72 / 25.4, Height: height * 72 / 25.4}
		if err := result.InsertBlankPages(ctx, types.IntSet{1: true}, dimensions, true); err != nil {
			return fmt.Errorf("insert blank PDF page: %w", err)
		}
		result.PageCount++
	}
	return api.WriteContext(ctx, result, contextWriter{ctx, dst})
}
