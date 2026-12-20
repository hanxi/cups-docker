package docconvert

import (
	"context"
	"fmt"
	"io"
	"math"
	"sort"
	"time"

	"github.com/signintech/gopdf"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

func (c *OfficeConverter) convertLegacyDocument(ctx context.Context, data []byte, dst io.Writer, format, filename string) ([]OfficeWarning, error) {
	warnings := map[OfficeWarning]bool{OfficeLayoutChanged: true}
	layout, err := c.newLayout(ctx, warnings)
	if err != nil {
		return nil, err
	}
	if format == "doc" {
		var sections []legacydoc.Section
		sections, err = legacydoc.ReadNamed(ctx, data, filename)
		if err == nil {
			err = layout.fitWordTextBoxes(sections)
		}
		if err == nil {
			needsCount := needsWordPageCount(sections)
			totalPages := 1
			for attempt := 0; ; attempt++ {
				err = layout.renderLegacyWord(sections, totalPages)
				if err != nil || !needsCount || totalPages == layout.pdf.GetNumberOfPages() {
					break
				}
				if attempt == 2 {
					err = fmt.Errorf("%w: page count did not converge", legacydoc.ErrUnsupportedLayout)
					break
				}
				totalPages = layout.pdf.GetNumberOfPages()
				layout, err = c.newLayout(ctx, warnings)
				if err != nil {
					break
				}
			}
		}
	} else {
		err = layout.legacySlides(ctx, data)
	}
	if err != nil {
		return nil, err
	}
	if err := layout.write(dst); err != nil {
		return nil, err
	}
	result := []OfficeWarning{OfficeLayoutChanged}
	if warnings[OfficeMissingGlyphs] {
		result = append(result, OfficeMissingGlyphs)
	}
	return result, nil
}

func (l *layout) renderLegacyWord(sections []legacydoc.Section, totalPages int) error {
	var number int64
	notes := wordNoteLayout{layout: l}
	var foreground []wordFloatingImage
	drawForeground := func() error {
		sort.SliceStable(foreground, func(i, j int) bool { return foreground[i].picture.Order < foreground[j].picture.Order })
		for _, image := range foreground {
			if err := l.drawWordFloatingPicture(image); err != nil {
				return err
			}
		}
		foreground = foreground[:0]
		l.wordPictureBands = l.wordPictureBands[:0]
		return nil
	}
	l.beforePage = func() error {
		if err := notes.flushPage(); err != nil {
			return err
		}
		return drawForeground()
	}
	defer func() {
		l.beforePage = nil
		l.wordPictureBands = nil
		l.afterPage = nil
		l.pageNoteHeight = 0
	}()
	for index, section := range sections {
		newPage := index == 0 || section.Break != 0 || !sameWordGeometry(section, sections[index-1])
		if index > 0 && len(sections[index-1].Columns) > 1 && sections[index-1].NoColumnBalance {
			newPage = true
		}
		if index > 0 && newPage {
			if err := notes.finishPages(); err != nil {
				return err
			}
		}
		// A parity break may insert a blank sheet before the next section.
		l.afterPage = nil
		if index > 0 {
			next := l.pdf.GetNumberOfPages() + 1
			if section.Break == 3 && next%2 != 0 || section.Break == 4 && next%2 == 0 {
				if err := l.page(); err != nil {
					return err
				}
				number++
			}
		}
		if section.RestartNumber {
			number = section.StartingNumber - 1
		}
		first := true
		l.afterPage = func() error {
			number++
			isFirst := first
			first = false
			if err := l.renderWordFurniture(section, isFirst, number, totalPages, &foreground); err != nil {
				return err
			}
			return notes.beginPage()
		}
		if newPage {
			l.width, l.height = section.Width, section.Height
			l.left, l.right, l.top, l.bottom = section.Left, section.Right, math.Abs(section.Top), math.Abs(section.Bottom)
			if err := notes.configure(section.NoteStories); err != nil {
				return err
			}
			if err := l.page(); err != nil {
				return err
			}
		}
		if len(section.Columns) > 1 {
			balance := !section.NoColumnBalance && index+1 < len(sections) && sections[index+1].Break == 0 && sameWordGeometry(section, sections[index+1])
			if err := l.renderWordColumns(section, balance); err != nil {
				return err
			}
			if err := notes.flushSection(section.FlushEndnotes); err != nil {
				return err
			}
			continue
		}
		for blockIndex, p := range section.Blocks {
			fontSize, lineHeight := wordBodyMetrics(p)
			if len(p.Cells) == 0 && p.Image.Empty() && len(p.Notes) == 0 && lineHeight > l.height-l.top-l.bottom {
				return fmt.Errorf("%w: Word line spacing exceeds the printable area", legacydoc.ErrUnsupportedLayout)
			}
			if p.PageBreakBefore && l.y > l.top {
				if err := l.page(); err != nil {
					return err
				}
			}
			gap := wordSpaceBefore(section.Blocks, blockIndex)
			if blockIndex+1 < len(section.Blocks) && section.Blocks[blockIndex+1].PageBreakBefore &&
				l.y > l.top && l.y+gap+lineHeight+l.pageNoteHeight > l.height-l.bottom &&
				p.Text == "" && !p.PageBreakBefore && !p.ColumnBreak &&
				p.Image.Empty() && len(p.Cells) == 0 && len(p.Notes) == 0 && len(p.Floating) == 0 &&
				p.TopRule.Width == 0 && p.BottomRule.Width == 0 {
				// A trailing spacer has no printable content to carry to a
				// new page immediately before the next explicit break.
				continue
			}
			if l.y > l.top && len(l.wordPictureBands) == 0 && (p.KeepLines || p.KeepWithNext) {
				pageHeight := l.height - l.top - l.bottom
				required, err := l.wordKeepHeight(section.Blocks, blockIndex, l.width-l.left-l.right, pageHeight, true)
				if err != nil {
					return err
				}
				startsChain := p.KeepWithNext && (blockIndex == 0 || !section.Blocks[blockIndex-1].KeepWithNext)
				if required > 0 && l.y+gap+required+l.pageNoteHeight > l.height-l.bottom &&
					(required <= pageHeight || startsChain) {
					if err := l.page(); err != nil {
						return err
					}
					gap = 0
				}
			}
			beforeGap := l.y
			if gap != 0 {
				if l.y+gap+lineHeight+l.pageNoteHeight <= l.height-l.bottom {
					l.y += gap
				} else if l.y > l.top {
					// An automatic page break consumes the leading gap.
					if err := l.page(); err != nil {
						return err
					}
					beforeGap = l.y
				}
			}
			if len(p.Floating) > 0 {
				if len(p.Notes) > 0 {
					return fmt.Errorf("%w: Word floating drawing with a note reference in its paragraph", legacydoc.ErrUnsupportedLayout)
				}
				l.skipWordPictures(lineHeight, true)
				if err := l.ensurePageSpace(lineHeight); err != nil {
					return err
				}
				if l.wordAnchorNeedsNewPage(section, p.Floating, lineHeight) {
					if err := l.page(); err != nil {
						return err
					}
				}
				images := make([]wordFloatingImage, len(p.Floating))
				for i, pic := range p.Floating {
					images[i] = l.positionWordFloatingPicture(section, pic, lineHeight)
				}
				for _, image := range images {
					pic := image.picture
					if pic.FittedTextBox {
						bounds := image.paintBounds()
						if bounds.X < -.001 || bounds.Y < -.001 ||
							bounds.X+bounds.W > l.width+.001 || bounds.Y+bounds.H > l.height+.001 {
							return fmt.Errorf("%w: auto-sized Word textbox extends outside its page", legacydoc.ErrUnsupportedLayout)
						}
					}
					if pic.WrapTopBottom || pic.WrapAround {
						if err := l.addWordPictureBand(image); err != nil {
							return err
						}
					}
					if pic.Behind {
						l.queueWordBackground(image)
					} else {
						foreground = append(foreground, image)
					}
				}
			}
			var err error
			if !p.Image.Empty() {
				err = l.legacyWordPicture(p)
			} else if len(p.Cells) != 0 {
				err = l.drawWordBodyRow(p)
			} else if len(p.Notes) != 0 {
				err = notes.paragraph(p)
				l.y += p.AfterSpacing
			} else {
				if len(l.wordPictureBands) == 0 && (p.WidowControl || p.TopRule.Width > 0 || p.BottomRule.Width > 0) {
					err = l.drawWordBodyLines(p, beforeGap > l.top)
				} else if len(p.FontSizes) != 0 {
					err = l.drawMixedWordParagraph(p)
				} else {
					err = l.wordBodyParagraph(p.Text, p.Alignment, fontSize, lineHeight)
				}
				l.y += p.AfterSpacing
			}
			if err != nil {
				return err
			}
		}
		if err := notes.flushSection(section.FlushEndnotes); err != nil {
			return err
		}
	}
	if err := notes.finishPages(); err != nil {
		return err
	}
	return drawForeground()
}

type wordFloatingImage struct {
	picture legacydoc.FloatingPicture
	x, y    float64
}

func (l *layout) positionWordFloatingPicture(section legacydoc.Section, picture legacydoc.FloatingPicture, lineHeight float64) wordFloatingImage {
	x, y := picture.X, picture.Y
	left, right := l.left, l.width-l.right
	if picture.HorizontalOrigin == legacydoc.FloatPage {
		left, right = 0, l.width
	}
	if picture.HorizontalOrigin == legacydoc.FloatText && picture.VerticalOrigin == legacydoc.FloatText &&
		picture.HorizontalAlignment == 0 && picture.WrapAround {
		// Earlier wrapped objects can offset the anchor paragraph from the margin.
		if spans, _ := l.wordTextSpans(lineHeight); len(spans) != 0 {
			left = spans[0].left
		}
	}
	switch picture.HorizontalAlignment {
	case 1:
		x = left
	case 2:
		x = (left + right - picture.Width) / 2
	case 3:
		x = right - picture.Width
	default:
		x += left
	}
	var top, bottom float64
	switch picture.VerticalOrigin {
	case legacydoc.FloatPage:
		bottom = l.height
	case legacydoc.FloatMargin:
		top, bottom = math.Abs(section.Top), l.height-math.Abs(section.Bottom)
	case legacydoc.FloatText:
		top = l.y
	}
	switch picture.VerticalAlignment {
	case 1:
		y = top
	case 2:
		y = (top + bottom - picture.Height) / 2
	case 3:
		y = bottom - picture.Height
	default:
		y += top
	}
	return wordFloatingImage{picture: picture, x: x, y: y}
}

func (image wordFloatingImage) transform() slidegeom.Matrix {
	return wordPictureTransform(image.picture.Style, image.x, image.y, image.picture.Width, image.picture.Height)
}

func wordPictureTransform(style legacydoc.PictureStyle, x, y, w, h float64) slidegeom.Matrix {
	return slidegeom.Shape(slidegeom.Rect{X: x, Y: y, W: w, H: h}, style.Rotation, style.FlipH, style.FlipV)
}

func (l *layout) drawWordPicture(img localImage, style legacydoc.PictureStyle, m slidegeom.Matrix, width, height float64) error {
	img, err := l.applyWordPictureEffects(img, style.Effects)
	if err != nil {
		return err
	}
	return l.drawSlideShape(m, width, height, 0, func(layer *layout, x, y float64) error {
		return layer.drawOfficePicture(img, style.Crop, x, y, width, height)
	})
}

func (l *layout) drawWordFloatingPicture(image wordFloatingImage) error {
	picture, m := image.picture, image.transform()
	if picture.WordArt != nil {
		return l.drawWordArt(*picture.WordArt, m, picture.Width, picture.Height)
	}
	if len(picture.Members) == 0 {
		return l.drawWordDrawingMember(legacydoc.DrawingMember{
			Kind: officeart.PictureFrame, Width: picture.Width, Height: picture.Height, Transform: m,
			Image: picture.Image, Crop: picture.Style.Crop, Effects: picture.Style.Effects, Stroke: picture.BorderWidth != 0,
			StrokeWidth: picture.BorderWidth, StrokeColor: picture.BorderColor,
		})
	}
	for i, member := range picture.Members {
		member.Transform = m.Then(member.Transform)
		if err := l.drawWordDrawingMember(member); err != nil {
			return fmt.Errorf("Word drawing member %d: %w", i+1, err)
		}
	}
	return nil
}

func (l *layout) drawWordDrawingMember(member legacydoc.DrawingMember) error {
	if !member.Image.Empty() || member.Fill || member.Stroke {
		if err := l.drawWordDrawingGeometry(member); err != nil {
			return err
		}
	}
	if member.TextBox != nil {
		return l.drawWordDrawingText(member)
	}
	return nil
}

func (l *layout) drawWordDrawingGeometry(member legacydoc.DrawingMember) error {
	img := localImage{}
	if !member.Image.Empty() {
		var err error
		img, err = decodeOfficePicture(member.Image)
		if err != nil {
			return err
		}
		img, err = l.applyWordPictureEffects(img, member.Effects)
		if err != nil {
			return err
		}
	}
	w, h, matrix := member.Width, member.Height, member.Transform
	strokeWidth, coordinateScale := member.StrokeWidth, 1.0
	if max(w, h) > 12000 {
		factor := max(w, h) / 3000
		coordinateScale = factor
		w, h, strokeWidth = w/factor, h/factor, strokeWidth/factor
		matrix = matrix.Then(slidegeom.Matrix{A: factor, D: factor})
	}
	if !member.Stroke {
		strokeWidth = 0
	}
	for _, shadow := range member.Shadows {
		placement := slidegeom.Translate(shadow.X, shadow.Y).Then(matrix)
		if err := l.drawWordShadow(member, shadow, placement, w, h, strokeWidth); err != nil {
			return err
		}
	}
	return l.drawSlideShape(matrix, max(.05, w), max(.05, h), strokeWidth, func(layer *layout, x, y float64) error {
		kind := member.Kind
		if !member.Image.Empty() {
			if err := layer.drawOfficePicture(img, member.Crop, x, y, w, h); err != nil {
				return err
			}
			if !member.Stroke {
				return nil
			}
			kind = officeart.Rectangle
		}
		if kind == officeart.TextBox {
			kind = officeart.Rectangle
		}
		specialFill := member.Gradient != nil || !member.FillImage.Empty()
		if specialFill {
			if err := layer.drawWordShapeFill(member, kind, x, y, w, h, coordinateScale); err != nil {
				return err
			}
		}
		solidFill := member.Fill && !specialFill
		if solidFill || member.Stroke {
			style := legacyppt.ShapeStyle{Filled: solidFill, Fill: member.FillColor,
				Stroked: member.Stroke, Stroke: member.StrokeColor, StrokeWidth: strokeWidth, StrokeDashes: member.StrokeDashes}
			layer.drawLegacySlideGeometry(kind, style, x, y, w, h)
		}
		return nil
	})
}

func (l *layout) drawWordShapeFill(member legacydoc.DrawingMember, kind uint16, x, y, w, h, coordinateScale float64) error {
	points := legacyPrimitivePoints(kind, x, y, w, h)
	if len(points) < 3 {
		return fmt.Errorf("%w: nonrectangular Word drawing paint", legacydoc.ErrUnsupportedLayout)
	}
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	l.pdf.ClipPolygon(points)
	switch {
	case member.Gradient != nil:
		return l.drawLinearFill(member.Gradient, x, y, w, h)
	case member.Tile != nil:
		return l.drawOfficeTile(member.FillImage, *member.Tile, x, y, w, h, coordinateScale, legacydoc.ErrUnsupportedLayout)
	default:
		img, err := decodeOfficePicture(member.FillImage)
		if err != nil {
			return err
		}
		return l.drawImage(img, x, y, &gopdf.Rect{W: w, H: h})
	}
}

type wordPicturePlacement struct {
	transform  slidegeom.Matrix
	frame, box slidegeom.Rect
}

// measureWordPicture fits the rotated bounds in a box starting at the origin.
func measureWordPicture(block legacydoc.Block, maxWidth, maxHeight float64) (wordPicturePlacement, error) {
	w, h := block.ImageWidth, block.ImageHeight
	bounds := wordPictureTransform(block.ImageStyle, 0, 0, w, h).Bounds(w, h)
	scale := min(1, maxWidth/bounds.W, maxHeight/bounds.H)
	if !(scale > 0) {
		return wordPicturePlacement{}, legacydoc.ErrUnsupportedLayout
	}
	w, h = w*scale, h*scale
	return wordPicturePlacement{
		transform: wordPictureTransform(block.ImageStyle, -bounds.X*scale, -bounds.Y*scale, w, h),
		frame:     slidegeom.Rect{W: w, H: h},
		box:       slidegeom.Rect{W: bounds.W * scale, H: bounds.H * scale},
	}, nil
}

func (l *layout) legacyWordPicture(block legacydoc.Block) error {
	img, err := decodeOfficePicture(block.Image)
	if err != nil {
		return err
	}
	placement, err := measureWordPicture(block, l.width-l.left-l.right, l.height-l.top-l.bottom)
	if err != nil {
		return err
	}
	if err := l.ensureSpace(placement.box.H); err != nil {
		return err
	}
	m := slidegeom.Translate(l.left, l.y).Then(placement.transform)
	if err := l.drawWordPicture(img, block.ImageStyle, m, placement.frame.W, placement.frame.H); err != nil {
		return err
	}
	l.y += placement.box.H
	return nil
}

func sameWordGeometry(a, b legacydoc.Section) bool {
	return a.Width == b.Width && a.Height == b.Height &&
		a.Left == b.Left && a.Right == b.Right && a.Top == b.Top && a.Bottom == b.Bottom
}

func (l *layout) legacySlides(ctx context.Context, data []byte) error {
	slides, err := legacyppt.Read(ctx, data)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, slide := range slides {
		l.width, l.height = slide.Width, slide.Height
		if err := l.page(); err != nil {
			return err
		}
		if bg := slide.Background; bg != nil {
			if err := l.drawLegacySlideBackground(bg); err != nil {
				return fmt.Errorf("slide %d background: %w", slide.Number, err)
			}
		}
		for j, inherited := range slide.MasterElements {
			box := legacyppt.EarlyMasterFields(inherited, slide.Number, now)
			if err := l.drawLegacySlideElement(box, slide.Background); err != nil {
				return fmt.Errorf("slide %d master shape %d (type %d): %w", slide.Number, j+1, box.Kind, err)
			}
		}
		for j, box := range slide.Elements {
			if err := l.drawLegacySlideElement(box, slide.Background); err != nil {
				return fmt.Errorf("slide %d, shape %d (type %d): %w", slide.Number, j+1, box.Kind, err)
			}
		}
	}
	return nil
}

func (l *layout) drawLegacySlideBackground(bg *legacyppt.Background) error {
	switch {
	case bg.Gradient != nil:
		return l.drawSlideGradient(bg.Gradient)
	case bg.Rectangular != nil:
		return l.drawRectangularSlideGradient(bg.Rectangular)
	case bg.Tile != nil:
		return l.drawSlideTile(bg)
	case bg.Image.Empty():
		l.pdf.SaveGraphicsState()
		defer l.pdf.RestoreGraphicsState()
		l.pdf.SetFillColor(uint8(bg.Color), uint8(bg.Color>>8), uint8(bg.Color>>16))
		l.pdf.RectFromUpperLeftWithStyle(0, 0, l.width, l.height, "F")
		return nil
	default:
		img, err := decodeOfficePicture(bg.Image)
		if err != nil {
			return err
		}
		return l.drawImage(img, 0, 0, &gopdf.Rect{W: l.width, H: l.height})
	}
}

func (l *layout) drawShapeSlideFill(box legacyppt.Element, bg *legacyppt.Background) error {
	if bg == nil {
		bg = &legacyppt.Background{Color: 0xffffff}
	}
	points := legacyPrimitivePoints(box.Kind, 0, 0, box.Width, box.Height)
	if len(points) < 3 {
		return legacyppt.ErrUnsupportedLayout
	}
	for i, point := range points {
		x, y := box.Transform.Apply(point.X, point.Y)
		points[i] = gopdf.Point{X: x, Y: y}
	}
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	l.pdf.ClipPolygon(points)
	if bg.Tile != nil || !bg.Image.Empty() ||
		bg.Gradient != nil && translucentGradient(bg.Gradient.Stops) ||
		bg.Rectangular != nil && translucentGradient(bg.Rectangular.Stops) {
		l.pdf.SetFillColor(255, 255, 255)
		l.pdf.RectFromUpperLeftWithStyle(0, 0, l.width, l.height, "F")
	}
	return l.drawLegacySlideBackground(bg)
}

func (l *layout) legacySlideArtwork(box legacyppt.Element, x, y, scale float64) error {
	w, h := box.Width, box.Height
	if box.Gradient != nil || box.Rectangular != nil {
		if err := l.drawLegacyShapeGradient(box, x, y); err != nil {
			return err
		}
	}
	if box.Tile != nil {
		if err := l.drawLegacyShapeTile(box, x, y, scale); err != nil {
			return err
		}
	} else if !box.Image.Empty() {
		img, err := decodeOfficePicture(box.Image)
		if err != nil {
			return err
		}
		if err := l.drawOfficePicture(img, box.Crop, x, y, w, h); err != nil {
			return err
		}
	}
	if len(box.Paths) != 0 {
		var paint slidePathStyle
		paint.width = box.Style.StrokeWidth
		paint.dashes = box.Style.StrokeDashes
		if box.Style.Filled {
			paint.fill = legacyPathColor(box.Style.Fill)
		}
		if box.Style.Stroked {
			paint.stroke = legacyPathColor(box.Style.Stroke)
		}
		if paint.fill != nil && box.FillTransparency > 0 {
			if box.FillTransparency < 1 {
				fill := slidePathStyle{fill: paint.fill, transparency: box.FillTransparency}
				if err := l.drawSlidePaths(box.Paths, fill, x, y, w, h); err != nil {
					return err
				}
			}
			paint.fill = nil
		}
		if err := l.drawSlidePaths(box.Paths, paint, x, y, w, h); err != nil {
			return err
		}
		if box.Line != nil {
			l.drawFreeformArrows(box, x, y)
		}
	} else if box.Line != nil {
		l.drawDecoratedLine(box, x, y)
	} else if box.Style.Filled || box.Style.Stroked {
		style := box.Style
		if style.Filled && box.FillTransparency > 0 {
			if box.FillTransparency < 1 {
				alpha := gopdf.Transparency{Alpha: 1 - box.FillTransparency, BlendModeType: gopdf.NormalBlendMode}
				if err := l.pdf.SetTransparency(alpha); err != nil {
					return err
				}
				fill := style
				fill.Stroked = false
				l.drawLegacySlideGeometry(box.Kind, fill, x, y, w, h)
				l.pdf.ClearTransparency()
			}
			style.Filled = false
		}
		if style.Filled || style.Stroked {
			l.drawLegacySlideGeometry(box.Kind, style, x, y, w, h)
		}
	}
	return nil
}

func (l *layout) drawLegacyShapeTile(box legacyppt.Element, x, y, scale float64) error {
	fill := func() error {
		return l.drawOfficeTile(box.Image, *box.Tile, x, y, box.Width, box.Height, 1/scale, legacyppt.ErrUnsupportedLayout)
	}
	if box.Tile.Mask != nil {
		return l.drawLegacyClippedFill(box, x, y, fill)
	}
	return fill()
}

func (l *layout) drawLegacyShapeGradient(box legacyppt.Element, x, y float64) error {
	return l.drawLegacyClippedFill(box, x, y, func() error {
		if box.Rectangular != nil {
			return l.drawRectangularFill(box.Rectangular, x, y, box.Width, box.Height)
		}
		return l.drawLinearFill(box.Gradient, x, y, box.Width, box.Height)
	})
}

func (l *layout) drawLegacyClippedFill(box legacyppt.Element, x, y float64, fill func() error) error {
	if box.Kind == legacyppt.Rectangle {
		return fill()
	}
	points := legacyShapeClipPoints(box, x, y)
	if len(points) < 3 {
		return legacyppt.ErrUnsupportedLayout
	}
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	l.pdf.ClipPolygon(points)
	return fill()
}

func legacyShapeClipPoints(box legacyppt.Element, x, y float64) []gopdf.Point {
	if box.Kind != 0 || len(box.Paths) != 1 {
		return legacyPrimitivePoints(box.Kind, x, y, box.Width, box.Height)
	}
	points := make([]gopdf.Point, 0, len(box.Paths[0].Segments))
	position := func(p slidegeom.Point) gopdf.Point {
		return gopdf.Point{X: x + p.X*box.Width, Y: y + p.Y*box.Height}
	}
	for _, segment := range box.Paths[0].Segments {
		p := segment.Points
		switch segment.Op {
		case slidegeom.MoveTo, slidegeom.LineTo:
			points = append(points, position(p[0]))
		case slidegeom.CubicTo:
			if len(points) == 0 {
				return nil
			}
			points = appendLegacyClipCurve(points, points[len(points)-1], position(p[0]), position(p[1]), position(p[2]), 0)
		case slidegeom.ClosePath:
		default:
			return nil
		}
	}
	return points
}

// ClipPolygon takes line segments. Subdivide in PDF points so the clip
// follows the cubic even on a large slide, with a fixed recursion limit.
func appendLegacyClipCurve(points []gopdf.Point, start, first, second, end gopdf.Point, depth int) []gopdf.Point {
	const tolerance = 0.05
	dx, dy := (end.X-start.X)/3, (end.Y-start.Y)/3
	firstError := math.Hypot(first.X-start.X-dx, first.Y-start.Y-dy)
	secondError := math.Hypot(second.X-end.X+dx, second.Y-end.Y+dy)
	if depth >= 8 || max(firstError, secondError) <= tolerance {
		return append(points, end)
	}
	mid := func(a, b gopdf.Point) gopdf.Point {
		return gopdf.Point{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2}
	}
	a, b, c := mid(start, first), mid(first, second), mid(second, end)
	d, e := mid(a, b), mid(b, c)
	middle := mid(d, e)
	points = appendLegacyClipCurve(points, start, a, d, middle, depth+1)
	return appendLegacyClipCurve(points, middle, e, c, end, depth+1)
}

func (l *layout) drawLegacySlideGeometry(kind uint16, style legacyppt.ShapeStyle, x, y, w, h float64) {
	var paint string
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	if style.Filled {
		l.pdf.SetFillColor(uint8(style.Fill), uint8(style.Fill>>8), uint8(style.Fill>>16))
		paint = "F"
	}
	if style.Stroked {
		l.pdf.SetStrokeColor(uint8(style.Stroke), uint8(style.Stroke>>8), uint8(style.Stroke>>16))
		l.pdf.SetLineWidth(style.StrokeWidth)
		if len(style.StrokeDashes) != 0 {
			setLegacyStrokeDashes(&l.pdf, style.StrokeDashes, style.StrokeWidth)
		}
		paint += "D"
	}
	switch kind {
	case legacyppt.Rectangle:
		l.pdf.RectFromUpperLeftWithStyle(x, y, w, h, paint)

	case legacyppt.Line, legacyppt.StraightConnector:
		if style.Stroked {
			l.pdf.Line(x, y, x+w, y+h)
		}
	default:
		if points := legacyPrimitivePoints(kind, x, y, w, h); len(points) != 0 {
			l.pdf.Polygon(points, paint)
		}
	}
}

func legacyPrimitivePoints(kind uint16, x, y, w, h float64) []gopdf.Point {
	switch kind {
	case officeart.Rectangle:
		return []gopdf.Point{{X: x, Y: y}, {X: x + w, Y: y}, {X: x + w, Y: y + h}, {X: x, Y: y + h}}
	case officeart.Ellipse:
		return slideEllipsePoints(x, y, w, h)
	case officeart.RoundRectangle:
		return slideRoundRectanglePoints(x, y, w, h)
	case officeart.Diamond:
		return []gopdf.Point{{X: x + w/2, Y: y}, {X: x + w, Y: y + h/2}, {X: x + w/2, Y: y + h}, {X: x, Y: y + h/2}}
	case officeart.Triangle:
		return []gopdf.Point{{X: x + w/2, Y: y}, {X: x + w, Y: y + h}, {X: x, Y: y + h}}
	case officeart.RightTriangle:
		return []gopdf.Point{{X: x, Y: y}, {X: x + w, Y: y + h}, {X: x, Y: y + h}}
	case officeart.Line, officeart.StraightConnector:
		return []gopdf.Point{{X: x, Y: y}, {X: x + w, Y: y + h}}
	}
	return nil
}
