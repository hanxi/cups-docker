package legacyppt

import (
	"encoding/binary"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/hanxi/cups-web/docconvert/internal/officeart/winmetafile"
)

// TextBox has local coordinates in points.
type TextBox struct {
	Left, Top, Right, Bottom float64
	Anchor                   uint32
	Grow                     bool
	NoWrap                   bool
	AllowOverflow            bool
	FitPlaceholder           bool
	Paragraphs               []TextParagraph
}

type TextParagraph struct {
	Text                       string
	FontSize                   float64
	FontFamily                 string
	FontStyle                  uint16
	Shadow                     bool
	Color                      TextColor
	Runs                       []TextRun
	Alignment                  uint16
	LineSpacing, Before, After int16
	LeftMargin, FirstMargin    float64
	DefaultTab                 float64
	TabStops                   []TextTabStop
	WrapTabsPastRuler          bool
	Bullet                     rune
	BulletSize                 int16
	BulletColor                TextColor
}

// Horizontal values in TextAlignmentEnum.
const (
	AlignCenter  = 1
	AlignRight   = 2
	AlignJustify = 3
)

type TextTabStop struct {
	Position float64 // Points from the text box's left inset.
	Kind     uint16
}

// Values in TextTabTypeEnum.
const (
	TabLeft = iota
	TabCenter
	TabRight
	TabDecimal
)

// TextRun applies through the given byte offset in the paragraph's UTF-8 text.
// A zero size uses the renderer's default.
type TextRun struct {
	End        int
	Size       float64
	FontFamily string
	FontStyle  uint16
	Color      TextColor
	Shadow     bool
}

type TextColor struct {
	RGB uint32
	Set bool
}

type paragraphRun struct {
	end                        int
	level                      uint16
	mask                       uint32
	align                      uint16
	lineSpacing, before, after int16
	left, first                int16
	defaultTab                 int16
	tabStops                   []TextTabStop
	bulletChar                 rune
	bulletFlags, bulletFont    uint16
	bulletSize                 int16
	bulletColor                colorIndex
}

const pointsPerMasterUnit = 72.0 / masterUnitsPerInch

type characterRun struct {
	end int
	characterProperties
}

type characterProperties struct {
	size       float64
	fontFamily string
	fontStyle  uint16
	styleMask  uint16
	color      colorIndex
}

func (p characterProperties) withDefaults(fallback characterProperties) characterProperties {
	if p.size == 0 {
		p.size = fallback.size
	}
	if !p.color.set {
		p.color = fallback.color
	}
	if p.fontFamily == "" {
		p.fontFamily = fallback.fontFamily
	}
	p.fontStyle = p.fontStyle&p.styleMask | fallback.fontStyle&^p.styleMask
	p.styleMask |= fallback.styleMask
	return p
}

type colorIndex struct {
	value uint32
	set   bool
}

func (c colorIndex) resolve(scheme []byte) TextColor {
	if !c.set {
		return TextColor{}
	}
	if index := int(c.value >> 24); index == 0xfe {
		return TextColor{RGB: c.value & 0xffffff, Set: true}
	} else if offset := index * 4; index < 8 && offset+4 <= len(scheme) {
		return TextColor{RGB: binary.LittleEndian.Uint32(scheme[offset:]) & 0xffffff, Set: true}
	}
	return TextColor{}
}

// textStyleReader reads optional fields in their serialized order. Marking
// a short record invalid allows the renderer to retain its plain-text path.
type textStyleReader struct {
	data []byte
	bad  bool
}

func (r *textStyleReader) skip(n int) []byte {
	if n > len(r.data) {
		r.bad = true
		return nil
	}
	field := r.data[:n]
	r.data = r.data[n:]
	return field
}

func (r *textStyleReader) u16() uint16 {
	if value := r.skip(2); value != nil {
		return binary.LittleEndian.Uint16(value)
	}
	return 0
}

func (r *textStyleReader) u32() uint32 {
	if value := r.skip(4); value != nil {
		return binary.LittleEndian.Uint32(value)
	}
	return 0
}

func (r *textStyleReader) optional(mask, field uint32, n int) {
	if mask&field != 0 {
		r.skip(n)
	}
}

func (r *textStyleReader) optional16(mask, field uint32) uint16 {
	if mask&field != 0 {
		return r.u16()
	}
	return 0
}

func (r *textStyleReader) color(mask, field uint32) colorIndex {
	if mask&field == 0 {
		return colorIndex{}
	}
	value := r.u32()
	index := value >> 24
	if index >= 8 && index != 0xfe {
		return colorIndex{}
	}
	return colorIndex{value: value, set: true}
}

func (r *textStyleReader) paragraph() paragraphRun {
	level := r.u16()
	p := r.paragraphProperties()
	p.level = level
	return p
}

