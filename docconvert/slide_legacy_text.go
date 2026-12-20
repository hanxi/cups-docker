package docconvert

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

type legacySlideTextLine struct {
	text               string
	font               legacydoc.FontFace
	x, y, size, height float64
	useBaseline        bool
	color              legacyppt.TextColor
	shadow             bool
}

func (l *layout) drawLegacySlideElement(box legacyppt.Element, background *legacyppt.Background) error {
	scale := 1.0
	// Some groups store their shapes in high-resolution local coordinates.
	// Normalize the artwork and text together before building the PDF form.
	if extent := max(box.Width, box.Height); extent > 12000 {
		scale = 3000 / extent
		box.Width *= scale
		box.Height *= scale
		box.Style.StrokeWidth *= scale
		box.Transform = box.Transform.Then(slidegeom.Matrix{A: 1 / scale, D: 1 / scale})
	}
	lines, needed, err := l.measureLegacySlideText(box, scale)
	if err != nil {
		return err
	}
	if needed > box.Height+.01 && box.TextBox != nil && box.TextBox.FitPlaceholder && !box.TextBox.Grow {
		lines, needed, err = l.fitLegacySlidePlaceholder(box, scale, lines, needed)
		if err != nil {
			return err
		}
	}
	if needed > box.Height+.01 && l.positionLegacySlideLabel(box, scale, needed, lines) {
		needed = box.Height
	}
	formHeight := box.Height
	if needed > box.Height+.01 {
		switch {
		case box.TextBox != nil && box.TextBox.Grow:
			box.Height = needed
		case box.TextBox != nil && box.TextBox.AllowOverflow:
			// Old PowerPoint allows text to extend below fixed artwork.
		default:
			return fmt.Errorf("%w: text does not fit in its original box", legacyppt.ErrUnsupportedLayout)
		}
		formHeight = needed
	}
	shift := 0.0
	if box.TextBox != nil {
		switch box.TextBox.Anchor {
		case 1, 4:
			shift = max(0, box.Height-needed) / 2
		case 2, 5:
			shift = max(0, box.Height-needed)
		}
	}
	extent := box.Style.StrokeWidth
	if box.Line != nil {
		extent = decoratedLineExtent(box.Line, extent)
	}
	if err := l.drawLegacySlideShadows(box, extent); err != nil {
		return err
	}
	if box.SlideFill {
		if err := l.drawShapeSlideFill(box, background); err != nil {
			return fmt.Errorf("slide-aligned fill: %w", err)
		}
	}
	for _, line := range lines {
		// A hanging indent may put the marker outside the shape's form.
		extent = max(extent, -2*line.x)
		if line.shadow {
			extent = max(extent, 4*scale)
		}
	}
	return l.drawSlideShape(box.Transform, box.Width, formHeight, extent, func(layer *layout, x, y float64) error {
		if err := layer.legacySlideArtwork(box, x, y, scale); err != nil {
			return err
		}
		if err := layer.drawLegacySlideTextShadows(lines, x, y+shift, 2*scale); err != nil {
			return err
		}
		return layer.drawLegacyTextLines(lines, box.TextColor, x, y+shift)
	})
}

func (l *layout) drawLegacyTextLines(lines []legacySlideTextLine, color uint32, x, y float64) error {
	for _, line := range lines {
		rgb := color
		if line.color.Set {
			rgb = line.color.RGB
		}
		l.pdf.SetTextColor(uint8(rgb), uint8(rgb>>8), uint8(rgb>>16))
		var err error
		if line.font == legacydoc.DefaultFont {
			err = l.setFont(line.size)
		} else {
			err = l.setWordFont(line.font, line.size)
		}
		if err != nil {
			return err
		}
		if line.useBaseline {
			l.pdf.SetXY(x+line.x, y+line.y)
			if err := l.pdf.Text(line.text); err != nil {
				return err
			}
		} else if err := l.line(line.text, x+line.x, y+line.y, line.height); err != nil {
			return err
		}
	}
	return nil
}

