package legacydoc

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
)

const wordListLevels = 9

type listProperties struct {
	index, level       int
	hasIndex, hasLevel bool
	left, first        int16
	hasLeft, hasFirst  bool
}

func (p *listProperties) inherit(base listProperties) {
	if !p.hasIndex {
		p.index, p.hasIndex = base.index, base.hasIndex
	}
	if !p.hasLevel {
		p.level, p.hasLevel = base.level, base.hasLevel
	}
	if !p.hasLeft {
		p.left, p.hasLeft = base.left, base.hasLeft
	}
	if !p.hasFirst {
		p.first, p.hasFirst = base.first, base.hasFirst
	}
}

type wordListLevel struct {
	start     int64
	format    byte
	flags     byte
	follow    byte
	restartAt int
	offsets   [wordListLevels]byte
	pattern   []uint16
	paragraph listProperties
	tabs      []TabStop
	character wordCharacterProperties
}

type wordListOverride struct {
	id       uint32
	levels   []wordListLevel
	restarts [wordListLevels]bool
}

type wordListNumbers struct {
	values [wordListLevels]int64
	active [wordListLevels]bool
}

type wordListState struct {
	numbers map[uint32]*wordListNumbers
	seen    map[int][wordListLevels]bool
}

func (d *document) readLists(fib, table []byte) {
	le := binary.LittleEndian
	definitionsFC := int(le.Uint32(fib[fib97PlfLst:]))
	definitionsSize := int(le.Uint32(fib[fib97PlfLst+4:]))
	overridesFC := int(le.Uint32(fib[fib97PlfLfo:]))
	overridesSize := int(le.Uint32(fib[fib97PlfLfo+4:]))
	if definitionsSize == 0 && overridesSize == 0 {
		return
	}
	if _, err := slice(table, definitionsFC, definitionsSize, "PlfLst"); err != nil {
		d.listError = err
		return
	}
	overrides, err := slice(table, overridesFC, overridesSize, "PlfLfo")
	if err != nil {
		d.listError = err
		return
	}
	// The FIB length covers the definition records. Their levels follow.
	d.lists, d.listError = parseWordLists(table[definitionsFC:], overrides, definitionsSize)
}

func parseWordLists(definitions, overrides []byte, definitionsHeader int) ([]wordListOverride, error) {
	const definitionSize, overrideSize = 28, 16
	le := binary.LittleEndian
	if definitionsHeader < 2 || len(definitions) < definitionsHeader || len(overrides) < 4 {
		return nil, ErrUnsupportedLayout
	}
	count := int(le.Uint16(definitions))
	if count > 4096 || definitionsHeader != 2+count*definitionSize {
		return nil, ErrUnsupportedLayout
	}
	byID := make(map[uint32][]wordListLevel, count)
	levels := definitions[definitionsHeader:]
	for i := range count {
		record := definitions[2+i*definitionSize:][:definitionSize]
		n := wordListLevels
		if record[26]&1 != 0 {
			n = 1
		}
		list := make([]wordListLevel, n)
		for j := range list {
			var err error
			list[j], levels, err = readWordListLevel(levels)
			if err != nil {
				return nil, err
			}
		}
		byID[le.Uint32(record)] = list
	}
	count = int(le.Uint32(overrides))
	if count < 0 || count > 4096 || count > (len(overrides)-4)/overrideSize {
		return nil, ErrUnsupportedLayout
	}
	result := make([]wordListOverride, count)
	data := overrides[4+count*overrideSize:]
	for i := range result {
		record := overrides[4+i*overrideSize:][:overrideSize]
		id := le.Uint32(record)
		entry := wordListOverride{id: id, levels: byID[id]}
		n := int(record[12])
		if n > wordListLevels || len(data) < 4 {
			return nil, ErrUnsupportedLayout
		}
		data = data[4:] // LFOData.cp
		if n != 0 {
			entry.levels = append([]wordListLevel(nil), entry.levels...)
		}
		for range n {
			if len(data) < 8 {
				return nil, ErrUnsupportedLayout
			}
			flags := data[4]
			j, start := int(flags&15), int64(int32(le.Uint32(data)))
			data = data[8:]
			if j >= wordListLevels {
				return nil, ErrUnsupportedLayout
			}
			var level wordListLevel
			if flags&0x20 != 0 {
				var err error
				level, data, err = readWordListLevel(data)
				if err != nil {
					return nil, err
				}
			}
			if j >= len(entry.levels) {
				continue // Unused overrides can refer to a removed definition.
			}
			if flags&0x20 != 0 {
				entry.levels[j] = level
			} else if flags&0x10 != 0 {
				entry.levels[j].start = start
			}
			entry.restarts[j] = flags&0x10 != 0
		}
		result[i] = entry
	}
	return result, nil
}

