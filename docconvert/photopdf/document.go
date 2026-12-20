// Package photopdf lays out photos for native and browser printing.
package photopdf

import (
	"fmt"
	"image"
	"io"
	"math"
	"strconv"

	"github.com/phpdave11/gofpdf"
)

const (
	MarginMM   = 10.0
	FillMarker = "cups-web:photo-layout:fill:v1"
)

type Options struct {
	WidthMM, HeightMM float64
	Orientation       string
	PerPage           int
	Borderless, Fill  bool
	Font              []byte
}

type Document struct {
	pdf        *gofpdf.Fpdf
	options    Options
	cols, rows int
	count      int
	fontLoaded bool
}

func New(options Options) (*Document, error) {
	w, h := options.WidthMM, options.HeightMM
	if !(w > 0 && h > 0) || math.IsInf(w, 0) || math.IsInf(h, 0) {
		return nil, fmt.Errorf("invalid photo paper size")
	}
	size := gofpdf.SizeType{Wd: min(w, h), Ht: max(w, h)}
	options.WidthMM, options.HeightMM = size.Wd, size.Ht
	orientation := "P"
	if options.Orientation == "landscape" {
		orientation = "L"
	}
	pdf := gofpdf.NewCustom(&gofpdf.InitType{UnitStr: "mm", Size: size, OrientationStr: orientation})
	if options.Fill {
		pdf.SetKeywords(FillMarker, false)
	}
	margin := MarginMM
	if options.Borderless {
		margin = 0
	}
	pdf.SetMargins(margin, margin, margin)
	pdf.SetAutoPageBreak(false, margin)
	cols, rows := grid(options.PerPage)
	return &Document{pdf: pdf, options: options, cols: cols, rows: rows}, pdf.Error()
}

// Add embeds an encoded JPEG, PNG or GIF and places the selected rotation on
// the current page. The caller can release the image after Add returns.
func (d *Document) Add(source io.Reader, cfg image.Config, format string, rotation int, date string) error {
	pdf := d.pdf
	name := "photo-" + strconv.Itoa(d.count)
	opts := gofpdf.ImageOptions{ReadDpi: true, AllowNegativePosition: true, ImageType: format}
	pdf.RegisterImageOptionsReader(name, opts, source)
	if pdf.Err() {
		return pdf.Error()
	}
	rotation = ((rotation % 360) + 360) % 360
	turned := rotation == 90 || rotation == 270
	photoW, photoH := float64(cfg.Width), float64(cfg.Height)
	if turned {
		photoW, photoH = photoH, photoW
	}
	slots := d.cols * d.rows
	slot := d.count % slots
	if slot == 0 {
		if d.options.Orientation == "auto" && slots == 1 && photoW > photoH {
			pdf.AddPageFormat("L", gofpdf.SizeType{Wd: d.options.WidthMM, Ht: d.options.HeightMM})
		} else {
			pdf.AddPage()
		}
	}

	pageW, pageH := pdf.GetPageSize()
	margin, _, _, _ := pdf.GetMargins()
	const gap = 4.0
	slotW := (pageW - 2*margin - float64(d.cols-1)*gap) / float64(d.cols)
	slotH := (pageH - 2*margin - float64(d.rows-1)*gap) / float64(d.rows)
	x := margin + float64(slot%d.cols)*(slotW+gap)
	y := margin + float64(slot/d.cols)*(slotH+gap)
	if slotW <= 0 || slotH <= 0 || photoW <= 0 || photoH <= 0 {
		return fmt.Errorf("invalid image content area")
	}
	scale := min(slotW/photoW, slotH/photoH)
	if d.options.Fill {
		scale = max(slotW/photoW, slotH/photoH)
		pdf.ClipRect(x, y, slotW, slotH, false)
	}
	w, h := photoW*scale, photoH*scale
	ix, iy := x+(slotW-w)/2, y+(slotH-h)/2
	if rotation == 0 {
		pdf.ImageOptions(name, ix, iy, w, h, false, opts, 0, "")
	} else {
		iw, ih := w, h
		if turned {
			iw, ih = h, w
		}
		cx, cy := ix+w/2, iy+h/2
		pdf.TransformBegin()
		pdf.TransformRotate(-float64(rotation), cx, cy)
		pdf.ImageOptions(name, cx-iw/2, cy-ih/2, iw, ih, false, opts, 0, "")
		pdf.TransformEnd()
	}
	if d.options.Fill {
		pdf.ClipEnd()
		d.drawDate(date, x, y, slotW, slotH)
	} else {
		d.drawDate(date, ix, iy, w, h)
	}
	d.count++
	return pdf.Error()
}

func (d *Document) Output(output io.Writer) error {
	if d.count == 0 {
		return fmt.Errorf("no photos provided")
	}
	return d.pdf.Output(output)
}

func grid(perPage int) (cols, rows int) {
	switch perPage {
	case 2:
		return 1, 2
	case 4:
		return 2, 2
	case 6:
		return 2, 3
	case 9:
		return 3, 3
	default:
		return 1, 1
	}
}
