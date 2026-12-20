package officeart

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"io"
)

// DecodePICT renders a standalone QuickDraw picture as a PDF form.
func DecodePICT(ctx context.Context, data []byte) (Picture, error) {
	if len(data) > maxMetafileBytes {
		return Picture{}, ErrUnsupportedImage
	}
	if err := ctx.Err(); err != nil {
		return Picture{}, err
	}
	page, err := pictPDF(data)
	return Picture{Vector: page}, err
}

// PICT carries QuickDraw operations. Convert them to PDF paths so the drawing
// can be placed at any size without flattening its artwork to a bitmap.
func pictPDF(data []byte) ([]byte, error) {
	p, err := openPICT(data)
	if err != nil {
		return nil, err
	}
	for operations := 0; operations < 8192; operations++ {
		op, err := p.opcode()
		if err != nil {
			return nil, err
		}
		if op == 0xff {
			if p.drawings == 0 {
				return nil, fmt.Errorf("%w: empty PICT", ErrUnsupportedImage)
			}
			if p.clipped {
				p.content.WriteString("Q\n")
			}
			var resources string
			var extra []string
			if len(p.text.used) != 0 {
				resources = p.text.resources(5 + len(p.images))
				extra = []string{pictRomanUnicodeStream}
			}
			return drawingPage(float64(p.frame.Dx()), float64(p.frame.Dy()), &p.content, resources, p.images, extra...), nil
		}
		if err := p.execute(op); err != nil {
			return nil, fmt.Errorf("PICT opcode 0x%04x: %w", op, err)
		}
	}
	return nil, fmt.Errorf("%w: too many PICT operations", ErrUnsupportedImage)
}

type pictColor [3]uint16
type pictPattern [8]byte

var pictSolid = pictPattern{255, 255, 255, 255, 255, 255, 255, 255}

type pictDecoder struct {
	images           []pictPDFImage
	bitmapPixelsUsed int
	regionRects      int
	data             []byte
	position         int
	version          int
	frame            image.Rectangle
	content          bytes.Buffer
	clipped          bool
	drawings         int
	vertices         int
	foreground       pictColor
	background       pictColor
	penPattern       pictPattern
	fillPattern      pictPattern
	backPattern      pictPattern
	penSize          image.Point
	penMode          uint16
	pen              image.Point
	origin           image.Point
	lastRect         image.Rectangle
	text             pictText
}

func openPICT(data []byte) (*pictDecoder, error) {
	for _, start := range []int{0, 512} {
		if len(data)-start < 12 {
			continue
		}
		picture := data[start:]
		rawFrame := pictRect(picture[2:10])
		p := &pictDecoder{
			data: picture, frame: rawFrame, position: 12, version: 1,
			background: pictColor{65535, 65535, 65535}, penSize: image.Pt(1, 1),
			penMode: 8, penPattern: pictSolid, fillPattern: pictSolid,
		}
		switch {
		case bytes.Equal(picture[10:12], []byte{0x11, 1}):
		case len(picture) >= 40 && bytes.Equal(picture[10:16], []byte{0, 0x11, 2, 0xff, 0x0c, 0}):
			p.version, p.position = 2, 40
			switch binary.BigEndian.Uint32(picture[16:]) {
			case 0xffffffff: // Picture at 72 dpi with a fixed-point bounding rectangle.
			case 0xfffe0000: // Extended picture supplies its source-coordinate rectangle.
				p.frame = pictRect(picture[28:36])
			default:
				return nil, fmt.Errorf("%w: unknown PICT version 2 header", ErrUnsupportedImage)
			}
		default:
			continue
		}
		if p.frame.Empty() || p.frame.Dx() > 16000 || p.frame.Dy() > 16000 {
			return nil, fmt.Errorf("%w: PICT frame outside render budget", ErrUnsupportedImage)
		}
		return p, nil
	}
	return nil, fmt.Errorf("%w: invalid PICT version", ErrUnsupportedImage)
}

func (p *pictDecoder) take(n int) ([]byte, error) {
	if n < 0 || n > len(p.data)-p.position {
		return nil, io.ErrUnexpectedEOF
	}
	b := p.data[p.position : p.position+n]
	p.position += n
	return b, nil
}

func (p *pictDecoder) opcode() (uint16, error) {
	if p.version == 2 {
		if p.position%2 != 0 {
			if _, err := p.take(1); err != nil {
				return 0, err
			}
		}
		b, err := p.take(2)
		if err != nil {
			return 0, err
		}
		return binary.BigEndian.Uint16(b), nil
	}
	b, err := p.take(1)
	if err != nil {
		return 0, err
	}
	return uint16(b[0]), nil
}

