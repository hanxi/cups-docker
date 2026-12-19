// Package slidegeom handles drawing transforms in slide coordinates (y down).
package slidegeom

import "math"

const MaxGroupDepth = 32

type Rect struct{ X, Y, W, H float64 }

// Matrix represents x'=A*x+C*y+X, y'=B*x+D*y+Y.
type Matrix struct{ A, B, C, D, X, Y float64 }

func Translate(x, y float64) Matrix { return Matrix{A: 1, D: 1, X: x, Y: y} }

func (m Matrix) Apply(x, y float64) (float64, float64) {
	return m.A*x + m.C*y + m.X, m.B*x + m.D*y + m.Y
}

// Bounds encloses a transformed rectangle whose local top-left corner is zero.
func (m Matrix) Bounds(w, h float64) Rect {
	ax, ay := m.Apply(w, 0)
	bx, by := m.Apply(0, h)
	cx, cy := m.Apply(w, h)
	left, top := min(m.X, ax, bx, cx), min(m.Y, ay, by, cy)
	return Rect{X: left, Y: top, W: max(m.X, ax, bx, cx) - left, H: max(m.Y, ay, by, cy) - top}
}

// Then applies n first and the parent m second.
func (m Matrix) Then(n Matrix) Matrix {
	x, y := m.Apply(n.X, n.Y)
	return Matrix{
		A: m.A*n.A + m.C*n.B, B: m.B*n.A + m.D*n.B,
		C: m.A*n.C + m.C*n.D, D: m.B*n.C + m.D*n.D, X: x, Y: y,
	}
}

func Shape(box Rect, degrees float64, flipH, flipV bool) Matrix {
	return Around(box.X+box.W/2, box.Y+box.H/2, box.W, box.H, 1, 1, degrees, flipH, flipV)
}

func Around(x, y, w, h, sx, sy, degrees float64, flipH, flipV bool) Matrix {
	if flipH {
		sx = -sx
	}
	if flipV {
		sy = -sy
	}
	sin, cos := math.Sincos(math.Remainder(degrees, 360) * math.Pi / 180)
	m := Matrix{A: sx * cos, B: sx * sin, C: -sy * sin, D: sy * cos, X: x, Y: y}
	return m.Then(Translate(-w/2, -h/2))
}

// Crop gives the inward offset of each source image edge as a fraction of
// the image width or height. Negative fractions extend the visible area.
type Crop struct{ Left, Top, Right, Bottom float64 }
