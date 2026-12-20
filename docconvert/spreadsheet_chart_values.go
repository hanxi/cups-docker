package docconvert

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/xuri/excelize/v2"
)

var errChartRange = errors.New("chart reference is not a local cell range")

type xlsxChartValues struct {
	ctx      context.Context
	workbook *excelize.File
	owner    string
	budget   *int
}

type xlsxChartDatum struct {
	Text     string
	Number   sheetplot.ChartValue
	Uncached bool
}

func (r xlsxChartValues) values(data chartXMLData, numeric bool) ([]xlsxChartDatum, error) {
	var points []xlsxChartDatum
	var err error
	switch {
	case data.Multi != nil:
		points, err = r.multi(data.Multi)
	case data.Numbers != nil:
		points, err = r.referenced(data.Numbers, numeric)
	case data.Strings != nil:
		points, err = r.referenced(data.Strings, numeric)
	case data.NumLiteral != nil:
		points, err = readChartCache(data.NumLiteral, numeric)
	case data.StrLiteral != nil:
		points, err = readChartCache(data.StrLiteral, numeric)
	}
	if err != nil {
		return nil, err
	}
	if len(points) > *r.budget {
		return nil, ErrOfficeTooLarge
	}
	*r.budget -= len(points)
	return points, nil
}

func (r xlsxChartValues) referenced(ref *chartXMLRef, numeric bool) ([]xlsxChartDatum, error) {
	cache := ref.Numbers
	if cache == nil {
		cache = ref.Strings
	}
	cached, err := readChartCache(cache, numeric)
	if err != nil {
		return nil, err
	}
	points, err := r.vector(ref.Formula, numeric)
	if err != nil {
		if errors.Is(err, errChartRange) && len(cached) != 0 {
			return cached, nil
		}
		return nil, err
	}
	for i := range points {
		if points[i].Uncached && i < len(cached) {
			points[i] = cached[i]
		}
	}
	return points, nil
}

func readChartCache(cache *chartXMLCache, numeric bool) ([]xlsxChartDatum, error) {
	if cache == nil {
		return nil, nil
	}
	count := 0
	if cache.Count != nil {
		count = cache.Count.Value
	}
	if count < 0 || count > maxXLSXChartPoints || len(cache.Points) > maxXLSXChartPoints {
		return nil, ErrOfficeTooLarge
	}
	for _, point := range cache.Points {
		if point.Index < 0 || point.Index >= maxXLSXChartPoints {
			return nil, fmt.Errorf("%w: invalid chart cache index", ErrInvalidOfficeDocument)
		}
		count = max(count, point.Index+1)
	}
	points := make([]xlsxChartDatum, count)
	seen := make([]bool, count)
	for _, point := range cache.Points {
		if seen[point.Index] {
			return nil, fmt.Errorf("%w: duplicate chart cache index", ErrInvalidOfficeDocument)
		}
		seen[point.Index] = true
		points[point.Index].Text = point.Text
		if numeric {
			points[point.Index].Number = parseXLSXChartNumber(point.Text)
		}
	}
	return points, nil
}

func (r xlsxChartValues) vector(formula string, numeric bool) ([]xlsxChartDatum, error) {
	sheet, source, err := r.cellRange(formula)
	if err != nil {
		return nil, err
	}
	if source.left != source.right && source.top != source.bottom {
		return nil, fmt.Errorf("%w: multidimensional chart series", errChartRange)
	}
	count := (source.right - source.left + 1) * (source.bottom - source.top + 1)
	if count > maxXLSXChartPoints || count > *r.budget {
		return nil, ErrOfficeTooLarge
	}
	result := make([]xlsxChartDatum, 0, count)
	for y := source.top; y <= source.bottom; y++ {
		for x := source.left; x <= source.right; x++ {
			point, err := r.cell(sheet, x, y, numeric)
			if err != nil {
				return nil, err
			}
			result = append(result, point)
		}
	}
	return result, nil
}

func (r xlsxChartValues) cellRange(formula string) (string, cellRange, error) {
	if r.workbook == nil {
		return "", cellRange{}, errChartRange
	}
	formula = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(formula), "="))
	name := r.owner
	if end := strings.LastIndexByte(formula, '!'); end >= 0 {
		name, formula = formula[:end], formula[end+1:]
		if len(name) >= 2 && name[0] == '\'' && name[len(name)-1] == '\'' {
			name = strings.ReplaceAll(name[1:len(name)-1], "''", "'")
		}
	}
	if strings.ContainsAny(name, "[]:") || name == "" {
		return "", cellRange{}, errChartRange
	}
	index, err := r.workbook.GetSheetIndex(name)
	if err != nil || index < 0 {
		return "", cellRange{}, errChartRange
	}
	source, err := readRange(formula)
	if err != nil {
		return "", cellRange{}, errChartRange
	}
	return name, source, nil
}

