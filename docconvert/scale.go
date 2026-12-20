package docconvert

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// ScalePDF centers the page artwork at a new scale inside each existing page
// box and incorporates supplied printable annotation appearances. It
// preserves graphics and text and leaves the page rotation and dimensions intact.
func ScalePDF(ctx context.Context, src io.ReadSeeker, dst io.Writer, percent int) error {
	if percent < 10 || percent > 400 {
		return errors.New("PDF scale must be between 10 and 400 percent")
	}
	if percent == 100 {
		_, err := io.Copy(contextWriter{ctx, dst}, contextReader{ctx, src})
		return err
	}
	conf := model.NewStatelessConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	document, err := api.ReadValidateAndOptimize(ctx, src, conf, nil)
	if err != nil {
		return err
	}
	if document.SignatureExist {
		return errors.New("scaling the PDF would invalidate its signature")
	}
	if err := preparePrintPageContent(ctx, document, float64(percent)/100); err != nil {
		return fmt.Errorf("scale PDF: %w", err)
	}
	return api.WriteContext(ctx, document, contextWriter{ctx, dst})
}

// preparePrintPageContent transforms page artwork and incorporates only the
// annotations meant for print. A factor of one keeps the original scale.
func preparePrintPageContent(ctx context.Context, document *model.Context, factor float64) error {
	removedAnnotations := false
	for index := 1; index <= document.PageCount; index++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		page, _, inherited, err := document.PageDict(ctx, index, false)
		if err != nil {
			return err
		}
		if factor == 1 && page["Annots"] == nil {
			continue
		}
		box := inherited.CropBox
		if box == nil {
			box = inherited.MediaBox
		}
		if box == nil {
			return fmt.Errorf("page %d has no page box", index)
		}
		var appearances bytes.Buffer
		if page["Annots"] != nil {
			resources := types.NewDict()
			for name, object := range inherited.Resources {
				resources[name] = object
			}
			if err := appendPrintableAnnotations(ctx, document, page, resources, &appearances); err != nil {
				return fmt.Errorf("page %d: %w", index, err)
			}
			if appearances.Len() != 0 {
				page.Update("Resources", resources)
			}
			delete(page, "Annots")
			removedAnnotations = true
		}
		if err := centerPDFContent(document, page, page["Contents"], box, factor, appearances.String()); err != nil {
			return fmt.Errorf("page %d: %w", index, err)
		}
	}
	if removedAnnotations {
		catalog, err := document.Catalog()
		if err != nil {
			return err
		}
		delete(catalog, "AcroForm")
	}
	return nil
}

func centerPDFContent(document *model.Context, page types.Dict, contents types.Object, box *types.Rectangle, factor float64, appearances string) error {
	cx, cy := (box.LL.X+box.UR.X)/2, (box.LL.Y+box.UR.Y)/2
	transform := fmt.Sprintf(
		"q\n%.8f 0 0 %.8f %.8f %.8f cm\n%.8f %.8f %.8f %.8f re W n\n",
		factor, factor, cx*(1-factor), cy*(1-factor),
		box.LL.X, box.LL.Y, box.Width(), box.Height(),
	)
	if appearances == "" {
		if contents == nil {
			return nil
		}
		return wrapPDFContent(document, page, contents, transform)
	}
	if contents == nil {
		stream, err := newPDFContentStream(document, transform+appearances+"Q\n")
		if err != nil {
			return err
		}
		page.Update("Contents", *stream)
		return nil
	}
	// Isolate the input artwork's graphics state before painting annotations.
	return wrapPDFContentWithSuffix(document, page, contents, transform+"q\n", "\nQ\n"+appearances+"Q\n")
}

func wrapPDFContent(document *model.Context, page types.Dict, contents types.Object, transform string) error {
	return wrapPDFContentWithSuffix(document, page, contents, transform, "\nQ\n")
}

func wrapPDFContentWithSuffix(document *model.Context, page types.Dict, contents types.Object, prefix, suffix string) error {
	contentObject, err := document.Dereference(contents)
	if err != nil {
		return err
	}
	original, ok := contentObject.(types.Array)
	if !ok {
		if _, ok := contentObject.(types.StreamDict); !ok {
			return errors.New("invalid page content stream")
		}
		original = types.Array{contents}
	}
	before, err := newPDFContentStream(document, prefix)
	if err != nil {
		return err
	}
	wrapped := make(types.Array, 0, len(original)+2)
	wrapped = append(wrapped, *before)
	wrapped = append(wrapped, original...)
	if suffix != "" {
		after, err := newPDFContentStream(document, suffix)
		if err != nil {
			return err
		}
		wrapped = append(wrapped, *after)
	}
	page.Update("Contents", wrapped)
	return nil
}

func newPDFContentStream(document *model.Context, content string) (*types.IndirectRef, error) {
	stream, err := document.NewStreamDictForBuf([]byte(content))
	if err != nil {
		return nil, err
	}
	if err := stream.Encode(); err != nil {
		return nil, err
	}
	return document.IndRefForNewObject(*stream)
}
