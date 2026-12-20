package docconvert

import (
	"bufio"
	"context"
	"errors"
	"io"
	"math"

	"github.com/phpdave11/gofpdf"
)

// ConvertTextPDF lays out plain text with the same pagination on the server
// and in the browser. The caller supplies the UTF-8 font and page dimensions.
func ConvertTextPDF(ctx context.Context, source io.Reader, output io.Writer, font []byte, widthMM, heightMM float64) error {
	if len(font) == 0 {
		return errors.New("text conversion font is missing")
	}
	if !(widthMM > 0 && heightMM > 0) || math.IsInf(widthMM, 0) || math.IsInf(heightMM, 0) {
		return errors.New("invalid text PDF paper size")
	}

	const margin, linesPerPage = 10.0, 60
	pdf := gofpdf.NewCustom(&gofpdf.InitType{UnitStr: "mm", Size: gofpdf.SizeType{Wd: widthMM, Ht: heightMM}})
	pdf.SetMargins(margin, margin, margin)
	pdf.SetAutoPageBreak(false, margin)
	pdf.AddPage()
	pdf.AddUTF8FontFromBytes("NotoSansSC", "", font)
	pdf.SetFont("NotoSansSC", "", 10)
	if pdf.Err() {
		return pdf.Error()
	}

	lineHeight := (heightMM - 2*margin) / linesPerPage
	if lineHeight <= 0 {
		lineHeight = 4
	}
	scanner := bufio.NewScanner(source)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	line := 0
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if line == linesPerPage {
			pdf.AddPage()
			line = 0
		}
		pdf.SetXY(margin, margin+lineHeight*float64(line))
		pdf.CellFormat(widthMM-2*margin, lineHeight, scanner.Text(), "", 0, "LM", false, 0, "")
		line++
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return pdf.Output(output)
}
