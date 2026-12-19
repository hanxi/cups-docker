package docconvert

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
)

type pptTableStyleList struct {
	Styles []pptTableStyle `xml:"tblStyle"`
}

type pptTableStyle struct {
	ID         string `xml:"styleId,attr"`
	Background struct {
		Fill *pptThemeFill `xml:"fill"`
		Ref  *pptPaintRef  `xml:"fillRef"`
	} `xml:"tblBg"`
	Whole    pptTableRegion `xml:"wholeTbl"`
	Band1H   pptTableRegion `xml:"band1H"`
	Band2H   pptTableRegion `xml:"band2H"`
	Band1V   pptTableRegion `xml:"band1V"`
	Band2V   pptTableRegion `xml:"band2V"`
	LastCol  pptTableRegion `xml:"lastCol"`
	FirstCol pptTableRegion `xml:"firstCol"`
	LastRow  pptTableRegion `xml:"lastRow"`
	FirstRow pptTableRegion `xml:"firstRow"`
	NE       pptTableRegion `xml:"neCell"`
	NW       pptTableRegion `xml:"nwCell"`
	SE       pptTableRegion `xml:"seCell"`
	SW       pptTableRegion `xml:"swCell"`
}

type pptTableProperties struct {
	ID       string            `xml:"tableStyleId"`
	Solid    *pptPaint         `xml:"solidFill"`
	Gradient *pptTableGradient `xml:"gradFill"`
	NoFill   *struct{}         `xml:"noFill"`
	Style    *pptTableStyle    `xml:"tableStyle"`
	FirstRow bool              `xml:"firstRow,attr"`
	LastRow  bool              `xml:"lastRow,attr"`
	FirstCol bool              `xml:"firstCol,attr"`
	LastCol  bool              `xml:"lastCol,attr"`
	BandRow  bool              `xml:"bandRow,attr"`
	BandCol  bool              `xml:"bandCol,attr"`
}

type pptTableRegion struct {
	Text struct {
		Bold   string `xml:"b,attr"`
		Italic string `xml:"i,attr"`
		pptPaint
	} `xml:"tcTxStyle"`
	Cell struct {
		Fill    *pptThemeFill `xml:"fill"`
		FillRef *pptPaintRef  `xml:"fillRef"`
		Borders struct {
			Left    pptTableBorder `xml:"left"`
			Right   pptTableBorder `xml:"right"`
			Top     pptTableBorder `xml:"top"`
			Bottom  pptTableBorder `xml:"bottom"`
			InsideH pptTableBorder `xml:"insideH"`
			InsideV pptTableBorder `xml:"insideV"`
		} `xml:"tcBdr"`
	} `xml:"tcStyle"`
}

type pptTableBorder struct {
	Line *pptTableLine `xml:"ln"`
	Ref  *pptPaintRef  `xml:"lnRef"`
}

type pptThemeFill struct {
	Solid    *pptPaint         `xml:"solidFill"`
	Gradient *pptTableGradient `xml:"gradFill"`
}

type pptTableGradient struct {
	Stops []struct {
		Position string `xml:"pos,attr"`
		pptPaint
	} `xml:"gsLst>gs"`
	Linear *struct {
		Angle  int  `xml:"ang,attr"`
		Scaled bool `xml:"scaled,attr"`
	} `xml:"lin"`
	Path *struct{} `xml:"path"`
}

type pptPaintRef struct {
	Index int `xml:"idx,attr"`
	pptPaint
}

type pptPaint struct {
	RGB    *pptColorValue `xml:"srgbClr"`
	System *pptColorValue `xml:"sysClr"`
	Scheme *pptColorValue `xml:"schemeClr"`
}

type pptColorValue struct {
	Value      string `xml:"val,attr"`
	Last       string `xml:"lastClr,attr"`
	Transforms []struct {
		XMLName xml.Name
		Value   string `xml:"val,attr"`
	} `xml:",any"`
}

type pptNamedPaint struct {
	XMLName xml.Name
	pptPaint
}

type pptTableTheme struct {
	Elements struct {
		Colors struct {
			Entries []pptNamedPaint `xml:",any"`
		} `xml:"clrScheme"`
		Formats struct {
			Fills struct {
				Entries []struct {
					XMLName xml.Name
					pptPaint
					pptTableGradient
				} `xml:",any"`
			} `xml:"fillStyleLst"`
			Lines []pptTableLine `xml:"lnStyleLst>ln"`
		} `xml:"fmtScheme"`
	} `xml:"themeElements"`
}

type pptTableColorMap struct {
	Values []xml.Attr `xml:",any,attr"`
}

type pptTableThemeContext struct {
	Theme pptTableTheme
	Map   *pptTableColorMap
}

