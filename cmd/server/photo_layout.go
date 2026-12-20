package main

import (
	"math"
	"os"

	"github.com/hanxi/cups-web/docconvert/photopdf"
	"github.com/phpdave11/gofpdf"
	rscpdf "rsc.io/pdf"
)

const photoFillLayoutKeyword = photopdf.FillMarker

func newPhotoPDF(orientation, paperSize string) *gofpdf.Fpdf {
	return gofpdf.NewCustom(&gofpdf.InitType{
		UnitStr: "mm", Size: portraitPhotoPaperSize(paperSize), OrientationStr: getOrientationCode(orientation),
	})
}

func portraitPhotoPaperSize(paperSize string) gofpdf.SizeType {
	_, size := paperSizeToGofpdf(paperSize)
	// Driver dimensions can be reported with the wide edge first.
	if size.Wd > size.Ht {
		size.Wd, size.Ht = size.Ht, size.Wd
	}
	return size
}

// photoPrintScaling keeps a completed photo layout from being filled/cropped a
// second time by CUPS. The marker travels with PDFs returned by /api/convert,
// including downloads later uploaded again or used for reprints/schedules.
// It is a layout hint, not an authentication or authorization mechanism.
func photoPrintScaling(path, scaling, mime, orientation, paperSize string) (effective string) {
	effective = scaling
	if scaling != "fill" || mime != "application/pdf" {
		return
	}
	// Malformed uploaded PDFs must retain the normal printing fallback.
	defer func() {
		if recover() != nil {
			effective = scaling
		}
	}()
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return
	}
	doc, err := rscpdf.NewReader(f, info.Size())
	if err != nil || doc.Trailer().Key("Info").Key("Keywords").Text() != photoFillLayoutKeyword {
		return
	}
	size := portraitPhotoPaperSize(paperSize)
	width, height := size.Wd*72/25.4, size.Ht*72/25.4
	if orientation == "landscape" {
		width, height = height, width
	}
	pages := doc.Trailer().Key("Root").Key("Pages").Key("Kids")
	if doc.NumPage() < 1 || pages.Len() != doc.NumPage() {
		return
	}
	// gofpdf emits a flat page tree. Only inspect those leaves directly, so a
	// malformed uploaded page tree cannot trap Reader.Page in a traversal cycle.
	for i := 0; i < pages.Len(); i++ {
		page := pages.Index(i)
		if page.Key("Type").Name() != "Page" {
			return
		}
		box := photoPageAttribute(page, "MediaBox")
		crop := photoPageAttribute(page, "CropBox")
		pageW, pageH := width, height
		if orientation == "auto" && matchesPhotoPageBox(box, height, width) {
			pageW, pageH = height, width
		}
		// Our photo PDFs use an unrotated page at the origin.
		// If another tool changes that geometry, leave scaling to CUPS.
		if !matchesPhotoPageBox(box, pageW, pageH) ||
			(!crop.IsNull() && !matchesPhotoPageBox(crop, pageW, pageH)) ||
			photoPageAttribute(page, "Rotate").Float64() != 0 ||
			(!page.Key("UserUnit").IsNull() && page.Key("UserUnit").Float64() != 1) {
			return
		}
	}
	return "none"
}

func matchesPhotoPageBox(box rscpdf.Value, width, height float64) bool {
	return box.Len() == 4 && box.Index(0).Float64() == 0 && box.Index(1).Float64() == 0 &&
		math.Abs(box.Index(2).Float64()-width) <= 0.05 && math.Abs(box.Index(3).Float64()-height) <= 0.05
}

func photoPageAttribute(page rscpdf.Value, key string) rscpdf.Value {
	// Bound traversal so malformed parent cycles cannot hang attribute lookup.
	for depth := 0; depth < 32 && !page.IsNull(); depth++ {
		if value := page.Key(key); !value.IsNull() {
			return value
		}
		page = page.Key("Parent")
	}
	return rscpdf.Value{}
}
