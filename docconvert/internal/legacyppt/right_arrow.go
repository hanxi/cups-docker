package legacyppt

import "github.com/hanxi/cups-web/docconvert/internal/slidegeom"

func (s shape) adjustment(index int, fallback int32) int32 {
	if s.adjustmentPresent[index] {
		return s.adjustments[index]
	}
	return fallback
}

// OfficeArt uses two positions in the 21600-unit preset, one for the
// shoulder and one for the top edge of the shaft.
func (s *shape) rightArrow() []slidegeom.Path {
	const units = 21600
	shoulder := float64(min(units, max(0, s.adjustment(0, 16200)))) / units
	shaft := float64(min(units/2, max(0, s.adjustment(1, 5400)))) / units

	textRight := shoulder + (1-shoulder)*2*shaft
	s.textBox.Right += (1 - textRight) * s.box.W
	s.textBox.Top += shaft * s.box.H
	s.textBox.Bottom += shaft * s.box.H
	return horizontalArrowPath(shoulder, shaft)
}

func horizontalArrowPath(shoulder, shaft float64) []slidegeom.Path {
	return polygonPath(0, shaft, shoulder, shaft, shoulder, 0, 1, .5,
		shoulder, 1, shoulder, 1-shaft, 0, 1-shaft)
}
