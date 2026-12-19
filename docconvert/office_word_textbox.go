package docconvert

import (
	"fmt"
	"math"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

type wordTextBoxLine struct {
	text, alignment  string
	width, y, height float64
	runLine          *wordRunLine
}

type wordTextBoxTextLayout struct {
	lines  []wordTextBoxLine
	height float64
}

// buildWordTextBoxLines uses the same line metrics for fitting and drawing.
// A no-wrap box can request its natural width before choosing the frame width.
func (l *layout) buildWordTextBoxLines(box legacydoc.DrawingTextBox, width, height float64, fitWidth bool) (wordTextBoxTextLayout, error) {
	var text wordTextBoxTextLayout
	if width <= 0 && !fitWidth || height <= 0 || box.Size <= 0 {
		return text, fmt.Errorf("%w: Word textbox has no usable text area", legacydoc.ErrUnsupportedLayout)
	}
	if err := l.setFont(box.Size); err != nil {
		return text, err
	}
	for i, paragraph := range box.Paragraphs {
		text.height += wordSpaceBefore(box.Paragraphs, i)
		if len(paragraph.FontSizes) != 0 {
			body, err := l.prepareWordRuns(paragraph, box.Size, nil)
			if err != nil {
				return text, err
			}
			wrapWidth := width
			if box.NoWrap {
				wrapWidth = math.Inf(1)
			}
			lines, err := l.wordRunLines(body, wrapWidth)
			if err != nil {
				return text, err
			}
			for j := range lines {
				line := &lines[j]
				lineHeight := paragraph.LineSpacing.Height(line.size, line.size*1.2)
				if text.height+lineHeight > height+.001 || !fitWidth && line.width > width+.001 {
					return text, fmt.Errorf("%w: Word textbox text exceeds its frame", legacydoc.ErrUnsupportedLayout)
				}
				text.lines = append(text.lines, wordTextBoxLine{
					alignment: paragraph.Alignment, width: line.width, y: text.height, height: lineHeight, runLine: line,
				})
				text.height += lineHeight
			}
			if i+1 < len(box.Paragraphs) {
				text.height += paragraph.AfterSpacing
			}
			continue
		}
		lineHeight := paragraph.LineSpacing.Height(box.Size, box.Size*1.2)
		var local []string
		if box.NoWrap {
			if err := l.setFont(box.Size); err != nil {
				return text, err
			}
			local = strings.Split(l.printableOfficeText(paragraph.Text), "\n")
		} else {
			var err error
			local, err = l.lines(paragraph.Text, box.Size, width)
			if err != nil {
				return text, err
			}
		}
		if text.height+float64(len(local))*lineHeight > height+.001 {
			return text, fmt.Errorf("%w: Word textbox text exceeds its frame", legacydoc.ErrUnsupportedLayout)
		}
		for _, line := range local {
			advance, err := l.pdf.MeasureTextWidth(line)
			if err != nil {
				return text, err
			}
			if !fitWidth && advance > width+.001 {
				return text, fmt.Errorf("%w: Word textbox text exceeds its frame", legacydoc.ErrUnsupportedLayout)
			}
			text.lines = append(text.lines, wordTextBoxLine{
				text: line, alignment: paragraph.Alignment, width: advance, y: text.height, height: lineHeight,
			})
			text.height += lineHeight
		}
		if i+1 < len(box.Paragraphs) {
			text.height += paragraph.AfterSpacing
		}
	}
	return text, nil
}

// Fit before pagination so text wrapping, page selection, and vector paint use
// the same box. Font and inset sizes are in page units even for scaled groups.
func (l *layout) fitWordTextBoxes(sections []legacydoc.Section) error {
	for _, section := range sections {
		for _, block := range section.Blocks {
			if err := l.ctx.Err(); err != nil {
				return err
			}
			for i := range block.Floating {
				picture := &block.Floating[i]
				for j := range picture.Members {
					member := &picture.Members[j]
					if member.TextBox == nil || !member.TextBox.FitToText {
						continue
					}
					if err := l.fitWordTextBox(picture, member); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func (l *layout) fitWordTextBox(picture *legacydoc.FloatingPicture, member *legacydoc.DrawingMember) error {
	box := *member.TextBox
	const maxFrame = 1584
	sx, sy := wordTextBoxScale(member.Transform)
	if !(sx > 0 && sy > 0) {
		return fmt.Errorf("%w: Word textbox scale", legacydoc.ErrUnsupportedLayout)
	}
	dx, dy := box.Left+box.Right, box.Top+box.Bottom
	savedWidth, savedHeight := member.Width*sx, member.Height*sy
	text, err := l.buildWordTextBoxLines(box, savedWidth-dx, maxFrame-dy, box.NoWrap)
	if err != nil {
		return err
	}
	width, height := savedWidth, text.height+dy
	if box.NoWrap {
		width = dx
		for _, line := range text.lines {
			width = max(width, dx+line.width)
		}
	}
	floatingFrame := !picture.Group && member.Kind == officeart.TextBox && !box.NoWrap
	if !floatingFrame {
		// Shapes retain their specified minimum dimensions.
		width, height = max(width, savedWidth), max(height, savedHeight)
	}
	if width <= 0 || height <= 0 || max(width, height) > maxFrame {
		return fmt.Errorf("%w: Word textbox automatic frame size", legacydoc.ErrUnsupportedLayout)
	}
	if math.Abs(width-savedWidth) <= .001 && math.Abs(height-savedHeight) <= .001 {
		return nil
	}
	width, height = width/sx, height/sy
	if picture.Group {
		bounds := member.Transform.Bounds(width, height)
		if bounds.X < -.001 || bounds.Y < -.001 || bounds.X+bounds.W > picture.Width+.001 || bounds.Y+bounds.H > picture.Height+.001 {
			if len(picture.WrapPolygon) != 0 {
				return fmt.Errorf("%w: auto-sized Word textbox extends outside a group with a wrap contour", legacydoc.ErrUnsupportedLayout)
			}
			picture.FittedTextBox = true
		}
	} else {
		picture.Width, picture.Height = width, height
		picture.FittedTextBox = true
	}
	member.Width, member.Height = width, height
	return nil
}

func wordTextBoxScale(m slidegeom.Matrix) (float64, float64) {
	return math.Hypot(m.A, m.B), math.Hypot(m.C, m.D)
}

func (l *layout) drawWordDrawingText(member legacydoc.DrawingMember) error {
	m := member.Transform
	sx, sy := wordTextBoxScale(m)
	if !(sx > 0 && sy > 0) {
		return fmt.Errorf("%w: Word textbox scale", legacydoc.ErrUnsupportedLayout)
	}
	// Move the group scaling into the frame dimensions. Font size, spacing
	// and insets use page units, and the text follows the frame axes.
	m = m.Then(slidegeom.Matrix{A: 1 / sx, D: 1 / sy})
	w, h := member.Width*sx, member.Height*sy
	return l.drawSlideShape(m, w, h, 0, func(layer *layout, x, y float64) error {
		return layer.drawWordTextBox(*member.TextBox, x, y, w, h)
	})
}

func (l *layout) drawWordTextBox(box legacydoc.DrawingTextBox, x, y, w, h float64) error {
	width, height := w-box.Left-box.Right, h-box.Top-box.Bottom
	text, err := l.buildWordTextBoxLines(box, width, height, false)
	if err != nil {
		return err
	}
	y += box.Top
	switch box.Anchor % 3 {
	case 1:
		y += (height - text.height) / 2
	case 2:
		y += height - text.height
	}
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	l.pdf.SetTextColor(0, 0, 0)
	for _, line := range text.lines {
		var offset float64
		switch {
		case line.alignment == "center" || box.Anchor >= 3:
			offset = (width - line.width) / 2
		case line.alignment == "right":
			offset = width - line.width
		}
		if line.runLine != nil {
			if err := l.drawWordRunLine(*line.runLine, x+box.Left+offset, y+line.y, width, line.height, ""); err != nil {
				return err
			}
		} else {
			if err := l.setFont(box.Size); err != nil {
				return err
			}
			if err := l.line(line.text, x+box.Left+offset, y+line.y, line.height); err != nil {
				return err
			}
		}
	}
	return nil
}
