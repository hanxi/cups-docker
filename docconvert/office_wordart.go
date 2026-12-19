package docconvert

import (
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

func (l *layout) drawWordArt(art legacydoc.DrawingWordArt, transform slidegeom.Matrix, width, height float64) error {
	if art.Opacity == 0 {
		return nil
	}
	const size = 100
	if err := l.setFont(size); err != nil {
		return err
	}
	text := l.printableOfficeText(art.Text)
	bounds, advance, lineHeight, err := l.wordArtMetrics(text, fixed.I(size))
	if err != nil {
		return err
	}
	w, h := float64(bounds.Max.X-bounds.Min.X)/64, float64(bounds.Max.Y-bounds.Min.Y)/64
	if w <= 0 || h <= 0 || advance <= 0 {
		return fmt.Errorf("%w: empty WordArt glyph bounds", legacydoc.ErrUnsupportedLayout)
	}
	sx, sy := art.Size/size, art.Size/size
	switch {
	case art.Stretch:
		sx = width / w
		drawHeight := height
		if art.UseFontHeightForStretch {
			drawHeight = min(drawHeight, width*lineHeight/advance)
		}
		sy = drawHeight / h
	case art.FitLine:
		sx = width / w
	}
	x := (width - w*sx) / 2
	switch art.Alignment {
	case 2:
		x = 0
	case 3:
		x = width - w*sx
	}
	y := (height - h*sy) / 2
	m := transform.Then(slidegeom.Matrix{A: sx, D: sy, X: x, Y: y})
	return l.drawTransformedOfficeShape(m, w, h, 0, func(layer *layout, localX, localY float64) error {
		if err := layer.setFont(size); err != nil {
			return err
		}
		layer.pdf.SetTextColor(uint8(art.Color), uint8(art.Color>>8), uint8(art.Color>>16))
		layer.pdf.SetXY(localX-float64(bounds.Min.X)/64, localY-float64(bounds.Min.Y)/64)
		return layer.pdf.Text(text)
	}, func(resources types.Dict) (string, string) {
		// Preserve the whole search phrase even when a reader segments the
		// visible glyphs differently because of their rotation.
		prefix := fmt.Sprintf("/Span << /ActualText <%x> >> BDC\n", types.EncodeUTF16String(text))
		if art.Opacity < 1 {
			resources.Update("ExtGState", types.Dict{"WordArtAlpha": types.Dict{
				"Type": types.Name("ExtGState"), "ca": types.Float(art.Opacity), "CA": types.Float(art.Opacity),
			}})
			prefix += "/WordArtAlpha gs\n"
		}
		return prefix, "\nEMC\n"
	})
}

func (l *layout) wordArtMetrics(text string, size fixed.Int26_6) (fixed.Rectangle26_6, float64, float64, error) {
	var ink fixed.Rectangle26_6
	if l.fontMetrics == nil {
		metrics, err := sfnt.Parse(l.fontData)
		if err != nil {
			return ink, 0, 0, err
		}
		l.fontMetrics = metrics
	}
	var buf sfnt.Buffer
	var x fixed.Int26_6
	for _, r := range text {
		index, err := l.fontMetrics.GlyphIndex(&buf, r)
		if err != nil {
			return ink, 0, 0, err
		}
		bounds, advance, err := l.fontMetrics.GlyphBounds(&buf, index, size, font.HintingNone)
		if err != nil {
			return ink, 0, 0, err
		}
		if !bounds.Empty() {
			ink = ink.Union(bounds.Add(fixed.Point26_6{X: x}))
		}
		x += advance
	}
	metrics, err := l.fontMetrics.Metrics(&buf, size, font.HintingNone)
	return ink, float64(x) / 64, float64(metrics.Height) / 64, err
}