func readWordListLevel(data []byte) (wordListLevel, []byte, error) {
	const fixed = 28
	var level wordListLevel
	if len(data) < fixed {
		return level, nil, ErrUnsupportedLayout
	}
	le := binary.LittleEndian
	level.start = int64(int32(le.Uint32(data)))
	level.format, level.flags, level.follow = data[4], data[5], data[15]
	level.restartAt = int(data[26])
	copy(level.offsets[:], data[6:15])
	papEnd := fixed + int(data[25])
	chpEnd := papEnd + int(data[24])
	if chpEnd+2 > len(data) {
		return level, nil, ErrUnsupportedLayout
	}
	props, err := scanParaSprms(data[fixed:papEnd], nil)
	if err != nil {
		return level, nil, err
	}
	level.paragraph, level.tabs = props.list, applyTabChanges(nil, props.tabChanges)
	level.character = scanWordCharacterProperties(data[papEnd:chpEnd], nil, wordCharacterProperties{})
	n := int(le.Uint16(data[chpEnd:]))
	data = data[chpEnd+2:]
	if n > len(data)/2 {
		return level, nil, ErrUnsupportedLayout
	}
	level.pattern = make([]uint16, n)
	for i := range level.pattern {
		level.pattern[i] = le.Uint16(data[2*i:])
	}
	return level, data[2*n:], nil
}

func (d *document) applyListMarker(block *Block, marker string, level wordListLevel, props paraProps, defaultTab float64) {
	indent := props.list
	if indent.index > 0 {
		indent.inherit(level.paragraph)
	}
	block.LeftIndent = float64(max(0, indent.left)) / 20
	block.FirstIndent = float64(max(0, int(indent.left)+int(indent.first))) / 20
	switch level.follow {
	case 0:
		marker += "\t"
		block.DefaultTab = defaultTab
		block.Tabs = props.tabs
		if len(block.Tabs) == 0 {
			block.Tabs = level.tabs
		}
		if len(block.Tabs) == 0 && block.LeftIndent > block.FirstIndent {
			block.Tabs = []TabStop{{Position: indent.left, Alignment: TabLeft}}
		}
	case 1:
		marker += " "
	}

	size, face := float64(level.character.size)/2, d.fontFace(level.character.font)
	if size == 0 {
		size = block.FontSize
	}
	if level.format == 0x17 {
		face = DefaultFont
	}
	prefix := len(marker)
	runs := make([]FontSizeRun, 1, 1+max(1, len(block.FontSizes)))
	runs[0] = FontSizeRun{End: prefix, Size: size, Face: face, Foreground: level.character.foreground}
	for _, run := range block.FontSizes {
		run.End += prefix
		runs = append(runs, run)
	}
	if len(block.FontSizes) == 0 && block.Text != "" {
		runs = append(runs, FontSizeRun{End: prefix + len(block.Text), Size: block.FontSize})
	}
	block.Text = marker + block.Text
	block.FontSizes = runs
	for i := range block.Notes {
		block.Notes[i].Offset += prefix
	}
}