func (p *pictDecoder) sized(minSize int) ([]byte, error) {
	if len(p.data)-p.position < 2 {
		return nil, io.ErrUnexpectedEOF
	}
	n := int(binary.BigEndian.Uint16(p.data[p.position:]))
	if n < minSize || n%2 != 0 {
		return nil, fmt.Errorf("%w: invalid QuickDraw record size", ErrUnsupportedImage)
	}
	return p.take(n)
}

func (p *pictDecoder) execute(op uint16) error {
	switch op {
	case 0, 0x1e: // NOP and default highlight color.
		return nil
	case 1:
		rects, err := p.region()
		if err != nil {
			return err
		}
		if p.clipped {
			p.content.WriteString("Q\n")
		}
		p.content.WriteString("q\n")
		if len(rects) == 0 {
			p.content.WriteString("0 0 0 0 re\n")
		}
		for _, rect := range rects {
			p.rectPath(rect.Add(p.origin))
		}
		p.content.WriteString("W* n\n")
		p.clipped = true
		return nil
	case 0x02, 0x09, 0x0a:
		data, err := p.take(8)
		if err != nil {
			return err
		}
		pattern := pictPattern(data)
		switch op {
		case 2:
			p.backPattern = pattern
		case 9:
			p.penPattern = pattern
		case 0x0a:
			p.fillPattern = pattern
		}
		return nil
	case 0x03, 0x04, 0x05, 0x06, 0x0d, 0x10, 0x28, 0x29, 0x2a, 0x2b, 0x2c:
		return p.textOpcode(op)
	case 0x07, 0x0c:
		b, err := p.take(4)
		if err != nil {
			return err
		}
		point := pictPoint(b)
		if op == 7 {
			p.penSize = point
		} else {
			// The recorded origin operands are horizontal then vertical.
			p.origin = p.origin.Sub(image.Pt(point.Y, point.X))
			if p.origin.X < -65536 || p.origin.X > 65536 || p.origin.Y < -65536 || p.origin.Y > 65536 {
				return fmt.Errorf("%w: PICT origin outside render budget", ErrUnsupportedImage)
			}
		}
		return nil
	case 8:
		b, err := p.take(2)
		if err != nil {
			return err
		}
		p.penMode = binary.BigEndian.Uint16(b)
		return nil
	case 0x0e, 0x0f, 0x1a, 0x1b:
		return p.readColor(op)
	case 0x20, 0x21, 0x22, 0x23:
		return p.line(op)
	case 0x30, 0x31, 0x32, 0x34, 0x38, 0x39, 0x3a, 0x3c:
		if op&8 == 0 {
			b, err := p.take(8)
			if err != nil {
				return err
			}
			p.lastRect = pictRect(b)
		}
		if p.lastRect.Empty() {
			return fmt.Errorf("%w: empty PICT rectangle", ErrUnsupportedImage)
		}
		if err := p.setPaint(op & 7); err != nil {
			return err
		}
		rect := p.lastRect.Add(p.origin)
		if op&7 == 0 {
			rect = image.Rectangle{Min: rect.Min.Add(p.penSize.Div(2)), Max: rect.Max.Sub(p.penSize.Div(2))}
		}
		p.rectPath(rect)
		p.finishPath(op & 7)
		return nil
	case 0x50, 0x51, 0x52, 0x54, 0x58, 0x59, 0x5a, 0x5c,
		0x60, 0x61, 0x62, 0x64, 0x68, 0x69, 0x6a, 0x6c:
		return p.ovalOrArc(op)
	case 0x81, 0x82, 0x84:
		rects, err := p.region()
		if err != nil {
			return err
		}
		if len(rects) == 0 {
			return nil
		}
		if err := p.setPaint(op & 7); err != nil {
			return err
		}
		for _, rect := range rects {
			p.rectPath(rect.Add(p.origin))
		}
		p.finishPath(op & 7)
		return nil
	case 0x90, 0x91, 0x98, 0x99, 0x9a, 0x9b:
		return p.bitmap(op)
	case 0x70, 0x71, 0x72, 0x74:
		return p.polygon(op & 7)
	case 0xa0, 0xa1:
		// Comments carry application metadata and may alter how another
		// renderer interprets the surrounding operations. Keep only the
		// ordinary drawing commands and reject PostScript comments.
		b, err := p.take(2)
		if err != nil {
			return err
		}
		kind := binary.BigEndian.Uint16(b)
		if kind >= 190 && kind <= 196 {
			return fmt.Errorf("%w: embedded PostScript comment", ErrUnsupportedImage)
		}
		if op == 0xa1 {
			b, err = p.take(2)
			if err != nil {
				return err
			}
			_, err = p.take(int(binary.BigEndian.Uint16(b)))
		}
		return err
	default:
		return fmt.Errorf("%w: QuickDraw operation not handled", ErrUnsupportedImage)
	}
}