// Retain the saved box and use the largest text scale that fits it.
func (l *layout) fitLegacySlidePlaceholder(box legacyppt.Element, scale float64, original []legacySlideTextLine, originalHeight float64) ([]legacySlideTextLine, float64, error) {
	smallest := math.Inf(1)
	for _, line := range original {
		smallest = min(smallest, line.size/scale)
	}
	minScale, maxScale := 8/smallest, 1.0
	if minScale == 0 || minScale >= maxScale {
		return original, originalHeight, nil
	}
	best, height, err := l.measureLegacySlideTextAtScale(box, scale, minScale)
	if err != nil || height > box.Height+.01 {
		return original, originalHeight, err
	}
	for range 9 {
		mid := (minScale + maxScale) / 2
		lines, needed, err := l.measureLegacySlideTextAtScale(box, scale, mid)
		if err != nil {
			return nil, 0, err
		}
		if needed > box.Height+.01 {
			maxScale = mid
		} else {
			minScale, best, height = mid, lines, needed
		}
	}
	return best, height, nil
}

func (l *layout) measureLegacySlideText(box legacyppt.Element, scale float64) ([]legacySlideTextLine, float64, error) {
	return l.measureLegacySlideTextAtScale(box, scale, 1)
}

func (l *layout) measureLegacySlideTextAtScale(box legacyppt.Element, scale, fontScale float64) ([]legacySlideTextLine, float64, error) {
	if box.Text == "" {
		return nil, 0, nil
	}
	style := box.TextBox
	if style == nil {
		style = &legacyppt.TextBox{Paragraphs: []legacyppt.TextParagraph{{Text: strings.TrimSpace(box.Text)}}}
	}
	left, right := style.Left*scale, style.Right*scale
	top, bottom := style.Top*scale, style.Bottom*scale
	width := box.Width - left - right
	if width <= 0 {
		return nil, 0, fmt.Errorf("%w: slide text insets occupy the whole box", legacyppt.ErrUnsupportedLayout)
	}
	var plan []legacySlideTextLine
	y, bottomOfText := top, top
	for paragraphIndex, paragraph := range style.Paragraphs {
		size := legacySlideFontSize(paragraph.FontSize, scale*fontScale)
		height := size * (19.0 / 16)
		start, first := left+paragraph.LeftMargin*scale, left+paragraph.FirstMargin*scale
		marker, markerWidth, err := l.legacySlideBullet(paragraph, first, size, scale*fontScale)
		if err != nil {
			return nil, 0, err
		}
		if marker.text != "" {
			first = max(start, marker.x+markerWidth+size*.25)
		}
		rightEdge := box.Width - right
		if start >= rightEdge || first >= rightEdge {
			if marker.text != "" || strings.TrimSpace(paragraph.Text) != "" {
				return nil, 0, fmt.Errorf("%w: paragraph indents occupy the whole box", legacyppt.ErrUnsupportedLayout)
			}
			// Keep the spacing of an empty paragraph even when its ruler extends beyond the box.
			start, first = left, left
		}
		if len(paragraph.Text) > maxText {
			return nil, 0, ErrOfficeTooLarge
		}
		if err := l.setFont(size); err != nil {
			return nil, 0, err
		}
		body, runs := l.legacySlideStyledText(paragraph, scale*fontScale)
		tabs, err := l.legacySlideTabs(paragraph, body, runs, scale)
		if err != nil {
			return nil, 0, err
		}
		var lines []officeLine
		if style.NoWrap {
			lines, err = wrapOfficeLineSpans(l.ctx, body, width, width, func(line string, _ float64, _ int) (int, int, error) {
				return len(line), len(line), nil
			})
		} else {
			lines, err = l.wrapLegacySlideText(body, runs, size, rightEdge-left, rightEdge-start, rightEdge-first, tabs)
		}
		if err != nil {
			return nil, 0, err
		}
		if len(plan)+len(lines)+1 > maxPages*120 {
			return nil, 0, ErrOfficeTooLarge
		}
		// Presentation text boxes apply paragraph spacing between paragraphs;
		// the first line starts at the text box's inset.
		if paragraphIndex != 0 {
			y += legacyParagraphSpacing(paragraph.Before, height, scale)
		}
		for i, span := range lines {
			x := start
			if i == 0 {
				x = first
			}
			var gaps []int
			if paragraph.Alignment == legacyppt.AlignJustify && i+1 < len(lines) && !strings.ContainsRune(body[span.start:span.end], '\t') {
				line := strings.TrimRight(body[span.start:span.end], " ")
				span.end = span.start + len(line)
				gaps = legacySlideWordGaps(line, span.start)
			}
			parts, length, maxSize, err := l.measureSlideTextRuns(body, runs, span, size, paragraph.Color, gaps, tabs, x-left)
			if err != nil {
				return nil, 0, err
			}
			lineHeight := maxSize * (19.0 / 16)
			advance := lineHeight
			if paragraph.LineSpacing != 0 {
				advance = legacyParagraphSpacing(paragraph.LineSpacing, lineHeight, scale)
			}
			if len(plan)+len(parts)+1 > maxPages*120 {
				return nil, 0, ErrOfficeTooLarge
			}
			extra := alignedLegacySlideOffset(paragraph.Alignment, rightEdge-x-length)
			gapWidth := 0.0
			if len(gaps) != 0 {
				gapWidth = max(0, rightEdge-x-length) / float64(len(gaps))
			}
			hasMarker := i == 0 && marker.text != ""
			if hasMarker {
				advance += max(0, marker.height-lineHeight)
				lineHeight = max(lineHeight, marker.height)
			}
			baseline := y + lineHeight*.8
			useBaseline := false
			for _, part := range parts {
				useBaseline = useBaseline || part.size != maxSize || part.shadow
			}
			if hasMarker {
				marker.x += extra
				marker.y, marker.height = y, lineHeight
				if useBaseline {
					marker.y, marker.useBaseline = baseline, true
				}
				plan = append(plan, marker)
			}
			offset, gap := span.start, 0
			for _, part := range parts {
				if gap < len(gaps) && offset == gaps[gap] {
					gap++
				}
				offset += len(part.text)
				part.x, part.y, part.height = x+extra+part.x+float64(gap)*gapWidth, y, lineHeight
				if useBaseline {
					part.y, part.useBaseline = baseline, true
				}
				plan = append(plan, part)
			}
			bottomOfText = max(bottomOfText, y+lineHeight)
			y += advance
		}
		y += legacyParagraphSpacing(paragraph.After, height, scale)
	}
	needed := max(bottomOfText, y) + bottom
	if math.IsNaN(needed) || needed > 12000 {
		return nil, 0, ErrOfficeTooLarge
	}
	return plan, needed, nil
}

