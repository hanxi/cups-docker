package docconvert

import (
	"bytes"
	"context"
	"fmt"
	"math"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// appendPrintableAnnotations copies the selected normal appearance of each
// printable annotation into the page form. The original appearance is itself
// a form and retains its artwork, resources and transformation matrix.
func appendPrintableAnnotations(ctx context.Context, document *model.Context, page, resources types.Dict, content *bytes.Buffer) error {
	if page["Annots"] == nil {
		return nil
	}
	list, err := document.DereferenceArray(page["Annots"])
	if err != nil {
		return err
	}
	xObjects := types.NewDict()
	if obj := resources["XObject"]; obj != nil {
		dict, err := document.DereferenceDict(obj)
		if err != nil {
			return err
		}
		for k, v := range dict {
			xObjects[k] = v
		}
	}
	for i, obj := range list {
		if err := ctx.Err(); err != nil {
			return err
		}
		annot, err := document.DereferenceDict(obj)
		if err != nil {
			return err
		}
		if annot == nil {
			continue
		}
		flags := 0
		if obj := annot["F"]; obj != nil {
			f, err := document.DereferenceInteger(obj)
			if err != nil {
				return err
			}
			if f != nil {
				flags = f.Value()
			}
		}
		const print, hidden = 1 << 2, 1 << 1
		if flags&print == 0 || flags&hidden != 0 {
			continue
		}
		if annot["FixedPrint"] != nil {
			return fmt.Errorf("annotation %d: %w: fixed print geometry", i+1, ErrUnsupportedPrintAppearance)
		}
		appearance, stream, err := annotationNormalAppearance(document, annot)
		if err != nil {
			if annot["AP"] == nil && isBorderlessLink(document, annot) {
				continue
			}
			return fmt.Errorf("annotation %d: %w: %w", i+1, ErrUnsupportedPrintAppearance, err)
		}
		rect, err := pdfNumbers(document, annot["Rect"], 4)
		if err != nil {
			return err
		}
		bounds, err := pdfNumbers(document, stream.Dict["BBox"], 4)
		if err != nil {
			return err
		}
		matrix := []float64{1, 0, 0, 1, 0, 0}
		if obj := stream.Dict["Matrix"]; obj != nil {
			matrix, err = pdfNumbers(document, obj, 6)
			if err != nil {
				return err
			}
		}
		left, bottom, right, top := appearanceBounds(bounds, matrix)
		x, y := min(rect[0], rect[2]), min(rect[1], rect[3])
		width, height := math.Abs(rect[2]-rect[0]), math.Abs(rect[3]-rect[1])
		if width == 0 || height == 0 {
			continue // Empty annotation rectangle.
		}
		if !(right > left && top > bottom) {
			return fmt.Errorf("annotation %d: %w: invalid appearance bounds", i+1, ErrUnsupportedPrintAppearance)
		}
		sx, sy := width/(right-left), height/(top-bottom)
		dx, dy := x-left*sx, y-bottom*sy
		if !(sx > 0 && sy > 0 && max(sx, sy, math.Abs(dx), math.Abs(dy)) <= 1e12) {
			return fmt.Errorf("annotation %d: %w: appearance transform exceeds bounds", i+1, ErrUnsupportedPrintAppearance)
		}
		name := fmt.Sprintf("PrintAnnot%d", i+1)
		for xObjects[name] != nil {
			name += "_"
		}
		xObjects[name] = appearance
		fmt.Fprintf(content, "q %.8f 0 0 %.8f %.8f %.8f cm /%s Do Q\n", sx, sy, dx, dy, name)
	}
	if len(xObjects) > 0 {
		resources["XObject"] = xObjects
	}
	return nil
}

// A link with an explicitly disabled border and without an appearance is
// an interactive hotspot and contributes no artwork to a print copy.
func isBorderlessLink(document *model.Context, annot types.Dict) bool {
	subtype, err := document.Dereference(annot["Subtype"])
	if err != nil || subtype != types.Name("Link") {
		return false
	}
	if bs := annot["BS"]; bs != nil {
		border, err := document.DereferenceDict(bs)
		if err != nil || border["W"] == nil {
			return false
		}
		width, err := document.DereferenceNumber(border["W"])
		return err == nil && width == 0
	}
	border, err := document.DereferenceArray(annot["Border"])
	if err != nil || len(border) < 3 {
		return false
	}
	width, err := document.DereferenceNumber(border[2])
	return err == nil && width == 0
}

func annotationNormalAppearance(document *model.Context, annot types.Dict) (types.Object, types.StreamDict, error) {
	ap, err := document.DereferenceDict(annot["AP"])
	if err != nil {
		return nil, types.StreamDict{}, err
	}
	normal := ap["N"]
	object, err := document.Dereference(normal)
	if err != nil {
		return nil, types.StreamDict{}, err
	}
	if states, ok := object.(types.Dict); ok {
		state, err := document.Dereference(annot["AS"])
		if err != nil {
			return nil, types.StreamDict{}, err
		}
		if name, ok := state.(types.Name); ok {
			normal = states[name.Value()]
		} else if len(states) == 1 {
			for _, ref := range states {
				normal = ref
			}
		} else {
			return nil, types.StreamDict{}, fmt.Errorf("appearance state is unspecified")
		}
		object, err = document.Dereference(normal)
		if err != nil {
			return nil, types.StreamDict{}, err
		}
	}
	stream, ok := object.(types.StreamDict)
	if !ok {
		return nil, types.StreamDict{}, fmt.Errorf("normal appearance is missing")
	}
	// Resource XObjects must be indirect streams.
	if _, ok := normal.(types.IndirectRef); !ok {
		ref, err := document.IndRefForNewObject(stream)
		if err != nil {
			return nil, types.StreamDict{}, err
		}
		normal = *ref
	}
	return normal, stream, nil
}

func pdfNumbers(document *model.Context, array types.Object, want int) ([]float64, error) {
	values, err := document.DereferenceArray(array)
	if err != nil {
		return nil, err
	}
	if len(values) != want {
		return nil, fmt.Errorf("PDF array has %d values, expected %d", len(values), want)
	}
	numbers := make([]float64, len(values))
	for i, obj := range values {
		value, err := document.DereferenceNumber(obj)
		if err != nil {
			return nil, err
		}
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, fmt.Errorf("non-finite PDF geometry")
		}
		numbers[i] = value
	}
	return numbers, nil
}

func appearanceBounds(box, m []float64) (left, bottom, right, top float64) {
	left, bottom, right, top = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, x := range []float64{box[0], box[2]} {
		for _, y := range []float64{box[1], box[3]} {
			px, py := x*m[0]+y*m[2]+m[4], x*m[1]+y*m[3]+m[5]
			left, bottom, right, top = min(left, px), min(bottom, py), max(right, px), max(top, py)
		}
	}
	return
}
