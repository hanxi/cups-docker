// Adapted from hanxi/pdf-workbench (MIT). See LICENSE-PDF-Workbench.

package docconvert

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
	"sync"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"github.com/signintech/gopdf"
	"github.com/triadmoko/office/pptx"
)

const emuPerPoint = 12700

type pointEMU struct {
	X int64 `xml:"x,attr"`
	Y int64 `xml:"y,attr"`
}

type sizeEMU struct {
	Width  int64 `xml:"cx,attr"`
	Height int64 `xml:"cy,attr"`
}

type pptTransform struct {
	Offset      pointEMU `xml:"off"`
	Extent      sizeEMU  `xml:"ext"`
	ChildOffset pointEMU `xml:"chOff"`
	ChildExtent sizeEMU  `xml:"chExt"`
	Rotate      int32    `xml:"rot,attr"`
	FlipH       bool     `xml:"flipH,attr"`
	FlipV       bool     `xml:"flipV,attr"`
}

type pptColor struct {
	RGB struct {
		Value string `xml:"val,attr"`
	} `xml:"srgbClr"`
}

type pptRunStyle struct {
	Size   int      `xml:"sz,attr"`
	Bold   *bool    `xml:"b,attr"`
	Italic *bool    `xml:"i,attr"`
	Fill   pptPaint `xml:"solidFill"`
}

type pptRun struct {
	XMLName    xml.Name
	Text       string      `xml:"t"`
	Properties pptRunStyle `xml:"rPr"`
}

type pptParagraph struct {
	Runs  []pptRun          `xml:",any"`
	Style pptParagraphStyle `xml:"pPr"`
	End   pptRunStyle       `xml:"endParaRPr"`
}

type pptShape struct {
	Transform   *pptTransform   `xml:"spPr>xfrm"`
	Placeholder *pptPlaceholder `xml:"nvSpPr>nvPr>ph"`
	ListStyle   pptListStyle    `xml:"txBody>lstStyle"`
	Geometry    struct {
		Form string `xml:"prst,attr"`
	} `xml:"spPr>prstGeom"`
	Fill   pptColor `xml:"spPr>solidFill"`
	Stroke struct {
		Width  int64     `xml:"w,attr"`
		Color  pptColor  `xml:"solidFill"`
		Hidden *struct{} `xml:"noFill"`
	} `xml:"spPr>ln"`
	CustomGeometry *struct{} `xml:"spPr>custGeom"`
	Image          struct {
		Blip struct {
			ID string `xml:"embed,attr"`
		} `xml:"blip"`
		Crop pptRelativeRect `xml:"srcRect"`
	} `xml:"blipFill"`
	Body  pptTextBodyProperties `xml:"txBody>bodyPr"`
	Lines []pptParagraph        `xml:"txBody>p"`
}

type pptRelativeRect struct {
	Left   string `xml:"l,attr"`
	Top    string `xml:"t,attr"`
	Right  string `xml:"r,attr"`
	Bottom string `xml:"b,attr"`
}

func (r pptRelativeRect) fractions() (slidegeom.Crop, error) {
	var crop slidegeom.Crop
	for _, edge := range []struct {
		source string
		target *float64
	}{
		{r.Left, &crop.Left}, {r.Top, &crop.Top}, {r.Right, &crop.Right}, {r.Bottom, &crop.Bottom},
	} {
		if edge.source == "" {
			continue
		}
		value, percent := strings.CutSuffix(edge.source, "%")
		scale := 100000.0
		if percent {
			scale = 100
		}
		n, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return slidegeom.Crop{}, ErrInvalidOfficeDocument
		}
		*edge.target = n / scale
	}
	return crop, nil
}

type relatedParts struct {
	Items []struct {
		ID   string `xml:"Id,attr"`
		Path string `xml:"Target,attr"`
		Mode string `xml:"TargetMode,attr"`
		Type string `xml:"Type,attr"`
	} `xml:"Relationship"`
}

type packageTarget struct {
	path string
	kind string
}

