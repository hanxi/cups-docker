package legacyppt

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"slices"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
)

const fillShadeColors = 0x0197

type GradientStop = officeart.GradientStop
type LinearGradient = officeart.LinearGradient

type RectangularGradient struct {
	FocusX, FocusY float64 // Fractions measured from the top-left of the slide.
	Stops          []GradientStop
}

type gradientProperties struct {
	angle, focus           int32
	backColor, backOpacity uint32
	opacity                uint32
	shadeType              uint32
	colors                 []byte
}

func officeArtComplexProperty(kind uint16, declared uint32, payload []byte) ([]byte, []byte, error) {
	data, remaining, err := officeart.ComplexProperty(kind, declared, payload)
	if err != nil {
		return nil, nil, malformed("%s", err)
	}
	return data, remaining, nil
}

func (p gradientProperties) linear(color uint32, scheme []byte, scaled bool) (*LinearGradient, error) {
	if p.focus < -100 || p.focus > 100 {
		return nil, malformed("invalid slide gradient focus %d", p.focus)
	}
	const (
		noColorCorrection = 1
		gammaCorrection   = 2
		bandedShade       = 8
		otherShadeModes   = 0x14
	)
	if p.opacity > 65536 || p.backOpacity > 65536 {
		return nil, malformed("invalid slide gradient opacity")
	}
	if p.shadeType&otherShadeModes != 0 ||
		p.shadeType&gammaCorrection != 0 && p.shadeType&noColorCorrection == 0 {
		return nil, fmt.Errorf("%w: slide gradient color correction", ErrUnsupportedLayout)
	}

	var stops []GradientStop
	if len(p.colors) > 0 {
		data, count, width, err := officeart.ArrayHeader(p.colors)
		if err != nil {
			return nil, err
		}
		if count == 0 || count > 256 || width != 8 || len(data) != count*width {
			return nil, malformed("invalid slide gradient stop array")
		}
		for i := 0; i < count; i++ {
			entry := data[i*width:]
			pos := binary.LittleEndian.Uint32(entry[4:])
			if pos > 65536 {
				return nil, malformed("slide gradient stop outside axis")
			}
			rgb, err := gradientStopColor(binary.LittleEndian.Uint32(entry), color, scheme)
			if err != nil {
				return nil, err
			}
			stops = append(stops, GradientStop{Position: float64(pos) / 65536, Color: rgb})
		}
		slices.SortStableFunc(stops, func(a, b GradientStop) int { return cmp.Compare(a.Position, b.Position) })
		stops = slices.Compact(stops)
		if stops[0].Position > 0 {
			stops = append([]GradientStop{{Color: stops[0].Color}}, stops...)
		}
		if last := stops[len(stops)-1]; last.Position < 1 {
			stops = append(stops, GradientStop{Position: 1, Color: last.Color})
		}
	} else {
		first, err := drawingColor(color, scheme)
		if err != nil {
			return nil, err
		}
		last, err := gradientStopColor(p.backColor, color, scheme)
		if err != nil {
			return nil, err
		}
		stops = []GradientStop{{Color: first}, {Position: 1, Color: last}}
	}
	if p.shadeType&bandedShade != 0 {
		stops = bandGradientStops(stops)
	}
	for i, stop := range stops {
		stops[i].Transparency = 1 - (float64(p.opacity)*(1-stop.Position)+float64(p.backOpacity)*stop.Position)/65536
	}
	return &LinearGradient{Angle: float64(p.angle) / 65536, Scaled: scaled, Stops: officeart.FocusGradientStops(stops, p.focus)}, nil
}

func gradientStopColor(ref, foreground uint32, scheme []byte) (uint32, error) {
	if ref>>24 != 0x10 || ref&0xff != 0xf0 {
		return drawingColor(ref, scheme)
	}
	// A one-color gradient can specify stops as shades or tints of its fill.
	base, err := drawingColor(foreground, scheme)
	if err != nil {
		return 0, err
	}
	procedure := ref & 0xff00
	amount := ref >> 16 & 0xff
	switch procedure {
	case 0:
		return base, nil
	case 0x0100, 0x0200:
		var rgb uint32
		for _, shift := range [...]uint{0, 8, 16} {
			channel := base >> shift & 0xff
			if procedure == 0x0100 {
				channel = (channel*amount + 127) / 255
			} else {
				channel = 255 - ((255-channel)*amount+127)/255
			}
			rgb |= channel << shift
		}
		return rgb, nil
	default:
		return drawingColor(ref, scheme)
	}
}

func bandGradientStops(stops []GradientStop) []GradientStop {
	banded := make([]GradientStop, 0, len(stops)*2-1)
	for i, stop := range stops[:len(stops)-1] {
		banded = append(banded, stop)
		next := stops[i+1]
		if stop.Position < next.Position && stop.Color != next.Color {
			// Office's default flat band occupies the first quarter of
			// each interval. Represent it as an additional PDF stop.
			stop.Position += (next.Position - stop.Position) / 4
			banded = append(banded, stop)
		}
	}
	return append(banded, stops[len(stops)-1])
}
