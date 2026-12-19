package officeart

import "slices"

type GradientStop struct {
	Position     float64
	Color        uint32
	Transparency float64
}

type LinearGradient struct {
	Angle  float64 // Degrees counterclockwise from vertical, starting at the bottom.
	Scaled bool
	Stops  []GradientStop
}

// FocusGradientStops shifts or reflects the original stops around the OfficeArt focus.
func FocusGradientStops(source []GradientStop, focus int32) []GradientStop {
	if focus == 0 {
		return source
	}
	pivot := float64(100-focus) / 100
	left := source
	right := slices.Clone(source)
	slices.Reverse(right)
	if focus < 0 {
		pivot = float64(-focus) / 100
		left, right = right, left
	}
	stops := make([]GradientStop, 0, len(source)*2-1)
	if pivot > 0 {
		for _, stop := range left {
			if focus < 0 {
				stop.Position = 1 - stop.Position
			}
			stop.Position *= pivot
			stops = append(stops, stop)
		}
	}
	if pivot < 1 {
		if len(stops) > 0 {
			right = right[1:] // The left segment already contains the pivot.
		}
		for _, stop := range right {
			if focus > 0 {
				stop.Position = 1 - stop.Position
			}
			stop.Position = pivot + (1-pivot)*stop.Position
			stops = append(stops, stop)
		}
	}
	return stops
}
