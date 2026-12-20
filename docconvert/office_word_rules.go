package docconvert

import "github.com/hanxi/cups-web/docconvert/internal/legacydoc"

func (l *layout) drawWordRule(rule legacydoc.ParagraphRule, left, y, width, leftIndent, rightIndent float64, bottom bool) {
	if rule.Width == 0 || leftIndent+rightIndent >= width {
		return
	}
	y += rule.Width / 2
	if bottom {
		y += rule.Gap
	}
	l.pdf.SaveGraphicsState()
	defer l.pdf.RestoreGraphicsState()
	l.pdf.SetStrokeColor(uint8(rule.RGB>>16), uint8(rule.RGB>>8), uint8(rule.RGB))
	l.pdf.SetLineWidth(rule.Width)
	l.pdf.Line(left+leftIndent, y, left+width-rightIndent, y)
}
