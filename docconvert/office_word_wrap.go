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
		return m.Bounds(picture.Width, picture.Height), nil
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
				bounds := image.transform().Bounds(picture.Width, picture.Height)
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

func (l *layout) wordBodyParagraph(text, alignment string, lineHeight float64) error {
	if len(l.wordPictureBands) == 0 {
		return l.paragraphAlignedWithHeight(text, wordBodyFontSize, 0, alignment, lineHeight)
	}
	if len(text) > maxText {
		return ErrOfficeTooLarge
	}
	if err := l.setFont(wordBodyFontSize); err != nil {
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