func (p *pictDecoder) readColor(op uint16) error {
	if op == 0x1a || op == 0x1b {
		b, err := p.take(6)
		if err != nil {
			return err
		}
		c := pictColor{binary.BigEndian.Uint16(b), binary.BigEndian.Uint16(b[2:]), binary.BigEndian.Uint16(b[4:])}
		if op == 0x1a {
			p.foreground = c
		} else {
			p.background = c
		}
		return nil
	}
	b, err := p.take(4)
	if err != nil {
		return err
	}
	const full = 65535
	colors := map[uint32]pictColor{
		30: {}, 33: {full, full, full}, 69: {full, full, 0}, 137: {full, 0, full},
		205: {full, 0, 0}, 273: {0, full, full}, 341: {0, full, 0}, 409: {0, 0, full},
	}
	c, ok := colors[binary.BigEndian.Uint32(b)]
	if !ok {
		return fmt.Errorf("%w: unknown classic PICT color", ErrUnsupportedImage)
	}
	if op == 0x0e {
		p.foreground = c
	} else {
		p.background = c
	}
	return nil
}

func (p *pictDecoder) polygon(verb uint16) error {
	b, err := p.sized(22)
	if err != nil {
		return err
	}
	coords := b[10:]
	if len(coords)%4 != 0 || p.vertices+len(coords)/4 > 120_000 {
		return fmt.Errorf("%w: invalid or excessive PICT polygon data", ErrUnsupportedImage)
	}
	p.vertices += len(coords) / 4
	if err := p.setPaint(verb); err != nil {
		return err
	}
	p.pointPath(pictPoint(coords).Add(p.origin), 'm')
	for i := 4; i < len(coords); i += 4 {
		p.pointPath(pictPoint(coords[i:]).Add(p.origin), 'l')
	}
	p.finishPath(verb)
	return nil
}

func (p *pictDecoder) line(op uint16) error {
	b, err := p.take([4]int{8, 4, 6, 2}[op-0x20])
	if err != nil {
		return err
	}
	if op == 0x20 || op == 0x22 {
		p.pen = pictPoint(b)
		b = b[4:]
	}
	from := p.pen
	if op < 0x22 {
		p.pen = pictPoint(b)
	} else {
		p.pen = p.pen.Add(image.Pt(int(int8(b[0])), int(int8(b[1]))))
	}
	if p.penSize.X == 0 || p.penSize.Y == 0 {
		return nil
	}
	from = from.Add(p.origin)
	to := p.pen.Add(p.origin)
	if p.penSize.X != p.penSize.Y && p.penSize.X > 0 && p.penSize.Y > 0 {
		return p.rectangularPenLine(from, to)
	}
	if err := p.setPaint(0); err != nil {
		return err
	}
	p.pointPath(from, 'm')
	p.pointPath(to, 'l')
	p.content.WriteString("S\n")
	p.drawings++
	return nil
}

// A square-ended PDF stroke cannot model the rectangular QuickDraw pen.
// Sweep its footprint from one endpoint to the other as a filled polygon.
func (p *pictDecoder) rectangularPenLine(from, to image.Point) error {
	if err := p.setPaint(1); err != nil {
		return err
	}
	if from.X > to.X {
		from, to = to, from
	}
	dx, dy := image.Pt(p.penSize.X, 0), image.Pt(0, p.penSize.Y)
	var points [6]image.Point
	if from.Y <= to.Y {
		points = [6]image.Point{from, from.Add(dx), to.Add(dx), to.Add(p.penSize), to.Add(dy), from.Add(dy)}
	} else {
		points = [6]image.Point{from, to, to.Add(dx), to.Add(p.penSize), from.Add(p.penSize), from.Add(dy)}
	}
	p.pointPath(points[0], 'm')
	for _, point := range points[1:] {
		p.pointPath(point, 'l')
	}
	p.finishPath(1)
	return nil
}