func (r *textStyleReader) paragraphProperties() paragraphRun {
	mask := r.u32()
	flags := r.optional16(mask, 0xf)
	bullet := rune(r.optional16(mask, 1<<7))
	font := r.optional16(mask, 1<<4)
	size := int16(r.optional16(mask, 1<<6))
	p := paragraphRun{
		mask:        mask,
		bulletFlags: flags,
		bulletChar:  bullet,
		bulletFont:  font,
		bulletSize:  size,
		bulletColor: r.color(mask, 1<<5),
		align:       r.optional16(mask, 1<<11),
		lineSpacing: int16(r.optional16(mask, 1<<12)),
		before:      int16(r.optional16(mask, 1<<13)),
		after:       int16(r.optional16(mask, 1<<14)),
		left:        int16(r.optional16(mask, 1<<8)),
		first:       int16(r.optional16(mask, 1<<10)),
	}
	p.defaultTab = int16(r.optional16(mask, 1<<15))
	if mask&(1<<20) != 0 {
		p.tabStops = r.tabStops(float64(p.left) * pointsPerMasterUnit)
	}
	r.optional(mask, 1<<16, 2) // font alignment.
	r.optional(mask, 7<<17, 2) // wrap flags.
	r.optional(mask, 1<<21, 2) // text direction.
	return p
}

type rulerLevel struct {
	left, first       int16
	hasLeft, hasFirst bool
}

type textRuler struct {
	levels     [5]rulerLevel
	defaultTab int16
	tabs       []TextTabStop
}

func (r *textStyleReader) tabStops(origin float64) []TextTabStop {
	count := int(r.u16())
	if count > len(r.data)/4 {
		r.bad = true
		return nil
	}
	stops := make([]TextTabStop, 0, count)
	for i := 0; i < count; i++ {
		position := origin + float64(int16(r.u16()))*pointsPerMasterUnit
		kind := r.u16()
		if kind <= TabDecimal {
			stops = append(stops, TextTabStop{Position: position, Kind: kind})
		}
	}
	sort.SliceStable(stops, func(i, j int) bool { return stops[i].Position < stops[j].Position })
	return stops
}

func readTextRuler(data []byte) textRuler {
	r := textStyleReader{data: data}
	flags := r.u32()
	r.optional(flags, 1<<1, 2) // level count.
	ruler := textRuler{defaultTab: int16(r.optional16(flags, 1))}
	if flags&(1<<2) != 0 {
		ruler.tabs = r.tabStops(0)
	}
	for i := range ruler.levels {
		leftField, firstField := uint32(1<<(3+i)), uint32(1<<(8+i))
		left := int16(r.optional16(flags, leftField))
		first := int16(r.optional16(flags, firstField))
		ruler.levels[i] = rulerLevel{left, first, flags&leftField != 0, flags&firstField != 0}
	}
	if r.bad || len(r.data) != 0 {
		return textRuler{}
	}
	return ruler
}

// ListBullet maps common symbol font list markers to Unicode. Other glyphs
// from those fonts use a conventional bullet with the shared PDF font.
func ListBullet(mark rune, family string) rune {
	switch strings.ToLower(family) {
	case "wingdings":
		switch mark & 0xff {
		case 'n':
			return '■'
		case 'o':
			return '□'
		case 'l':
			return '●'
		case 'v':
			return '❖'
		}
		return '•'
	case "symbol", "wingdings 2", "wingdings 3", "webdings":
		return '•'
	}
	if !unicode.IsPrint(mark) || unicode.IsSpace(mark) {
		return '•'
	}
	return mark
}

func dingbatListBullet(mark byte, family string) (rune, bool) {
	switch strings.ToLower(family) {
	case "wingdings 2":
		switch {
		case mark == 0x69:
			return '⓪', true
		case mark >= 0x6a && mark <= 0x73:
			return '①' + rune(mark-0x6a), true
		case mark == 0x98:
			return '⬤', true
		case mark == 0xa2:
			return '■', true
		}
	case "wingdings 3":
		switch mark {
		case 'p':
			return '▲', true
		case 'q':
			return '▼', true
		case 't':
			return '◄', true
		case 'u':
			return '►', true
		}
	case "monotype sorts", "zapf dingbats", "zapfdingbats":
		switch mark {
		case 'l':
			return '●', true
		case 'n':
			return '■', true
		case 's':
			return '▲', true
		case 't':
			return '▼', true
		case 'u':
			return '◆', true
		case 'v':
			return '❖', true
		case 'y':
			return '❙', true
		case 'z':
			return '❚', true
		}
		return '•', true
	}
	return 0, false
}

