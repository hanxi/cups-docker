package legacyxls

import (
	"errors"
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

type excelDrawing struct {
	anchor       *sheetplot.ChartAnchor
	groupBounds  *slidegeom.Rect
	childAnchor  *slidegeom.Rect
	parent       int
	client       bool
	hidden       bool
	kind         uint16
	flags        uint32
	properties   []artRecord
	picture      uint32
	printPicture uint32
	rotation     uint32
	crop         slidegeom.Crop
}

func readDrawings(data []byte) ([]excelDrawing, error) {
	var drawings []excelDrawing
	var visit func([]byte, *excelDrawing, int, int) error
	visit = func(data []byte, drawing *excelDrawing, parent, depth int) error {
		if depth > 16 {
			return fmt.Errorf("%w: OfficeArt nesting limit", ErrUnsupportedLayout)
		}
		for len(data) > 0 {
			rec, rest, err := readArtRecord(data)
			if err != nil {
				return err
			}
			body := rec.body
			data = rest
			switch rec.kind {
			case 0xf003: // SpgrContainer, with its frame before its children.
				leader, members, err := readArtRecord(body)
				if err != nil || leader.kind != 0xf004 {
					return fmt.Errorf("%w: incomplete Excel drawing group", ErrUnsupportedLayout)
				}
				frame := excelDrawing{parent: parent}
				if err := visit(leader.body, &frame, parent, depth+1); err != nil {
					return err
				}
				childParent := parent
				if frame.client {
					if frame.flags&1 != 0 {
						childParent = len(drawings)
					}
					drawings = append(drawings, frame)
				} else if parent >= 0 && frame.flags&1 != 0 {
					return fmt.Errorf("%w: nested Excel drawing group has no object", ErrUnsupportedLayout)
				}
				if err := visit(members, nil, childParent, depth+1); err != nil {
					return err
				}
			case 0xf004: // SpContainer.
				shape := excelDrawing{parent: parent}
				if err := visit(body, &shape, parent, depth+1); err != nil {
					return err
				}
				if shape.client {
					drawings = append(drawings, shape)
				}
			case 0xf00a: // OfficeArtFSP.
				if drawing != nil && len(body) >= 8 {
					drawing.kind = rec.flags >> 4
					drawing.flags = le.Uint32(body[4:])
				}
			case 0xf00b, 0xf121, 0xf122: // Shape properties.
				if drawing != nil {
					drawing.properties = append(drawing.properties, rec)
					if err := drawing.readPictureProperties(rec); err != nil {
						return err
					}
				}
			case 0xf009, 0xf00f: // Group coordinates and a child's rectangle.
				if drawing == nil || len(body) != 16 {
					return errors.New("invalid Excel group bounds or child anchor")
				}
				if rec.kind == 0xf009 {
					drawing.groupBounds = drawingRectangle(body)
				} else {
					drawing.childAnchor = drawingRectangle(body)
				}
			case 0xf010: // ClientAnchorSheet.
				if drawing == nil || drawing.anchor != nil || len(body) != 18 {
					return errors.New("invalid Excel drawing anchor")
				}
				anchor := sheetplot.ChartAnchor{
					Left: int(le.Uint16(body[2:])) + 1, LeftFraction: int(le.Uint16(body[4:])),
					Top: int(le.Uint16(body[6:])) + 1, TopFraction: int(le.Uint16(body[8:])),
					Right: int(le.Uint16(body[10:])) + 1, RightFraction: int(le.Uint16(body[12:])),
					Bottom: int(le.Uint16(body[14:])) + 1, BottomFraction: int(le.Uint16(body[16:])),
				}
				if anchor.Right > 256 || anchor.Left > 256 ||
					anchor.LeftFraction > 1024 || anchor.RightFraction > 1024 ||
					anchor.TopFraction > 256 || anchor.BottomFraction > 256 {
					return errors.New("invalid Excel drawing coordinates")
				}
				anchor.Left, anchor.LeftFraction = anchor.Left+anchor.LeftFraction/1024, anchor.LeftFraction%1024
				anchor.Right, anchor.RightFraction = anchor.Right+anchor.RightFraction/1024, anchor.RightFraction%1024
				anchor.Top, anchor.TopFraction = anchor.Top+anchor.TopFraction/256, anchor.TopFraction%256
				anchor.Bottom, anchor.BottomFraction = anchor.Bottom+anchor.BottomFraction/256, anchor.BottomFraction%256
				drawing.anchor = &anchor
			case 0xf011: // ClientData links this shape to an OBJ.
				if drawing == nil {
					return errors.New("Excel drawing missing shape container")
				}
				drawing.client = true
			default:
				if rec.flags&15 == 15 {
					if err := visit(body, drawing, parent, depth+1); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	if err := visit(data, nil, -1, 0); err != nil {
		return nil, err
	}
	return drawings, nil
}

func drawingRectangle(body []byte) *slidegeom.Rect {
	x, y := float64(int32(le.Uint32(body))), float64(int32(le.Uint32(body[4:])))
	return &slidegeom.Rect{
		X: x, Y: y,
		W: float64(int32(le.Uint32(body[8:]))) - x, H: float64(int32(le.Uint32(body[12:]))) - y,
	}
}

func (d *excelDrawing) readPictureProperties(rec artRecord) error {
	count := int(rec.flags >> 4)
	if count*6 > len(rec.body) {
		return errors.New("truncated Excel OfficeArt properties")
	}
	for i := range count {
		p := rec.body[i*6:]
		id, value := le.Uint16(p), le.Uint32(p[2:])
		switch id {
		case 0x0004:
			d.rotation = value
		case 0x0100:
			d.crop.Top = float64(int32(value)) / 65536
		case 0x0101:
			d.crop.Bottom = float64(int32(value)) / 65536
		case 0x0102:
			d.crop.Left = float64(int32(value)) / 65536
		case 0x0103:
			d.crop.Right = float64(int32(value)) / 65536
		case 0x4104:
			d.picture = value
		case 0x410f:
			d.printPicture = value
		case 0x03bf: // GroupShapeBooleanProperties, fHidden.
			if value&(1<<17) != 0 {
				d.hidden = value&(1<<1) != 0
			}
		}
	}
	return nil
}

type sheetObject struct {
	kind  uint16
	print bool
	text  *drawingText
	chart *pendingChart
}

func readSheetObject(data []byte) (sheetObject, error) {
	if len(data) < 10 || le.Uint16(data) != 0x15 || le.Uint16(data[2:]) != 0x12 {
		return sheetObject{}, fmt.Errorf("%w: invalid Excel drawing object", ErrUnsupportedLayout)
	}
	return sheetObject{kind: le.Uint16(data[4:]), print: le.Uint16(data[8:])&0x10 != 0}, nil
}

// A complete Obj ends with FtEnd. An incomplete Obj can own its own Continue
// record, whose bytes do not belong to the OfficeArt drawing.
func endsDrawingObject(data []byte) bool {
	for len(data) >= 4 {
		kind, size := le.Uint16(data), int(le.Uint16(data[2:]))
		if kind == 0 {
			return size == 0
		}
		if size > len(data)-4 {
			return false
		}
		data = data[4+size:]
	}
	return false
}

func (s *sink) attachDrawings(data []byte, objects []sheetObject, printNotes bool) error {
	if len(data) == 0 && len(objects) == 0 {
		return nil
	}
	drawings, err := readDrawings(data)
	if err != nil {
		return err
	}
	if len(drawings) != len(objects) {
		return fmt.Errorf("%w: Excel drawing objects and anchors do not match", ErrUnsupportedLayout)
	}
	index := s.metadata[s.next-1].index
	shapes := make([]*Shape, len(drawings))
	for i, object := range objects {
		drawing := drawings[i]
		if object.kind == 0x19 { // Note
			if printNotes {
				return fmt.Errorf("%w: worksheet requests printed cell notes", ErrUnsupportedLayout)
			}
			continue
		}
		if !object.print || drawing.hidden || drawing.flags&(1<<3) != 0 { // fDeleted
			continue
		}
		inGroup := drawing.parent >= 0
		var relative slidegeom.Rect
		anchor := drawing.anchor
		if inGroup {
			parent := shapes[drawing.parent]
			if parent == nil {
				continue // The group containing this shape is hidden or non-printing.
			}
			bounds := drawings[drawing.parent].groupBounds
			child := drawing.childAnchor
			if child == nil || child.W < 0 || child.H < 0 {
				return fmt.Errorf("%w: invalid Excel child drawing bounds", ErrUnsupportedLayout)
			}
			if child.W == 0 || child.H == 0 {
				continue
			}
			relative = slidegeom.Rect{
				X: child.X - bounds.X, Y: child.Y - bounds.Y, W: child.W, H: child.H,
			}
		} else {
			if anchor == nil {
				return fmt.Errorf("%w: printable Excel drawing object %d", ErrUnsupportedLayout, object.kind)
			}
			w := (anchor.Right-anchor.Left)*1024 + anchor.RightFraction - anchor.LeftFraction
			h := (anchor.Bottom-anchor.Top)*256 + anchor.BottomFraction - anchor.TopFraction
			if w < 0 || h < 0 {
				return errors.New("reversed Excel drawing anchor")
			}
			if w == 0 || h == 0 {
				continue
			}
		}
		shape := drawing.transformShape()
		switch {
		case object.kind == 5 && object.chart != nil && !inGroup:
			object.chart.chart.Anchor = anchor
			object.chart.chart.DrawOrder = i
			s.charts[index] = append(s.charts[index], *object.chart)
			continue
		case object.kind == 8:
			id := drawing.picture
			if drawing.printPicture != 0 {
				id = drawing.printPicture
			}
			picture, err := s.resolvePicture(id)
			if err != nil {
				return err
			}
			if !inGroup && shape.Rotation == 0 && !shape.FlipH && !shape.FlipV {
				s.pictures[s.sheet] = append(s.pictures[s.sheet], Picture{Anchor: *anchor, Image: picture, Crop: drawing.crop, DrawOrder: i})
				continue
			}
			shape.Image, shape.Crop = picture, drawing.crop
		case object.kind == 0 && drawing.flags&1 != 0:
			bounds := drawing.groupBounds
			if bounds == nil || bounds.W <= 0 || bounds.H <= 0 {
				return fmt.Errorf("%w: invalid Excel drawing group frame", ErrUnsupportedLayout)
			}
			if object.text != nil {
				return fmt.Errorf("%w: text on an Excel drawing group frame", ErrUnsupportedLayout)
			}
			shape.GroupBounds = *bounds
		case object.kind == 2 || object.kind == 3 || object.kind == 6 || object.kind == 9 || object.kind == 0x1e:
			var err error
			shape, err = drawing.printableShape(object.text, s.drawingFonts, s.drawingPalette)
			if err != nil {
				return fmt.Errorf("Excel drawing object %d: %w", object.kind, err)
			}
			if !shape.Filled && !shape.Stroked && shape.Text == nil {
				continue
			}
		default:
			return fmt.Errorf("%w: printable Excel drawing object %d", ErrUnsupportedLayout, object.kind)
		}
		if inGroup {
			shape.ChildFrame = relative
			parent := shapes[drawing.parent]
			parent.Children = append(parent.Children, &shape)
		} else {
			shape.Anchor, shape.DrawOrder = *anchor, i
		}
		shapes[i] = &shape
	}
	for i, shape := range shapes {
		if shape != nil && drawings[i].parent < 0 && (drawings[i].flags&1 == 0 || len(shape.Children) != 0) {
			s.shapes[s.sheet] = append(s.shapes[s.sheet], *shape)
		}
	}
	return nil
}