func packageRelationships(ctx context.Context, files map[string]*zip.File, source string) (map[string]packageTarget, error) {
	name := path.Join(path.Dir(source), "_rels", path.Base(source)+".rels")
	part, err := findArchivePart(files, name)
	if err != nil {
		return nil, err
	}
	if part == nil {
		return nil, nil
	}
	data, err := readFile(ctx, part, maxText)
	if err != nil {
		return nil, err
	}
	var rels relatedParts
	if err := xml.Unmarshal(data, &rels); err != nil {
		return nil, err
	}
	targets := make(map[string]packageTarget, len(rels.Items))
	for _, rel := range rels.Items {
		if strings.EqualFold(rel.Mode, "external") {
			continue
		}
		target, ok := archivePath(source, rel.Path)
		if abs, found := strings.CutPrefix(rel.Path, "/"); found && filepathInArchive(abs) {
			target, ok = abs, true
		}
		if ok {
			targets[rel.ID] = packageTarget{path: target, kind: rel.Type}
		}
	}
	return targets, nil
}

func relatedID(attrs []xml.Attr) string {
	for _, attr := range attrs {
		if attr.Name.Local == "id" && strings.HasSuffix(attr.Name.Space, "/relationships") {
			return attr.Value
		}
	}
	return ""
}

func (c *OfficeConverter) renderPPTX(ctx context.Context, src io.ReaderAt, size int64, files map[string]*zip.File, dst io.Writer, warnings map[OfficeWarning]bool) error {
	presentation, err := pptx.Open(src, size)
	if err != nil {
		return err
	}
	main := strings.TrimPrefix(presentation.MainPart(), "/")
	data, err := readFile(ctx, files[main], maxText)
	if err != nil {
		return err
	}
	var deck struct {
		Size   sizeEMU `xml:"sldSz"`
		Slides []struct {
			Attributes []xml.Attr `xml:",any,attr"`
		} `xml:"sldIdLst>sldId"`
	}
	if err := xml.Unmarshal(data, &deck); err != nil || len(deck.Slides) == 0 {
		return ErrInvalidOfficeDocument
	}
	if len(deck.Slides) > maxPages {
		return ErrOfficeTooLarge
	}
	targets, err := packageRelationships(ctx, files, main)
	if err != nil {
		return err
	}
	styleName, err := pptRelationshipPart(targets, "tableStyles")
	if err != nil {
		return err
	}
	var tableStyles pptTableStyleList
	if err := readPPTPart(ctx, files, styleName, &tableStyles); err != nil {
		return err
	}
	printHidden := false
	foundProperties := false
	for _, target := range targets {
		switch target.kind {
		case "http://schemas.openxmlformats.org/officeDocument/2006/relationships/presProps",
			"http://purl.oclc.org/ooxml/officeDocument/relationships/presProps":
			if foundProperties {
				return fmt.Errorf("%w: multiple presentation properties parts", ErrInvalidOfficeDocument)
			}
			foundProperties = true
			data, err := readFile(ctx, files[target.path], maxText)
			if err != nil {
				return err
			}
			var properties struct {
				Print struct {
					HiddenSlides bool `xml:"hiddenSlides,attr"`
				} `xml:"prnPr"`
			}
			if err := xml.Unmarshal(data, &properties); err != nil {
				return err
			}
			printHidden = properties.Print.HiddenSlides
		}
	}
	l, err := c.newLayout(ctx, warnings)
	if err != nil {
		return err
	}
	l.width, l.height = float64(deck.Size.Width)/emuPerPoint, float64(deck.Size.Height)/emuPerPoint
	if l.width < 36 || l.width > 3000 || l.height < 36 || l.height > 3000 {
		return ErrInvalidOfficeDocument
	}
	warnings[OfficeLayoutChanged] = true
	for i, item := range deck.Slides {
		name := targets[relatedID(item.Attributes)].path
		if err := l.pptSlide(files, name, printHidden, targets, tableStyles); err != nil {
			return fmt.Errorf("slide %d: %w", i+1, err)
		}
	}
	if l.pdf.GetNumberOfPages() == 0 {
		return fmt.Errorf("%w: presentation contains no printable slides", ErrInvalidOfficeDocument)
	}
	return l.write(dst)
}

