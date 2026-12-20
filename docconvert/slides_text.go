package docconvert

import (
	"cmp"
	"image/color"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

type pptTextBodyProperties struct {
	AutoFit *struct{} `xml:"spAutoFit"`
	Wrap    string    `xml:"wrap,attr"`
	Anchor  string    `xml:"anchor,attr"`
	Left    *int64    `xml:"lIns,attr"`
	Right   *int64    `xml:"rIns,attr"`
	Top     *int64    `xml:"tIns,attr"`
	Bottom  *int64    `xml:"bIns,attr"`
}

type pptTextFrame struct {
	lines                    []pptTextLine
	left, right, top, bottom float64
	width, height            float64
}

type pptTextLine struct {
	line               wordRunLine
	bullet             pptBulletMark
	height             float64
	left, right, markX float64
	align              string
}

type pptBulletMark struct {
	text          wordRunLine
	picture       *pptBulletImage
	width, height float64
}

func (p pptParagraph) text() (string, float64) {
	size := cmp.Or(p.Style.Default.Size, p.End.Size)
	var text strings.Builder
	first := true
	for _, run := range p.Runs {
		switch run.XMLName.Local {
		case "r", "fld":
			if first && run.Properties.Size > 0 {
				size = run.Properties.Size
			}
			first = false
			text.WriteString(run.Text)
		case "br":
			text.WriteByte('\n')
		}
	}
	if size == 0 {
		size = 2000
	}
	return text.String(), pptTextPointSize(size)
}

// The cell style supplies the inherited color and weight. The paragraph and
// its individual text runs can override either independently.
type pptTextAppearance struct {
	Color        pptTableRGB
	Bold, Italic bool
}

func (appearance pptTextAppearance) withStyle(theme pptTableThemeContext, style pptRunStyle) pptTextAppearance {
	if fill := theme.rgb(style.Fill, pptTableRGB{}); fill.ok {
		appearance.Color = fill
	}
	if style.Bold != nil {
		appearance.Bold = *style.Bold
	}
	if style.Italic != nil {
		appearance.Italic = *style.Italic
	}
	return appearance
}

func (l *layout) measurePPTStyledParagraph(p pptParagraph, width, firstWidth float64, theme pptTableThemeContext, inherited pptTextAppearance) ([]wordRunLine, error) {
	paragraphSize := cmp.Or(p.Style.Default.Size, p.End.Size, 2000)
	defaults := inherited.withStyle(theme, p.Style.Default)
	body, _ := p.text()
	offset := 0
	var styled wordRunBuilder
	for _, run := range p.Runs {
		var text string
		switch run.XMLName.Local {
		case "r", "fld":
			text = run.Text
		case "br":
			text = "\n"
		default:
			continue
		}
		if text == "" {
			continue
		}
		appearance := defaults.withStyle(theme, run.Properties)
		c := appearance.Color
		styled.foreground = color.NRGBA{R: c.r, G: c.g, B: c.b, A: 255}
		face := legacydoc.DefaultFont
		switch {
		case appearance.Bold && appearance.Italic:
			face = legacydoc.DejaVuSansBoldOblique
		case appearance.Bold:
			face = legacydoc.DejaVuSansBold
		case appearance.Italic:
			face = legacydoc.DejaVuSansOblique
		}
		size := pptTextPointSize(cmp.Or(run.Properties.Size, paragraphSize))
		if err := l.appendPPTText(&styled, text, body, offset, size, face); err != nil {
			return nil, err
		}
		offset += len(text)
	}
	return l.wordRunLinesWithFirstWidth(styled.text(pptTextPointSize(paragraphSize)), width, firstWidth)
}

func (l *layout) appendPPTText(styled *wordRunBuilder, text, body string, offset int, size float64, face legacydoc.FontFace) error {
	if face != legacydoc.DefaultFont {
		return l.appendWordText(styled, text, size, face)
	}
	start := 0
	for i, r := range text {
		selected := l.slideGlyphFace(body, offset+i, r, face)
		if selected == face {
			continue
		}
		if i > start {
			if err := l.appendWordText(styled, text[start:i], size, face); err != nil {
				return err
			}
		}
		if err := l.appendWordText(styled, "’", size, selected); err != nil {
			return err
		}
		start = i + len("’")
	}
	if start == len(text) {
		return nil
	}
	return l.appendWordText(styled, text[start:], size, face)
}

// The bundled CJK font draws U+2019 with a full-em advance. Use a proportional
// glyph inside Latin contractions while keeping the original Unicode text.
func (l *layout) slideGlyphFace(text string, offset int, r rune, preferred legacydoc.FontFace) legacydoc.FontFace {
	if preferred != legacydoc.DefaultFont || r != '’' {
		return preferred
	}
	before, _ := utf8.DecodeLastRuneInString(text[:offset])
	after, _ := utf8.DecodeRuneInString(text[offset+len("’"):])
	if !unicode.Is(unicode.Latin, before) || !unicode.Is(unicode.Latin, after) {
		return preferred
	}
	metrics, err := l.officeFontMetrics(preferred)
	if err != nil {
		return preferred
	}
	glyph, err := metrics.GlyphIndex(nil, r)
	if err != nil || glyph == 0 {
		return preferred
	}
	em := fixed.I(1000)
	advance, err := metrics.GlyphAdvance(nil, glyph, em, font.HintingNone)
	if err == nil && advance >= em {
		return legacydoc.DejaVuSans
	}
	return preferred
}

func (l *layout) pptBullet(paragraph pptParagraph, label string, theme pptTableThemeContext, inherited pptTextAppearance) (pptBulletMark, error) {
	style := paragraph.Style
	if style.PictureBullet == nil && strings.TrimSpace(label) == "" {
		return pptBulletMark{}, nil
	}
	body, firstSize := paragraph.text()
	if strings.TrimSpace(body) == "" {
		return pptBulletMark{}, nil
	}
	size := firstSize
	if style.Default.Size != 0 {
		size = pptTextPointSize(style.Default.Size)
	}
	switch {
	case style.SizePoints != nil:
		size = pptTextPointSize(style.SizePoints.Value)
	case style.SizePercent != nil:
		if ratio, ok := pptPercentage(style.SizePercent.Value); ok {
			size = firstSize * max(.25, min(4, ratio))
		}
	case style.SizeText != nil:
		size = firstSize
	}
	if style.PictureBullet != nil {
		picture, err := l.pptPictureBullet(style.PictureBullet)
		if err != nil {
			return pptBulletMark{}, err
		}
		if picture.aspect > 0 {
			height := size
			if style.SizePoints == nil && style.SizePercent == nil {
				height = firstSize * .75
			}
			return pptBulletMark{picture: &picture, width: height * picture.aspect, height: height}, nil
		}
		label = "•"
	} else if style.Bullet != nil && style.BulletFont != nil {
		label = strings.Map(func(r rune) rune {
			if r >= 0xF020 && r <= 0xF0FF {
				return legacyppt.ListBullet(r, style.BulletFont.Typeface)
			}
			return r
		}, label)
	}
	c := inherited.withStyle(theme, style.Default).Color
	mark := wordRunBuilder{foreground: color.NRGBA{R: c.r, G: c.g, B: c.b, A: 255}}
	if err := l.appendWordText(&mark, label, size, legacydoc.DefaultFont); err != nil {
		return pptBulletMark{}, err
	}
	text := mark.text(size)
	line, err := l.measureWordRunLine(text, officeLine{start: 0, end: len(text.text)})
	return pptBulletMark{text: line, width: line.width, height: line.size}, err
}

func pptTextPointSize(size int) float64 {
	return max(4, min(200, float64(size)/100))
}

func pptInset(value *int64, fallback float64) float64 {
	if value == nil {
		return fallback
	}
	return max(0, float64(*value)/emuPerPoint)
}

// Measure the same lines that will be painted, before calculating the shape's
// final dimensions and transform. An explicit zero source height is valid.
func (l *layout) measurePPTTextFrame(body pptTextBodyProperties, paragraphs []pptParagraph, boxWidth float64, theme pptTableThemeContext, appearance pptTextAppearance) (*pptTextFrame, error) {
	frame := &pptTextFrame{
		left: pptInset(body.Left, 7.2), right: pptInset(body.Right, 7.2),
		top: pptInset(body.Top, 3.6), bottom: pptInset(body.Bottom, 3.6),
	}
	contentWidth := max(1, boxWidth-frame.left-frame.right)
	width := contentWidth
	if body.Wrap == "none" {
		width = math.Inf(1)
	}
	var numbering pptListNumbering
	for _, paragraph := range paragraphs {
		style := paragraph.Style
		left, right := pptInset(style.Left, 0), pptInset(style.Right, 0)
		first := left
		if style.Indent != nil {
			first = max(0, left+float64(*style.Indent)/emuPerPoint)
		}
		bullet, err := l.pptBullet(paragraph, numbering.label(style), theme, appearance)
		if err != nil {
			return nil, err
		}
		if bullet.picture != nil && bullet.width > contentWidth {
			bullet.height *= contentWidth / bullet.width
			bullet.width = contentWidth
		}
		markX := first
		if bullet.width > 0 {
			first = max(left, markX+bullet.width+bullet.height*.25)
			if style.Left == nil {
				left = first
			}
		}
		lines, err := l.measurePPTStyledParagraph(paragraph, max(1, width-left-right), max(1, width-first-right), theme, appearance)
		if err != nil {
			return nil, err
		}
		var alignment string
		switch paragraph.Style.Alignment {
		case "ctr":
			alignment = "center"
		case "r":
			alignment = "right"
		}
		for i, line := range lines {
			placed := pptTextLine{line: line, left: left, right: right, align: alignment}
			if i == 0 {
				placed.left, placed.bullet, placed.markX = first, bullet, markX
			}
			height := line.size * 1.25
			if placed.bullet.picture != nil {
				height = max(height, placed.bullet.height/.8)
			}
			placed.height = height
			frame.width = max(frame.width, placed.left+line.width+right)
			frame.height += height
			frame.lines = append(frame.lines, placed)
		}
	}
	return frame, nil
}

func (l *layout) drawPPTTextFrame(frame *pptTextFrame, x, y, w, h float64, anchor string) error {
	top := y + frame.top
	width := w - frame.left - frame.right
	remaining := max(0, h-frame.top-frame.bottom-frame.height)
	switch anchor {
	case "ctr":
		top += remaining / 2
	case "b":
		top += remaining
	}
	for _, line := range frame.lines {
		bullet := line.bullet
		markX := x + frame.left + line.markX
		if bullet.picture != nil {
			y := top + line.height*.8 - bullet.height
			if err := l.drawOfficePicture(bullet.picture.image, slidegeom.Crop{}, markX, y, bullet.width, bullet.height); err != nil {
				return err
			}
		} else if len(bullet.text.fragments) != 0 {
			if err := l.drawWordRunLine(bullet.text, markX, top, 0, line.height, ""); err != nil {
				return err
			}
		}
		if err := l.drawWordRunLine(line.line, x+frame.left+line.left, top, width-line.left-line.right, line.height, line.align); err != nil {
			return err
		}
		top += line.height
	}
	return nil
}

func (l *layout) measurePPTParagraph(body string, size, width float64) ([]wordRunLine, error) {
	var styled wordRunBuilder
	if err := l.appendWordText(&styled, body, size, legacydoc.DefaultFont); err != nil {
		return nil, err
	}
	return l.wordRunLines(styled.text(size), width)
}

func (l *layout) pptParagraphWithFallback(body string, x, top, width, bottom, size, lineHeight float64) (float64, error) {
	lines, err := l.measurePPTParagraph(body, size, width)
	if err != nil {
		return top, err
	}
	for _, line := range lines {
		if top+lineHeight > bottom {
			break
		}
		if err := l.drawWordRunLine(line, x, top, width, lineHeight, ""); err != nil {
			return top, err
		}
		top += lineHeight
	}
	return top, nil
}
