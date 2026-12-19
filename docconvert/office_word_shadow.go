package docconvert

import (
	"bytes"
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"github.com/signintech/gopdf"
)

func (l *layout) drawWordShadow(member legacydoc.DrawingMember, shadow legacydoc.DrawingShadow, placement slidegeom.Matrix, w, h, strokeWidth float64) error {
	// Pad the form for the mitered corners of the stroke before transforming it.
	pad := max(1, strokeWidth*5)
	width, height := w+2*pad, h+2*pad
	placement = placement.Then(slidegeom.Translate(-pad, -pad))
	points := legacyPrimitivePoints(member.Kind, pad, pad, w, h)
	if len(points) < 2 {
		return legacydoc.ErrUnsupportedLayout
	}
	var path bytes.Buffer
	r, g, b := float64(uint8(shadow.Color))/255, float64(uint8(shadow.Color>>8))/255, float64(uint8(shadow.Color>>16))/255
	if member.Fill {
		fmt.Fprintf(&path, "%.6f %.6f %.6f rg\n", r, g, b)
	}
	if member.Stroke {
		fmt.Fprintf(&path, "%.6f %.6f %.6f RG %.8f w\n", r, g, b, strokeWidth)
		if len(member.StrokeDashes) != 0 {
			path.WriteByte('[')
			for _, dash := range member.StrokeDashes {
				fmt.Fprintf(&path, " %.8f", dash*max(strokeWidth, .25))
			}
			path.WriteString(" ] 0 d\n")
		}
	}
	fmt.Fprintf(&path, "%.8f %.8f m\n", points[0].X, height-points[0].Y)
	for _, point := range points[1:] {
		fmt.Fprintf(&path, "%.8f %.8f l\n", point.X, height-point.Y)
	}
	if len(points) > 2 {
		path.WriteString("h\n")
	}
	switch {
	case member.Fill && member.Stroke:
		path.WriteString("B\n")
	case member.Fill:
		path.WriteString("f\n")
	default:
		path.WriteString("S\n")
	}
	vector := officeart.VectorPageWithOpacity(width, height, shadow.Opacity, &path)
	return l.drawSlideShape(placement, width, height, 0, func(layer *layout, x, y float64) error {
		return layer.drawImage(localImage{vector: vector}, x, y, &gopdf.Rect{W: width, H: height})
	})
}
