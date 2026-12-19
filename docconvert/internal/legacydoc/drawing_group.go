package legacydoc

import (
	"encoding/binary"
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

// DrawingMember has a transform from its local space into the anchored
// drawing's frame. Members are emitted in OfficeArt painting order.
type DrawingMember struct {
	TextBox                *DrawingTextBox
	Shadows                []DrawingShadow
	Kind                   uint16
	Width, Height          float64
	Transform              slidegeom.Matrix
	Image                  officeart.Picture
	FillImage              officeart.Picture
	Gradient               *officeart.LinearGradient
	Tile                   *officeart.TileFill
	Crop                   slidegeom.Crop
	Effects                PictureEffects
	FillColor, StrokeColor uint32
	Fill, Stroke           bool
	StrokeWidth            float64
	StrokeDashes           []float64
}

type drawingResources struct {
	image   func(uint32) (officeart.Picture, error)
	textBox func(wordDrawingShape) (*DrawingTextBox, error)
}

func wordPrimitive(kind uint16) bool {
	switch kind {
	case officeart.Rectangle, officeart.Ellipse, officeart.Diamond, officeart.Triangle,
		officeart.RightTriangle, officeart.Line, officeart.StraightConnector:
		return true
	}
	return false
}

// Word child and group rectangle coordinates use twip units.
func wordDrawingBox(data []byte) *slidegeom.Rect {
	if len(data) != 16 {
		return nil
	}
	f := func(i int) float64 { return float64(int32(binary.LittleEndian.Uint32(data[i:]))) / 20 }
	left, top, right, bottom := f(0), f(4), f(8), f(12)
	return &slidegeom.Rect{X: left, Y: top, W: right - left, H: bottom - top}
}

func readWordDrawingMember(kind uint16, body []byte) (uint32, wordDrawingShape, error) {
	if kind == 0xf004 {
		return readWordDrawingShape(body)
	}
	if kind != 0xf003 {
		return 0, wordDrawingShape{}, fmt.Errorf("%w: unexpected Word group record 0x%04x", ErrUnsupportedLayout, kind)
	}
	record, _, frame, children := pictureRecord(body)
	if record != 0xf004 || len(children) == 0 {
		return 0, wordDrawingShape{}, fmt.Errorf("%w: incomplete Word group", ErrUnsupportedLayout)
	}
	id, group, err := readWordDrawingShape(frame)
	group.groupMembers = children
	return id, group, err
}

func (shape wordDrawingShape) drawingMembers(frame slidegeom.Rect, resources drawingResources, count *int) ([]DrawingMember, error) {
	var members []DrawingMember
	inner := shape.groupBounds
	if inner == nil || inner.W <= 0 || inner.H <= 0 {
		return nil, fmt.Errorf("%w: invalid Word group coordinates", ErrUnsupportedLayout)
	}
	matrix := slidegeom.Matrix{A: frame.W / inner.W, D: frame.H / inner.H}
	matrix = matrix.Then(slidegeom.Translate(-inner.X, -inner.Y))
	err := walkWordDrawingGroup(shape.groupMembers, matrix, resources, count, 1, &members)
	return members, err
}

func walkWordDrawingGroup(data []byte, parent slidegeom.Matrix, resources drawingResources, count *int, depth int, out *[]DrawingMember) error {
	if depth > slidegeom.MaxGroupDepth {
		return fmt.Errorf("%w: Word group nesting limit", ErrUnsupportedLayout)
	}
	for len(data) > 0 {
		kind, _, body, rest := pictureRecord(data)
		_, shape, err := readWordDrawingMember(kind, body)
		if err != nil {
			return err
		}
		data = rest
		(*count)++
		if *count > 8192 {
			return fmt.Errorf("%w: Word group drawing member limit", ErrUnsupportedLayout)
		}
		if shape.flags&(1<<3) != 0 { // fDeleted
			continue
		}
		box := shape.childAnchor
		flags := shape.flags &^ (wordFlipH | wordFlipV)
		if box == nil || box.W < 0 || box.H < 0 || shape.unsupported {
			return fmt.Errorf("%w: Word group member geometry", ErrUnsupportedLayout)
		}
		if shape.groupMembers != nil {
			if shape.textID != 0 {
				return fmt.Errorf("%w: text on a Word group frame", ErrUnsupportedLayout)
			}
			inner := shape.groupBounds
			if inner == nil || inner.W <= 0 || inner.H <= 0 || box.W <= 0 || box.H <= 0 || flags&^0x800 != 0x203 || shape.shadow.enabled {
				return fmt.Errorf("%w: nested Word group coordinates", ErrUnsupportedLayout)
			}
			m := slidegeom.Around(box.X+box.W/2, box.Y+box.H/2, inner.W, inner.H,
				box.W/inner.W, box.H/inner.H, shape.style.Rotation, shape.style.FlipH, shape.style.FlipV)
			m = parent.Then(m.Then(slidegeom.Translate(-inner.X, -inner.Y)))
			if err := walkWordDrawingGroup(shape.groupMembers, m, resources, count, depth+1, out); err != nil {
				return err
			}
			continue
		}
		if flags != 0xa02 {
			return fmt.Errorf("%w: Word group member flags 0x%x", ErrUnsupportedLayout, flags)
		}
		m := parent.Then(slidegeom.Shape(*box, shape.style.Rotation, shape.style.FlipH, shape.style.FlipV))
		member, err := shape.drawingMember(box.W, box.H, m, resources)
		if err != nil {
			return err
		}
		*out = append(*out, member)
	}
	return nil
}

func (shape wordDrawingShape) drawingMember(w, h float64, m slidegeom.Matrix, resources drawingResources) (DrawingMember, error) {
	line := shape.kind == officeart.Line || shape.kind == officeart.StraightConnector
	stroke := shape.border || !shape.borderSet && wordPrimitive(shape.kind)
	member := DrawingMember{Kind: shape.kind, Transform: m, Width: w, Height: h, Crop: shape.style.Crop, Effects: shape.style.Effects,
		StrokeColor: shape.borderColor, Stroke: stroke, StrokeWidth: shape.borderWidth}
	if (w <= 0 || h <= 0) && !line {
		return member, fmt.Errorf("%w: empty Word drawing member", ErrUnsupportedLayout)
	}
	if member.Stroke && (shape.unsupportedBorder || member.StrokeWidth < 0 || member.StrokeWidth > 256 || member.StrokeColor > 0xffffff) {
		return member, fmt.Errorf("%w: Word group member paint", ErrUnsupportedLayout)
	}
	if stroke && shape.borderDash != 0 {
		dashes, ok := officeart.DashPattern(shape.borderDash)
		if !ok {
			return member, fmt.Errorf("%w: Word preset stroke dash", ErrUnsupportedLayout)
		}
		member.StrokeDashes = dashes
	}
	if err := shape.fill.apply(&member, resources); err != nil {
		return member, err
	}
	shadows, err := shape.shadow.layers(member)
	if err != nil {
		return member, err
	}
	member.Shadows = shadows
	if shape.textID != 0 {
		if shape.kind == officeart.PictureFrame || resources.textBox == nil {
			return member, fmt.Errorf("%w: Word drawing text", ErrUnsupportedLayout)
		}
		member.TextBox, err = resources.textBox(shape)
		if err != nil {
			return member, err
		}
	}
	switch {
	case shape.kind == officeart.PictureFrame:
		var err error
		member.Image, err = resources.image(shape.blip)
		return member, err
	case (wordPrimitive(shape.kind) || shape.kind == officeart.TextBox) && shape.blip == 0 && !shape.customGeometry:
		return member, nil
	default:
		return member, fmt.Errorf("%w: Word drawing member type %d", ErrUnsupportedLayout, shape.kind)
	}
}