func (r *textStyleReader) characterProperties(fontMaps ...map[uint16]string) characterProperties {
	mask := r.u32()
	const characterStyle = 1 | 2 | 4 | 1<<4 | 1<<5 | 1<<7 | 1<<9 | 0xf<<10
	style := r.optional16(mask, characterStyle)
	font := r.optional16(mask, 1<<16)
	eastAsianFont := r.optional16(mask, 1<<21)
	ansiFont := r.optional16(mask, 1<<22)
	symbolFont := r.optional16(mask, 1<<23)
	var fontFamily string
	if len(fontMaps) > 0 {
		fonts := fontMaps[0]
		for _, ref := range []struct {
			flag  uint32
			index uint16
		}{{1 << 23, symbolFont}, {1 << 16, font}, {1 << 22, ansiFont}, {1 << 21, eastAsianFont}} {
			if family := fonts[ref.index]; mask&ref.flag != 0 && family != "" {
				fontFamily = family
				break
			}
		}
	}
	size := int16(r.optional16(mask, 1<<17))
	color := r.color(mask, 1<<18)
	r.optional(mask, 1<<19, 2) // baseline position.
	if size < 1 || size > 4000 {
		size = 0
	}
	return characterProperties{size: float64(size), fontFamily: fontFamily, fontStyle: style & 3, styleMask: uint16(mask & 3), color: color}
}

func isLegacySymbolFont(family string) bool {
	family = strings.ToLower(strings.TrimSpace(family))
	return strings.HasPrefix(family, "symbol") || strings.HasPrefix(family, "wingdings")
}

func readTextStyle(data []byte, count int, fontMaps ...map[uint16]string) ([]paragraphRun, []characterRun, bool) {
	const maxRuns = 16384
	r := textStyleReader{data: data}
	var paragraphs []paragraphRun
	var characters []characterRun
	for start := 0; start < count; {
		n := r.u32()
		p := r.paragraph()
		if r.bad || n == 0 || uint64(n) > uint64(count-start) || len(paragraphs) >= maxRuns {
			return nil, nil, false
		}
		p.end = start + int(n)
		paragraphs = append(paragraphs, p)
		start = p.end
	}
	for start := 0; start < count; {
		n := r.u32()
		properties := r.characterProperties(fontMaps...)
		if r.bad || n == 0 || uint64(n) > uint64(count-start) || len(characters) >= maxRuns {
			return nil, nil, false
		}
		start += int(n)
		characters = append(characters, characterRun{end: start, characterProperties: properties})
	}
	if len(r.data) != 0 {
		return nil, nil, false
	}
	return paragraphs, characters, true
}

func utf16Length(value string) int {
	var n int
	for _, r := range value {
		n++
		if r >= 0x10000 {
			n++
		}
	}
	return n
}

func slideTextParagraphs(source text, fonts map[uint16]string, master slideTextStyles, scheme []byte, values slideFieldValues) ([]TextParagraph, error) {
	count := utf16Length(source.chars)
	paragraphs, characters, ok := readTextStyle(source.style, count+1, fonts) // implicit final paragraph mark
	if !ok {
		paragraphs, characters, _ = readTextStyle(source.style, count, fonts)
	}
	ruler := readTextRuler(source.ruler)
	fields := slices.Clone(source.fields)
	sort.SliceStable(fields, func(i, j int) bool { return fields[i].position < fields[j].position })
	applySlideFieldLanguages(fields, source.info)
	var result []TextParagraph
	start := 0
	value := strings.TrimRight(source.chars, "\r\n\v")
	for {
		if len(result) >= 16384 {
			return nil, fmt.Errorf("%w: too many slide text paragraphs", ErrUnsupportedLayout)
		}
		cut := strings.IndexAny(value, "\r\n")
		if cut < 0 {
			cut = len(value)
		}
		line := value[:cut]
		end := start + utf16Length(line)
		for len(paragraphs) > 0 && paragraphs[0].end <= start {
			paragraphs = paragraphs[1:]
		}
		for len(characters) > 0 && characters[0].end <= start {
			characters = characters[1:]
		}
		p := TextParagraph{Text: strings.ReplaceAll(line, "\v", "\n")}
		var style paragraphRun
		if len(paragraphs) > 0 {
			style = paragraphs[0]
		}
		level := master.level(source.kind, style.level)
		style = style.withDefaults(level.paragraph)
		p.Alignment, p.LineSpacing, p.Before, p.After = style.align, style.lineSpacing, style.before, style.after
		var margin rulerLevel
		if int(style.level) < len(ruler.levels) {
			margin = ruler.levels[style.level]
		}
		if !margin.hasLeft && style.mask&(1<<8) != 0 {
			margin.left = style.left
		}
		if !margin.hasFirst && style.mask&(1<<10) != 0 {
			margin.first, margin.hasFirst = style.first, true
		}
		if !margin.hasFirst {
			margin.first = margin.left
		}
		p.LeftMargin, p.FirstMargin = float64(margin.left)*pointsPerMasterUnit, float64(margin.first)*pointsPerMasterUnit
		if strings.ContainsRune(line, '\t') {
			p.DefaultTab = float64(style.defaultTab) * pointsPerMasterUnit
			if ruler.defaultTab > 0 {
				p.DefaultTab = float64(ruler.defaultTab) * pointsPerMasterUnit
			}
			p.TabStops = style.tabStops
			if ruler.tabs != nil {
				p.TabStops = ruler.tabs
			}
		}
		if style.mask&1 != 0 && style.bulletFlags&1 != 0 {
			var family string
			if style.mask&(1<<4) != 0 && style.bulletFlags&(1<<1) != 0 {
				family = fonts[style.bulletFont]
			}
			p.Bullet = ListBullet(style.bulletChar, family)
			if style.bulletFlags&(1<<3) != 0 {
				p.BulletSize = style.bulletSize
			}
			if style.bulletFlags&(1<<2) != 0 {
				p.BulletColor = style.bulletColor.resolve(scheme)
			}
		}
		base, runs := paragraphTextRuns(line, start, end, characters, level.character, scheme)
		line, base, runs = mapLegacySymbolText(line, base, runs)
		p.Text = strings.ReplaceAll(line, "\v", "\n")
		p.FontSize, p.FontFamily, p.FontStyle, p.Color, p.Runs = base.Size, base.FontFamily, base.FontStyle, base.Color, runs
		if p.Bullet != 0 && !p.BulletColor.Set {
			p.BulletColor = p.Color
		}
		for len(fields) > 0 && fields[0].position < uint32(start) {
			fields = fields[1:]
		}
		lastField := 0
		for lastField < len(fields) && fields[lastField].position < uint32(end) {
			lastField++
		}
		if err := expandSlideFields(&p, start, fields[:lastField], values); err != nil {
			return nil, err
		}
		fields = fields[lastField:]
		result = append(result, p)
		if cut == len(value) {
			break
		}
		separator := 1
		if strings.HasPrefix(value[cut:], "\r\n") {
			separator = 2
		}
		start, value = end+separator, value[cut+separator:]
	}
	return result, nil
}

