// Package sheetplot defines the data and placement of spreadsheet charts.
package sheetplot

import "errors"

var ErrUnsupported = errors.New("unsupported spreadsheet chart feature")

const (
	ColumnChart   = "column"
	BarChart      = "bar"
	LineChart     = "line"
	PieChart      = "pie"
	DoughnutChart = "doughnut"
	ComboChart    = "combo"
	ScatterChart  = "scatter"
	BubbleChart   = "bubble"
	AreaChart     = "area"
	RadarChart    = "radar"
)

// ChartAnchor locates an embedded chart using one-based worksheet coordinates.
// Fractions use 1024 parts of a column and 256 parts of a row.
type ChartAnchor struct {
	Left, Top, Right, Bottom    int
	LeftFraction, RightFraction int
	TopFraction, BottomFraction int
}

type Chart struct {
	Kind, Title, XTitle, YTitle string
	Anchor                      *ChartAnchor
	DrawOrder                   int
	Series                      []ChartSeries
	Stacked, Percent, Legend    bool
	CategoriesOnTicks           bool
	LegendPosition              *ChartLegendPosition
	LinkScatterPoints           bool
	HideScatterMarkers          bool
	Bubbles                     BubbleSettings
	FillRadar, HideRadarLabels  bool
	FirstSlice, HolePercent     float64
	EmptyCells                  string
	XAxis, YAxis                ChartAxis
	DateAxis                    *ChartDateAxis
	Width, Height               float64
}

type BubbleSettings struct {
	Scale        float64 // Percentage of the default diameter.
	SizeIsWidth  bool
	ShowNegative bool
	VaryColors   bool
}

func (c Chart) XY() bool { return c.Kind == ScatterChart || c.Kind == BubbleChart }

// ChartLegendPosition places the legend relative to the chart frame.
// A zero width or height lets the renderer size the entries.
type ChartLegendPosition struct {
	X, Y          float64
	Width, Height float64 // points
	Vertical      bool
}

type ChartSeries struct {
	Kind        string
	Name        string
	Categories  []string
	Values, X   []ChartValue
	BubbleSizes []ChartValue
	Color       [3]uint8
	HasColor    bool
	Markers     bool
	Marker      *ChartMarker // Explicit series marker, including a saved "none".
}

type MarkerShape uint8

const (
	MarkerNone MarkerShape = iota
	MarkerSquare
	MarkerDiamond
	MarkerTriangle
	MarkerX
	MarkerStar
	MarkerShortBar
	MarkerLongBar
	MarkerCircle
	MarkerPlus
)

type ChartMarker struct {
	Shape                MarkerShape
	Size                 float64 // Points.
	Stroke, Fill         [3]uint8
	HideStroke, HideFill bool
}

type ChartValue struct {
	Number float64
	Valid  bool
}

type ChartAxis struct {
	Min, Max           float64
	FixedMin, FixedMax bool
	Reverse            bool
	MajorUnit          float64 // Exponent interval on a logarithmic axis. Zero selects it automatically.
	LogBase            float64 // Zero selects a linear scale.
}

func (a ChartAxis) Accepts(value float64) bool { return a.LogBase == 0 || value > 0 }

type DateUnit uint8

const (
	DateDays DateUnit = iota
	DateMonths
	DateYears
)

// ChartDateAxis holds the saved date-axis settings. Bounds are counts in the
// base unit from the workbook's date system. MajorUnit is independent.
type ChartDateAxis struct {
	Min, Max            float64
	FixedMin, FixedMax  bool
	Between, Date1904   bool
	Major               int // Zero lets the renderer choose an interval.
	BaseUnit, MajorUnit DateUnit
	LabelFormat         string
}

func (c Chart) Circular() bool { return c.Kind == PieChart || c.Kind == DoughnutChart }
