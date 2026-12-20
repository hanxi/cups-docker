package legacyppt

import "math/bits"

// PowerPoint 3/4 retain the first 22 monochrome PowerPoint 2 patterns and
// replace the remaining entries in the pattern menu.
var ppt34AdditionalPatterns = [...][4]uint16{
	{0x7fff, 0xffff, 0xf7ff, 0xffff}, {0x0088, 0x4422, 0x1100, 0x0000},
	{0x0011, 0x2244, 0x8800, 0x0000}, {0x8080, 0x8080, 0x0808, 0x0808},
	{0xf000, 0x0000, 0x0f00, 0x0000}, {0x8142, 0x2418, 0x8142, 0x2418},
	{0x8000, 0x2200, 0x0800, 0x2200}, {0x1038, 0x7cfe, 0x7c38, 0x1000},
	{0x0102, 0x0408, 0x1824, 0x4281}, {0xc1e0, 0x7038, 0x1c0e, 0x0783},
	{0x8307, 0x0e1c, 0x3870, 0xe0c1}, {0xcccc, 0xcccc, 0xcccc, 0xcccc},
	{0xffff, 0x0000, 0xffff, 0x0000}, {0xf0f0, 0xf0f0, 0x0f0f, 0x0f0f},
	{0x6699, 0x9966, 0x6699, 0x9966}, {0x8142, 0x2418, 0x1824, 0x4281},
}

func ppt4Pattern(frame []byte, palette []byte) *TileFill {
	const sharedPatterns = 22
	id := int(frame[12])
	if id == 0 || id > sharedPatterns+len(ppt34AdditionalPatterns) {
		return nil
	}
	fg, foreOK := ppt4PaletteColor(palette, uint16(frame[13]))
	bg, backOK := ppt4PaletteColor(palette, uint16(frame[14]))
	if !foreOK || !backOK {
		return nil
	}
	var words [4]uint16
	if id <= sharedPatterns {
		words = ppt2Patterns[id-1]
	} else {
		words = ppt34AdditionalPatterns[id-sharedPatterns-1]
	}
	var mask [8]byte
	for i, word := range words {
		mask[2*i] = bits.Reverse8(byte(word >> 8))
		mask[2*i+1] = bits.Reverse8(byte(word))
	}
	return &TileFill{Pattern: true, Mask: &mask, Foreground: fg, Back: bg}
}