func (l *layout) pptSlide(files map[string]*zip.File, name string, printHidden bool, deck map[string]packageTarget, styles pptTableStyleList) error {
	defer func() { l.pptPictures = nil }()
	content, err := readFile(l.ctx, files[name], 16<<20)
	if err != nil {
		return err
	}
	// Decode the shape tree separately to preserve mixed shape and image order.
	var slide struct {
		ColorMap   *pptTableColorMap `xml:"clrMapOvr>overrideClrMapping"`
		Show       *bool             `xml:"show,attr"`
		Background pptColor          `xml:"cSld>bg>bgPr>solidFill"`
		Tree       struct {
			Body []byte `xml:",innerxml"`
		} `xml:"cSld>spTree"`
	}
	if err := xml.Unmarshal(content, &slide); err != nil {
		return err
	}
	if !printHidden && slide.Show != nil && !*slide.Show {
		return nil
	}
	targets, err := packageRelationships(l.ctx, files, name)
	if err != nil {
		return err
	}
	if err := l.page(); err != nil {
		return err
	}
	if r, g, b, ok := rgbColor(slide.Background.RGB.Value); ok {
		l.pdf.SetFillColor(r, g, b)
		l.pdf.RectFromUpperLeftWithStyle(0, 0, l.width, l.height, "F")
	}
	tableTheme := sync.OnceValues(func() (pptTableThemeContext, error) {
		return loadPPTTableTheme(l.ctx, files, targets, deck, slide.ColorMap)
	})
	placeholders := sync.OnceValues(func() (pptPlaceholderStyles, error) {
		return loadPPTPlaceholderStyles(l.ctx, files, targets)
	})
	decoder := xml.NewDecoder(bytes.NewReader(slide.Tree.Body))
	fallbackY := l.height * .09
	count := 0
	chartBudget := maxCells
	return l.pptShapes(decoder, targets, files, &fallbackY, &count, 0, pptPlacement{
		points: slidegeom.Translate(0, 0), sx: 1, sy: 1,
	}, styles, tableTheme, placeholders, &chartBudget)
}

type pptPlacement struct {
	points          slidegeom.Matrix
	sx, sy, degrees float64
	flipH, flipV    bool
}

func (t pptTransform) box() slidegeom.Rect {
	return slidegeom.Rect{
		X: float64(t.Offset.X) / emuPerPoint, Y: float64(t.Offset.Y) / emuPerPoint,
		W: float64(t.Extent.Width) / emuPerPoint, H: float64(t.Extent.Height) / emuPerPoint,
	}
}

func (t pptTransform) degrees() float64 { return float64(t.Rotate) / 60000 }

func (p pptPlacement) group(t pptTransform) (pptPlacement, error) {
	box := t.box()
	if box.W < 0 || box.H < 0 || t.ChildExtent.Width < 0 || t.ChildExtent.Height < 0 {
		return pptPlacement{}, ErrInvalidOfficeDocument
	}
	sx, sy := 1.0, 1.0
	cw, ch := float64(t.ChildExtent.Width)/emuPerPoint, float64(t.ChildExtent.Height)/emuPerPoint
	if cw != 0 {
		sx = box.W / cw
	}
	if ch != 0 {
		sy = box.H / ch
	}
	matrix := slidegeom.Around(box.X+box.W/2, box.Y+box.H/2, cw, ch, sx, sy, t.degrees(), t.FlipH, t.FlipV)
	return pptPlacement{
		points: p.points.Then(matrix.Then(slidegeom.Translate(-float64(t.ChildOffset.X)/emuPerPoint, -float64(t.ChildOffset.Y)/emuPerPoint))),
		sx:     p.sx * sx, sy: p.sy * sy, degrees: p.degrees + t.degrees(),
		flipH: p.flipH != t.FlipH, flipV: p.flipV != t.FlipV,
	}, nil
}

