package docconvert

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/render"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/font"
	pdffont "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/font"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/signintech/gopdf"
)

var ErrPDFNeedsFontRepair = errors.New("PDF contains an unembedded non-standard font")

// RepairPDF rewrites the PDF structure while preserving its page content and
// font programs. A missing font program requires a separate repair step.
func RepairPDF(ctx context.Context, src io.ReadSeeker, dst io.Writer) error {
	return repairPDF(ctx, src, dst, nil, nil)
}

// RepairPDFWithCJKFallback embeds an authorized replacement TrueType font for
// unembedded Type 0 fonts that use the supported Adobe-GB1 CMaps.
// It retains PDF character codes, text positions, and advance widths.
func RepairPDFWithCJKFallback(ctx context.Context, src io.ReaderAt, size int64, dst io.Writer, fallbackFont []byte) error {
	reader := io.NewSectionReader(src, 0, size)
	return repairPDF(ctx, reader, dst, &pdfCJKFallback{input: reader, size: size, program: fallbackFont}, nil)
}

// RepairPDFWithFontFallback performs authorized font replacement with the
// supplied TrueType font for supported Adobe-GB1 fonts and Go Regular for
// missing simple fonts with an explicit WinAnsi base encoding, including
// supported glyph-name differences.
func RepairPDFWithFontFallback(ctx context.Context, src io.ReaderAt, size int64, dst io.Writer, fallbackFont []byte) error {
	reader := io.NewSectionReader(src, 0, size)
	cjk := &pdfCJKFallback{input: reader, size: size, program: fallbackFont}
	return repairPDF(ctx, reader, dst, cjk, &pdfWinAnsiFallback{})
}

func repairPDF(ctx context.Context, src io.ReadSeeker, dst io.Writer, fallback *pdfCJKFallback, winAnsi *pdfWinAnsiFallback) error {
	conf := model.NewStatelessConfiguration()
	conf.Optimize = true
	conf.WriteObjectStream = false
	conf.WriteXRefStream = false
	doc, err := api.ReadValidateAndOptimize(ctx, src, conf, nil)
	if err != nil {
		return err
	}
	if doc.SignatureExist {
		return errors.New("rewriting the PDF would invalidate its signature")
	}
	cmaps := make(map[string]embeddedCMap)
	seenFonts := make(map[int]bool)
	for _, fonts := range []map[int]*model.FontObject{doc.Optimize.FontObjects, doc.Optimize.FormFontObjects} {
		for number, object := range fonts {
			if seenFonts[number] || object == nil || object.SubType() == "Type3" || font.IsCoreFont(object.FontName) {
				continue
			}
			seenFonts[number] = true
			embedded, err := pdffont.Embedded(doc.XRefTable, object.FontDict, number)
			if err != nil {
				return err
			}
			if !embedded {
				switch {
				case fallback != nil && object.SubType() == "Type0":
					err = fallback.prepare(doc, object.FontDict)
				case winAnsi != nil && (object.SubType() == "TrueType" || object.SubType() == "Type1"):
					err = winAnsi.prepare(doc, object.FontDict)
				default:
					return fmt.Errorf("%w: %s", ErrPDFNeedsFontRepair, object.FontName)
				}
				if err != nil {
					return fmt.Errorf("%w: %s: %w", ErrPDFNeedsFontRepair, object.FontName, err)
				}
			}
			if object.SubType() == "Type0" {
				if err := embedPDFCMap(doc, object.FontDict, cmaps); err != nil {
					return fmt.Errorf("PDF font %s: %w", object.FontName, err)
				}
			}
		}
	}
	if fallback != nil && len(fallback.encodings) > 0 {
		if err := fallback.checkGlyphs(ctx, doc); err != nil {
			return fmt.Errorf("%w: %w", ErrPDFNeedsFontRepair, err)
		}
		if err := fallback.embedSubset(doc); err != nil {
			return fmt.Errorf("%w: %w", ErrPDFNeedsFontRepair, err)
		}
	}
	if winAnsi != nil && len(winAnsi.targets) > 0 {
		if err := winAnsi.embed(doc); err != nil {
			return fmt.Errorf("%w: %w", ErrPDFNeedsFontRepair, err)
		}
	}
	return api.WriteContext(ctx, doc, contextWriter{ctx, dst})
}