type pptTableRGB struct {
	r, g, b      uint8
	ok           bool
	transparency float64
}

func pptRelationshipPart(relationships map[string]packageTarget, kind string) (string, error) {
	var name string
	for _, rel := range relationships {
		if rel.kind != "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"+kind &&
			rel.kind != "http://purl.oclc.org/ooxml/officeDocument/relationships/"+kind {
			continue
		}
		if name != "" {
			return "", fmt.Errorf("%w: duplicate PowerPoint %s relationship", ErrInvalidOfficeDocument, kind)
		}
		name = rel.path
	}
	return name, nil
}

func readPPTPart(ctx context.Context, files map[string]*zip.File, name string, target any) error {
	if name == "" {
		return nil
	}
	data, err := readFile(ctx, files[name], maxText)
	if err != nil {
		return err
	}
	return xml.Unmarshal(data, target)
}

func loadPPTTableTheme(ctx context.Context, files map[string]*zip.File, slide, deck map[string]packageTarget, slideMap *pptTableColorMap) (pptTableThemeContext, error) {
	var result pptTableThemeContext
	layoutName, err := pptRelationshipPart(slide, "slideLayout")
	if err != nil {
		return result, err
	}
	var layoutPart struct {
		Map *pptTableColorMap `xml:"clrMapOvr>overrideClrMapping"`
	}
	if err := readPPTPart(ctx, files, layoutName, &layoutPart); err != nil {
		return result, err
	}
	layoutRels, err := packageRelationships(ctx, files, layoutName)
	if err != nil {
		return result, err
	}
	masterName, err := pptRelationshipPart(layoutRels, "slideMaster")
	if err != nil {
		return result, err
	}
	var master struct {
		Map *pptTableColorMap `xml:"clrMap"`
	}
	if err := readPPTPart(ctx, files, masterName, &master); err != nil {
		return result, err
	}
	masterRels, err := packageRelationships(ctx, files, masterName)
	if err != nil {
		return result, err
	}
	themeName, err := pptRelationshipPart(masterRels, "theme")
	if err != nil {
		return result, err
	}
	if themeName == "" {
		themeName, err = pptRelationshipPart(deck, "theme")
		if err != nil {
			return result, err
		}
	}
	switch {
	case slideMap != nil:
		result.Map = slideMap
	case layoutPart.Map != nil:
		result.Map = layoutPart.Map
	default:
		result.Map = master.Map
	}
	err = readPPTPart(ctx, files, themeName, &result.Theme)
	return result, err
}

func (theme pptTableThemeContext) rgb(paint pptPaint, placeholder pptTableRGB) pptTableRGB {
	switch {
	case paint.RGB != nil:
		return pptResolveColor(paint.RGB.Value, paint.RGB)
	case paint.System != nil:
		return pptResolveColor(paint.System.Last, paint.System)
	case paint.Scheme == nil:
		return pptTableRGB{}
	}
	name := paint.Scheme.Value
	if name == "phClr" {
		return placeholder.transformed(paint.Scheme)
	}
	if theme.Map != nil {
		for _, attr := range theme.Map.Values {
			if attr.Name.Local == name {
				name = attr.Value
				break
			}
		}
	}
	switch name {
	case "bg1":
		name = "lt1"
	case "tx1":
		name = "dk1"
	case "bg2":
		name = "lt2"
	case "tx2":
		name = "dk2"
	}
	for _, entry := range theme.Theme.Elements.Colors.Entries {
		if entry.XMLName.Local == name && entry.Scheme == nil {
			return theme.rgb(entry.pptPaint, pptTableRGB{}).transformed(paint.Scheme)
		}
	}
	return pptTableRGB{}
}

func pptResolveColor(raw string, color *pptColorValue) pptTableRGB {
	r, g, b, ok := rgbColor(raw)
	return (pptTableRGB{r: r, g: g, b: b, ok: ok}).transformed(color)
}

func pptPercentage(raw string) (float64, bool) {
	value, percent := strings.CutSuffix(raw, "%")
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return 0, false
	}
	if percent {
		return parsed / 100, true
	}
	return parsed / 100000, true
}

func (rgb pptTableRGB) transformed(color *pptColorValue) pptTableRGB {
	if !rgb.ok {
		return rgb
	}
	r, g, b := float64(rgb.r), float64(rgb.g), float64(rgb.b)
	for _, transform := range color.Transforms {
		ratio, ok := pptPercentage(transform.Value)
		if !ok {
			continue
		}
		ratio = max(0, min(1, ratio))
		switch transform.XMLName.Local {
		case "tint":
			r, g, b = 255-(255-r)*ratio, 255-(255-g)*ratio, 255-(255-b)*ratio
		case "shade":
			r, g, b = r*ratio, g*ratio, b*ratio
		case "alpha":
			rgb.transparency = 1 - ratio
		}
	}
	rgb.r, rgb.g, rgb.b = uint8(math.Round(r)), uint8(math.Round(g)), uint8(math.Round(b))
	return rgb
}

