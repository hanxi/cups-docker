package legacydoc

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"
)

func flatWordFormattingPages(data []byte, slot int) ([]uint32, []uint32, error) {
	bins, err := flatWordTable(data, slot)
	if err != nil || len(bins) == 0 {
		return nil, nil, err
	}
	bad := fmt.Errorf("%w: invalid early Word formatting page table at FIB slot %#x", extraction.ErrMalformedDocument, slot)
	if len(bins) < 10 || (len(bins)-4)%6 != 0 {
		return nil, nil, bad
	}
	le := binary.LittleEndian
	n := (len(bins) - 4) / 6
	boundaries, pages := make([]uint32, n+1), make([]uint32, n)
	for i := range boundaries {
		boundaries[i] = le.Uint32(bins[4*i:])
		if i > 0 && boundaries[i] < boundaries[i-1] {
			return nil, nil, bad
		}
	}
	for i := range pages {
		pn := uint32(le.Uint16(bins[4*(n+1)+2*i:]))
		if pn == 0 || int(pn+1)*fkpSize > len(data) {
			return nil, nil, bad
		}
		pages[i] = pn
	}
	return boundaries, pages, nil
}

func (d *document) readFlatCharacters(data []byte) error {
	var err error
	d.flatChpFc, d.flatChpPn, err = flatWordFormattingPages(data, 0xa0)
	if err != nil {
		return err
	}
	fonts, err := flatWordTable(data, 0xb2)
	if err != nil || len(fonts) == 0 {
		return err
	}
	bad := fmt.Errorf("%w: invalid early Word font table", extraction.ErrMalformedDocument)
	if len(fonts) < 2 || int(binary.LittleEndian.Uint16(fonts)) != len(fonts) {
		return bad
	}
	fonts = fonts[2:]
	prefix := 2 // Family byte and character set.
	if d.flatWord1 {
		prefix = 1
		d.fontNames = []string{"Tms Rmn", "Helv", "Courier"}
	}
	for len(fonts) != 0 {
		n := int(fonts[0])
		fonts = fonts[1:]
		if n <= prefix || n > len(fonts) {
			return bad
		}
		name := fonts[prefix:n]
		end := bytes.IndexByte(name, 0)
		if end < 0 {
			return bad
		}
		text, err := d.word6Text.codePage.NewDecoder().Bytes(name[:end])
		if err != nil {
			return err
		}
		d.fontNames = append(d.fontNames, string(text))
		fonts = fonts[n:]
	}
	if !d.flatWord1 {
		// An omitted font property uses Word 2's font code zero, the
		// first entry in the saved font table.
		d.defaultFont = 1
	}
	return nil
}

func (d *document) flatCharacterRunAt(cp int, p piece, base wordCharacterProperties) (wordCharacterProperties, int) {
	fc := uint32(p.fc + cp - p.cpStart)
	i := sort.Search(len(d.flatChpFc), func(i int) bool { return d.flatChpFc[i] > fc })
	if i == 0 || i > len(d.flatChpPn) {
		return base, p.cpEnd
	}
	offset := int(d.flatChpPn[i-1]) * fkpSize
	properties, end := chpxOnFormattingPage(d.stream[offset:offset+fkpSize], fc)
	if end <= fc {
		end = d.flatChpFc[i]
	}
	next := cp + int(min(uint32(p.cpEnd-cp), end-fc))
	return applyFlatWordCharacter(properties, d.flatWord1, base), next
}

func applyFlatWordCharacter(data []byte, word1 bool, base wordCharacterProperties) wordCharacterProperties {
	if len(data) == 0 {
		return base
	}
	// A saved CHP can end before its trailing zero bytes, even in the
	// middle of a two-byte font code or size.
	var chp [8]byte
	copy(chp[:], data)
	base.emphasis ^= chp[0] & 3 // Bold and italic toggle the inherited style.
	flags, fontOffset, fontMask, sizeMask := 2, 4, byte(2), byte(4)
	if word1 {
		flags, fontOffset, fontMask, sizeMask = 1, 2, 8, 16
	}
	if chp[flags]&fontMask != 0 {
		if index := binary.LittleEndian.Uint16(chp[fontOffset:]); index < 0x8000 {
			base.font = index + 1
		}
	}
	sizeOffset := fontOffset + 2
	if chp[flags]&sizeMask != 0 {
		size := uint16(chp[sizeOffset])
		if !word1 {
			size = binary.LittleEndian.Uint16(chp[sizeOffset:])
		}
		if size >= 2 && size <= 3276 {
			base.size = size
		}
	}
	return base
}

func (d *document) characterFace(ch wordCharacterProperties) FontFace {
	if d.earlyWordUsesCondensedSans(ch.font) {
		return [...]FontFace{HerosCondensed, HerosCondensedBold, HerosCondensedItalic, HerosCondensedBoldItalic}[ch.emphasis&3]
	}
	if d.earlyWordUsesSerif(ch.font) {
		return [...]FontFace{LiberationSerif, LiberationSerifBold, LiberationSerifItalic, LiberationSerifBoldItalic}[ch.emphasis&3]
	}
	if d.earlyWordUsesSans(ch.font) {
		return [...]FontFace{LiberationSans, LiberationSansBold, LiberationSansItalic, LiberationSansBoldItalic}[ch.emphasis&3]
	}
	switch ch.emphasis {
	case 1:
		return DejaVuSansBold
	case 2:
		return DejaVuSansOblique
	case 3:
		return DejaVuSansBoldOblique
	default:
		return d.fontFace(ch.font)
	}
}

func (d *document) earlyWordUsesCondensedSans(font uint16) bool {
	if d.flatParagraphStyles == nil && !d.word6 {
		return false
	}
	switch d.fontName(font) {
	case "helvetica-narrow", "helvetica-narro":
		return true
	default:
		return false
	}
}

func (d *document) earlyWordUsesSans(font uint16) bool {
	if d.flatParagraphStyles == nil && !d.word6 {
		return false
	}
	switch d.fontName(font) {
	case "arial", "arial mt", "helv", "helvetica", "liberation sans":
		return true
	default:
		return false
	}
}

func (d *document) earlyWordUsesSerif(font uint16) bool {
	if d.flatParagraphStyles == nil && !d.word6 {
		return false
	}
	switch d.fontName(font) {
	case "times new roman", "times", "tms rmn", "liberation serif", "nimbus roman no9 l":
		return true
	case "":
		// Use a Roman face when a flat DOC has no font names.
		return d.flatParagraphStyles != nil && len(d.fontNames) == 0
	default:
		return false
	}
}
