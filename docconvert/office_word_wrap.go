package docconvert

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

const (
	wordBodyFontSize   = 11
	wordBodyLineHeight = wordBodyFontSize * 1.45
)

type wordPictureBand struct {
	left, right, top, bottom float64
	fullWidth                bool
	contour                  []wordContourStrip
	gap                      legacydoc.WrapDistances
	side                     uint8
	through                  bool
}

func (l *layout) addWordPictureBand(image wordFloatingImage) error {
	picture := image.picture
	bounds, points := image.wordWrapGeometry()
	gap := picture.WrapDistances
	border := picture.BorderWidth / 2
	gap.Left, gap.Top, gap.Right, gap.Bottom = gap.Left+border, gap.Top+border, gap.Right+border, gap.Bottom+border
	left, right := l.left, l.width-l.right
	band := wordPictureBand{fullWidth: picture.WrapTopBottom, gap: gap, through: picture.WrapThrough, side: picture.WrapSide}
	if len(points) > 0 {
		var err error
		band.contour, err = wordContourStrips(points)
		if err != nil {
			return err
		}
		total := len(band.contour)
		for _, existing := range l.wordPictureBands {
			total += len(existing.contour)
		}
		if total > 32768 {
			return fmt.Errorf("%w: too many Word wrap edges on one page", legacydoc.ErrUnsupportedLayout)
		}
	}
	band.left, band.right = bounds.X-gap.Left, bounds.X+bounds.W+gap.Right
	band.top, band.bottom = bounds.Y-gap.Top, bounds.Y+bounds.H+gap.Bottom
	if picture.WrapAround && (band.right <= left || band.left >= right) {
		return nil
	}
	if (bounds.Y < l.y-.001 && l.y > l.top+.001) || band.bottom > l.height-l.bottom-l.pageNoteHeight+.001 {
		return fmt.Errorf("%w: Word floating drawing extends outside its text area (page %d)", legacydoc.ErrUnsupportedLayout, l.pdf.GetNumberOfPages())
	}
	if band.side == legacydoc.WrapLargestSide {
		band.side = legacydoc.WrapRightSide
		if band.left-left >= right-band.right {
			band.side = legacydoc.WrapLeftSide
		}
	}
	if picture.WrapTopBottom || band.side == legacydoc.WrapRightSide {
		band.left = left
	}
	if picture.WrapTopBottom || band.side == legacydoc.WrapLeftSide {
		band.right = right
	}
	l.wordPictureBands = append(l.wordPictureBands, band)
	sort.Slice(l.wordPictureBands, func(i, j int) bool { return l.wordPictureBands[i].top < l.wordPictureBands[j].top })
	return nil
}

func (image wordFloatingImage) wordWrapGeometry() (slidegeom.Rect, []slidegeom.Point) {
	picture, m := image.picture, image.transform()
	if len(picture.WrapPolygon) == 0 {
		return image.paintBounds(), nil
	}
	points := make([]slidegeom.Point, len(picture.WrapPolygon))
	x1, y1, x2, y2 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i, point := range picture.WrapPolygon {
		x, y := m.Apply(point.X*picture.Width, point.Y*picture.Height)
		points[i] = slidegeom.Point{X: x, Y: y}
		x1, y1, x2, y2 = min(x1, x), min(y1, y), max(x2, x), max(y2, y)
	}
	return slidegeom.Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}, points
}

// The saved group dimensions still determine the anchor and member matrices.
// A fitted textbox can extend the painted and rectangular wrap bounds.
func (image wordFloatingImage) paintBounds() slidegeom.Rect {
	picture, m := image.picture, image.transform()
	bounds := m.Bounds(picture.Width, picture.Height)
	if !picture.Group || !picture.FittedTextBox {
		return bounds
	}
	left, top, right, bottom := bounds.X, bounds.Y, bounds.X+bounds.W, bounds.Y+bounds.H
	for _, member := range picture.Members {
		if member.TextBox == nil || !member.TextBox.FitToText {
			continue
		}
		box := m.Then(member.Transform).Bounds(member.Width, member.Height)
		left, top = min(left, box.X), min(top, box.Y)
		right, bottom = max(right, box.X+box.W), max(bottom, box.Y+box.H)
	}
	return slidegeom.Rect{X: left, Y: top, W: right - left, H: bottom - top}
}

