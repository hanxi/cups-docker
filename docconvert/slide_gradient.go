package docconvert

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/signintech/gopdf"
)

func (l *layout) drawSlideGradient(gradient *legacyppt.LinearGradient) error {
	return l.drawLinearFill(gradient, 0, 0, l.width, l.height)
}

func (l *layout) drawLinearFill(gradient *legacyppt.LinearGradient, x, y, width, height float64) error {
	sine, cosine := math.Sincos(math.Mod(gradient.Angle, 360) * math.Pi / 180)
	nx, ny := -sine, cosine
	if gradient.Scaled {
		// A scaled OfficeArt angle is measured in normalized slide coordinates.
		nx, ny = nx/width, ny/height
	}
	// Project the bounds onto the gradient direction. The end of the PDF
	// shading axis lies on the infinite line through the furthest corner
	// perpendicular to the direction, so the full slide uses the color ramp.
	span := math.Abs(nx)*width + math.Abs(ny)*height
	distance := span / (2 * (nx*nx + ny*ny))
	dx, dy := distance*nx, distance*ny
	axis := func(t float64) (float64, float64) {
		return width/2 + (2*t-1)*dx, height/2 + (2*t-1)*dy
	}
	var resource strings.Builder
	var mask strings.Builder
	translucent := translucentGradient(gradient.Stops)
	resource.WriteString("/Shading <<")
	if translucent {
		mask.WriteString("/Shading <<")
	}
	var content bytes.Buffer
	for i, stops := range slideGradientSections(gradient.Stops) {
		start, end := stops[0].Position, stops[len(stops)-1].Position
		x0, y0 := axis(start)
		x1, y1 := axis(end)
		fmt.Fprintf(&resource, " /SlideGradient%d << /ShadingType 2 /ColorSpace /DeviceRGB /Coords [%.9f %.9f %.9f %.9f] /Extend [true true] /Function ",
			i, x0, y0, x1, y1)
		writeSlideGradientFunction(&resource, stops, false)
		resource.WriteString(" >>")
		if translucent {
			fmt.Fprintf(&mask, " /SlideGradient%d << /ShadingType 2 /ColorSpace /DeviceGray /Coords [%.9f %.9f %.9f %.9f] /Extend [true true] /Function ",
				i, x0, y0, x1, y1)
			writeSlideGradientFunction(&mask, stops, true)
			mask.WriteString(" >>")
		}

		content.WriteString("q\n")
		if i != 0 {
			// Clip subsequent shadings at their first color. Separate shadings
			// keep abrupt transitions crisp in renderers that sample functions.
			radius := math.Hypot(width, height)
			scale := radius / math.Hypot(nx, ny)
			fx, fy := scale*nx, scale*ny
			fmt.Fprintf(&content, "%.9f %.9f m %.9f %.9f l %.9f %.9f l %.9f %.9f l h W n\n",
				x0-fy, y0+fx, x0+fy, y0-fx,
				x0+fx+fy, y0+fy-fx, x0+fx-fy, y0+fy+fx)
		}
		fmt.Fprintf(&content, "/SlideGradient%d sh\nQ\n", i)
	}
	resource.WriteString(" >>")
	var page []byte
	if translucent {
		mask.WriteString(" >>")
		page = officeart.MaskedVectorPage(width, height, &content, resource.String(), mask.String())
	} else {
		page = officeart.VectorPageWithResources(width, height, &content, resource.String())
	}
	return l.drawImage(localImage{vector: page}, x, y, &gopdf.Rect{W: width, H: height})
}

func (l *layout) drawRectangularSlideGradient(gradient *legacyppt.RectangularGradient) error {
	return l.drawRectangularFill(gradient, 0, 0, l.width, l.height)
}

