package officeart

// DashPattern uses the line width as the unit for the OfficeArt stroke pattern.
// Its returned slice is read-only.
func DashPattern(value uint32) ([]float64, bool) {
	if value >= uint32(len(lineDashes)) {
		return nil, false
	}
	return lineDashes[value], true
}

var lineDashes = [...][]float64{
	nil, {3, 1}, {1, 1}, {3, 1, 1, 1}, {3, 1, 1, 1, 1, 1},
	{1, 3}, {4, 3}, {8, 3}, {4, 3, 1, 3}, {8, 3, 1, 3}, {8, 3, 1, 3, 1, 3},
}
