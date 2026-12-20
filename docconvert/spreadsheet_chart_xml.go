package docconvert

import (
	"context"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/xuri/excelize/v2"
)

const (
	maxXLSXChartPoints = 4096
	maxXLSXChartSeries = 64
)

type chartXMLValue struct {
	Value string `xml:"val,attr"`
}

type chartXMLNumber struct {
	Value float64 `xml:"val,attr"`
}

type chartXMLPoint struct {
	Index int    `xml:"idx,attr"`
	Text  string `xml:"v"`
}

type chartXMLCache struct {
	Count *struct {
		Value int `xml:"val,attr"`
	} `xml:"ptCount"`
	Points []chartXMLPoint `xml:"pt"`
}

type chartXMLRef struct {
	Formula string         `xml:"f"`
	Numbers *chartXMLCache `xml:"numCache"`
	Strings *chartXMLCache `xml:"strCache"`
}

type chartXMLMultiRef struct {
	Formula string `xml:"f"`
	Levels  []struct {
		Points []chartXMLPoint `xml:"pt"`
	} `xml:"multiLvlStrCache>lvl"`
}

type chartXMLData struct {
	Numbers    *chartXMLRef      `xml:"numRef"`
	Strings    *chartXMLRef      `xml:"strRef"`
	Multi      *chartXMLMultiRef `xml:"multiLvlStrRef"`
	NumLiteral *chartXMLCache    `xml:"numLit"`
	StrLiteral *chartXMLCache    `xml:"strLit"`
}

type chartXMLText struct {
	Value string       `xml:"v"`
	Ref   *chartXMLRef `xml:"strRef"`
	Rich  *struct {
		Paragraphs []struct {
			Parts []struct {
				XMLName xml.Name
				Text    string `xml:"t"`
			} `xml:",any"`
		} `xml:"p"`
	} `xml:"rich"`
}

type chartXMLSeries struct {
	Index  *chartXMLNumber `xml:"idx"`
	Order  *chartXMLNumber `xml:"order"`
	Text   chartXMLText    `xml:"tx"`
	Cat    chartXMLData    `xml:"cat"`
	Val    chartXMLData    `xml:"val"`
	X      chartXMLData    `xml:"xVal"`
	Y      chartXMLData    `xml:"yVal"`
	Sizes  chartXMLData    `xml:"bubbleSize"`
	Marker *chartXMLValue  `xml:"marker>symbol"`
	Style  struct {
		Fill chartXMLValue `xml:"solidFill>srgbClr"`
		Line chartXMLValue `xml:"ln>solidFill>srgbClr"`
	} `xml:"spPr"`
}

type chartXMLAxis struct {
	Position chartXMLValue   `xml:"axPos"`
	Between  chartXMLValue   `xml:"crossBetween"`
	Labels   chartXMLValue   `xml:"tickLblPos"`
	Title    chartXMLText    `xml:"title>tx"`
	Major    *chartXMLNumber `xml:"majorUnit"`
	Scale    struct {
		Orientation chartXMLValue   `xml:"orientation"`
		Min         *chartXMLNumber `xml:"min"`
		Max         *chartXMLNumber `xml:"max"`
		LogBase     *chartXMLNumber `xml:"logBase"`
	} `xml:"scaling"`
}

type chartXMLGroup struct {
	XMLName     xml.Name
	Group       chartXMLValue    `xml:"grouping"`
	Direction   chartXMLValue    `xml:"barDir"`
	Scatter     chartXMLValue    `xml:"scatterStyle"`
	BubbleScale *chartXMLNumber  `xml:"bubbleScale"`
	BubbleSize  chartXMLValue    `xml:"sizeRepresents"`
	Negative    *chartXMLValue   `xml:"showNegBubbles"`
	VaryColors  *chartXMLValue   `xml:"varyColors"`
	Radar       chartXMLValue    `xml:"radarStyle"`
	FirstSlice  *chartXMLNumber  `xml:"firstSliceAng"`
	HolePercent *chartXMLNumber  `xml:"holeSize"`
	Series      []chartXMLSeries `xml:"ser"`
	Axes        []chartXMLValue  `xml:"axId"`
}

