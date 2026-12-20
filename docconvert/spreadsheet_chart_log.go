package docconvert

import (
	"fmt"
	"math"

	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
)

func makeLogChartScale(axis sheetplot.ChartAxis, low, high float64, autoIntervals int) (chartScale, error) {
	if !(axis.LogBase >= 2 && axis.LogBase <= 1000) {
		return chartScale{}, fmt.Errorf("%w: invalid logarithmic chart base", sheetplot.ErrUnsupported)
	}
	if low <= 0 || high <= 0 {
		low, high = 1, axis.LogBase
		if axis.FixedMin {
			low, high = axis.Min, axis.Min*axis.LogBase
		} else if axis.FixedMax {
			low, high = axis.Max/axis.LogBase, axis.Max
		}
	}
	logBase := math.Log10(axis.LogBase)
	minimum := math.Floor(math.Log10(low) / logBase)
	maximum := math.Ceil(math.Log10(high) / logBase)
	if axis.FixedMin {
		minimum = math.Log10(axis.Min) / logBase
	}
	if axis.FixedMax {
		maximum = math.Log10(axis.Max) / logBase
	}
	// A single value on a power of the base still needs a visible range.
	// An automatic bound can also fall beyond the opposite, explicit bound.
	if minimum >= maximum {
		if !axis.FixedMin {
			minimum = maximum - 1
		}
		if !axis.FixedMax {
			maximum = minimum + 1
			if !axis.FixedMin {
				maximum++
			}
		}
	}
	if !(minimum < maximum) || math.IsInf(minimum, 0) || math.IsInf(maximum, 0) {
		return chartScale{}, fmt.Errorf("%w: invalid logarithmic chart limits", sheetplot.ErrUnsupported)
	}
	step := axis.MajorUnit
	if step == 0 {
		step = max(1, math.Ceil((maximum-minimum)/float64(autoIntervals)))
	}
	if !(step > 0) || math.IsInf(step, 0) || (maximum-minimum)/step >= maxChartMajorTicks {
		return chartScale{}, fmt.Errorf("%w: invalid logarithmic chart major unit", sheetplot.ErrUnsupported)
	}
	return chartScale{min: minimum, max: maximum, step: step, reverse: axis.Reverse, logBase: axis.LogBase}, nil
}

func (s chartScale) logTicks() []float64 {
	const tolerance = 1e-10
	first := math.Ceil(s.min/s.step-tolerance) * s.step
	var ticks []float64
	for i := range maxChartMajorTicks {
		exponent := first + float64(i)*s.step
		if exponent > s.max+tolerance {
			break
		}
		if v := math.Pow(s.logBase, exponent); v > 0 && !math.IsInf(v, 0) {
			ticks = append(ticks, v)
		}
	}
	if len(ticks) == 0 {
		// Custom limits can both fall between two powers of the base.
		for _, exponent := range []float64{s.min, s.max} {
			if v := math.Pow(s.logBase, exponent); v > 0 && !math.IsInf(v, 0) {
				ticks = append(ticks, v)
			}
		}
	}
	return ticks
}

func (s chartScale) baseline() float64 {
	if s.logBase == 0 {
		return s.unit(0)
	}
	if s.reverse {
		return 1
	}
	return 0
}