// A paragraph-relative picture that would overrun the body goes to the next
// page together with its anchor, before either is emitted into the PDF.
func (l *layout) wordAnchorNeedsNewPage(section legacydoc.Section, pictures []legacydoc.FloatingPicture, lineHeight float64) bool {
	if l.y <= l.top+.001 {
		return false
	}
	for _, picture := range pictures {
		if picture.VerticalOrigin != legacydoc.FloatText {
			continue
		}
		if !picture.WrapAround && !picture.WrapTopBottom {
			if picture.FittedTextBox {
				image := l.positionWordFloatingPicture(section, picture, lineHeight)
				bounds := image.paintBounds()
				if bounds.Y+bounds.H > l.height+.001 {
					return true
				}
			}
			continue
		}
		bounds, _ := l.positionWordFloatingPicture(section, picture, lineHeight).wordWrapGeometry()
		gap, border := picture.WrapDistances, picture.BorderWidth/2
		if picture.WrapAround && (bounds.X+bounds.W+gap.Right+border <= l.left || bounds.X-gap.Left-border >= l.width-l.right) {
			continue
		}
		if bounds.Y+bounds.H+gap.Bottom+border > l.height-l.bottom-l.pageNoteHeight+.001 {
			return true
		}
	}
	return false
}

func (l *layout) skipWordPictures(height float64, onlyFullWidth bool) {
	for _, band := range l.wordPictureBands {
		if (!onlyFullWidth || band.fullWidth) && l.y < band.bottom && l.y+height > band.top {
			l.y = band.bottom
		}
	}
}

type wordTextSpan struct{ left, right float64 }

// wordTextSpans subtracts the picture areas intersecting this line from
// the text area. All fragments share the same baseline.
func (l *layout) wordTextSpans(height float64) ([]wordTextSpan, float64) {
	left, right := l.left, l.width-l.right
	var exclusions []wordTextSpan
	next := math.Inf(1)
	for _, band := range l.wordPictureBands {
		if band.top >= l.y+height {
			break
		}
		if l.y >= band.bottom || band.right <= left || band.left >= right {
			continue
		}
		if len(band.contour) == 0 {
			exclusions = append(exclusions, wordTextSpan{band.left, band.right})
			next = min(next, band.bottom)
		} else {
			previous := len(exclusions)
			exclusions = band.appendContourExclusions(exclusions, l.y, l.y+height, left, right)
			if len(exclusions) > previous {
				// An opening could be wider on the next line.
				next = min(next, band.bottom, l.y+height)
			}
		}
	}
	sort.Slice(exclusions, func(i, j int) bool { return exclusions[i].left < exclusions[j].left })
	var spans []wordTextSpan
	for _, cut := range exclusions {
		if cut.left > left {
			spans = append(spans, wordTextSpan{left, cut.left})
		}
		left = max(left, cut.right)
	}
	if left < right {
		spans = append(spans, wordTextSpan{left, right})
	}
	return spans, next
}

func wordBodyMetrics(block legacydoc.Block) (size, height float64) {
	size = block.FontSize
	if size == 0 {
		size = wordBodyFontSize
	}
	return size, block.LineHeight(size, 1.45)
}

// The previous paragraph has already advanced by its trailing spacing.
// Subtract it when the document combines adjacent paragraph gaps.
func wordSpaceBefore(blocks []legacydoc.Block, i int) float64 {
	before := blocks[i].BeforeSpacing
	if i == 0 || blocks[i].PageBreakBefore || blocks[i].SeparateParagraphSpacing {
		return before
	}
	return max(0, before-blocks[i-1].AfterSpacing)
}