// Return the byte offset after each group of ordinary spaces between words.
// Keep the spaces in the PDF text and add advance only after the group.
func legacySlideWordGaps(line string, offset int) []int {
	var gaps []int
	start := len(line) - len(strings.TrimLeft(line, " "))
	for start < len(line) {
		space := strings.IndexByte(line[start:], ' ')
		if space < 0 {
			break
		}
		start += space
		start = len(line) - len(strings.TrimLeft(line[start:], " "))
		if start < len(line) {
			gaps = append(gaps, offset+start)
		}
	}
	return gaps
}

func alignedLegacySlideOffset(alignment uint16, available float64) float64 {
	switch alignment {
	case legacyppt.AlignCenter:
		return max(0, available) / 2
	case legacyppt.AlignRight:
		return max(0, available)
	default:
		return 0
	}
}

func legacySlideFontSize(size, scale float64) float64 {
	if size == 0 {
		size = 16
	}
	return size * scale
}

func (l *layout) legacySlideStyledText(p legacyppt.TextParagraph, scale float64) (string, []legacyppt.TextRun) {
	if len(p.Runs) == 0 {
		text := l.printableOfficeTextWithFallbackTabs(p.Text, true, true)
		if text == "" || !p.Shadow && legacySlideFontFace(p.FontFamily, p.FontStyle) == legacydoc.DefaultFont {
			return text, nil
		}
		return text, []legacyppt.TextRun{{End: len(text), Size: legacySlideFontSize(p.FontSize, scale),
			FontFamily: p.FontFamily, FontStyle: p.FontStyle, Color: p.Color, Shadow: p.Shadow}}
	}
	var body strings.Builder
	var runs []legacyppt.TextRun
	start := 0
	for _, run := range p.Runs {
		fragment := l.printableOfficeTextWithFallbackTabs(p.Text[start:run.End], true, true)
		start = run.End
		if fragment == "" {
			continue
		}
		body.WriteString(fragment)
		run.Size = legacySlideFontSize(run.Size, scale)
		run.End = body.Len()
		if n := len(runs); n > 0 && runs[n-1].Size == run.Size && runs[n-1].Color == run.Color &&
			runs[n-1].FontFamily == run.FontFamily && runs[n-1].FontStyle == run.FontStyle && runs[n-1].Shadow == run.Shadow {
			runs[n-1].End = run.End
		} else {
			runs = append(runs, run)
		}
	}
	return body.String(), runs
}

