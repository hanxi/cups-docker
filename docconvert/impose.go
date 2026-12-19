package docconvert

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

var ErrUnsupportedPrintAppearance = errors.New("PDF requires print appearance preparation")

// PDFPlacement fits a one-based source page into a rectangle in PDF points.
// Source is zero-based, and X and Y measure from the sheet's upper left.
type PDFPlacement struct {
	Source, Page        int
	X, Y, Width, Height float64
}

// PDFSheet contains the printable artwork in paint order.
type PDFSheet struct {
	Width, Height float64
	Pages         []PDFPlacement
	CutLine       *PDFCutLine
}

// PDFCutLine marks a horizontal cut in PDF points from the upper left.
type PDFCutLine struct{ Left, Right, Y float64 }

// PDFPageCount reads the page tree using the same PDF reader as imposition.
func PDFPageCount(ctx context.Context, src io.ReadSeeker) (int, error) {
	return api.PageCount(ctx, src, impositionConfig())
}

func impositionConfig() *model.Configuration {
	conf := model.NewStatelessConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	conf.CreateBookmarks = false
	conf.WriteObjectStream = false
	conf.WriteXRefStream = false
	return conf
}

// ImposePDF builds print sheets from source page artwork and printable
// annotation appearances. It copies vector graphics and text as PDF forms.
func ImposePDF(ctx context.Context, sources []io.ReadSeeker, sheets []PDFSheet, dst io.Writer) error {
	if len(sources) == 0 || len(sheets) == 0 || len(sources) > 1000 || len(sheets) > 1000 {
		return errors.New("invalid imposition source or sheet count")
	}
	for _, sheet := range sheets {
		if err := validatePDFSheet(sheet); err != nil {
			return err
		}
	}
	conf := impositionConfig()
	pages, err := pdfcpu.CreateContextWithXRefTable(conf, &types.Dim{Width: sheets[0].Width, Height: sheets[0].Height})
	if err != nil {
		return err
	}
	imported, err := loadImpositionSources(ctx, pages, sources, conf)
	if err != nil {
		return err
	}
	rootRef, err := pages.Pages()
	if err != nil {
		return err
	}
	root, err := pages.DereferenceDict(*rootRef)
	if err != nil {
		return err
	}
	for index, sheet := range sheets {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := imposeSheet(ctx, pages, &sheet, imported, root, rootRef); err != nil {
			return fmt.Errorf("print sheet %d: %w", index+1, err)
		}
	}
	pages.PageCount = len(sheets)
	return api.WriteContext(ctx, pages, contextWriter{ctx, dst})
}

func validatePDFSheet(sheet PDFSheet) error {
	if !(sheet.Width > 0 && sheet.Height > 0 && sheet.Width <= 14400 && sheet.Height <= 14400) || len(sheet.Pages) == 0 || len(sheet.Pages) > 64 {
		return errors.New("invalid print sheet dimensions or placement count")
	}
	for _, p := range sheet.Pages {
		if !(p.X >= 0 && p.Y >= 0 && p.Width > 0 && p.Height > 0 && p.X+p.Width <= sheet.Width && p.Y+p.Height <= sheet.Height) {
			return errors.New("PDF page placement is outside its print sheet")
		}
	}
	if line := sheet.CutLine; line != nil {
		if !(line.Left >= 0 && line.Right <= sheet.Width && line.Right > line.Left && line.Y >= 0 && line.Y <= sheet.Height) {
			return errors.New("cut line is outside its print sheet")
		}
	}
	return nil
}

type impositionSource struct {
	document *model.Context
	copied   map[types.IndirectRef]types.IndirectRef
	forms    map[int]pdfPrintForm
}

