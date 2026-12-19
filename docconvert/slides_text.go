package docconvert

import (
	"cmp"
	"image/color"
	"math"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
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
	line, bullet       wordRunLine
	height             float64
	left, right, markX float64
	align              string
}

func (p pptParagraph) text() (string, float64) {
	size := p.End.Size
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
		if err := l.appendWordText(&styled, text, size, face); err != nil {
			return nil, err
		}
	}
	return l.wordRunLinesWithFirstWidth(styled.text(pptTextPointSize(paragraphSize)), width, firstWidth)
}

func (l *layout) pptBullet(paragraph pptParagraph, label string, theme pptTableThemeContext, inherited pptTextAppearance) (wordRunLine, error) {
	style := paragraph.Style
	if strings.TrimSpace(label) == "" {
		return wordRunLine{}, nil
	}
	body, firstSize := paragraph.text()
	if strings.TrimSpace(body) == "" {
		return wordRunLine{}, nil
	}
	size := firstSize
	if style.Default.Size != 0 {
		size = pptTextPointSize(style.Default.Size)
	}
	c := inherited.withStyle(theme, style.Default).Color
	mark := wordRunBuilder{foreground: color.NRGBA{R: c.r, G: c.g, B: c.b, A: 255}}
	if err := l.appendWordText(&mark, label, size, legacydoc.DefaultFont); err != nil {
		return wordRunLine{}, err
	}
	text := mark.text(size)
	return l.measureWordRunLine(text, officeLine{start: 0, end: len(text.text)})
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
	width := max(1, boxWidth-frame.left-frame.right)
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
		markX := first
		if len(bullet.fragments) != 0 {
			first = max(left, markX+bullet.width+bullet.size*.25)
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
		if len(line.bullet.fragments) != 0 {
			if err := l.drawWordRunLine(line.bullet, x+frame.left+line.markX, top, 0, line.height, ""); err != nil {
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
