package legacydoc

// ParagraphRule is a solid horizontal border. Width and Gap are in points.
type ParagraphRule struct {
	Width, Gap float64
	RGB        uint32
}

type paragraphRules struct {
	topRule, bottomRule       ParagraphRule
	hasTopRule, hasBottomRule bool
	hasOtherBorder            bool
}

func (p *paragraphRules) inherit(parent paragraphRules) {
	if !p.hasTopRule {
		p.topRule, p.hasTopRule = parent.topRule, parent.hasTopRule
	}
	if !p.hasBottomRule {
		p.bottomRule, p.hasBottomRule = parent.bottomRule, parent.hasBottomRule
	}
	p.hasOtherBorder = p.hasOtherBorder || parent.hasOtherBorder
}

func (p paragraphRules) continues(previous paragraphRules) bool {
	return !p.hasOtherBorder && !previous.hasOtherBorder &&
		(p.topRule.Width > 0 || p.bottomRule.Width > 0) &&
		p.topRule == previous.topRule && p.bottomRule == previous.bottomRule
}

func flatWordRule(value uint16) ParagraphRule {
	width := value & 7
	style := value >> 3 & 3
	if width == 0 || width > 5 || style < 1 || style > 2 {
		return ParagraphRule{}
	}
	if style == 2 {
		width *= 2
	}
	palette := [...]uint32{
		0x000000, 0x000000, 0x0000ff, 0x00ffff, 0x00ff00, 0xff00ff, 0xff0000, 0xffff00, 0xffffff,
		0x000080, 0x008080, 0x008000, 0x800080, 0x800000, 0x808000, 0x808080, 0xc0c0c0,
	}
	color := value >> 6 & 31
	rule := ParagraphRule{Width: float64(width) * .75, Gap: float64(value >> 11)}
	if int(color) < len(palette) {
		rule.RGB = palette[color]
	}
	return rule
}

func flatWordRule10(value uint16) ParagraphRule {
	// BRC10 stores two stroke widths and their separation. The early
	// solid single-line border uses only the first stroke.
	width := value >> 6 & 7
	if value&63 != 0 || width == 0 || width > 5 {
		return ParagraphRule{}
	}
	return ParagraphRule{Width: float64(width) * .75, Gap: float64(value>>9&31) * .75}
}
