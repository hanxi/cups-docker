package docconvert

import "github.com/hanxi/cups-web/docconvert/internal/sheetplot"

func stackedChartValues(source []sheetplot.ChartValue, count int, empty string) []sheetplot.ChartValue {
	switch empty {
	case "zero":
		values := make([]sheetplot.ChartValue, count)
		copy(values, source)
		for i := range values {
			if !values[i].Valid {
				values[i] = sheetplot.ChartValue{Valid: true}
			}
		}
		return values
	case "span":
		values := append([]sheetplot.ChartValue(nil), source...)
		previous := -1
		for i, value := range source {
			if !value.Valid {
				continue
			}
			if previous >= 0 {
				for j := previous + 1; j < i; j++ {
					fraction := float64(j-previous) / float64(i-previous)
					number := (1-fraction)*source[previous].Number + fraction*value.Number
					values[j] = sheetplot.ChartValue{Number: number, Valid: true}
				}
			}
			previous = i
		}
		return values
	default:
		return source
	}
}