func (r xlsxChartValues) cell(sheet string, x, y int, numeric bool) (xlsxChartDatum, error) {
	if err := r.ctx.Err(); err != nil {
		return xlsxChartDatum{}, err
	}
	address, err := excelize.CoordinatesToCellName(x, y)
	if err != nil {
		return xlsxChartDatum{}, err
	}
	text, err := r.workbook.GetCellValue(sheet, address, excelize.Options{RawCellValue: numeric})
	if err != nil {
		return xlsxChartDatum{}, err
	}
	datum := xlsxChartDatum{Text: text}
	if numeric {
		kind, err := r.workbook.GetCellType(sheet, address)
		if err != nil {
			return xlsxChartDatum{}, err
		}
		if kind == excelize.CellTypeNumber || kind == excelize.CellTypeUnset {
			datum.Number = parseXLSXChartNumber(text)
		}
	}
	if text == "" {
		formula, err := r.workbook.GetCellFormula(sheet, address)
		if err != nil {
			return xlsxChartDatum{}, err
		}
		datum.Uncached = formula != ""
	}
	return datum, nil
}

func parseXLSXChartNumber(text string) sheetplot.ChartValue {
	number, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || math.Abs(number) > 1e100 {
		return sheetplot.ChartValue{}
	}
	return sheetplot.ChartValue{Number: number, Valid: true}
}

func (r xlsxChartValues) multi(ref *chartXMLMultiRef) ([]xlsxChartDatum, error) {
	sheet, source, err := r.cellRange(ref.Formula)
	if err != nil {
		return r.multiCache(ref)
	}
	rows, cols := source.bottom-source.top+1, source.right-source.left+1
	if len(ref.Levels) > 16 || int64(rows)*int64(cols) > maxXLSXChartPoints || int64(rows)*int64(cols) > int64(*r.budget) {
		return nil, ErrOfficeTooLarge
	}
	levels := len(ref.Levels)
	if levels <= 1 {
		levels = min(rows, cols)
	}
	byColumn := rows == levels && cols != levels
	count := rows
	if byColumn {
		count = cols
	}
	if byColumn && rows > 16 || !byColumn && cols > 16 {
		return nil, fmt.Errorf("%w: excessive chart category hierarchy", sheetplot.ErrUnsupported)
	}
	out := make([]xlsxChartDatum, count)
	var previous []string
	for i := range out {
		var parts []string
		levels := cols
		if byColumn {
			levels = rows
		}
		for j := 0; j < levels; j++ {
			x, y := source.left+j, source.top+i
			if byColumn {
				x, y = source.left+i, source.top+j
			}
			datum, err := r.cell(sheet, x, y, false)
			if err != nil {
				return nil, err
			}
			part := datum.Text
			if part == "" && j < levels-1 && j < len(previous) {
				part = previous[j]
			}
			parts = append(parts, part)
		}
		previous = parts
		out[i].Text = joinCategories(parts)
	}
	return out, nil
}

func (r xlsxChartValues) multiCache(ref *chartXMLMultiRef) ([]xlsxChartDatum, error) {
	if len(ref.Levels) == 0 {
		return nil, errChartRange
	}
	if len(ref.Levels) > 16 {
		return nil, ErrOfficeTooLarge
	}
	var labels [][]string
	for i := len(ref.Levels) - 1; i >= 0; i-- {
		entries, err := readChartCache(&chartXMLCache{Points: ref.Levels[i].Points}, false)
		if err != nil {
			return nil, err
		}
		for len(labels) < len(entries) {
			labels = append(labels, nil)
		}
		var prior string
		for j := range labels {
			if j < len(entries) && (entries[j].Text != "" || i == 0) {
				prior = entries[j].Text
			}
			if i == 0 && j >= len(entries) {
				prior = ""
			}
			labels[j] = append(labels[j], prior)
		}
	}
	out := make([]xlsxChartDatum, len(labels))
	for i := range out {
		out[i].Text = joinCategories(labels[i])
	}
	return out, nil
}

func joinCategories(parts []string) string {
	var members []string
	for _, part := range parts {
		if part != "" {
			members = append(members, part)
		}
	}
	return strings.Join(members, " / ")
}