type pptTableBackground struct {
	Solid    pptTableRGB
	Gradient *officeart.LinearGradient
}

func (theme pptTableThemeContext) background(props pptTableProperties, style *pptTableStyle, width, height float64) pptTableBackground {
	switch {
	case props.NoFill != nil:
		return pptTableBackground{}
	case props.Solid != nil:
		return pptTableBackground{Solid: theme.rgb(*props.Solid, pptTableRGB{})}
	case props.Gradient != nil:
		return pptTableBackground{Gradient: theme.gradient(props.Gradient, pptTableRGB{}, width, height)}
	case style == nil:
		return pptTableBackground{}
	case style.Background.Fill != nil:
		fill := style.Background.Fill
		if fill.Solid != nil {
			return pptTableBackground{Solid: theme.rgb(*fill.Solid, pptTableRGB{})}
		}
		return pptTableBackground{Gradient: theme.gradient(fill.Gradient, pptTableRGB{}, width, height)}
	case style.Background.Ref != nil:
		ref := style.Background.Ref
		fills := theme.Theme.Elements.Formats.Fills.Entries
		if ref.Index <= 0 || ref.Index > len(fills) {
			return pptTableBackground{}
		}
		fill := fills[ref.Index-1]
		placeholder := theme.rgb(ref.pptPaint, pptTableRGB{})
		switch fill.XMLName.Local {
		case "solidFill":
			return pptTableBackground{Solid: theme.rgb(fill.pptPaint, placeholder)}
		case "gradFill":
			return pptTableBackground{Gradient: theme.gradient(&fill.pptTableGradient, placeholder, width, height)}
		}
	}
	return pptTableBackground{}
}

func (theme pptTableThemeContext) gradient(src *pptTableGradient, placeholder pptTableRGB, width, height float64) *officeart.LinearGradient {
	if src == nil || src.Path != nil || len(src.Stops) < 2 || len(src.Stops) > 64 || width <= 0 || height <= 0 {
		return nil
	}
	// DrawingML angles start from the left, increasing clockwise. The
	// OfficeArt renderer measures angles from the bottom of the PDF form.
	var angle float64
	if src.Linear != nil {
		angle = float64(src.Linear.Angle) / 60000
		if src.Linear.Scaled {
			sin, cos := math.Sincos(angle * math.Pi / 180)
			angle = math.Atan2(height*sin, width*cos) * 180 / math.Pi
		}
	}
	gradient := &officeart.LinearGradient{Angle: 270 - angle}
	for _, stop := range src.Stops {
		position, ok := pptPercentage(stop.Position)
		c := theme.rgb(stop.pptPaint, placeholder)
		if !ok || !c.ok || position < 0 || position > 1 ||
			len(gradient.Stops) != 0 && position <= gradient.Stops[len(gradient.Stops)-1].Position {
			return nil
		}
		gradient.Stops = append(gradient.Stops, officeart.GradientStop{Position: position,
			Color: uint32(c.r) | uint32(c.g)<<8 | uint32(c.b)<<16, Transparency: c.transparency})
	}
	return gradient
}

func (p pptPaint) defined() bool {
	return p.RGB != nil || p.System != nil || p.Scheme != nil
}

func (styles pptTableStyleList) forTable(props pptTableProperties) (*pptTableStyle, error) {
	if props.Style != nil {
		return props.Style, nil
	}
	id := strings.TrimSpace(props.ID)
	if id == "" {
		return nil, nil
	}
	for i := range styles.Styles {
		if strings.EqualFold(styles.Styles[i].ID, id) {
			return &styles.Styles[i], nil
		}
	}
	builtin, err := pptBuiltinTableStyles()
	if err != nil {
		return nil, err
	}
	return builtin[strings.ToUpper(id)], nil
}

