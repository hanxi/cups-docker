package legacydoc

import (
	"fmt"
	"math"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

// DrawingShadow is a colored silhouette translated in page coordinates.
type DrawingShadow struct {
	slidegeom.Point
	Color   uint32
	Opacity float64
}

type wordShadow struct {
	enabled, obscured bool
	kind              uint32
	main, highlight   DrawingShadow
}

func defaultWordShadow() wordShadow {
	return wordShadow{
		main:      DrawingShadow{Point: slidegeom.Point{X: 2, Y: 2}, Color: 0x808080, Opacity: 1},
		highlight: DrawingShadow{Color: 0xcbcbcb},
	}
}

func (s *wordShadow) set(property uint16, value uint32) {
	offset := float64(int32(value)) / 12700
	switch property {
	case 0x0200:
		s.kind = value
	case 0x0201:
		s.main.Color = value
	case 0x0202:
		s.highlight.Color = value
	case 0x0204:
		s.main.Opacity = float64(value) / 65536
	case 0x0205:
		s.main.X = offset
	case 0x0206:
		s.main.Y = offset
	case 0x0207:
		s.highlight.X = offset
	case 0x0208:
		s.highlight.Y = offset
	case 0x023f:
		if value&(1<<17) != 0 {
			s.enabled = value&(1<<1) != 0
		}
		if value&(1<<16) != 0 {
			s.obscured = value&1 != 0
		}
	}
}

func (s wordShadow) layers(member DrawingMember) ([]DrawingShadow, error) {
	if !s.enabled {
		return nil, nil
	}
	line := member.Kind == officeart.Line || member.Kind == officeart.StraightConnector
	if !wordPrimitive(member.Kind) || s.kind > 1 || s.main.Color > 0xffffff || s.main.Opacity > 1 ||
		(s.obscured && !member.Fill && !line) || max(math.Abs(s.main.X), math.Abs(s.main.Y)) > 1584 ||
		member.Gradient != nil || !member.FillImage.Empty() {
		return nil, fmt.Errorf("%w: Word drawing shadow style", ErrUnsupportedLayout)
	}
	if s.main.Opacity == 0 || !member.Fill && !member.Stroke {
		return nil, nil
	}
	if s.kind == 0 {
		return []DrawingShadow{s.main}, nil
	}
	if s.highlight.Color > 0xffffff || max(math.Abs(s.highlight.X), math.Abs(s.highlight.Y)) > 1584 {
		return nil, fmt.Errorf("%w: Word drawing highlight shadow", ErrUnsupportedLayout)
	}
	if s.highlight.X == 0 && s.highlight.Y == 0 {
		s.highlight.X, s.highlight.Y = -s.main.X, -s.main.Y
	}
	s.highlight.Opacity = s.main.Opacity
	return []DrawingShadow{s.highlight, s.main}, nil
}