type chartXMLSpace struct {
	XMLName xml.Name `xml:"chartSpace"`
	Chart   struct {
		Title *struct {
			Text chartXMLText `xml:"tx"`
		} `xml:"title"`
		DisplayEmpty     chartXMLValue `xml:"dispBlanksAs"`
		AutoTitleDeleted *struct {
			Value bool `xml:"val,attr"`
		} `xml:"autoTitleDeleted"`
		Legend *struct{} `xml:"legend"`
		Plot   struct {
			Category []chartXMLAxis  `xml:"catAx"`
			Date     []chartXMLAxis  `xml:"dateAx"`
			Value    []chartXMLAxis  `xml:"valAx"`
			Groups   []chartXMLGroup `xml:",any"`
		} `xml:"plotArea"`
	} `xml:"chart"`
}

func decodeDrawingChart(ctx context.Context, book *excelize.File, sheet string, data []byte, budget *int) (sheetplot.Chart, error) {
	var source chartXMLSpace
	if err := xml.Unmarshal(data, &source); err != nil {
		return sheetplot.Chart{}, err
	}
	var groups []chartXMLGroup
	var plots []sheetplot.Chart
	var seriesCount int
	for _, group := range source.Chart.Plot.Groups {
		if !strings.HasSuffix(group.XMLName.Local, "Chart") {
			continue // Positioning, styling and extensions are separate from the plot.
		}
		plot, err := group.plotType()
		if err != nil {
			return sheetplot.Chart{}, err
		}
		seriesCount += len(group.Series)
		groups, plots = append(groups, group), append(plots, plot)
	}
	if seriesCount == 0 {
		return sheetplot.Chart{}, fmt.Errorf("%w: chart has no series", ErrInvalidOfficeDocument)
	}
	if seriesCount > maxXLSXChartSeries || len(groups) > maxXLSXChartSeries {
		return sheetplot.Chart{}, ErrOfficeTooLarge
	}
	chart := plots[0]
	if len(groups) > 1 {
		if len(source.Chart.Plot.Value) != 1 || len(groups[0].Axes) != 2 {
			return chart, fmt.Errorf("%w: combination chart with multiple sets of axes", sheetplot.ErrUnsupported)
		}
		first := groups[0].Axes
		for i, group := range groups {
			axes, plot := group.Axes, plots[i]
			if (plot.Kind != sheetplot.ColumnChart && plot.Kind != sheetplot.LineChart && plot.Kind != sheetplot.AreaChart) ||
				plot.Stacked || plot.Percent || len(axes) != 2 ||
				(axes[0] != first[0] || axes[1] != first[1]) && (axes[0] != first[1] || axes[1] != first[0]) {
				return chart, fmt.Errorf("%w: combination chart types or axes", sheetplot.ErrUnsupported)
			}
		}
		chart.Kind = sheetplot.ComboChart
	}
	var err error
	read := xlsxChartValues{ctx: ctx, workbook: book, owner: sheet, budget: budget}
	if source.Chart.Title != nil {
		chart.Title, err = read.label(source.Chart.Title.Text)
		if err != nil {
			return chart, err
		}
	}
	chart.Legend = source.Chart.Legend != nil
	chart.EmptyCells = source.Chart.DisplayEmpty.Value
	for _, axis := range append(source.Chart.Plot.Category, source.Chart.Plot.Date...) {
		chart.XTitle, err = read.label(axis.Title)
		if err != nil {
			return chart, err
		}
		chart.XAxis.Reverse = axis.Scale.Orientation.Value == "maxMin"
		if chart.Kind == sheetplot.RadarChart {
			chart.HideRadarLabels = axis.Labels.Value == "none"
		}
	}
	for _, axis := range source.Chart.Plot.Value {
		scale := sheetplot.ChartAxis{Reverse: axis.Scale.Orientation.Value == "maxMin"}
		if axis.Scale.LogBase != nil {
			scale.LogBase = axis.Scale.LogBase.Value
			if !(scale.LogBase >= 2 && scale.LogBase <= 1000) {
				return chart, fmt.Errorf("%w: invalid logarithmic chart base", ErrInvalidOfficeDocument)
			}
		}
		if axis.Scale.Min != nil {
			scale.Min, scale.FixedMin = axis.Scale.Min.Value, true
		}
		if axis.Scale.Max != nil {
			scale.Max, scale.FixedMax = axis.Scale.Max.Value, true
		}
		if axis.Major != nil {
			if !(axis.Major.Value > 0) || math.IsInf(axis.Major.Value, 0) {
				return chart, fmt.Errorf("%w: invalid chart major unit", ErrInvalidOfficeDocument)
			}
			scale.MajorUnit = axis.Major.Value
			if scale.LogBase != 0 {
				scale.MajorUnit = max(0, math.Log(scale.MajorUnit)/math.Log(scale.LogBase))
			}
		}
		label, err := read.label(axis.Title)
		if err != nil {
			return chart, err
		}
		if chart.XY() && (axis.Position.Value == "b" || axis.Position.Value == "t") {
			chart.XAxis, chart.XTitle = scale, label
		} else {
			chart.YAxis, chart.YTitle = scale, label
			if chart.Stacked && (chart.Kind == sheetplot.LineChart || chart.Kind == sheetplot.AreaChart) {
				chart.CategoriesOnTicks = axis.Between.Value == "midCat"
			}
		}
	}
	for i, group := range groups {
		plot := plots[i]
		plot.EmptyCells = chart.EmptyCells
		sort.SliceStable(group.Series, func(i, j int) bool {
			return chartSeriesOrder(group.Series[i]) < chartSeriesOrder(group.Series[j])
		})
		for _, source := range group.Series {
			series, err := read.series(plot, source)
			if err != nil {
				return chart, err
			}
			if series.Name == "" {
				series.Name = fmt.Sprintf("Series %d", len(chart.Series)+1)
			}
			series.Kind = plot.Kind
			if plot.Kind == sheetplot.RadarChart {
				series.Markers = group.Radar.Value == "marker"
				if source.Marker != nil {
					series.Markers = source.Marker.Value != "none"
				}
			}
			chart.Series = append(chart.Series, series)
		}
	}
	autoTitle := source.Chart.Title != nil
	if source.Chart.AutoTitleDeleted != nil {
		autoTitle = !source.Chart.AutoTitleDeleted.Value
	}
	if autoTitle && chart.Title == "" && len(chart.Series) == 1 {
		chart.Title = chart.Series[0].Name
	}
	return chart, nil
}