func (l *layout) wrapLegacySlideText(text string, runs []legacyppt.TextRun, defaultSize, rulerWidth, width, firstWidth float64, tabs *slideTabs) ([]officeLine, error) {
	if len(runs) == 0 && tabs == nil && !strings.ContainsRune(text, '’') {
		return l.wrapOfficeLinesWithFirstWidth(text, width, firstWidth, nil)
	}
	// The shared PDF font's glyph advances scale with its point size.
	// Measure at a single reference size to reuse the glyph-width cache.
	const reference = 16
	if err := l.setFont(reference); err != nil {
		return nil, err
	}
	return wrapOfficeLineSpans(l.ctx, text, width, firstWidth, func(line string, available float64, start int) (int, int, error) {
		run := slideTextRunIndex(runs, start)
		wrapTab := -1
		end, _, err := fitOfficeLine(line, available, start, nil, func(offset int, _ string, r rune, measured float64) (float64, error) {
			if r == '\t' {
				advance, explicit := tabs.advance(rulerWidth-available+measured, offset)
				if tabs.wrapPastRuler && !explicit && offset > start &&
					measured+advance+tabs.fields[offset].width > available {
					// The field starts a new row at the left margin. Do not
					// reapply the separating tab on that row.
					wrapTab = offset - start
					return available + 1, nil
				}
				return advance, nil
			}
			size := defaultSize
			face := legacydoc.DefaultFont
			for run < len(runs) && offset >= runs[run].End {
				run++
			}
			if run < len(runs) {
				size = runs[run].Size
				face = legacySlideFontFace(runs[run].FontFamily, runs[run].FontStyle)
			}
			face = l.slideGlyphFace(text, offset, r, face)
			if _, err := l.setLegacySlideGlyphFont(face, reference, r); err != nil {
				return 0, err
			}
			advance, err := l.officeGlyphWidth(r)
			return advance * size / reference, err
		})
		next := end
		if end == wrapTab {
			next++
		}
		return end, next, err
	})
}

func slideTextRunIndex(runs []legacyppt.TextRun, offset int) int {
	return sort.Search(len(runs), func(i int) bool { return runs[i].End > offset })
}

func (l *layout) measureSlideTextRuns(body string, runs []legacyppt.TextRun, span officeLine, defaultSize float64, defaultColor legacyppt.TextColor, splitAt []int, tabs *slideTabs, origin float64) ([]legacySlideTextLine, float64, float64, error) {
	if span.end == span.start {
		return nil, 0, defaultSize, nil
	}
	var parts []legacySlideTextLine
	var width, largest float64
	index := slideTextRunIndex(runs, span.start)
	for start := span.start; start < span.end; {
		if len(parts) >= maxPages*120 {
			return nil, 0, 0, ErrOfficeTooLarge
		}
		run := legacyppt.TextRun{End: span.end, Size: defaultSize, Color: defaultColor}
		if index < len(runs) {
			run = runs[index]
		}
		end := min(span.end, run.End)
		if tabs != nil {
			if body[start] == '\t' {
				advance, _ := tabs.advance(origin+width, start)
				width += advance
				start++
				if start == run.End {
					index++
				}
				continue
			}
			if tab := strings.IndexByte(body[start:end], '\t'); tab >= 0 {
				end = start + tab
			}
		}
		if len(splitAt) > 0 && splitAt[0] <= end {
			end = splitAt[0]
			splitAt = splitAt[1:]
		}
		if end == run.End {
			index++
		}
		size := run.Size
		fragment := body[start:end]
		preferred := legacySlideFontFace(run.FontFamily, run.FontStyle)
		var segments []legacySlideTextLine
		for offset, r := range fragment {
			selected := l.slideGlyphFace(body, start+offset, r, preferred)
			face, err := l.setLegacySlideGlyphFont(selected, size, r)
			if err != nil {
				return nil, 0, 0, err
			}
			if len(segments) != 0 && segments[len(segments)-1].font == face {
				segments[len(segments)-1].text += string(r)
			} else {
				segments = append(segments, legacySlideTextLine{text: string(r), font: face})
			}
		}
		for _, segment := range segments {
			if segment.font == legacydoc.DefaultFont {
				if err := l.setFont(size); err != nil {
					return nil, 0, 0, err
				}
			} else if err := l.setWordFont(segment.font, size); err != nil {
				return nil, 0, 0, err
			}
			advance, err := l.pdf.MeasureTextWidth(segment.text)
			if err != nil {
				return nil, 0, 0, err
			}
			segment.x, segment.size, segment.color = width, size, run.Color
			segment.shadow = run.Shadow
			parts = append(parts, segment)
			width += advance
		}
		largest = max(largest, size)
		start = end
	}
	if largest == 0 {
		largest = defaultSize
	}
	return parts, width, largest, nil
}

