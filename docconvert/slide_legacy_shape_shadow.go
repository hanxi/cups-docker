package docconvert

import (
	"slices"

	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"github.com/signintech/gopdf"
)

func (l *layout) drawLegacySlideShadows(box legacyppt.Element, extent float64) error {
	if len(box.Shadows) == 0 {
		return nil
	}
	silhouette := legacyppt.Element{
		Kind: box.Kind, Paths: box.Paths, Line: box.Line, Width: box.Width, Height: box.Height, Style: box.Style,
	}
	silhouette.Style.Filled = box.Style.Filled || box.Gradient != nil || box.Rectangular != nil || box.Tile != nil || box.SlideFill
	if box.Shadows[0].EdgesOnly && box.Line == nil && (len(box.Paths) == 0 || !box.Paths[0].NoFill) {
		if clip := l.legacyEmbossClip(box); len(clip) != 0 {
			l.pdf.SaveGraphicsState()
			defer l.pdf.RestoreGraphicsState()
			l.pdf.ClipPolygon(clip)
			silhouette.Style.Filled, silhouette.Style.Stroked = true, false
		}
	}
	for _, shadow := range box.Shadows {
		silhouette.Style.Fill, silhouette.Style.Stroke = shadow.Color, shadow.Color
		m := slidegeom.Translate(shadow.Offset.X, shadow.Offset.Y).Then(box.Transform)
		if err := l.drawSlideShape(m, box.Width, box.Height, extent, func(layer *layout, x, y float64) error {
			return layer.legacySlideArtwork(silhouette, x, y, 1)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (l *layout) legacyEmbossClip(box legacyppt.Element) []gopdf.Point {
	hole := legacyShapeClipPoints(box, 0, 0)
	if len(hole) < 3 {
		return nil
	}
	for i, point := range hole {
		hole[i].X, hole[i].Y = box.Transform.Apply(point.X, point.Y)
	}
	var area float64
	for i, from := range hole {
		to := hole[(i+1)%len(hole)]
		area += from.X*to.Y - from.Y*to.X
	}
	if area > 0 {
		slices.Reverse(hole)
	}
	// ClipPolygon uses nonzero winding and accepts one contour. Closing the
	// outer rectangle and joining the hole with a retraced edge subtracts
	// the original shape without filling a transparent center.
	clip := []gopdf.Point{{}, {X: l.width}, {X: l.width, Y: l.height}, {Y: l.height}, {}}
	clip = append(clip, hole...)
	return append(clip, hole[0])
}