func chartSeriesOrder(s chartXMLSeries) float64 {
	if s.Order != nil {
		return s.Order.Value
	}
	if s.Index != nil {
		return s.Index.Value
	}
	return 0
}

func (g chartXMLGroup) plotType() (sheetplot.Chart, error) {
	var chart sheetplot.Chart
	switch g.XMLName.Local {
	case "barChart":
		chart.Kind = sheetplot.ColumnChart
		if g.Direction.Value == "bar" {
			chart.Kind = sheetplot.BarChart
		}
		chart.Stacked = g.Group.Value == "stacked" || g.Group.Value == "percentStacked"
		chart.Percent = g.Group.Value == "percentStacked"
	case "lineChart", "areaChart":
		chart.Kind = sheetplot.LineChart
		if g.XMLName.Local == "areaChart" {
			chart.Kind = sheetplot.AreaChart
		}
		chart.Percent = g.Group.Value == "percentStacked"
		chart.Stacked = g.Group.Value == "stacked" || chart.Percent
	case "pieChart", "doughnutChart":
		chart.Kind = sheetplot.PieChart
		if g.XMLName.Local == "doughnutChart" {
			chart.Kind = sheetplot.DoughnutChart
			chart.HolePercent = 50
			if g.HolePercent != nil {
				chart.HolePercent = g.HolePercent.Value
			}
			if !(chart.HolePercent >= 10 && chart.HolePercent <= 90) {
				return chart, fmt.Errorf("%w: invalid XLSX doughnut hole size", ErrInvalidOfficeDocument)
			}
		}
		if g.FirstSlice != nil {
			chart.FirstSlice = g.FirstSlice.Value
			if math.IsNaN(chart.FirstSlice) || math.IsInf(chart.FirstSlice, 0) {
				return chart, fmt.Errorf("%w: invalid XLSX slice angle", ErrInvalidOfficeDocument)
			}
		}
	case "scatterChart":
		chart.Kind = sheetplot.ScatterChart
		chart.LinkScatterPoints = g.Scatter.Value == "line" || g.Scatter.Value == "lineMarker" ||
			g.Scatter.Value == "smooth" || g.Scatter.Value == "smoothMarker"
		chart.HideScatterMarkers = g.Scatter.Value == "line" || g.Scatter.Value == "smooth"
	case "bubbleChart":
		chart.Kind = sheetplot.BubbleChart
		chart.Bubbles = sheetplot.BubbleSettings{Scale: 100, SizeIsWidth: g.BubbleSize.Value == "w"}
		if g.VaryColors != nil {
			chart.Bubbles.VaryColors = g.VaryColors.Value != "0" && g.VaryColors.Value != "false"
		}
		if g.Negative != nil {
			chart.Bubbles.ShowNegative = g.Negative.Value != "0" && g.Negative.Value != "false"
		}
		if g.BubbleScale != nil {
			scale := g.BubbleScale.Value
			if !(scale >= 0 && scale <= 300) {
				return chart, fmt.Errorf("%w: invalid XLSX bubble scale", ErrInvalidOfficeDocument)
			}
			chart.Bubbles.Scale = scale
		}
	case "radarChart":
		chart.Kind = sheetplot.RadarChart
		chart.FillRadar = g.Radar.Value == "filled"
	default:
		return chart, fmt.Errorf("%w: %s", sheetplot.ErrUnsupported, g.XMLName.Local)
	}
	return chart, nil
}