func legacySlideFontFace(family string, style uint16) legacydoc.FontFace {
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "arial", "arial mt", "helvetica", "helv", "liberation sans":
		return [4]legacydoc.FontFace{legacydoc.LiberationSans, legacydoc.LiberationSansBold, legacydoc.LiberationSansItalic, legacydoc.LiberationSansBoldItalic}[style&3]
	case "times", "times new roman", "tms rmn", "liberation serif":
		return [4]legacydoc.FontFace{legacydoc.LiberationSerif, legacydoc.LiberationSerifBold, legacydoc.LiberationSerifItalic, legacydoc.LiberationSerifBoldItalic}[style&3]
	case "arial black":
		return [2]legacydoc.FontFace{legacydoc.DejaVuSansBold, legacydoc.DejaVuSansBoldOblique}[(style>>1)&1]
	case "book antiqua", "palatino", "palatino linotype", "domitian", "tex gyre pagella":
		return [4]legacydoc.FontFace{legacydoc.DomitianRoman, legacydoc.DomitianBold, legacydoc.DomitianItalic, legacydoc.DomitianBoldItalic}[style&3]
	case "arial narrow", "liberation sans narrow", "tex gyre heros cn":
		return [4]legacydoc.FontFace{legacydoc.HerosCondensed, legacydoc.HerosCondensedBold, legacydoc.HerosCondensedItalic, legacydoc.HerosCondensedBoldItalic}[style&3]
	default:
		// Preserve emphasis when the original font family has no mapped face.
		return [4]legacydoc.FontFace{legacydoc.DefaultFont, legacydoc.DejaVuSansBold, legacydoc.DejaVuSansOblique, legacydoc.DejaVuSansBoldOblique}[style&3]
	}
}

func (l *layout) setLegacySlideGlyphFont(preferred legacydoc.FontFace, size float64, r rune) (legacydoc.FontFace, error) {
	if err := l.setWordFont(preferred, size); err != nil {
		return preferred, err
	}
	if exists, _ := l.pdf.IsCurrFontContainGlyph(r); exists {
		return preferred, nil
	}
	if err := l.setFont(size); err != nil {
		return legacydoc.DefaultFont, err
	}
	if exists, _ := l.pdf.IsCurrFontContainGlyph(r); exists {
		return legacydoc.DefaultFont, nil
	}
	if face, supported := l.officeGlyphFallback(r); supported {
		return face, l.setWordFont(face, size)
	}
	return legacydoc.DefaultFont, l.setFont(size)
}

func (l *layout) legacySlideBullet(p legacyppt.TextParagraph, x, fontSize, scale float64) (legacySlideTextLine, float64, error) {
	if p.Bullet == 0 || p.Text == "" {
		return legacySlideTextLine{}, 0, nil
	}
	size := fontSize
	switch value := p.BulletSize; {
	case value >= 25 && value <= 400:
		size = float64(value) / 100 * fontSize
	case value < 0 && value >= -4000:
		size = -float64(value) * scale
	}
	mark := p.Bullet
	preferred := legacySlideFontFace(p.FontFamily, p.FontStyle)
	face, err := l.setLegacySlideGlyphFont(preferred, size, mark)
	if err != nil {
		return legacySlideTextLine{}, 0, err
	}
	if ok, _ := l.pdf.IsCurrFontContainGlyph(mark); !ok {
		mark = '•'
		face, err = l.setLegacySlideGlyphFont(preferred, size, mark)
		if err != nil {
			return legacySlideTextLine{}, 0, err
		}
	}
	text := l.printableOfficeText(string(mark))
	width, err := l.pdf.MeasureTextWidth(text)
	return legacySlideTextLine{text: text, font: face, x: x, size: size, height: size * (19.0 / 16), color: p.BulletColor}, width, err
}

func legacyParagraphSpacing(value int16, lineHeight, scale float64) float64 {
	if value < 0 {
		return -float64(value) * (72.0 / 576) * scale
	}
	return float64(value) / 100 * lineHeight
}
