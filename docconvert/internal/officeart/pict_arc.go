package officeart

import (
	"encoding/binary"
	"fmt"
	"math"
)

func (p *pictDecoder) ovalOrArc(op uint16) error {
	if op&8 == 0 {
		rect, err := p.take(8)
		if err != nil {
			return err
		}
		p.lastRect = pictRect(rect)
	}
	start, sweep := 0, 360
	if op >= 0x60 {
		angles, err := p.take(4)
		if err != nil {
			return err
		}
		start = int(int16(binary.BigEndian.Uint16(angles))) % 360
		sweep = max(-360, min(360, int(int16(binary.BigEndian.Uint16(angles[2:])))))
	}
	rect := p.lastRect.Add(p.origin)
	if rect.Empty() || sweep == 0 {
		return nil
	}
	verb := op & 7
	if err := p.setPaint(verb); err != nil {
		return err
	}

	rx, ry := float64(rect.Dx())/2, float64(rect.Dy())/2
	cx := float64(rect.Min.X-p.frame.Min.X) + rx
	cy := float64(p.frame.Max.Y-rect.Max.Y) + ry
	if verb == 0 {
		rx -= float64(p.penSize.X) / 2
		ry -= float64(p.penSize.Y) / 2
		if rx <= 0 || ry <= 0 {
			return nil
		}
	}
	// QuickDraw measures clockwise from the top in the ellipse's scaled
	// coordinates. Filled arcs are wedges, while framed arcs are open.
	angle := float64(start) * math.Pi / 180
	full := sweep == 360 || sweep == -360
	steps := (int(math.Abs(float64(sweep))) + 89) / 90
	step := float64(sweep) * math.Pi / (180 * float64(steps))
	x, y := cx+rx*math.Sin(angle), cy+ry*math.Cos(angle)
	if !full && verb != 0 {
		fmt.Fprintf(&p.content, "%.6f %.6f m\n%.6f %.6f l\n", cx, cy, x, y)
	} else {
		fmt.Fprintf(&p.content, "%.6f %.6f m\n", x, y)
	}
	factor := 4.0 / 3.0 * math.Tan(step/4)
	for range steps {
		end := angle + step
		ex, ey := cx+rx*math.Sin(end), cy+ry*math.Cos(end)
		fmt.Fprintf(&p.content, "%.6f %.6f %.6f %.6f %.6f %.6f c\n",
			x+factor*rx*math.Cos(angle), y-factor*ry*math.Sin(angle),
			ex-factor*rx*math.Cos(end), ey+factor*ry*math.Sin(end), ex, ey)
		angle, x, y = end, ex, ey
	}
	if !full && verb == 0 {
		p.content.WriteString("S\n")
		p.drawings++
	} else {
		p.finishPath(verb)
	}
	return nil
}
