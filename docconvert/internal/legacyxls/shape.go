package legacyxls

import (
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

// Shape is anchored to cells or positioned in the coordinate space of a group.
type Shape struct {
	Anchor          sheetplot.ChartAnchor
	ChildFrame      slidegeom.Rect // Position relative to the group's coordinate origin.
	GroupBounds     slidegeom.Rect
	Children        []*Shape
	Image           officeart.Picture
	Crop            slidegeom.Crop
	Kind            uint16
	Paths           []slidegeom.Path
	Text            *ShapeText
	Dashes          []float64
	Rotation        float64
	Filled, Stroked bool
	Fill, Stroke    uint32
	StrokeWidth     float64
	LineJoin        int
	LineCap         int
	FlipH, FlipV    bool
	DrawOrder       int
}

func (d excelDrawing) transformShape() Shape {
	return Shape{Kind: d.kind, FlipH: d.flags&0x40 != 0, FlipV: d.flags&0x80 != 0, Rotation: float64(int32(d.rotation)) / 65536}
}

func (d excelDrawing) printableShape(txo *drawingText, fonts []drawingFont, palette []uint32) (Shape, error) {
	shape := d.transformShape()
	shape.Filled, shape.Stroked, shape.Fill = true, true, 0xffffff
	shape.StrokeWidth, shape.LineJoin = .75, 1
	freeform := officeart.Freeform{Right: 21600, Bottom: 21600}
	var fillType, lineType, shadow, textID, textFlow, textWrap uint32
	text := ShapeText{Left: 7.2, Right: 7.2, Top: 3.6, Bottom: 3.6}
	var unsupportedFill, unsupportedStroke bool
	if d.flags&0x11d != 0 {
		return Shape{}, fmt.Errorf("%w: worksheet group or OLE shape", ErrUnsupportedLayout)
	}
	for _, rec := range d.properties {
		tableSize := int(rec.flags>>4) * 6
		payload := rec.body[tableSize:]
		for i := 0; i < tableSize; i += 6 {
			prop, value := le.Uint16(rec.body[i:]), le.Uint32(rec.body[i+2:])
			id := prop & 0x3fff
			if prop&0x8000 != 0 {
				var data []byte
				var err error
				data, payload, err = officeart.ComplexProperty(id, value, payload)
				if err != nil {
					return Shape{}, fmt.Errorf("%w: %w", ErrUnsupportedLayout, err)
				}
				switch id {
				case 0x0145:
					freeform.Vertices = data
				case 0x0146:
					freeform.Segments = data
				case 0x00c0: // WordArt text is not stored in TxO.
					if len(data) > 2 {
						return Shape{}, fmt.Errorf("%w: worksheet WordArt", ErrUnsupportedLayout)
					}
				}
				continue
			}
			switch id {
			case 0x0080:
				textID = value
			case 0x0081:
				text.Left = float64(int32(value)) / 12700
			case 0x0082:
				text.Top = float64(int32(value)) / 12700
			case 0x0083:
				text.Right = float64(int32(value)) / 12700
			case 0x0084:
				text.Bottom = float64(int32(value)) / 12700
			case 0x0085:
				textWrap = value
			case 0x0088:
				textFlow = value
			case 0x0140:
				freeform.Left = int32(value)
			case 0x0141:
				freeform.Top = int32(value)
			case 0x0142:
				freeform.Right = int32(value)
			case 0x0143:
				freeform.Bottom = int32(value)
			case 0x0144:
				freeform.Mode = value
			case 0x0180:
				fillType = value
			case 0x0181:
				shape.Fill = value
			case 0x0182:
				unsupportedFill = unsupportedFill || value != 65536
			case 0x01bf:
				if value&(1<<20) != 0 {
					shape.Filled = value&(1<<4) != 0
				}
			case 0x01c0:
				shape.Stroke = value
			case 0x01c1:
				unsupportedStroke = unsupportedStroke || value != 65536
			case 0x01c4:
				lineType = value
			case 0x01cb:
				shape.StrokeWidth = float64(value) / 12700
			case 0x01ce:
				var ok bool
				shape.Dashes, ok = officeart.DashPattern(value)
				unsupportedStroke = unsupportedStroke || !ok
			case 0x01cd, 0x01d0, 0x01d1:
				unsupportedStroke = unsupportedStroke || value != 0
			case 0x01d7:
				// OfficeArt bevel, miter, round map to the PDF join numbers.
				switch value {
				case 0:
					shape.LineJoin = 2
				case 1:
					shape.LineJoin = 0
				case 2:
					shape.LineJoin = 1
				default:
					unsupportedStroke = true
				}
			case 0x01d8:
				// OfficeArt round, square, flat use PDF cap values 1, 2, 0.
				if value <= 2 {
					shape.LineCap = int((value + 1) % 3)
				} else {
					unsupportedStroke = true
				}
			case 0x01ff:
				if value&(1<<19) != 0 {
					shape.Stroked = value&(1<<3) != 0
				}
			case 0x023f:
				if value&(1<<17) != 0 {
					shadow = value & (1 << 1)
				}
			}
		}
	}
	if textID != 0 && txo == nil || shadow != 0 ||
		shape.Filled && (fillType != 0 || shape.Fill > 0xffffff || unsupportedFill) ||
		shape.Stroked && (lineType != 0 || shape.Stroke > 0xffffff || shape.StrokeWidth > 256 || unsupportedStroke) {
		return Shape{}, fmt.Errorf("%w: worksheet shape styling", ErrUnsupportedLayout)
	}
	if txo != nil && len(txo.units) != 0 {
		if textFlow != 0 || textWrap > 2 || min(text.Left, text.Top, text.Right, text.Bottom) < 0 {
			return Shape{}, fmt.Errorf("%w: worksheet text flow or insets", ErrUnsupportedLayout)
		}
		text.NoWrap = textWrap == 2
		var err error
		shape.Text, err = txo.printable(fonts, palette, text)
		if err != nil {
			return Shape{}, err
		}
	}
	if len(freeform.Vertices) != 0 || len(freeform.Segments) != 0 {
		paths, err := freeform.Paths()
		if err != nil {
			return Shape{}, fmt.Errorf("%w: %w", ErrUnsupportedLayout, err)
		}
		shape.Paths = paths
		return shape, nil
	}
	switch d.kind {
	case officeart.Rectangle, officeart.TextBox, officeart.Ellipse, officeart.Diamond, officeart.Triangle, officeart.RightTriangle:
		return shape, nil
	default:
		return Shape{}, fmt.Errorf("%w: OfficeArt shape type %d", ErrUnsupportedLayout, d.kind)
	}
}
