package docconvert

import (
	"fmt"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
)

type wordTextBoxLine struct {
	text, alignment  string
	width, y, height float64
}

type wordTextBoxTextLayout struct {
	lines  []wordTextBoxLine
	height float64
}

// buildWordTextBoxLines uses the same line metrics for fitting and drawing.
// A no-wrap box can request its natural width before choosing the frame width.
func (l *layout) buildWordTextBoxLines(box legacydoc.DrawingTextBox, width, height, coordinateScale float64, fitWidth bool) (wordTextBoxTextLayout, error) {
	var text wordTextBoxTextLayout
	if width <= 0 && !fitWidth || height <= 0 || box.Size <= 0 {
		return text, fmt.Errorf("%w: Word textbox has no usable text area", legacydoc.ErrUnsupportedLayout)
	}
	if err := l.setFont(box.Size); err != nil {
		return text, err
	}
	for i, paragraph := range box.Paragraphs {
		// Exact and minimum distances are stored in original Word units,
		// even when the drawing is normalized for its intermediate PDF form.
		originalSize := box.Size * coordinateScale
		lineHeight := paragraph.LineSpacing.Height(originalSize, originalSize*1.2) / coordinateScale
		var local []string
		if box.NoWrap {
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
			text.height += paragraph.AfterSpacing / coordinateScale
		}
	}
	return text, nil
}

// Fit before pagination so text wrapping, page selection, and vector paint use
// the same box. Group members can grow in the saved group's coordinate space.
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
	dx, dy := box.Left+box.Right, box.Top+box.Bottom
	text, err := l.buildWordTextBoxLines(box, member.Width-dx, maxFrame-dy, 1, box.NoWrap)
	if err != nil {
		return err
	}
	width, height := member.Width, text.height+dy
	if box.NoWrap {
		width = dx
		for _, line := range text.lines {
			width = max(width, dx+line.width)
		}
	}
	floatingFrame := !picture.Group && member.Kind == officeart.TextBox && !box.NoWrap
	if !floatingFrame {
		// Shapes retain their specified minimum dimensions.
		width, height = max(width, member.Width), max(height, member.Height)
	}
	if width <= 0 || height <= 0 || max(width, height) > maxFrame {
		return fmt.Errorf("%w: Word textbox automatic frame size", legacydoc.ErrUnsupportedLayout)
	}
	resized := width != member.Width || height != member.Height
	if picture.Group && resized {
		bounds := member.Transform.Bounds(width, height)
		if bounds.X < -.001 || bounds.Y < -.001 || bounds.X+bounds.W > picture.Width+.001 || bounds.Y+bounds.H > picture.Height+.001 {
			return fmt.Errorf("%w: auto-sized Word textbox extends outside its drawing group", legacydoc.ErrUnsupportedLayout)
		}
	}
	if !picture.Group {
		picture.Width, picture.Height = width, height
		picture.FittedTextBox = resized
	}
	member.Width, member.Height = width, height
	return nil
}

func (l *layout) drawWordTextBox(box legacydoc.DrawingTextBox, x, y, w, h, coordinateScale float64) error {
	width, height := w-box.Left-box.Right, h-box.Top-box.Bottom
	text, err := l.buildWordTextBoxLines(box, width, height, coordinateScale, false)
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
		if err := l.line(line.text, x+box.Left+offset, y+line.y, line.height); err != nil {
			return err
		}
	}
	return nil
}