func (l *layout) pptShapes(decoder *xml.Decoder, targets map[string]packageTarget, files map[string]*zip.File, fallbackY *float64, count *int, depth int, placement pptPlacement, styles pptTableStyleList, tableTheme func() (pptTableThemeContext, error), placeholders func() (pptPlaceholderStyles, error), chartBudget *int) error {
	if depth > slidegeom.MaxGroupDepth {
		return ErrOfficeTooLarge
	}
	for {
		if err := l.ctx.Err(); err != nil {
			return err
		}
		tok, err := decoder.Token()
		if errors.Is(err, io.EOF) && depth == 0 {
			return nil
		}
		if err != nil {
			return err
		}
		if _, ok := tok.(xml.EndElement); ok {
			return nil // end of the current group
		}
		element, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		(*count)++
		if *count > 8192 {
			return ErrOfficeTooLarge
		}
		switch element.Name.Local {
		case "grpSp":
			if err := l.pptShapes(decoder, targets, files, fallbackY, count, depth+1, placement, styles, tableTheme, placeholders, chartBudget); err != nil {
				return err
			}
		case "grpSpPr":
			var group struct {
				Transform *pptTransform `xml:"xfrm"`
			}
			if err := decoder.DecodeElement(&group, &element); err != nil {
				return err
			}
			if group.Transform != nil && depth > 0 {
				placement, err = placement.group(*group.Transform)
				if err != nil {
					return err
				}
			}
		case "sp", "pic", "cxnSp":
			var shape pptShape
			if err := decoder.DecodeElement(&shape, &element); err != nil {
				return err
			}
			if element.Name.Local == "cxnSp" && shape.Geometry.Form == "" {
				shape.Geometry.Form = "line"
			}
			findPicture := pptPictureFiles(files, targets)
			shape.ListStyle.bindPictures(findPicture)
			for i := range shape.Lines {
				shape.Lines[i].Style.bindPicture(findPicture)
			}
			var inherited pptPlaceholderStyles
			if shape.Placeholder != nil && depth == 0 {
				inherited, err = placeholders()
				if err != nil {
					return err
				}
			}
			styled := inherited.apply(&shape)
			if err := l.pptElement(shape, targets, files, fallbackY, placement, depth > 0, styled); err != nil {
				return err
			}
		case "graphicFrame":
			var frame pptGraphicFrame
			if err := decoder.DecodeElement(&frame, &element); err != nil {
				return err
			}
			if frame.Table != nil {
				frame.Table.bindBulletPictures(pptPictureFiles(files, targets))
				theme, err := tableTheme()
				if err != nil {
					return err
				}
				style, err := styles.forTable(frame.Table.Properties)
				if err != nil {
					return err
				}
				if err := l.pptTable(frame, placement, style, theme); err != nil {
					return err
				}
			} else if frame.Chart != nil {
				if err := l.pptChart(frame, placement, targets, files, chartBudget); err != nil {
					return err
				}
			} else if depth > 0 {
				return fmt.Errorf("unsupported PowerPoint group member %s", element.Name.Local)
			}
		case "nvGrpSpPr", "extLst":
			if err := decoder.Skip(); err != nil {
				return err
			}
		default:
			if depth > 0 {
				return fmt.Errorf("unsupported PowerPoint group member %s", element.Name.Local)
			}
			if err := decoder.Skip(); err != nil {
				return err
			}
		}
	}
}

func (l *layout) pptChart(frame pptGraphicFrame, placement pptPlacement, targets map[string]packageTarget, files map[string]*zip.File, budget *int) error {
	part := targets[relatedID(frame.Chart.Attrs)].path
	file, err := findArchivePart(files, part)
	if err != nil {
		return err
	}
	if file == nil {
		return fmt.Errorf("%w: PowerPoint chart relationship is missing", ErrInvalidOfficeDocument)
	}
	data, err := readFile(l.ctx, file, maxText)
	if err != nil {
		return err
	}
	chart, err := decodeDrawingChart(l.ctx, nil, "", data, budget)
	if err != nil {
		return fmt.Errorf("%s: %w", part, err)
	}
	box := frame.Transform.box()
	return l.drawSlideShape(placement.shapeMatrix(box, frame.Transform), box.W, box.H, 1, func(layer *layout, x, y float64) error {
		return layer.sheetChart(chart, chartRect{x: x, y: y, w: box.W, h: box.H})
	})
}