func (p *pictDecoder) setPaint(verb uint16) error {
	pattern := p.penPattern
	// With a solid black pattern, patOr makes every covered pixel black.
	blackOverlay := p.penMode == 9 && pattern == pictSolid && p.foreground == (pictColor{})
	if verb <= 1 && p.penMode != 0 && p.penMode != 8 && !blackOverlay {
		return fmt.Errorf("%w: unsupported QuickDraw pen mode", ErrUnsupportedImage)
	}
	switch verb {
	case 2:
		pattern = p.backPattern
	case 4:
		pattern = p.fillPattern
	}
	var c pictColor
	switch pattern {
	case pictSolid:
		c = p.foreground
	case pictPattern{}:
		c = p.background
	default:
		return fmt.Errorf("%w: non-solid QuickDraw pattern", ErrUnsupportedImage)
	}
	op := "rg"
	if verb == 0 {
		if p.penSize.X != p.penSize.Y || p.penSize.X <= 0 {
			return fmt.Errorf("%w: nonuniform or invisible QuickDraw pen", ErrUnsupportedImage)
		}
		fmt.Fprintf(&p.content, "%d w\n", p.penSize.X)
		op = "RG"
	}
	fmt.Fprintf(&p.content, "%.5f %.5f %.5f %s\n", float64(c[0])/65535, float64(c[1])/65535, float64(c[2])/65535, op)
	return nil
}

func (p *pictDecoder) finishPath(verb uint16) {
	if verb == 0 {
		p.content.WriteString("s\n")
	} else {
		p.content.WriteString("f*\n")
	}
	p.drawings++
}

func (p *pictDecoder) pointPath(point image.Point, op byte) {
	fmt.Fprintf(&p.content, "%d %d %c\n", point.X-p.frame.Min.X, p.frame.Max.Y-point.Y, op)
}

func (p *pictDecoder) rectPath(r image.Rectangle) {
	fmt.Fprintf(&p.content, "%d %d %d %d re\n", r.Min.X-p.frame.Min.X, p.frame.Max.Y-r.Max.Y, r.Dx(), r.Dy())
}

func pictPoint(b []byte) image.Point {
	return image.Pt(int(int16(binary.BigEndian.Uint16(b[2:]))), int(int16(binary.BigEndian.Uint16(b))))
}

func pictRect(b []byte) image.Rectangle {
	return image.Rectangle{Min: pictPoint(b), Max: pictPoint(b[4:])}
}

// VectorPage wraps generated drawing operators in a self-contained PDF page.
func VectorPage(width, height float64, content *bytes.Buffer) []byte {
	return VectorPageWithResources(width, height, content, "")
}

// VectorPageWithResources accepts PDF resource entries generated by the caller.
func VectorPageWithResources(width, height float64, content *bytes.Buffer, entries string) []byte {
	return drawingPage(width, height, content, entries, nil)
}

// TriangleMeshPage wraps a colored triangle mesh with 16-bit coordinates
// normalized to the page and 8-bit flags and RGB components.
func TriangleMeshPage(width, height float64, mesh, mask *bytes.Buffer) []byte {
	content := bytes.NewBufferString("/Gradient sh\n")
	shading := fmt.Sprintf("<< /ShadingType 4 /ColorSpace /DeviceRGB /BitsPerCoordinate 16 /BitsPerComponent 8 /BitsPerFlag 8 /Decode [0 %.8f 0 %.8f 0 1 0 1 0 1] /Length %d >>\nstream\n%s\nendstream",
		width, height, mesh.Len(), mesh.Bytes())
	if mask != nil {
		opacity := fmt.Sprintf("<< /ShadingType 4 /ColorSpace /DeviceGray /BitsPerCoordinate 16 /BitsPerComponent 16 /BitsPerFlag 8 /Decode [0 %.8f 0 %.8f 0 1] /Length %d >>\nstream\n%s\nendstream",
			width, height, mask.Len(), mask.Bytes())
		return MaskedVectorPage(width, height, content, "/Shading << /Gradient 8 0 R >>", "/Shading << /Gradient 9 0 R >>", shading, opacity)
	}
	return drawingPage(width, height, content, "/Shading << /Gradient 5 0 R >>", nil, shading)
}

func drawingPage(width, height float64, content *bytes.Buffer, entries string, images []pictPDFImage, extraObjects ...string) []byte {
	var resources bytes.Buffer
	resources.WriteString(entries)
	if len(images) > 0 {
		resources.WriteString(" /XObject <<")
		for i := range images {
			fmt.Fprintf(&resources, " /Im%d %d 0 R", i+1, i+5)
		}
		resources.WriteString(" >>")
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.8f %.8f] /Resources << %s >> /Contents 4 0 R >>", width, height, resources.String()),
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", content.Len(), content.Bytes()),
	}
	for _, image := range images {
		objects = append(objects, fmt.Sprintf("<< /Type /XObject /Subtype /Image /ColorSpace /DeviceRGB /BitsPerComponent 8 /Width %d /Height %d /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream",
			image.width, image.height, len(image.data), image.data))
	}
	objects = append(objects, extraObjects...)
	var output bytes.Buffer
	output.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = output.Len()
		fmt.Fprintf(&output, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := output.Len()
	fmt.Fprintf(&output, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&output, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&output, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return output.Bytes()
}
