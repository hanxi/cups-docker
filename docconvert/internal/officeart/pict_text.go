package officeart

import (
	"encoding/binary"
	"fmt"
	"image"
	"slices"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

type pictText struct {
	baseline image.Point
	font     uint16
	size     uint16
	face     byte
	mode     uint16
	spacing  int32
	scale    image.Point
	divisor  image.Point
	names    map[uint16]string
	used     map[string]bool
}

func (p *pictDecoder) textOpcode(op uint16) error {
	t := &p.text
	switch op {
	case 3, 5, 0x0d:
		b, err := p.take(2)
		if err != nil {
			return err
		}
		switch op {
		case 3:
			t.font = binary.BigEndian.Uint16(b)
		case 5:
			t.mode = binary.BigEndian.Uint16(b)
		case 0x0d:
			t.size = binary.BigEndian.Uint16(b)
		}
	case 4:
		b, err := p.take(1)
		if err != nil {
			return err
		}
		t.face = b[0]
	case 6:
		b, err := p.take(4)
		if err != nil {
			return err
		}
		t.spacing = int32(binary.BigEndian.Uint32(b))
	case 0x10:
		b, err := p.take(8)
		if err != nil {
			return err
		}
		t.scale, t.divisor = pictPoint(b), pictPoint(b[4:])
		if t.scale.X <= 0 || t.scale.Y <= 0 || t.divisor.X <= 0 || t.divisor.Y <= 0 {
			return fmt.Errorf("%w: invalid QuickDraw text ratio", ErrUnsupportedImage)
		}
	case 0x2c:
		b, err := p.take(2)
		if err != nil {
			return err
		}
		name, err := p.take(int(binary.BigEndian.Uint16(b)))
		if err != nil {
			return err
		}
		if len(name) < 3 || int(name[2]) != len(name)-3 {
			return fmt.Errorf("%w: invalid QuickDraw font name", ErrUnsupportedImage)
		}
		if t.names == nil {
			t.names = make(map[uint16]string)
		}
		t.names[binary.BigEndian.Uint16(name)] = string(name[3:])
	default:
		return p.drawText(op)
	}
	return nil
}

func (p *pictDecoder) drawText(op uint16) error {
	t := &p.text
	if op == 0x28 {
		point, err := p.take(4)
		if err != nil {
			return err
		}
		t.baseline = pictPoint(point)
	} else {
		if op&1 != 0 {
			delta, err := p.take(1)
			if err != nil {
				return err
			}
			t.baseline.X += int(delta[0])
		}
		if op&2 != 0 {
			delta, err := p.take(1)
			if err != nil {
				return err
			}
			t.baseline.Y += int(delta[0])
		}
	}
	length, err := p.take(1)
	if err != nil {
		return err
	}
	chars, err := p.take(int(length[0]))
	if err != nil || len(chars) == 0 {
		return err
	}
	if t.mode != 0 && !(t.mode == 1 && p.foreground == (pictColor{})) {
		return fmt.Errorf("%w: QuickDraw text transfer mode %d", ErrUnsupportedImage, t.mode)
	}
	if t.face&^3 != 0 {
		return fmt.Errorf("%w: QuickDraw text face %d", ErrUnsupportedImage, t.face)
	}
	font := t.baseFont()
	if t.used == nil {
		t.used = make(map[string]bool)
	}
	t.used[font] = true
	size := t.size
	if size == 0 {
		size = 12
	}
	xScale, yScale := 1.0, 1.0
	if t.divisor != (image.Point{}) {
		xScale = float64(t.scale.X) / float64(t.divisor.X)
		yScale = float64(t.scale.Y) / float64(t.divisor.Y)
	}
	point := t.baseline.Add(p.origin)
	c := p.foreground
	fmt.Fprintf(&p.content, "BT\n/%s %d Tf\n%.5f %.5f %.5f rg\n%.6f Tw\n%.6f 0 0 %.6f %d %d Tm\n<%x> Tj\nET\n",
		font, size, float64(c[0])/65535, float64(c[1])/65535, float64(c[2])/65535,
		float64(t.spacing)/65536, xScale, yScale, point.X-p.frame.Min.X, p.frame.Max.Y-point.Y, chars)
	p.drawings++
	return nil
}

func (t pictText) baseFont() string {
	name := strings.ToLower(t.names[t.font])
	family := "Helvetica"
	switch {
	case strings.Contains(name, "courier"), strings.Contains(name, "monaco"), name == "" && (t.font == 4 || t.font == 22):
		family = "Courier"
	case strings.Contains(name, "times"), strings.Contains(name, "new york"), name == "" && (t.font == 2 || t.font == 20):
		return [4]string{"Times-Roman", "Times-Bold", "Times-Italic", "Times-BoldItalic"}[t.face&3]
	}
	return family + [4]string{"", "-Bold", "-Oblique", "-BoldOblique"}[t.face&3]
}

func (t pictText) resources(unicodeObject int) string {
	names := make([]string, 0, len(t.used))
	for name := range t.used {
		names = append(names, name)
	}
	slices.Sort(names)
	var result strings.Builder
	result.WriteString("/Font <<")
	for _, font := range names {
		fmt.Fprintf(&result, " /%s << /Type /Font /Subtype /Type1 /BaseFont /%s /Encoding /MacRomanEncoding /ToUnicode %d 0 R >>", font, font, unicodeObject)
	}
	result.WriteString(" >>")
	return result.String()
}

// Core PDF fonts paint MacRoman bytes. A separate Unicode mapping keeps
// accented chart labels searchable when the reader has no glyph name data.
var pictRomanUnicodeStream = func() string {
	var cmap strings.Builder
	cmap.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n")
	cmap.WriteString("/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n")
	cmap.WriteString("/CMapName /QuickDraw-MacRoman-UCS def\n/CMapType 2 def\n")
	cmap.WriteString("1 begincodespacerange\n<00> <ff>\nendcodespacerange\n")
	cmap.WriteString("1 beginbfrange\n<00> <7f> <0000>\nendbfrange\n")
	for start := 128; start < 256; start += 64 {
		cmap.WriteString("64 beginbfchar\n")
		for code := start; code < start+64; code++ {
			fmt.Fprintf(&cmap, "<%02x> <%04x>\n", code, charmap.Macintosh.DecodeByte(byte(code)))
		}
		cmap.WriteString("endbfchar\n")
	}
	cmap.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", cmap.Len(), cmap.String())
}()