func rgbColor(raw string) (uint8, uint8, uint8, bool) {
	value, err := strconv.ParseUint(raw, 16, 24)
	return uint8(value >> 16), uint8(value >> 8), uint8(value), len(raw) == 6 && err == nil
}

func (l *layout) pptElement(shape pptShape, targets map[string]packageTarget, files map[string]*zip.File, fallbackY *float64, placement pptPlacement, grouped, styled bool) error {
	var coords pptTransform
	if shape.Transform != nil {
		coords = *shape.Transform
	}
	box := coords.box()
	if box.W < 0 || box.H < 0 {
		return ErrInvalidOfficeDocument
	}
	var frame *pptTextFrame
	if shape.Body.AutoFit != nil && box.W > 0 && len(shape.Lines) != 0 {
		var err error
		frame, err = l.measurePPTTextFrame(shape.Body, shape.Lines, box.W, pptTableThemeContext{}, pptTextAppearance{})
		if err != nil {
			return err
		}
		if frame.width > 0 {
			box.W = max(box.W, frame.width+frame.left+frame.right)
			box.H = max(box.H, frame.height+frame.top+frame.bottom)
		}
	}
	if box.W == 0 || box.H == 0 {
		switch {
		case shape.Geometry.Form == "line":
			// Give horizontal and vertical lines a nonempty PDF form.
			box.W, box.H = max(.05, box.W), max(.05, box.H)
		case grouped:
			return fmt.Errorf("PowerPoint group member has no shape bounds")
		default:
			box = slidegeom.Rect{X: .08 * l.width, Y: *fallbackY, W: .84 * l.width, H: max(25, .16*l.height)}
			*fallbackY += box.H
		}
	}
	if frame == nil && styled {
		var err error
		frame, err = l.measurePPTTextFrame(shape.Body, shape.Lines, box.W, pptTableThemeContext{}, pptTextAppearance{})
		if err != nil {
			return err
		}
	}
	matrix := placement.shapeMatrix(box, coords)
	return l.drawSlideShape(matrix, box.W, box.H, shape.strokeWidth(), func(layer *layout, x, y float64) error {
		return layer.pptArtwork(shape, targets, files, x, y, box.W, box.H, grouped, frame)
	})
}

func (p pptPlacement) shapeMatrix(box slidegeom.Rect, coords pptTransform) slidegeom.Matrix {
	// DrawingML applies ancestor transforms to the center and combines their
	// scale, rotation and flips for the artwork.
	x, y := p.points.Apply(box.X+box.W/2, box.Y+box.H/2)
	return slidegeom.Around(x, y, box.W, box.H, p.sx, p.sy, p.degrees+coords.degrees(),
		p.flipH != coords.FlipH, p.flipV != coords.FlipV)
}

func (l *layout) pptArtwork(shape pptShape, targets map[string]packageTarget, files map[string]*zip.File, x, y, w, h float64, grouped bool, frame *pptTextFrame) error {
	if shape.Image.Blip.ID != "" {
		file := files[targets[shape.Image.Blip.ID].path]
		if file == nil {
			l.warnings[OfficeExternalImages] = true
			return nil
		}
		data, err := readFile(l.ctx, file, 32<<20)
		if err != nil {
			return err
		}
		img, err := decodeLocalImage(data)
		if errors.Is(err, ErrInvalidOfficeImage) && !grouped {
			return nil // The result already carries a layout warning.
		}
		if err != nil {
			return err
		}
		crop, err := shape.Image.Crop.fractions()
		if err != nil {
			return err
		}
		return l.drawOfficePicture(img, crop, x, y, w, h)
	}
	if err := l.pptGeometry(shape, x, y, w, h, grouped); err != nil {
		return err
	}
	if frame != nil {
		return l.drawPPTTextFrame(frame, x, y, w, h, shape.Body.Anchor)
	}
	top := y + 2
	for _, paragraph := range shape.Lines {
		if w <= 8 {
			continue
		}
		body, size := paragraph.text()
		lineHeight := size * 1.25
		if hasGothicText(body) {
			var err error
			top, err = l.pptParagraphWithFallback(body, x+4, top, w-8, y+h, size, lineHeight)
			if err != nil {
				return err
			}
			continue
		}
		lines, err := l.lines(body, size, w-8)
		if err != nil {
			return err
		}
		for _, line := range lines {
			if top+lineHeight > y+h {
				break
			}
			if err := l.line(line, x+4, top, lineHeight); err != nil {
				return err
			}
			top += lineHeight
		}
	}
	return nil
}

