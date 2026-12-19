package docconvert

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
)

func needsWordPageCount(sections []legacydoc.Section) bool {
	for _, section := range sections {
		for _, story := range section.Furniture {
			if wordStoryUsesPageCount(story) {
				return true
			}
		}
	}
	return false
}

func wordStoryUsesPageCount(blocks []legacydoc.Block) bool {
	for _, block := range blocks {
		if strings.ContainsRune(block.Text, legacydoc.PageCountMarker) {
			return true
		}
		for _, cell := range block.Cells {
			if wordStoryUsesPageCount(cell) {
				return true
			}
		}
	}
	return false
}

func (l *layout) renderWordFurniture(section legacydoc.Section, first bool, number int64, count int, foreground *[]wordFloatingImage) error {
	header, footer := legacydoc.OddHeader, legacydoc.OddFooter
	switch {
	case first && section.FirstPage:
		header, footer = legacydoc.FirstHeader, legacydoc.FirstFooter
	case section.FacingPages && number%2 == 0:
		header, footer = legacydoc.EvenHeader, legacydoc.EvenFooter
	}
	headerStory, headerHeight, err := l.measureWordStory(section.Furniture[header], section.NumberFormat, number, count)
	if err != nil {
		return fmt.Errorf("Word header: %w", err)
	}
	footerStory, footerHeight, err := l.measureWordStory(section.Furniture[footer], section.NumberFormat, number, count)
	if err != nil {
		return fmt.Errorf("Word footer: %w", err)
	}
	l.top, l.bottom = math.Abs(section.Top), math.Abs(section.Bottom)
	if len(headerStory) > 0 && section.Top >= 0 {
		l.top = max(l.top, section.HeaderDistance+headerHeight)
	}
	if len(footerStory) > 0 && section.Bottom >= 0 {
		l.bottom = max(l.bottom, section.FooterDistance+footerHeight)
	}
	if l.top+l.bottom >= l.height {
		return fmt.Errorf("%w: headers and footers fill the page", legacydoc.ErrUnsupportedLayout)
	}
	footerY := l.height - section.FooterDistance - footerHeight
	images := l.wordStoryDrawings(section, headerStory, section.HeaderDistance, nil)
	images = l.wordStoryDrawings(section, footerStory, footerY, images)
	sort.SliceStable(images, func(i, j int) bool { return images[i].picture.Order < images[j].picture.Order })
	for _, image := range images {
		if image.picture.Behind {
			l.queueWordBackground(image)
		} else {
			*foreground = append(*foreground, image)
		}
	}
	l.y = l.top
	if err := l.drawWordStory(headerStory, section.HeaderDistance); err != nil {
		return fmt.Errorf("Word header: %w", err)
	}
	if err := l.drawWordStory(footerStory, footerY); err != nil {
		return fmt.Errorf("Word footer: %w", err)
	}
	return nil
}

type wordStoryBlock struct {
	row      wordRow
	items    []wordItem
	drawings []legacydoc.FloatingPicture
	height   float64
}

func (l *layout) wordStoryDrawings(section legacydoc.Section, story []wordStoryBlock, y float64, images []wordFloatingImage) []wordFloatingImage {
	for _, block := range story {
		for _, picture := range block.drawings {
			savedY := l.y
			l.y = y
			lineHeight := block.height
			if len(block.items) != 0 {
				l.y += block.items[0].before
				lineHeight -= block.items[0].before + block.items[len(block.items)-1].after
			}
			images = append(images, l.positionWordFloatingPicture(section, picture, lineHeight))
			l.y = savedY
		}
		y += block.height
	}
	return images
}

func (l *layout) measureWordStory(blocks []legacydoc.Block, numberFormat byte, number int64, count int) ([]wordStoryBlock, float64, error) {
	replaceField := func(text string) (string, error) {
		if strings.ContainsRune(text, legacydoc.PageNumberMarker) {
			page, err := wordPageNumber(numberFormat, number)
			if err != nil {
				return "", err
			}
			text = strings.ReplaceAll(text, string(legacydoc.PageNumberMarker), page)
		}
		text = strings.ReplaceAll(text, string(legacydoc.ArabicPageMarker), strconv.FormatInt(number, 10))
		return strings.ReplaceAll(text, string(legacydoc.PageCountMarker), strconv.Itoa(count)), nil
	}
	story := make([]wordStoryBlock, 0, len(blocks))
	var height float64
	for i, block := range blocks {
		if block.PageBreakBefore {
			return nil, 0, legacydoc.ErrUnsupportedLayout
		}
		if len(block.Cells) > 0 {
			row, err := l.prepareWordRow(block, l.width-l.left-l.right, replaceField)
			if err != nil {
				return nil, 0, err
			}
			story = append(story, wordStoryBlock{row: row, height: row.height})
			height += row.height
		} else {
			lines, itemHeight, err := l.measureSpacedWordBlock(blocks, i, l.width-l.left-l.right, replaceField)
			if err != nil {
				return nil, 0, err
			}
			story = append(story, wordStoryBlock{items: lines, drawings: block.Floating, height: itemHeight})
			height += itemHeight
		}
	}
	return story, height, nil
}

func (l *layout) drawWordStory(story []wordStoryBlock, y float64) error {
	for _, block := range story {
		if block.row.height != 0 {
			if err := l.drawWordRow(block.row, l.left, y); err != nil {
				return err
			}
			y += block.row.height
		} else {
			var err error
			y, err = l.drawWordItems(block.items, l.left, y, l.width-l.left-l.right)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func wordPageNumber(format byte, number int64) (string, error) {
	if format == 0 || number == 0 {
		return strconv.FormatInt(number, 10), nil
	}
	if number < 0 || number > 3999 || format > 4 {
		return "", fmt.Errorf("%w: page number format %d", legacydoc.ErrUnsupportedLayout, format)
	}
	var result strings.Builder
	switch format {
	case 1, 2:
		symbols := [...]struct {
			value int64
			glyph string
		}{{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"}, {50, "L"},
			{40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}}
		for _, symbol := range symbols {
			for number >= symbol.value {
				result.WriteString(symbol.glyph)
				number -= symbol.value
			}
		}
	case 3, 4:
		// Word repeats letters after Z (AA, BB, ...).
		number--
		result.WriteString(strings.Repeat(string(rune('A'+number%26)), 1+int(number/26)))
	}
	s := result.String()
	if format == 2 || format == 4 {
		s = strings.ToLower(s)
	}
	return s, nil
}
