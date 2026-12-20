package legacyppt

import (
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

// LineStyle describes a straight stroke. Dash lengths and band positions
// are relative to the total stroke width.
type LineStyle struct {
	Dashes     []float64
	Bands      []StrokeBand
	Start, End Arrowhead
	Horizontal bool
	Vertical   bool
	ReverseX   bool // Start at the right edge of the local bounds.
	ReverseY   bool // Start at the bottom edge of the local bounds.
}

type StrokeBand struct {
	Offset, Width float64
}

type Arrowhead struct {
	Kind          ArrowheadKind
	Width, Length float64 // Multiples of the arrowhead's reference line width.
}

type ArrowheadKind uint8

const (
	NoArrowhead ArrowheadKind = iota
	TriangleArrowhead
	StealthArrowhead
	DiamondArrowhead
	OvalArrowhead
	OpenArrowhead
)

type arrowProperties struct {
	kind, width, length uint32
}

type lineProperties struct {
	compound, dash uint32
	start, end     arrowProperties
}

// Keep the parallel strokes and their gaps within the declared line width.
var compoundBands = [...][]StrokeBand{
	{{0, 1}},
	{{-1.0 / 3, 1.0 / 3}, {1.0 / 3, 1.0 / 3}},
	{{-0.25, 0.5}, {0.375, 0.25}},
	{{-0.375, 0.25}, {0.25, 0.5}},
	{{-3.0 / 7, 1.0 / 7}, {0, 3.0 / 7}, {3.0 / 7, 1.0 / 7}},
}

func (p lineProperties) apply(item *Element) error {
	if p.compound == 0 && p.dash == 0 && p.start.kind == 0 && p.end.kind == 0 {
		return nil
	}
	dashes, ok := officeart.DashPattern(p.dash)
	start, err := p.start.arrowhead()
	if err != nil {
		return err
	}
	end, err := p.end.arrowhead()
	if err != nil {
		return err
	}
	customPath := len(item.Paths) != 0
	if ok && p.compound == 0 && (customPath || solidPrimitive(item.Kind)) {
		item.Style.StrokeDashes = dashes
		if start.Kind == NoArrowhead && end.Kind == NoArrowhead {
			return nil
		}
		if openStrokePath(item.Paths) {
			item.Line = &LineStyle{Start: start, End: end}
			return nil
		}
	}
	if customPath || (item.Kind != Line && item.Kind != StraightConnector) ||
		p.compound >= uint32(len(compoundBands)) || !ok {
		return fmt.Errorf("%w: patterned or decorated stroke for shape %d", ErrUnsupportedLayout, item.Kind)
	}
	item.Line = &LineStyle{Dashes: dashes, Bands: compoundBands[p.compound], Start: start, End: end}
	return nil
}

func openStrokePath(paths []slidegeom.Path) bool {
	if len(paths) != 1 || paths[0].NoStroke || len(paths[0].Segments) < 2 {
		return false
	}
	for _, segment := range paths[0].Segments[1:] {
		if segment.Op != slidegeom.LineTo && segment.Op != slidegeom.CubicTo {
			return false
		}
	}
	return paths[0].Segments[0].Op == slidegeom.MoveTo
}

func (p arrowProperties) arrowhead() (Arrowhead, error) {
	if p.kind == 0 || p.kind == 6 || p.kind == 7 {
		return Arrowhead{}, nil
	}
	if p.kind > uint32(OpenArrowhead) || p.width > 2 || p.length > 2 {
		return Arrowhead{}, fmt.Errorf("%w: invalid arrowhead type or dimensions", ErrUnsupportedLayout)
	}
	sizes := [...]float64{2, 3, 5}
	if p.kind == uint32(OpenArrowhead) {
		sizes = [...]float64{3.5, 4.5, 6}
	}
	return Arrowhead{Kind: ArrowheadKind(p.kind), Width: sizes[p.width], Length: sizes[p.length]}, nil
}