func (s pptShape) strokeWidth() float64 {
	return max(.1, min(100, float64(s.Stroke.Width)/emuPerPoint))
}

func (l *layout) pptGeometry(shape pptShape, x, y, w, h float64, grouped bool) error {
	if grouped && shape.CustomGeometry != nil {
		return errors.New("unsupported custom PowerPoint group geometry")
	}
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	var paint string
	if r, g, b, solid := rgbColor(shape.Fill.RGB.Value); solid {
		l.pdf.SetFillColor(r, g, b)
		paint = "F"
	}
	if r, g, b, solid := rgbColor(shape.Stroke.Color.RGB.Value); solid && shape.Stroke.Hidden == nil {
		l.pdf.SetStrokeColor(r, g, b)
		l.pdf.SetLineWidth(shape.strokeWidth())
		paint += "D"
	}
	if shape.Geometry.Form == "line" || shape.Geometry.Form == "straightConnector1" {
		if shape.Stroke.Hidden == nil {
			l.pdf.Line(x, y, x+w, y+h)
		}
		return nil
	}
	switch shape.Geometry.Form {
	case "", "rect", "roundRect", "ellipse", "triangle", "flowChartExtract", "flowChartDelay", "diamond":
	default:
		if grouped {
			return fmt.Errorf("unsupported PowerPoint group shape %q", shape.Geometry.Form)
		}
	}
	if paint == "" {
		return nil
	}
	switch shape.Geometry.Form {
	case "rect":
		l.pdf.RectFromUpperLeftWithStyle(x, y, w, h, paint)
	case "roundRect":
		radius := math.Min(w, h) / 6
		points := make([]gopdf.Point, 0, 36)
		corners := [...]gopdf.Point{{X: x + w - radius, Y: y + radius}, {X: x + w - radius, Y: y + h - radius}, {X: x + radius, Y: y + h - radius}, {X: x + radius, Y: y + radius}}
		for corner, center := range corners {
			for i := range 9 {
				sin, cos := math.Sincos(float64((corner-1)*8+i) * math.Pi / 16)
				points = append(points, gopdf.Point{X: center.X + radius*cos, Y: center.Y + radius*sin})
			}
		}
		l.pdf.Polygon(points, paint)
	case "ellipse":
		drawSlideEllipse(&l.pdf, x, y, w, h, paint)
	case "triangle", "flowChartExtract":
		l.pdf.Polygon([]gopdf.Point{{X: x + w/2, Y: y}, {X: x + w, Y: y + h}, {X: x, Y: y + h}}, paint)
	case "diamond":
		l.pdf.Polygon([]gopdf.Point{{X: x + w/2, Y: y}, {X: x + w, Y: y + h/2}, {X: x + w/2, Y: y + h}, {X: x, Y: y + h/2}}, paint)
	case "flowChartDelay":
		points := []gopdf.Point{{X: x, Y: y}}
		for i := range 25 {
			sin, cos := math.Sincos(float64(i-12) * math.Pi / 24)
			points = append(points, gopdf.Point{X: x + w*(1+cos)/2, Y: y + h*(1+sin)/2})
		}
		l.pdf.Polygon(append(points, gopdf.Point{X: x, Y: y + h}), paint)
	}
	return nil
}
