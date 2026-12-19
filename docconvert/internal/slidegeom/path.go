package slidegeom

type Point struct{ X, Y float64 }

type PathOp uint8

const (
	MoveTo PathOp = iota
	LineTo
	CubicTo
	ClosePath
)

type Segment struct {
	Op     PathOp
	Points [3]Point
}

type Path struct {
	Segments         []Segment
	NoFill, NoStroke bool
}
