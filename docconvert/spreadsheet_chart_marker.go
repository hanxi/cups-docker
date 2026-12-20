package docconvert

import (
	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/signintech/gopdf"
)

func (l *layout) drawChartMarker(center gopdf.Point, marker sheetplot.ChartMarker) {
	if marker.Shape == sheetplot.MarkerNone || marker.HideFill && marker.HideStroke {
		return
	}
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	l.pdf.SetLineWidth(.5)
	l.pdf.SetStrokeColor(marker.Stroke[0], marker.Stroke[1], marker.Stroke[2])
	l.pdf.SetFillColor(marker.Fill[0], marker.Fill[1], marker.Fill[2])
	style := "DF"
	switch {
	case marker.HideFill:
		style = "D"
	case marker.HideStroke:
		style = "F"
	}
	x, y, r := center.X, center.Y, marker.Size/2
	switch marker.Shape {
	case sheetplot.MarkerCircle:
		drawSlideEllipse(&l.pdf, x-r, y-r, marker.Size, marker.Size, style)
	case sheetplot.MarkerDiamond:
		l.pdf.Polygon([]gopdf.Point{{X: x - r, Y: y}, {X: x, Y: y - r}, {X: x + r, Y: y}, {X: x, Y: y + r}}, style)
	case sheetplot.MarkerTriangle:
		l.pdf.Polygon([]gopdf.Point{{X: x, Y: y - r}, {X: x + r, Y: y + r}, {X: x - r, Y: y + r}}, style)
	case sheetplot.MarkerX, sheetplot.MarkerPlus, sheetplot.MarkerStar:
		// These symbols have no filled region.
		if marker.HideStroke {
			return
		}
		if marker.Shape != sheetplot.MarkerPlus {
			d := r * .70710678
			l.pdf.Line(x-d, y-d, x+d, y+d)
			l.pdf.Line(x-d, y+d, x+d, y-d)
		}
		if marker.Shape != sheetplot.MarkerX {
			l.pdf.Line(x-r, y, x+r, y)
			l.pdf.Line(x, y-r, x, y+r)
		}
	case sheetplot.MarkerShortBar, sheetplot.MarkerLongBar:
		width := marker.Size
		if marker.Shape == sheetplot.MarkerShortBar {
			width /= 2
		}
		l.pdf.RectFromUpperLeftWithStyle(x-width/2, y-marker.Size/8, width, marker.Size/4, style)
	case sheetplot.MarkerSquare:
		l.pdf.RectFromUpperLeftWithStyle(x-r, y-r, marker.Size, marker.Size, style)
	}
}