// wordKeepHeight measures a chain of paragraphs that should start together.
// The last paragraph contributes enough lines to start without an orphan.
func (l *layout) wordKeepHeight(blocks []legacydoc.Block, first int, width, pageHeight float64, protectWidows bool) (float64, error) {
	if !blocks[first].KeepLines && (first+1 == len(blocks) || blocks[first+1].PageBreakBefore || blocks[first+1].ColumnBreak) {
		return 0, nil
	}
	var height float64
	for i := first; i < len(blocks); i++ {
		block := blocks[i]
		if i > first {
			if block.PageBreakBefore || block.ColumnBreak {
				break
			}
			height += blocks[i-1].AfterSpacing + wordSpaceBefore(blocks, i)
		}
		if len(block.Floating) != 0 || len(block.Notes) != 0 || !block.Image.Empty() {
			// These need page-specific placement and cannot be measured here.
			return 0, nil
		}
		firstLineOnly := i > first && !block.KeepLines && !block.KeepWithNext
		switch {
		case len(block.Cells) != 0:
			row, err := l.prepareWordRow(block, width, nil)
			if err != nil {
				return 0, err
			}
			height += row.height
		case block.TopRule.Width > 0 || block.BottomRule.Width > 0 || protectWidows && block.WidowControl && firstLineOnly:
			_, heights, err := l.measureWordBodyLines(block, width)
			if err != nil {
				return 0, err
			}
			count := len(heights)
			if firstLineOnly {
				count = min(1, len(heights))
				if block.WidowControl && protectWidows {
					count = min(2, len(heights))
					if len(heights) == 3 {
						count = 3
					}
				}
			}
			for _, lineHeight := range heights[:count] {
				height += lineHeight
			}
		case len(block.FontSizes) != 0:
			text, err := l.prepareWordRuns(block, wordBodyFontSize, nil)
			if err != nil {
				return 0, err
			}
			lines, err := l.wordRunLines(text, width)
			if err != nil {
				return 0, err
			}
			for _, line := range lines {
				height += block.LineHeight(line.size, 1.45)
				if firstLineOnly {
					break
				}
			}
		default:
			size, lineHeight := wordBodyMetrics(block)
			if firstLineOnly {
				height += lineHeight
			} else {
				lines, err := l.lines(block.Text, size, width)
				if err != nil {
					return 0, err
				}
				height += float64(len(lines)) * lineHeight
			}
		}
		if !block.KeepWithNext || height > pageHeight {
			break
		}
	}
	return height, nil
}

func (l *layout) wordBodyParagraph(text, alignment string, size, lineHeight float64) error {
	if len(l.wordPictureBands) == 0 {
		return l.paragraphAlignedWithHeight(text, size, 0, alignment, lineHeight)
	}
	if len(text) > maxText {
		return ErrOfficeTooLarge
	}
	if err := l.setFont(size); err != nil {
		return err
	}
	for line := range strings.SplitSeq(l.printableOfficeText(text), "\n") {
		for {
			if err := l.ensurePageSpace(lineHeight); err != nil {
				return err
			}
			spans, next := l.wordTextSpans(lineHeight)
			remainder, err := l.drawWordTextFragments(line, alignment, spans, !math.IsInf(next, 1), lineHeight)
			if err != nil {
				return err
			}
			if remainder == line && (line != "" || len(spans) == 0) {
				if math.IsInf(next, 1) {
					return legacydoc.ErrUnsupportedLayout
				}
				l.y = next
				continue
			}
			l.y += lineHeight
			if remainder == "" {
				break
			}
			line = remainder
		}
	}
	return nil
}

func (l *layout) drawWordTextFragments(line, alignment string, spans []wordTextSpan, constrained bool, lineHeight float64) (string, error) {
	for _, span := range spans {
		if line == "" {
			break
		}
		width := span.right - span.left
		end, forced, err := l.officeLineEnd(line, width, 0, nil)
		if err != nil {
			return "", err
		}
		// Keep Latin words together across the gap. CJK text can break between
		// individual characters without an intervening space.
		previous, _ := utf8.DecodeLastRuneInString(line[:end])
		next, _ := utf8.DecodeRuneInString(line[end:])
		if constrained && forced && wordWrapLetter(previous) && wordWrapLetter(next) {
			continue
		}
		fragment := line[:end]
		advance, err := l.pdf.MeasureTextWidth(fragment)
		if err != nil {
			return "", err
		}
		if constrained && advance > width+.001 {
			continue
		}
		x := span.left
		switch alignment {
		case "center":
			x += max(0, width-advance) / 2
		case "right":
			x += max(0, width-advance)
		}
		if err := l.line(fragment, x, l.y, lineHeight); err != nil {
			return "", err
		}
		line = strings.TrimLeft(line[end:], " ")
	}
	return line, nil
}

func wordWrapLetter(r rune) bool {
	return unicode.Is(unicode.Latin, r) || unicode.IsDigit(r)
}
