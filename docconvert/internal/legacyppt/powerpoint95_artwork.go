package legacyppt

import (
	"context"
	"encoding/binary"
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

type ppt95Artwork struct {
	width, height float64
	rulers        []ppt95Record
	pictures      []ppt95Record
	fonts         []ppt95Font
	pictureCache  map[uint32]officeart.Picture
}

func newPPT95Artwork(width, height float64, data []byte) (*ppt95Artwork, error) {
	env, err := ppt95Records(data)
	if err != nil {
		return nil, err
	}
	rulers, err := ppt95Slots(ppt95Find(env, 4016), 4069)
	if err != nil {
		return nil, err
	}
	pictures, err := ppt95Slots(ppt95Find(env, 2006), 4028)
	if err != nil {
		return nil, err
	}
	fonts, err := ppt95Fonts(ppt95Find(env, 2005))
	if err != nil {
		return nil, err
	}
	return &ppt95Artwork{width: width, height: height, rulers: rulers, pictures: pictures, fonts: fonts,
		pictureCache: make(map[uint32]officeart.Picture)}, nil
}

func ppt95Slots(data []byte, kind uint32) ([]ppt95Record, error) {
	records, err := ppt95Records(data)
	if err != nil {
		return nil, err
	}
	var slots []ppt95Record
	var value ppt95Record
	for _, record := range records {
		switch record.kind {
		case kind:
			value = record
		case 2017:
			if len(slots) >= 4096 {
				return nil, fmt.Errorf("%w: PowerPoint 95 resource count", ErrUnsupportedLayout)
			}
			slots = append(slots, value)
			value = ppt95Record{}
		}
	}
	return slots, nil
}

type ppt95Palette [8]uint32

func ppt95Colors(page ppt95Page, palette ppt95Palette) (ppt95Palette, error) {
	if scheme := ppt95Find(page.parts, ppt95Scheme); scheme != nil {
		parts, err := ppt95Records(scheme)
		if err != nil {
			return palette, err
		}
		colors := ppt95Find(parts, 2031)
		if len(colors) < 4 {
			return palette, malformed("missing PowerPoint 95 color scheme")
		}
		count := min(binary.LittleEndian.Uint32(colors), uint32(len(palette)))
		if int(count)*4+4 > len(colors) {
			return palette, malformed("truncated PowerPoint 95 color scheme")
		}
		for i := range count {
			palette[i] = binary.LittleEndian.Uint32(colors[4+i*4:]) & 0xffffff
		}
	}
	return palette, nil
}

func (p ppt95Palette) color(data []byte) (uint32, error) {
	switch index := data[3]; {
	case index == 0xfe:
		return binary.LittleEndian.Uint32(data) & 0xffffff, nil
	case int(index) < len(p):
		return p[index], nil
	default:
		return 0, fmt.Errorf("%w: PowerPoint 95 color index %d", ErrUnsupportedLayout, index)
	}
}

func (d *ppt95Artwork) slide(ctx context.Context, number int, page, master ppt95Page) (Slide, error) {
	// RGB bytes are stored in little-endian order, as in OfficeArt.
	defaults := ppt95Palette{0xffffff, 0, 0x969696, 0, 0x99cc00, 0xcc3333, 0xffcccc, 0xb2b2b2}
	masterPalette, err := ppt95Colors(master, defaults)
	if err != nil {
		return Slide{}, err
	}
	palette := masterPalette
	if master.parts == nil || !page.followsMaster(17) {
		palette, err = ppt95Colors(page, palette)
		if err != nil {
			return Slide{}, err
		}
	}
	background, bgPalette := page, palette
	if master.parts != nil && page.followsMaster(20) {
		background, bgPalette = master, masterPalette
	}
	fill, err := ppt95Background(background, bgPalette)
	if err != nil {
		return Slide{}, err
	}
	slide := Slide{Number: number, Width: d.width, Height: d.height, Background: &Background{Color: fill}}
	if master.parts != nil && page.followsMaster(16) {
		slide.Elements, err = d.drawings(ctx, ppt95Find(master.parts, ppt95Objects), masterPalette, nil, true, 0)
		if err != nil {
			return Slide{}, fmt.Errorf("master: %w", err)
		}
	}
	slide.Elements, err = d.drawings(ctx, ppt95Find(page.parts, ppt95Objects), palette, slide.Elements, false, 0)
	return slide, err
}

func ppt95Background(page ppt95Page, palette ppt95Palette) (uint32, error) {
	shape := ppt95Find(page.parts, ppt95Shape)
	if shape == nil {
		return palette[0], nil
	}
	parts, err := ppt95Records(shape)
	if err != nil {
		return 0, err
	}
	format := ppt95Find(parts, ppt95Format)
	if len(format) < 24 {
		return 0, malformed("truncated PowerPoint 95 background")
	}
	if format[12] == 0xff || format[12] == 1 {
		return 0xffffff, nil
	}
	switch format[13] {
	case 1:
		return palette.color(format[20:24])
	case 2:
		return palette[0], nil
	default:
		return 0, fmt.Errorf("%w: PowerPoint 95 background fill type %d", ErrUnsupportedLayout, format[13])
	}
}

func (d *ppt95Artwork) drawings(ctx context.Context, data []byte, palette ppt95Palette, elements []Element, master bool, depth int) ([]Element, error) {
	if depth > 32 {
		return nil, fmt.Errorf("%w: PowerPoint 95 group depth", ErrUnsupportedLayout)
	}
	objects, err := ppt95Records(data)
	if err != nil {
		return nil, err
	}
	for _, object := range objects {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(elements) >= 10000 {
			return nil, fmt.Errorf("%w: PowerPoint 95 slide object count", ErrUnsupportedLayout)
		}
		if object.kind == 2001 { // Object count in a group.
			continue
		}
		parts, err := ppt95Records(object.data)
		if err != nil {
			return nil, err
		}
		if object.kind == ppt95Group {
			elements, err = d.drawings(ctx, ppt95Find(parts, ppt95List), palette, elements, master, depth+1)
		} else if object.kind != ppt95Placeholder || !master {
			var element Element
			element, err = d.element(ctx, object.kind, parts, palette)
			if err == nil && (element.Text != "" || element.Style.Filled || element.Style.Stroked || !element.Image.Empty()) {
				if !element.Image.Empty() && element.Style.Filled {
					background := Element{Kind: element.Kind, Width: element.Width, Height: element.Height,
						Transform: element.Transform, Style: ShapeStyle{Filled: true, Fill: element.Style.Fill},
						FillTransparency: element.FillTransparency}
					elements = append(elements, background)
					element.Style.Filled = false
				}
				elements = append(elements, element)
			}
		}
		if err != nil {
			return nil, err
		}
	}
	return elements, nil
}

func (d *ppt95Artwork) element(ctx context.Context, kind uint32, parts []ppt95Record, palette ppt95Palette) (Element, error) {
	geometry := ppt95Find(parts, ppt95Geometry)
	format := ppt95Find(parts, ppt95Format)
	var sides []byte
	var out Element
	switch kind {
	case ppt95Shape, ppt95Placeholder:
		if len(geometry) < 32 {
			return out, malformed("truncated PowerPoint 95 shape geometry")
		}
		sides = geometry[12:28]
		switch int8(geometry[0]) {
		case -3:
			out.Kind = Rectangle
		case -1:
			out.Kind = Ellipse
		case 0:
			out.Kind = Diamond
		case 1:
			out.Kind = Triangle
		case 2:
			out.Kind = RightTriangle
		default:
			return out, fmt.Errorf("%w: PowerPoint 95 shape code %d", ErrUnsupportedLayout, int8(geometry[0]))
		}
		if ppt95Int(geometry, 28) != 0 || int8(geometry[0]) >= 0 && geometry[1] != 0 {
			return out, fmt.Errorf("%w: rotated or mirrored PowerPoint 95 shape", ErrUnsupportedLayout)
		}
	case ppt95Line:
		sides = ppt95Find(parts, ppt95LineAtom)
		out.Kind = Line
	case ppt95Freeform:
		sides = ppt95Find(parts, ppt95FreeformAtom)
	default:
		return out, fmt.Errorf("%w: PowerPoint 95 drawing record %d", ErrUnsupportedLayout, kind)
	}
	if len(sides) < 16 {
		return out, malformed("truncated PowerPoint 95 drawing bounds")
	}
	left, top := ppt95Int(sides, 0), ppt95Int(sides, 4)
	right, bottom := ppt95Int(sides, 8), ppt95Int(sides, 12)
	box := slidegeom.Rect{
		X: d.width/2 + float64(min(left, right))*pointsPerMasterUnit,
		Y: d.height/2 + float64(min(top, bottom))*pointsPerMasterUnit,
		W: (float64(max(right, left)) - float64(min(right, left))) * pointsPerMasterUnit,
		H: (float64(max(top, bottom)) - float64(min(top, bottom))) * pointsPerMasterUnit,
	}
	if kind == ppt95Line {
		box.W, box.H = max(minLineExtent, box.W), max(minLineExtent, box.H)
	}
	if box.W <= 0 || box.H <= 0 {
		return out, malformed("invalid PowerPoint 95 drawing bounds")
	}
	out.Width, out.Height = box.W, box.H
	out.Transform = slidegeom.Shape(box, 0, kind == ppt95Line && right < left, kind == ppt95Line && bottom < top)
	if kind == ppt95Freeform {
		path, err := ppt95Path(sides, ppt95Find(parts, ppt95Points))
		if err != nil {
			return out, err
		}
		out.Paths = []slidegeom.Path{path}
	}
	if kind != ppt95Placeholder {
		if err := ppt95Paint(&out, kind, parts, format, palette); err != nil {
			return out, err
		}
	}
	if link := ppt95Find(parts, ppt95PictureLink); link != nil {
		if err := d.picture(ctx, &out, link); err != nil {
			return out, err
		}
	}
	var err error
	out.Text, out.TextBox, err = d.text(ppt95Find(parts, ppt95Text), sides, palette)
	return out, err
}

func ppt95Paint(out *Element, kind uint32, parts []ppt95Record, format []byte, palette ppt95Palette) error {
	if format == nil {
		if kind == ppt95Line || kind == ppt95Freeform {
			out.Style = ShapeStyle{Stroked: true, Stroke: palette[1], StrokeWidth: 1}
		}
	} else {
		if len(format) < 28 {
			return malformed("truncated PowerPoint 95 drawing format")
		}
		// Line endpoints and freeform vertices are stored in slide space,
		// including transformations already applied by PowerPoint.
		hasLocalGeometry := kind != ppt95Line && (kind != ppt95Freeform || ppt95Find(parts, ppt95Text) != nil)
		transformed := hasLocalGeometry && (len(format) >= 52 && ppt95Int(format, 48) != 0 ||
			len(format) >= 56 && ppt95Int(format, 52) != 0)
		if len(format) >= 29 && format[28] == 0 || transformed {
			return fmt.Errorf("%w: PowerPoint 95 shadow, rotation or flip", ErrUnsupportedLayout)
		}
		var err error
		if kind != ppt95Line && format[12] != 0xff && format[12] != 1 {
			out.Style.Filled = true
			switch format[13] {
			case 1, 3:
				out.Style.Fill, err = palette.color(format[20:24])
				if err != nil {
					return err
				}
				if format[13] == 3 {
					if kind == ppt95Freeform {
						return fmt.Errorf("%w: translucent PowerPoint 95 freeform fill", ErrUnsupportedLayout)
					}
					out.FillTransparency = .5
				}
			case 2:
				out.Style.Fill = palette[0]
			default:
				return fmt.Errorf("%w: PowerPoint 95 fill type %d", ErrUnsupportedLayout, format[13])
			}
		}
		if format[0] == 0xff || format[0] == 1 {
			return nil
		}
		widths := [...]float64{1, 2, 4, 6, 8, 10}
		if int(format[3]) >= len(widths) {
			return fmt.Errorf("%w: PowerPoint 95 line width %d", ErrUnsupportedLayout, format[3])
		}
		out.Style.Stroked, out.Style.StrokeWidth = true, widths[format[3]]
		out.Style.Stroke, err = palette.color(format[4:8])
		if err != nil {
			return err
		}
	}
	if !out.Style.Stroked {
		return nil
	}
	var stroke lineProperties
	if format != nil {
		dashes := [...]uint32{0, 2, 6, 7, 8}
		if int(format[1]) >= len(dashes) {
			return fmt.Errorf("%w: PowerPoint 95 dash type %d", ErrUnsupportedLayout, format[1])
		}
		stroke.dash = dashes[format[1]]
	}
	if arrow := ppt95Find(parts, 3007); arrow != nil {
		if len(arrow) < 2 {
			return malformed("truncated PowerPoint 95 arrowheads")
		}
		for i, endpoint := range []*arrowProperties{&stroke.start, &stroke.end} {
			switch arrow[i] {
			case 0:
			case 1:
				*endpoint = arrowProperties{kind: uint32(TriangleArrowhead), width: 2, length: 2}
			case 4:
				*endpoint = arrowProperties{kind: uint32(StealthArrowhead), width: 1, length: 1}
			default:
				return fmt.Errorf("%w: PowerPoint 95 arrowhead %d", ErrUnsupportedLayout, arrow[i])
			}
		}
	}
	if err := stroke.apply(out); err != nil {
		return err
	}
	if kind == ppt95Line {
		if out.Line == nil {
			out.Line = &LineStyle{Bands: compoundBands[0]}
		}
		out.Line.Horizontal = out.Height == minLineExtent
		out.Line.Vertical = out.Width == minLineExtent
	}
	return nil
}

func ppt95Path(sides, data []byte) (slidegeom.Path, error) {
	var out slidegeom.Path
	if len(sides) < 40 || len(data) < 2 {
		return out, malformed("truncated PowerPoint 95 freeform")
	}
	count := int(binary.LittleEndian.Uint16(data))
	if count < 2 || count > 8192 || count*8 > len(data)-2 {
		return out, malformed("invalid PowerPoint 95 path point count")
	}
	x, y := float64(ppt95Int(sides, 0)), float64(ppt95Int(sides, 4))
	w, h := float64(ppt95Int(sides, 8))-x, float64(ppt95Int(sides, 12))-y
	if w <= 0 || h <= 0 {
		return out, malformed("invalid PowerPoint 95 freeform bounds")
	}
	closed := sides[36] == 1
	out.NoFill = !closed
	for i := range count {
		verb := slidegeom.LineTo
		if i == 0 {
			verb = slidegeom.MoveTo
		}
		point := slidegeom.Point{X: (float64(ppt95Int(data, 2+i*8)) - x) / w, Y: (float64(ppt95Int(data, 6+i*8)) - y) / h}
		out.Segments = append(out.Segments, slidegeom.Segment{Op: verb, Points: [3]slidegeom.Point{point}})
	}
	if closed {
		out.Segments = append(out.Segments, slidegeom.Segment{Op: slidegeom.ClosePath})
	}
	return out, nil
}

func (d *ppt95Artwork) picture(ctx context.Context, out *Element, data []byte) error {
	link, err := ppt95Records(data)
	if err != nil {
		return err
	}
	parts, err := ppt95Records(ppt95Find(link, 4053))
	if err != nil {
		return err
	}
	ref := ppt95Find(parts, 4036)
	if len(ref) < 4 {
		return fmt.Errorf("%w: PowerPoint 95 picture reference", ErrUnsupportedLayout)
	}
	slot := binary.LittleEndian.Uint32(ref)
	if uint64(slot) >= uint64(len(d.pictures)) {
		return malformed("unresolved PowerPoint 95 picture slot %d", slot)
	}
	picture, ok := d.pictureCache[slot]
	if !ok {
		parts, err = ppt95Records(d.pictures[slot].data)
		if err != nil {
			return err
		}
		parts, err = ppt95Records(ppt95Find(parts, 4037))
		if err != nil {
			return err
		}
		picture, err = officeart.DecodePowerPointWMF(ctx, ppt95Find(parts, 4033))
		if err != nil {
			return fmt.Errorf("%w: PowerPoint 95 picture %d: %w", ErrUnsupportedLayout, slot, err)
		}
		d.pictureCache[slot] = picture
	}
	if crop := ppt95Find(link, 4015); crop != nil {
		if len(crop) < 16 {
			return malformed("truncated PowerPoint 95 picture crop")
		}
		out.Crop = slidegeom.Crop{
			Left: float64(ppt95Int(crop, 0)) / 10000, Top: float64(ppt95Int(crop, 4)) / 10000,
			Right: float64(ppt95Int(crop, 8)) / 10000, Bottom: float64(ppt95Int(crop, 12)) / 10000,
		}
	}
	out.Image = picture
	return nil
}