func loadImpositionSources(ctx context.Context, dest *model.Context, sources []io.ReadSeeker, conf *model.Configuration) ([]impositionSource, error) {
	imported := make([]impositionSource, 0, len(sources))
	for index, src := range sources {
		if src == nil {
			return nil, errors.New("missing imposition source")
		}
		document, err := api.ReadAndValidate(ctx, src, conf)
		if err != nil {
			return nil, fmt.Errorf("read source PDF %d: %w", index+1, err)
		}
		catalog, err := document.Catalog()
		if err != nil {
			return nil, err
		}
		if catalog["OCProperties"] != nil {
			return nil, fmt.Errorf("source PDF %d has optional content layers: %w", index+1, ErrUnsupportedPrintAppearance)
		}
		if document.XRefTable.Version() == model.V20 {
			version := model.V20
			dest.HeaderVersion = &version
		}
		imported = append(imported, impositionSource{document: document, copied: make(map[types.IndirectRef]types.IndirectRef), forms: make(map[int]pdfPrintForm)})
	}
	return imported, nil
}

func imposeSheet(ctx context.Context, document *model.Context, sheet *PDFSheet, sources []impositionSource, pagesRoot types.Dict, rootRef *types.IndirectRef) error {
	var content bytes.Buffer
	xObjects := types.NewDict()
	for index, p := range sheet.Pages {
		if p.Source < 0 || p.Source >= len(sources) {
			return errors.New("imposed source does not exist")
		}
		source := &sources[p.Source]
		if p.Page < 1 || p.Page > source.document.PageCount {
			return errors.New("imposed source page does not exist")
		}
		form, ok := source.forms[p.Page]
		if !ok {
			var err error
			form, err = source.form(ctx, document, p.Page)
			if err != nil {
				return fmt.Errorf("source %d page %d: %w", p.Source+1, p.Page, err)
			}
			source.forms[p.Page] = form
		}
		name := fmt.Sprintf("P%d", index+1)
		xObjects.Insert(name, form.ref)
		scale := min(p.Width/form.width, p.Height/form.height)
		x := p.X + (p.Width-form.width*scale)/2
		y := sheet.Height - p.Y - (p.Height+form.height*scale)/2
		fmt.Fprintf(&content, "q %.9f 0 0 %.9f %.9f %.9f cm /%s Do Q\n", scale, scale, x, y, name)
	}
	if line := sheet.CutLine; line != nil {
		y := sheet.Height - line.Y
		fmt.Fprintf(&content, "q 0.705882 G %.6f w [%.6f %.6f] 0 d %.8f %.8f m %.8f %.8f l S Q\n",
			.3*72/25.4, 3.*72/25.4, 2.*72/25.4, line.Left, y, line.Right, y)
	}
	stream, err := newPDFContentStream(document, content.String())
	if err != nil {
		return err
	}
	page := types.Dict{
		"Type": types.Name("Page"), "Parent": *rootRef,
		"MediaBox": types.NewNumberArray(0, 0, sheet.Width, sheet.Height),
		"Contents": *stream, "Resources": types.Dict{"XObject": xObjects},
	}
	ref, err := document.IndRefForNewObject(page)
	if err != nil {
		return err
	}
	return model.AppendPageTree(ref, 1, pagesRoot)
}

type pdfPrintForm struct {
	ref           types.IndirectRef
	width, height float64
}

func (s *impositionSource) form(ctx context.Context, dest *model.Context, page int) (pdfPrintForm, error) {
	form, err := sourcePrintForm(ctx, s.document, page)
	if err != nil {
		return pdfPrintForm{}, err
	}
	ref, err := s.copyObject(ctx, dest, form.ref, 0)
	if err != nil {
		return pdfPrintForm{}, err
	}
	form.ref = ref.(types.IndirectRef)
	return form, nil
}

