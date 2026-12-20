package docconvert

import (
	"math"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Use filled glyph outlines for the shadow so the title remains one
// searchable text run, even when a PDF reader ignores decorative tags.
func (l *layout) drawLegacySlideTextShadows(lines []legacySlideTextLine, x, y, offset float64) error {
	var paths []slidegeom.Path
	var buf sfnt.Buffer
	var segments int
	for _, line := range lines {
		if !line.shadow {
			continue
		}
		face, err := l.officeFontMetrics(line.font)
		if err != nil {
			return err
		}
		size := fixed.Int26_6(math.Round(line.size * 64))
		left := line.x
		for _, r := range line.text {
			if err := l.ctx.Err(); err != nil {
				return err
			}
			glyph, err := face.GlyphIndex(&buf, r)
			if err != nil {
				return err
			}
			outline, err := face.LoadGlyph(&buf, glyph, size, nil)
			if err != nil {
				return err
			}
			segments += len(outline)
			if segments > 100_000 {
				return ErrOfficeTooLarge
			}
			if len(outline) > 0 {
				paths = append(paths, slidegeom.Path{Segments: slideShadowOutline(outline, left, line.y)})
			}
			advance, err := face.GlyphAdvance(&buf, glyph, size, font.HintingNone)
			if err != nil {
				return err
			}
			left += float64(advance) / 64
		}
	}
	if len(paths) == 0 {
		return nil
	}
	return l.drawSlidePaths(paths, slidePathStyle{fill: &[3]uint8{}, nonZeroFill: true}, x+offset, y+offset, 1, 1)
}

func slideShadowOutline(outline sfnt.Segments, x, y float64) []slidegeom.Segment {
	path := make([]slidegeom.Segment, 0, len(outline)+1)
	point := func(p fixed.Point26_6) slidegeom.Point {
		return slidegeom.Point{X: x + float64(p.X)/64, Y: y + float64(p.Y)/64}
	}
	var current slidegeom.Point
	for _, segment := range outline {
		to := point(segment.Args[0])
		switch segment.Op {
		case sfnt.SegmentOpMoveTo:
			if len(path) > 0 {
				path = append(path, slidegeom.Segment{Op: slidegeom.ClosePath})
			}
			path = append(path, slidegeom.Segment{Op: slidegeom.MoveTo, Points: [3]slidegeom.Point{to}})
		case sfnt.SegmentOpLineTo:
			path = append(path, slidegeom.Segment{Op: slidegeom.LineTo, Points: [3]slidegeom.Point{to}})
		case sfnt.SegmentOpQuadTo:
			end := point(segment.Args[1])
			a := slidegeom.Point{X: (current.X + 2*to.X) / 3, Y: (current.Y + 2*to.Y) / 3}
			b := slidegeom.Point{X: (end.X + 2*to.X) / 3, Y: (end.Y + 2*to.Y) / 3}
			path = append(path, slidegeom.Segment{Op: slidegeom.CubicTo, Points: [3]slidegeom.Point{a, b, end}})
			to = end
		case sfnt.SegmentOpCubeTo:
			end := point(segment.Args[2])
			path = append(path, slidegeom.Segment{Op: slidegeom.CubicTo, Points: [3]slidegeom.Point{to, point(segment.Args[1]), end}})
			to = end
		}
		current = to
	}
	return append(path, slidegeom.Segment{Op: slidegeom.ClosePath})
}