func (l *layout) drawRectangularFill(gradient *legacyppt.RectangularGradient, x, y, w, h float64) error {
	// Adjacent bands share vertex coordinates. A single mesh interpolates
	// the stop colors through them without blending with the underlying page.
	focus := gopdf.Point{X: gradient.FocusX, Y: 1 - gradient.FocusY}
	corners := [...]gopdf.Point{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}}
	var mesh, mask bytes.Buffer
	translucent := translucentGradient(gradient.Stops)
	point := func(p gopdf.Point, t float64) gopdf.Point {
		return gopdf.Point{X: focus.X + (p.X-focus.X)*t, Y: focus.Y + (p.Y-focus.Y)*t}
	}
	vertex := func(p gopdf.Point, stop legacyppt.GradientStop) {
		// Flag zero starts a triangle when it appears on its first vertex.
		data := [8]byte{0, 0, 0, 0, 0, byte(stop.Color), byte(stop.Color >> 8), byte(stop.Color >> 16)}
		binary.BigEndian.PutUint16(data[1:], uint16(math.Round(p.X*65535)))
		binary.BigEndian.PutUint16(data[3:], uint16(math.Round(p.Y*65535)))
		mesh.Write(data[:])
		if translucent {
			binary.BigEndian.PutUint16(data[5:], uint16(math.Round((1-stop.Transparency)*65535)))
			mask.Write(data[:7])
		}
	}
	for i, a := range corners {
		b := corners[(i+1)%len(corners)]
		for j := 1; j < len(gradient.Stops); j++ {
			start, end := gradient.Stops[j-1], gradient.Stops[j]
			if start.Position == end.Position {
				continue
			}
			nearA, nearB := point(a, start.Position), point(b, start.Position)
			farA, farB := point(a, end.Position), point(b, end.Position)
			vertex(nearA, start)
			vertex(farA, end)
			vertex(farB, end)
			if nearA != nearB {
				vertex(nearA, start)
				vertex(farB, end)
				vertex(nearB, start)
			}
		}
	}
	var opacity *bytes.Buffer
	if translucent {
		opacity = &mask
	}
	page := officeart.TriangleMeshPage(w, h, &mesh, opacity)
	return l.drawImage(localImage{vector: page}, x, y, &gopdf.Rect{W: w, H: h})
}

func slideGradientSections(stops []legacyppt.GradientStop) [][]legacyppt.GradientStop {
	start := 0
	var sections [][]legacyppt.GradientStop
	for i := 1; i < len(stops); i++ {
		if stops[i-1].Position == stops[i].Position {
			if i-start > 1 {
				sections = append(sections, stops[start:i])
			}
			start = i
		}
	}
	if len(stops)-start > 1 {
		sections = append(sections, stops[start:])
	}
	return sections
}

func translucentGradient(stops []legacyppt.GradientStop) bool {
	for _, stop := range stops {
		if stop.Transparency != 0 {
			return true
		}
	}
	return false
}

func writeSlideGradientFunction(out *strings.Builder, stops []legacyppt.GradientStop, opacity bool) {
	if len(stops) > 2 {
		out.WriteString("<< /FunctionType 3 /Domain [0 1] /Functions [")
	}
	for i := 1; i < len(stops); i++ {
		out.WriteString("<< /FunctionType 2 /Domain [0 1] /N 1 /C0 ")
		writeSlideGradientColor(out, stops[i-1], opacity)
		out.WriteString(" /C1 ")
		writeSlideGradientColor(out, stops[i], opacity)
		out.WriteString(" >>")
	}
	if len(stops) > 2 {
		start, end := stops[0].Position, stops[len(stops)-1].Position
		out.WriteString("] /Bounds [")
		for _, stop := range stops[1 : len(stops)-1] {
			fmt.Fprintf(out, "%.9f ", (stop.Position-start)/(end-start))
		}
		out.WriteString("] /Encode [")
		for i := 1; i < len(stops); i++ {
			out.WriteString("0 1 ")
		}
		out.WriteString("] >>")
	}
}

func writeSlideGradientColor(out *strings.Builder, stop legacyppt.GradientStop, opacity bool) {
	if opacity {
		fmt.Fprintf(out, "[%.9f]", 1-stop.Transparency)
		return
	}
	color := stop.Color
	fmt.Fprintf(out, "[%.9f %.9f %.9f]", float64(uint8(color))/255, float64(uint8(color>>8))/255, float64(uint8(color>>16))/255)
}