// RasterizePDF produces a new print document containing the rendered page
// images. Use this operation only when the caller has accepted loss of the
// original text, interactive content, and vector artwork.
func RasterizePDF(ctx context.Context, src io.ReaderAt, length int64, dst io.Writer) (int, error) {
	const maxPages = 100
	const maxPixels = 60_000_000
	doc, err := pdf.Open(ctx, src, length)
	if err != nil {
		return 0, err
	}
	defer doc.Close()
	if doc.NumPages() < 1 || doc.NumPages() > maxPages {
		return 0, fmt.Errorf("image PDF requires 1 to %d pages", maxPages)
	}
	printDoc, err := prepareRasterPrintDocument(ctx, doc, src, length)
	if err != nil {
		return 0, fmt.Errorf("prepare image PDF for print: %w", err)
	}
	if printDoc != doc {
		defer printDoc.Close()
		doc = printDoc
	}
	profile := render.ProfilePreview
	profile.Annotations = render.AnnotationNone
	renderer, err := render.NewRenderer(render.Options{Profile: profile})
	if err != nil {
		return 0, err
	}
	var output gopdf.GoPdf
	output.Start(gopdf.Config{Unit: gopdf.UnitPT})
	remainingPixels := maxPixels
	for i := 0; i < doc.NumPages(); i++ {
		page, err := doc.Page(i)
		if err != nil {
			return 0, err
		}
		if remainingPixels < 1 {
			return 0, errors.New("image PDF exceeds total pixel limit")
		}
		img, err := renderer.RenderImage(ctx, page, render.PageOptions{
			DPI: 180, Background: "white", MaxPixels: min(remainingPixels, 16_000_000),
		})
		if err != nil {
			return 0, fmt.Errorf("render page %d: %w", i+1, err)
		}
		width, height := page.Size()
		rect := &gopdf.Rect{W: width, H: height}
		output.AddPageWithOption(gopdf.PageOption{PageSize: rect})
		remainingPixels -= img.Image.Bounds().Dx() * img.Image.Bounds().Dy()
		err = output.ImageFrom(img.Image, 0, 0, rect)
		img.Release()
		if err != nil {
			return 0, err
		}
	}
	_, err = output.WriteTo(contextWriter{ctx, dst})
	return doc.NumPages(), err
}

func prepareRasterPrintDocument(ctx context.Context, source *pdf.Document, src io.ReaderAt, length int64) (*pdf.Document, error) {
	conf := model.NewStatelessConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	document, err := api.ReadContext(ctx, io.NewSectionReader(src, 0, length), conf)
	if err != nil {
		// The renderer can recover some PDFs that the PDF rewriter cannot read.
		// Keep this path available when there are no annotations to prepare.
		for i := 0; i < source.NumPages(); i++ {
			page, pageErr := source.Page(i)
			if pageErr != nil {
				return nil, pageErr
			}
			annotations, annotationErr := page.Annotations(ctx)
			if annotationErr != nil {
				return nil, annotationErr
			}
			if len(annotations) != 0 {
				return nil, err
			}
		}
		return source, nil
	}
	if err := document.EnsurePageCount(); err != nil {
		return nil, err
	}
	for i := 1; i <= document.PageCount; i++ {
		page, _, _, err := document.PageDict(ctx, i, false)
		if err != nil {
			return nil, err
		}
		if page["Annots"] == nil {
			continue
		}
		if err := preparePrintPageContent(ctx, document, 1); err != nil {
			return nil, err
		}
		var printCopy bytes.Buffer
		if err := api.WriteContext(ctx, document, contextWriter{ctx, &printCopy}); err != nil {
			return nil, err
		}
		return pdf.Open(ctx, bytes.NewReader(printCopy.Bytes()), int64(printCopy.Len()))
	}
	return source, nil
}
