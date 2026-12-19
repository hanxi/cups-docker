package docconvert

import (
	"fmt"
	"slices"
	"sort"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

const wordContourEpsilon = 1e-7

type wordContourEdge struct{ top, bottom slidegeom.Point }

func (edge wordContourEdge) xAt(y float64) float64 {
	return edge.top.X + (edge.bottom.X-edge.top.X)*(y-edge.top.Y)/(edge.bottom.Y-edge.top.Y)
}

type wordContourStrip struct {
	top, bottom float64
	left, right wordContourEdge
}

// wordContourStrips decomposes the even-odd polygon into filled trapezoids.
// Splitting at vertex heights and edge intersections keeps each trapezoid's
// left and right edges in order, including in contours with holes.
func wordContourStrips(points []slidegeom.Point) ([]wordContourStrip, error) {
	if len(points) < 3 {
		return nil, fmt.Errorf("%w: Word wrap polygon has fewer than three vertices", legacydoc.ErrUnsupportedLayout)
	}
	cuts := make([]float64, 0, len(points))
	edges := make([]wordContourEdge, 0, len(points))
	previous := points[len(points)-1]
	for _, point := range points {
		cuts = append(cuts, point.Y)
		if previous.Y < point.Y-wordContourEpsilon {
			edges = append(edges, wordContourEdge{previous, point})
		} else if point.Y < previous.Y-wordContourEpsilon {
			edges = append(edges, wordContourEdge{point, previous})
		}
		previous = point
	}
	for i, a := range edges {
		for _, b := range edges[:i] {
			top, bottom := max(a.top.Y, b.top.Y), min(a.bottom.Y, b.bottom.Y)
			if bottom-top <= wordContourEpsilon {
				continue
			}
			first, last := a.xAt(top)-b.xAt(top), a.xAt(bottom)-b.xAt(bottom)
			if first*last < 0 {
				if len(cuts) >= 8192 {
					return nil, fmt.Errorf("%w: Word wrap polygon has too many intersections", legacydoc.ErrUnsupportedLayout)
				}
				cuts = append(cuts, top+(bottom-top)*first/(first-last))
			}
		}
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)
	var filled []wordContourStrip
	active := make([]wordContourEdge, 0, len(edges))
	for i := 1; i < len(cuts); i++ {
		top, bottom := cuts[i-1], cuts[i]
		if bottom-top <= wordContourEpsilon {
			continue
		}
		mid := (top + bottom) / 2
		active = active[:0]
		for _, edge := range edges {
			if edge.top.Y < mid && mid < edge.bottom.Y {
				active = append(active, edge)
			}
		}
		if len(active)%2 != 0 {
			return nil, fmt.Errorf("%w: unclosed Word wrap polygon", legacydoc.ErrUnsupportedLayout)
		}
		sort.Slice(active, func(i, j int) bool { return active[i].xAt(mid) < active[j].xAt(mid) })
		for j := 0; j < len(active); j += 2 {
			left, right := active[j], active[j+1]
			if right.xAt(mid)-left.xAt(mid) <= wordContourEpsilon {
				continue
			}
			if len(filled) >= 16384 {
				return nil, fmt.Errorf("%w: Word wrap polygon is too complex", legacydoc.ErrUnsupportedLayout)
			}
			filled = append(filled, wordContourStrip{top, bottom, left, right})
		}
	}
	if len(filled) == 0 {
		return nil, fmt.Errorf("%w: empty Word wrap polygon", legacydoc.ErrUnsupportedLayout)
	}
	return filled, nil
}

// appendContourExclusions projects occupied portions of the entire line box
// onto the horizontal axis. Text only enters an opening if it fits through
// that opening across the full line height.
func (band wordPictureBand) appendContourExclusions(spans []wordTextSpan, top, bottom, left, right float64) []wordTextSpan {
	top, bottom = top-band.gap.Bottom, bottom+band.gap.Top
	start := sort.Search(len(band.contour), func(i int) bool { return band.contour[i].bottom > top })
	first := len(spans)
	permitOpenings := band.through && band.side == legacydoc.WrapBothSides
	for _, strip := range band.contour[start:] {
		if strip.top >= bottom {
			break
		}
		y1, y2 := max(top, strip.top), min(bottom, strip.bottom)
		x1 := min(strip.left.xAt(y1), strip.left.xAt(y2)) - band.gap.Left
		x2 := max(strip.right.xAt(y1), strip.right.xAt(y2)) + band.gap.Right
		if !permitOpenings || x1 < right && x2 > left {
			spans = append(spans, wordTextSpan{x1, x2})
		}
	}
	if len(spans) == first {
		return spans
	}
	if !permitOpenings {
		extent := spans[first]
		for _, span := range spans[first+1:] {
			extent.left, extent.right = min(extent.left, span.left), max(extent.right, span.right)
		}
		if band.side == legacydoc.WrapLeftSide {
			extent.right = right
		}
		if band.side == legacydoc.WrapRightSide {
			extent.left = left
		}
		if extent.left >= right || extent.right <= left {
			return spans[:first]
		}
		spans[first] = extent
		return spans[:first+1]
	}
	return spans
}