func (p pptTableProperties) regions(s *pptTableStyle, row, col, rows, cols int) []*pptTableRegion {
	if s == nil {
		return nil
	}
	regions := []*pptTableRegion{&s.Whole}
	firstRow, lastRow := p.FirstRow && row == 0, p.LastRow && row == rows-1
	firstCol, lastCol := p.FirstCol && col == 0, p.LastCol && col == cols-1
	if p.BandRow && !firstRow && !lastRow {
		offset := row
		if p.FirstRow {
			offset--
		}
		regions = append(regions, [2]*pptTableRegion{&s.Band1H, &s.Band2H}[offset%2])
	}
	if p.BandCol && !firstCol && !lastCol {
		offset := col
		if p.FirstCol {
			offset--
		}
		regions = append(regions, [2]*pptTableRegion{&s.Band1V, &s.Band2V}[offset%2])
	}
	for _, item := range []struct {
		active bool
		region *pptTableRegion
	}{
		{lastCol, &s.LastCol}, {firstCol, &s.FirstCol},
		{lastRow, &s.LastRow}, {lastRow && lastCol, &s.SE}, {lastRow && firstCol, &s.SW},
		{firstRow, &s.FirstRow}, {firstRow && lastCol, &s.NE}, {firstRow && firstCol, &s.NW},
	} {
		if item.active {
			regions = append(regions, item.region)
		}
	}
	return regions
}

type pptTableCellPaint struct {
	Fill                     pptTableRGB
	Text                     pptTextAppearance
	Left, Right, Top, Bottom pptTableStroke
}

type pptTableStroke struct {
	Color pptTableRGB
	Width float64
}

func (theme pptTableThemeContext) stroke(line pptTableLine, placeholder pptTableRGB) pptTableStroke {
	if line.None != nil {
		return pptTableStroke{}
	}
	return pptTableStroke{Color: theme.rgb(line.Color, placeholder), Width: line.width()}
}

func (theme pptTableThemeContext) applyBorder(out *pptTableStroke, border pptTableBorder) {
	switch {
	case border.Line != nil:
		*out = theme.stroke(*border.Line, pptTableRGB{})
	case border.Ref != nil:
		*out = pptTableStroke{}
		index := border.Ref.Index
		if lines := theme.Theme.Elements.Formats.Lines; index > 0 && index <= len(lines) {
			*out = theme.stroke(lines[index-1], theme.rgb(border.Ref.pptPaint, pptTableRGB{}))
		}
	}
}

func (theme pptTableThemeContext) cellPaint(props pptTableProperties, style *pptTableStyle, cell pptTableCellStyle, row, col, endRow, endCol, rows, cols int) pptTableCellPaint {
	var paint pptTableCellPaint
	for i, region := range props.regions(style, row, col, rows, cols) {
		switch {
		case region.Cell.Fill != nil:
			paint.Fill = pptTableRGB{}
			if solid := region.Cell.Fill.Solid; solid != nil {
				paint.Fill = theme.rgb(*solid, pptTableRGB{})
			}
		case region.Cell.FillRef != nil:
			paint.Fill = pptTableRGB{}
			ref := region.Cell.FillRef
			fills := theme.Theme.Elements.Formats.Fills.Entries
			if ref.Index > 0 && ref.Index <= len(fills) && fills[ref.Index-1].XMLName.Local == "solidFill" {
				paint.Fill = theme.rgb(fills[ref.Index-1].pptPaint, theme.rgb(ref.pptPaint, pptTableRGB{}))
			}
		}
		if region.Text.defined() {
			paint.Text.Color = theme.rgb(region.Text.pptPaint, pptTableRGB{})
		}
		switch region.Text.Bold {
		case "on":
			paint.Text.Bold = true
		case "off":
			paint.Text.Bold = false
		}
		switch region.Text.Italic {
		case "on":
			paint.Text.Italic = true
		case "off":
			paint.Text.Italic = false
		}
		borders := region.Cell.Borders
		if i == 0 {
			// The whole-table region uses the outside border only at its perimeter.
			if col > 0 {
				borders.Left = borders.InsideV
			}
			if endCol < cols {
				borders.Right = borders.InsideV
			}
			if row > 0 {
				borders.Top = borders.InsideH
			}
			if endRow < rows {
				borders.Bottom = borders.InsideH
			}
		}
		theme.applyBorder(&paint.Left, borders.Left)
		theme.applyBorder(&paint.Right, borders.Right)
		theme.applyBorder(&paint.Top, borders.Top)
		theme.applyBorder(&paint.Bottom, borders.Bottom)
	}
	switch {
	case cell.NoFill != nil:
		paint.Fill = pptTableRGB{}
	case cell.Fill.defined():
		paint.Fill = theme.rgb(cell.Fill, pptTableRGB{})
	}
	for _, edge := range []struct {
		source pptTableLine
		stroke *pptTableStroke
	}{{cell.Left, &paint.Left}, {cell.Right, &paint.Right}, {cell.Top, &paint.Top}, {cell.Bottom, &paint.Bottom}} {
		if edge.source.Color.defined() || edge.source.None != nil {
			*edge.stroke = theme.stroke(edge.source, pptTableRGB{})
		} else if edge.source.Width != nil {
			edge.stroke.Width = edge.source.width()
		}
	}
	return paint
}