func (d *document) listMarker(p listProperties) (string, wordListLevel, error) {
	index := p.index
	if index < 0 && index >= -2046 {
		index = -index
	}
	if index <= 0 || p.level == 0xc {
		return "", wordListLevel{}, nil
	}
	if d.listError != nil {
		return "", wordListLevel{}, d.listError
	}
	// Some documents retain paragraph references after both list tables
	// have been removed. Keep their text printable without inventing labels.
	if d.lists == nil {
		return "", wordListLevel{}, nil
	}
	if index > len(d.lists) {
		return "", wordListLevel{}, fmt.Errorf("%w: missing Word list %d", ErrUnsupportedLayout, index)
	}
	list := d.lists[index-1]
	if p.level >= len(list.levels) {
		return "", wordListLevel{}, fmt.Errorf("%w: missing Word list level %d", ErrUnsupportedLayout, p.level)
	}
	level := list.levels[p.level]
	if level.format == 0xff {
		return "", level, nil
	}
	if d.listState.numbers == nil {
		d.listState.numbers = make(map[uint32]*wordListNumbers)
		d.listState.seen = make(map[int][wordListLevels]bool)
	}
	state := d.listState.numbers[list.id]
	if state == nil {
		state = &wordListNumbers{}
		d.listState.numbers[list.id] = state
	}
	seen := d.listState.seen[index]
	if !state.active[p.level] || !seen[p.level] && list.restarts[p.level] {
		state.values[p.level] = max(0, level.start)
		state.active[p.level] = true
	} else {
		state.values[p.level]++
	}
	seen[p.level] = true
	d.listState.seen[index] = seen
	for i := p.level + 1; i < len(list.levels); i++ {
		child := list.levels[i]
		if child.flags&8 == 0 || p.level < child.restartAt {
			state.active[i] = false
		}
	}

	if level.format == 0x17 {
		family := ""
		if i := int(level.character.font); i > 0 && i <= len(d.fontNames) {
			family = d.fontNames[i-1]
		}
		marker := strings.Map(func(r rune) rune {
			if r == 0xf0b7 {
				return '•'
			}
			if family == "" && unicode.Is(unicode.Co, r) {
				return '•'
			}
			return legacyppt.ListBullet(r, family)
		}, string(utf16.Decode(level.pattern)))
		return marker, level, nil
	}
	var result strings.Builder
	offset := 0
	for _, position := range level.offsets {
		if position == 0 {
			break
		}
		at := int(position) - 1
		if at < offset || at >= len(level.pattern) || int(level.pattern[at]) > p.level {
			return "", level, fmt.Errorf("%w: invalid Word list placeholder", ErrUnsupportedLayout)
		}
		j := int(level.pattern[at])
		result.WriteString(string(utf16.Decode(level.pattern[offset:at])))
		value := state.values[j]
		if !state.active[j] {
			value = max(0, list.levels[j].start)
		}
		format := list.levels[j].format
		if level.flags&4 != 0 && format != 22 {
			format = 0
		}
		number, err := formatWordListNumber(format, value)
		if err != nil {
			return "", level, err
		}
		result.WriteString(number)
		offset = at + 1
	}
	result.WriteString(string(utf16.Decode(level.pattern[offset:])))
	return result.String(), level, nil
}

func formatWordListNumber(format byte, number int64) (string, error) {
	switch format {
	case 0:
		return strconv.FormatInt(number, 10), nil
	case 1, 2, 3, 4:
		if number > 0 && number <= 3999 {
			return FormatNumber(format, number), nil
		}
		if number == 0 {
			return "0", nil
		}
	case 22: // Decimal with leading zero.
		if number < 10 {
			return "0" + strconv.FormatInt(number, 10), nil
		}
		return strconv.FormatInt(number, 10), nil
	}
	return "", fmt.Errorf("%w: list number format %d", ErrUnsupportedLayout, format)
}

// FormatNumber formats a positive Word number in one of the Roman or Latin styles (1–4).
func FormatNumber(format byte, number int64) string {
	var result strings.Builder
	switch format {
	case 1, 2:
		symbols := [...]struct {
			value int64
			glyph string
		}{{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"}, {50, "L"},
			{40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}}
		for _, symbol := range symbols {
			for number >= symbol.value {
				result.WriteString(symbol.glyph)
				number -= symbol.value
			}
		}
	case 3, 4:
		// Word repeats letters after Z (AA, BB, ...).
		number--
		result.WriteString(strings.Repeat(string(rune('A'+number%26)), 1+int(number/26)))
	}
	s := result.String()
	if format == 2 || format == 4 {
		s = strings.ToLower(s)
	}
	return s
}