func paragraphTextRuns(text string, start, end int, runs []characterRun, fallback characterProperties, scheme []byte) (TextRun, []TextRun) {
	styleOf := func(p characterProperties) TextRun {
		p = p.withDefaults(fallback)
		return TextRun{Size: p.size, FontFamily: p.fontFamily, FontStyle: p.fontStyle, Color: p.color.resolve(scheme)}
	}
	if len(runs) == 0 {
		return styleOf(fallback), nil
	}
	first := styleOf(runs[0].characterProperties)
	for i, run := range runs {
		if i > 0 && runs[i-1].end >= end {
			return first, nil
		}
		if styleOf(run.characterProperties) != first {
			break
		}
		if i == len(runs)-1 {
			return first, nil
		}
	}

	// Translate UTF-16 run ends into UTF-8 boundaries. When a run boundary
	// splits a surrogate pair, keep the character in the run where it starts.
	current := first
	var styles []TextRun
	for offset, r := range text {
		for len(runs) > 1 && start >= runs[0].end {
			runs = runs[1:]
		}
		if style := styleOf(runs[0].characterProperties); style != current {
			current.End = offset
			styles = append(styles, current)
			current = style
		}
		start++
		if r >= 0x10000 {
			start++
		}
	}
	if len(styles) == 0 {
		return first, nil
	}
	current.End = len(text)
	return first, append(styles, current)
}

func mapLegacySymbolText(text string, base TextRun, runs []TextRun) (string, TextRun, []TextRun) {
	var output strings.Builder
	output.Grow(len(text))
	var mappedRuns []TextRun
	styleIndex := 0
	for offset, r := range text {
		for len(runs) > 0 && styleIndex < len(runs)-1 && offset >= runs[styleIndex].End {
			styleIndex++
		}
		style := base
		if len(runs) > 0 {
			style = runs[styleIndex]
		}
		if isLegacySymbolFont(style.FontFamily) {
			r = winmetafile.SymbolRune(style.FontFamily, r)
			style.FontFamily = ""
		}
		output.WriteRune(r)
		style.End = output.Len()
		if len(mappedRuns) > 0 && mappedRuns[len(mappedRuns)-1].Size == style.Size && mappedRuns[len(mappedRuns)-1].Color == style.Color &&
			mappedRuns[len(mappedRuns)-1].FontFamily == style.FontFamily && mappedRuns[len(mappedRuns)-1].FontStyle == style.FontStyle {
			mappedRuns[len(mappedRuns)-1].End = style.End
		} else {
			mappedRuns = append(mappedRuns, style)
		}
	}
	if isLegacySymbolFont(base.FontFamily) {
		base.FontFamily = ""
	}
	if len(mappedRuns) <= 1 {
		return output.String(), base, nil
	}
	return output.String(), base, mappedRuns
}
