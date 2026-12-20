package docconvert

import (
	"math"

	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// positionLegacySlideLabel preserves the font size when the nominal line
// boxes overflow a centered, non-wrapping shape but the glyphs can fit.
func (l *layout) positionLegacySlideLabel(box legacyppt.Element, scale, needed float64, lines []legacySlideTextLine) bool {
	style := box.TextBox
	if style == nil || !style.NoWrap || style.Grow || style.FitPlaceholder || style.AllowOverflow || len(lines) == 0 ||
		(style.Anchor != 1 && style.Anchor != 4) {
		return false
	}
	var ink fixed.Rectangle26_6
	singleLine := true
	for _, line := range lines {
		bounds, ok := l.legacySlideLabelInk(line)
		if !ok {
			return false
		}
		singleLine = singleLine && line.y == lines[0].y
		if !bounds.Empty() {
			offset := fixed.Int26_6(math.Round(legacySlideLabelBaseline(line) * 64))
			ink = ink.Union(bounds.Add(fixed.Point26_6{Y: offset}))
		}
	}
	if ink.Empty() || ink.Min.X < 0 || float64(ink.Max.X)/64 > box.Width ||
		float64(ink.Max.Y-ink.Min.Y)/64 > box.Height {
		return false
	}
	top, bottom := float64(ink.Min.Y)/64, float64(ink.Max.Y)/64
	shift := (box.Height - needed) / 2
	if singleLine && len(style.Paragraphs) == 1 {
		shift = (box.Height + (style.Top-style.Bottom)*scale - top - bottom) / 2
	}
	// Keep the recorded spacing between lines, including empty paragraphs.
	// Shift the whole text only as far as needed to keep its ink in the box.
	shift = min(box.Height-bottom, max(-top, shift))
	for i := range lines {
		lines[i].y = legacySlideLabelBaseline(lines[i]) + shift
		lines[i].useBaseline = true
	}
	return true
}

func legacySlideLabelBaseline(line legacySlideTextLine) float64 {
	if line.useBaseline {
		return line.y
	}
	return line.y + line.height*.8
}

func (l *layout) legacySlideLabelInk(line legacySlideTextLine) (fixed.Rectangle26_6, bool) {
	var ink fixed.Rectangle26_6
	face, err := l.officeFontMetrics(line.font)
	if err != nil {
		return ink, false
	}
	var buffer sfnt.Buffer
	size := fixed.Int26_6(math.Round(line.size * 64))
	x := fixed.Int26_6(math.Round(line.x * 64))
	for _, r := range line.text {
		index, err := face.GlyphIndex(&buffer, r)
		if err != nil || index == 0 {
			return ink, false
		}
		bounds, advance, err := face.GlyphBounds(&buffer, index, size, font.HintingNone)
		if err != nil {
			return ink, false
		}
		ink = ink.Union(bounds.Add(fixed.Point26_6{X: x}))
		x += advance
	}
	return ink, true
}