// copyObject imports only the resources reachable from the print form. In
// particular, the original document catalog and actions stay in the source.
func (s *impositionSource) copyObject(ctx context.Context, dest *model.Context, obj types.Object, depth int) (types.Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if depth > 128 {
		return nil, errors.New("print form resource nesting limit exceeded")
	}
	switch value := obj.(type) {
	case types.IndirectRef:
		if ref, ok := s.copied[value]; ok {
			return ref, nil
		}
		original, err := s.document.Dereference(value)
		if err != nil || original == nil {
			return nil, err
		}
		ref, err := dest.IndRefForNewObject(types.NewDict())
		if err != nil {
			return nil, err
		}
		s.copied[value] = *ref
		cloned, err := s.copyObject(ctx, dest, original, depth+1)
		if err != nil {
			return nil, err
		}
		dest.Table[ref.ObjectNumber.Value()].Object = cloned
		return *ref, nil
	case types.StreamDict:
		dict, err := s.copyObject(ctx, dest, value.Dict, depth+1)
		if err != nil {
			return nil, err
		}
		value.Dict = dict.(types.Dict)
		return value, nil
	case types.Dict:
		cloned := types.NewDict()
		for name, entry := range value {
			item, err := s.copyObject(ctx, dest, entry, depth+1)
			if err != nil {
				return nil, err
			}
			cloned[name] = item
		}
		return cloned, nil
	case types.Array:
		cloned := make(types.Array, len(value))
		for i, entry := range value {
			item, err := s.copyObject(ctx, dest, entry, depth+1)
			if err != nil {
				return nil, err
			}
			cloned[i] = item
		}
		return cloned, nil
	default:
		return value, nil
	}
}

func sourcePrintForm(ctx context.Context, document *model.Context, page int) (pdfPrintForm, error) {
	dict, _, attrs, err := document.PageDict(ctx, page, false)
	if err != nil {
		return pdfPrintForm{}, err
	}
	box := attrs.MediaBox
	if box == nil {
		return pdfPrintForm{}, errors.New("PDF page has no media box")
	}
	if c := attrs.CropBox; c != nil {
		box = types.NewRectangle(max(box.LL.X, c.LL.X), max(box.LL.Y, c.LL.Y), min(box.UR.X, c.UR.X), min(box.UR.Y, c.UR.Y))
	}
	w, h := box.Width(), box.Height()
	if !(w > 0 && h > 0 && w <= 14400 && h <= 14400 && math.Abs(box.LL.X) <= 1e8 && math.Abs(box.LL.Y) <= 1e8) {
		return pdfPrintForm{}, errors.New("invalid visible PDF page box")
	}
	// The form's BBox clips in original page coordinates. Its matrix puts
	// that clipped area at the origin and materializes the page rotation.
	matrix := types.NewNumberArray(1, 0, 0, 1, -box.LL.X, -box.LL.Y)
	switch ((attrs.Rotate % 360) + 360) % 360 {
	case 90:
		matrix = types.NewNumberArray(0, -1, 1, 0, -box.LL.Y, box.UR.X)
		w, h = h, w
	case 180:
		matrix = types.NewNumberArray(-1, 0, 0, -1, box.UR.X, box.UR.Y)
	case 270:
		matrix = types.NewNumberArray(0, 1, -1, 0, box.UR.Y, -box.LL.X)
		w, h = h, w
	case 0:
	default:
		return pdfPrintForm{}, errors.New("invalid PDF page rotation")
	}
	art, err := document.PageContent(dict, page)
	if err != nil && !errors.Is(err, model.ErrNoContent) {
		return pdfPrintForm{}, err
	}
	resources := types.NewDict()
	for name, obj := range attrs.Resources {
		resources[name] = obj
	}
	var content bytes.Buffer
	content.WriteString("q\n")
	content.Write(art)
	content.WriteString("\nQ\n")
	if err := appendPrintableAnnotations(ctx, document, dict, resources, &content); err != nil {
		return pdfPrintForm{}, err
	}
	form, err := document.NewStreamDictForBuf(content.Bytes())
	if err != nil {
		return pdfPrintForm{}, err
	}
	form.Update("Type", types.Name("XObject"))
	form.Update("Subtype", types.Name("Form"))
	form.Update("BBox", box.Array())
	form.Update("Matrix", matrix)
	form.Update("Resources", resources)
	if group := dict["Group"]; group != nil {
		form.Update("Group", group)
	}
	if err := form.Encode(); err != nil {
		return pdfPrintForm{}, err
	}
	ref, err := document.IndRefForNewObject(*form)
	if err != nil {
		return pdfPrintForm{}, err
	}
	return pdfPrintForm{ref: *ref, width: w, height: h}, nil
}