func (r xlsxChartValues) series(chart sheetplot.Chart, data chartXMLSeries) (sheetplot.ChartSeries, error) {
	var series sheetplot.ChartSeries
	var err error
	series.Name, err = r.label(data.Text)
	if err != nil {
		return series, err
	}
	rgb := data.Style.Fill.Value
	if chart.Kind == sheetplot.LineChart || chart.Kind == sheetplot.ScatterChart {
		if data.Style.Line.Value != "" {
			rgb = data.Style.Line.Value
		}
	}
	if len(rgb) == 6 {
		if color, err := hex.DecodeString(rgb); err == nil {
			copy(series.Color[:], color)
			series.HasColor = true
		}
	}
	values := data.Val
	if chart.XY() {
		values = data.Y
	}
	points, err := r.values(values, true)
	if err != nil || len(points) == 0 {
		if err == nil {
			err = fmt.Errorf("%w: missing chart series values", sheetplot.ErrUnsupported)
		}
		return series, err
	}
	for _, point := range points {
		value := point.Number
		if !value.Valid && chart.EmptyCells == "zero" {
			value = sheetplot.ChartValue{Valid: true}
		}
		series.Values = append(series.Values, value)
	}
	if chart.XY() {
		points, err := r.values(data.X, true)
		if err != nil {
			return series, err
		}
		for _, point := range points {
			series.X = append(series.X, point.Number)
		}
		if len(points) == 0 {
			for i := range series.Values {
				series.X = append(series.X, sheetplot.ChartValue{Number: float64(i + 1), Valid: true})
			}
		}
	} else {
		points, err := r.values(data.Cat, false)
		if err != nil {
			return series, err
		}
		for _, point := range points {
			series.Categories = append(series.Categories, point.Text)
		}
	}
	if chart.Kind == sheetplot.BubbleChart {
		sizes, err := r.values(data.Sizes, true)
		if err != nil {
			return series, err
		}
		if len(sizes) == 0 {
			return series, fmt.Errorf("%w: missing XLSX bubble sizes", sheetplot.ErrUnsupported)
		}
		for _, point := range sizes {
			series.BubbleSizes = append(series.BubbleSizes, point.Number)
		}
	}
	return series, nil
}

func (r xlsxChartValues) label(text chartXMLText) (string, error) {
	if text.Rich != nil {
		var paragraphs []string
		for _, p := range text.Rich.Paragraphs {
			var line strings.Builder
			for _, part := range p.Parts {
				if part.XMLName.Local == "br" {
					line.WriteByte('\n')
				} else {
					line.WriteString(part.Text)
				}
			}
			paragraphs = append(paragraphs, line.String())
		}
		return strings.Join(paragraphs, "\n"), nil
	}
	if text.Ref == nil {
		return text.Value, nil
	}
	points, err := r.values(chartXMLData{Strings: text.Ref}, false)
	if err != nil || len(points) == 0 {
		return "", err
	}
	return points[0].Text, nil
}
