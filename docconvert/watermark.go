package docconvert

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"github.com/phpdave11/gofpdf"
)

// WatermarkPDF stamps translucent text over every page while preserving the
// existing PDF contents as text and artwork. The caller supplies the font.
func WatermarkPDF(ctx context.Context, src io.ReadSeeker, dst io.Writer, text string, font []byte) error {
	if text == "" {
		_, err := io.Copy(contextWriter{ctx, dst}, contextReader{ctx, src})
		return err
	}
	if len(font) == 0 {
		return errors.New("watermark font is missing")
	}
	conf := model.NewStatelessConfiguration()
	conf.Cmd = model.ADDWATERMARKS
	conf.ValidationMode = model.ValidationRelaxed
	conf.OptimizeDuplicateContentStreams = false
	document, err := api.ReadValidateAndOptimize(ctx, src, conf, nil)
	if err != nil {
		return err
	}
	if document.SignatureExist {
		return errors.New("watermarking the PDF would invalidate its signature")
	}
	var overlay bytes.Buffer
	if err := writeWatermark(&overlay, text, font); err != nil {
		return err
	}
	wm, err := api.PDFWatermarkForReadSeeker(ctx, bytes.NewReader(overlay.Bytes()), 1, "scalefactor:1 rel, opacity:1", true, false, types.POINTS)
	if err != nil {
		return err
	}
	pages, err := api.PagesForSelection(document.PageCount, nil, true)
	if err != nil {
		return err
	}
	if err := api.WatermarkContext(ctx, document, pages, wm); err != nil {
		return err
	}
	return api.WriteContext(ctx, document, contextWriter{ctx, dst})
}

func writeWatermark(output io.Writer, text string, font []byte) error {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0)
	pdf.AddPage()

	pdf.AddUTF8FontFromBytes("NotoSansSC", "", font)
	pdf.SetFont("NotoSansSC", "", 28)
	if pdf.Err() {
		return pdf.Error()
	}

	pdf.SetTextColor(180, 180, 180)
	pdf.SetAlpha(0.15, "")

	pageW, pageH := pdf.GetPageSize()
	textW := pdf.GetStringWidth(text)
	if textW < 10 {
		textW = 10
	}

	stepX := textW + 30
	stepY := 45.0
	diag := math.Sqrt(pageW*pageW + pageH*pageH)

	for y := -diag / 2; y < pageH+diag/2; y += stepY {
		for x := -diag / 2; x < pageW+diag/2; x += stepX {
			pdf.TransformBegin()
			pdf.TransformRotate(45, x, y)
			pdf.Text(x, y, text)
			pdf.TransformEnd()
		}
	}

	return pdf.Output(output)
}
