package legacyppt

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

type ppt95TextRun struct {
	data []byte
	end  int
}

type ppt95Font struct {
	family  string
	charset byte
}

func ppt95Fonts(data []byte) ([]ppt95Font, error) {
	slots, err := ppt95Slots(data, 4022)
	if err != nil {
		return nil, err
	}
	fonts := make([]ppt95Font, len(slots))
	for i, slot := range slots {
		if slot.data == nil {
			continue
		}
		parts, err := ppt95Records(slot.data)
		if err != nil {
			return nil, err
		}
		atom := ppt95Find(parts, 4023)
		if len(atom) < 60 {
			return nil, malformed("truncated PowerPoint 95 font")
		}
		name, _, _ := bytes.Cut(atom[28:60], []byte{0})
		family, err := charmap.Windows1252.NewDecoder().String(string(name))
		if err != nil {
			return nil, err
		}
		fonts[i] = ppt95Font{family: family, charset: atom[23]}
	}
	return fonts, nil
}

func (d *ppt95Artwork) font(id uint16) ppt95Font {
	if int(id) < len(d.fonts) {
		return d.fonts[id]
	}
	return ppt95Font{}
}

func ppt95Bullet(mark byte, font ppt95Font) rune {
	switch strings.ToLower(font.family) {
	case "monotype sorts", "zapf dingbats", "zapfdingbats":
		switch mark {
		case 'l':
			return '●'
		case 'n':
			return '■'
		case 's':
			return '▲'
		case 't':
			return '▼'
		case 'u':
			return '◆'
		case 'v':
			return '❖'
		case 'y':
			return '❙'
		case 'z':
			return '❚'
		}
		return '•'
	}
	if font.charset == 2 && !strings.EqualFold(font.family, "Wingdings") {
		return '•'
	}
	return listBullet(charmap.Windows1252.DecodeByte(mark), font.family)
}

func (f ppt95Font) decodeByte(c byte) (rune, error) {
	if f.charset == 2 {
		switch strings.ToLower(f.family) {
		case "symbol":
			switch c {
			case 0xb1:
				return '±', nil
			case 0xb4:
				return '×', nil
			case 0xb8:
				return '÷', nil
			case 0xb9:
				return '≠', nil
			case 0xba:
				return '≡', nil
			}
		case "zapf dingbats", "zapfdingbats":
			if c == 0xd4 {
				return '➔', nil
			}
		}
	} else if c < 128 || f.charset <= 1 {
		if mark := charmap.Windows1252.DecodeByte(c); mark != utf8.RuneError {
			return mark, nil
		}
	}
	return 0, fmt.Errorf("%w: PowerPoint 95 character 0x%02x in font %q (charset %d)", ErrUnsupportedLayout, c, f.family, f.charset)
}

func ppt95RunTable(data []byte, recordSize, textSize int) ([]ppt95TextRun, error) {
	parts, err := ppt95Records(data)
	if err != nil {
		return nil, err
	}
	table := ppt95Find(parts, 2030)
	if len(table)%recordSize != 0 {
		return nil, malformed("truncated PowerPoint 95 text run table")
	}
	var runs []ppt95TextRun
	covered := 0
	for len(table) != 0 {
		record := table[:recordSize]
		count := binary.LittleEndian.Uint32(record)
		table = table[recordSize:]
		if count == 0 {
			continue
		}
		if uint64(count) > uint64(textSize+1-covered) {
			return nil, malformed("PowerPoint 95 text run extends beyond text")
		}
		covered += int(count)
		runs = append(runs, ppt95TextRun{data: record[20:], end: covered})
	}
	if covered < textSize {
		return nil, malformed("PowerPoint 95 text runs do not cover the text")
	}
	return runs, nil
}

func (d *ppt95Artwork) text(data, sides []byte, palette ppt95Palette) (string, *TextBox, error) {
	if data == nil {
		return "", nil, nil
	}
	outer, err := ppt95Records(data)
	if err != nil {
		return "", nil, err
	}
	body, err := ppt95Records(ppt95Find(outer, 4002))
	if err != nil {
		return "", nil, err
	}
	runs, err := ppt95Records(ppt95Find(body, 4064))
	if err != nil {
		return "", nil, err
	}
	var chars, characterTable, paragraphTable []byte
	for _, run := range runs {
		switch {
		case run.kind == 2030 && run.tag == 0x35:
			chars = run.data
		case run.kind == 2028 && run.tag == 0x2f:
			characterTable = run.data
		case run.kind == 2028 && run.tag == 0x30:
			paragraphTable = run.data
		}
	}
	if len(chars) == 0 {
		return "", nil, nil
	}
	if len(chars) > 1<<20 {
		return "", nil, fmt.Errorf("%w: oversized PowerPoint 95 text", ErrUnsupportedLayout)
	}
	atom := ppt95Find(body, 4003)
	if len(atom) < 36 {
		return "", nil, malformed("truncated PowerPoint 95 text geometry")
	}
	if ppt95Int(atom, 16) != 0 || atom[8]>>4&3 == 3 {
		return "", nil, fmt.Errorf("%w: rotated or unsupported PowerPoint 95 text alignment", ErrUnsupportedLayout)
	}
	box := &TextBox{
		Left:          ppt95Inset(atom, 20, sides, 0),
		Top:           ppt95Inset(atom, 24, sides, 4),
		Right:         -ppt95Inset(atom, 28, sides, 8),
		Bottom:        -ppt95Inset(atom, 32, sides, 12),
		Anchor:        uint32(atom[8] >> 4 & 3),
		NoWrap:        atom[4]&4 == 0,
		AllowOverflow: true,
	}
	var ruler []byte
	if ref := ppt95Find(body, 4021); ref != nil {
		if len(ref) < 4 {
			return "", nil, malformed("truncated PowerPoint 95 ruler reference")
		}
		index := binary.LittleEndian.Uint32(ref)
		if index < uint32(len(d.rulers)) {
			parts, err := ppt95Records(d.rulers[index].data)
			if err != nil {
				return "", nil, err
			}
			ruler = ppt95Find(parts, 4019)
		}
	}
	characterRuns, err := ppt95RunTable(characterTable, 44, len(chars))
	if err != nil {
		return "", nil, err
	}
	paragraphRuns, err := ppt95RunTable(paragraphTable, 72, len(chars))
	if err != nil {
		return "", nil, err
	}
	// Byte offsets in these files index a Windows-1252 character stream.
	// Translate each span separately so the renderer receives UTF-8 offsets.
	var whole strings.Builder
	for start := 0; start < len(chars); {
		end := len(chars)
		if n := bytes.IndexByte(chars[start:], '\r'); n >= 0 {
			end = start + n
		}
		for paragraphRuns[0].end <= start {
			paragraphRuns = paragraphRuns[1:]
		}
		props := paragraphRuns[0].data
		if paragraphRuns[0].end < end || len(box.Paragraphs) >= 4096 || props[28] > AlignJustify {
			return "", nil, fmt.Errorf("%w: PowerPoint 95 paragraph ranges or alignment", ErrUnsupportedLayout)
		}
		p := TextParagraph{
			Alignment:   uint16(props[28]),
			LineSpacing: ppt95Spacing(ppt95Int(props, 32)),
			Before:      ppt95Spacing(ppt95Int(props, 36)),
			After:       ppt95Spacing(ppt95Int(props, 40)),
		}
		level := int(props[24])
		if level < 5 && len(ruler) >= level*8+8 {
			p.LeftMargin = float64(ppt95Int(ruler, level*8)) * pointsPerMasterUnit
			p.FirstMargin = float64(ppt95Int(ruler, level*8+4)) * pointsPerMasterUnit
		}
		bulletFlags := binary.LittleEndian.Uint16(props)
		var text strings.Builder
		stylePos := start
		for {
			for characterRuns[0].end <= stylePos {
				characterRuns = characterRuns[1:]
			}
			run := characterRuns[0]
			size := float64(binary.LittleEndian.Uint16(run.data[4:]))
			if size < 1 || size > 512 {
				return "", nil, fmt.Errorf("%w: PowerPoint 95 text size", ErrUnsupportedLayout)
			}
			color, err := palette.color(run.data[10:14])
			if err != nil {
				return "", nil, err
			}
			fill := TextColor{RGB: color, Set: true}
			font := d.font(binary.LittleEndian.Uint16(run.data))
			if stylePos == start {
				p.FontSize, p.Color = size, fill
				if bulletFlags&1 != 0 {
					bulletFont := font
					if bulletFlags&4 != 0 {
						bulletFont = d.font(binary.LittleEndian.Uint16(props[8:]))
					}
					p.Bullet = ppt95Bullet(props[6], bulletFont)
					if bulletFlags&0x40 != 0 {
						p.BulletSize = int16(binary.LittleEndian.Uint16(props[12:]))
					}
					if bulletFlags&0x10 != 0 && props[5] != 0xfd {
						color, err := palette.color(props[2:6])
						if err != nil {
							return "", nil, err
						}
						p.BulletColor = TextColor{RGB: color, Set: true}
					}
				}
			}
			to := min(end, run.end)
			for _, c := range chars[stylePos:to] {
				if c < ' ' && c != '\t' && c != '\v' {
					return "", nil, fmt.Errorf("%w: PowerPoint 95 special text character %d", ErrUnsupportedLayout, c)
				}
				if c == '\v' {
					text.WriteByte('\n')
				} else {
					mark, err := font.decodeByte(c)
					if err != nil {
						return "", nil, err
					}
					text.WriteRune(mark)
				}
			}
			if to != stylePos {
				p.Runs = append(p.Runs, TextRun{End: text.Len(), Size: size, Color: fill})
			}
			if to == end {
				break
			}
			stylePos = to
		}
		p.Text = text.String()
		if whole.Len() != 0 {
			whole.WriteByte('\n')
		}
		whole.WriteString(p.Text)
		box.Paragraphs = append(box.Paragraphs, p)
		start = end + 1
	}
	return whole.String(), box, nil
}

func ppt95Inset(text []byte, textOffset int, shape []byte, shapeOffset int) float64 {
	return (float64(ppt95Int(text, textOffset)) - float64(ppt95Int(shape, shapeOffset))) * pointsPerMasterUnit
}

func ppt95Spacing(value int32) int16 {
	if value < 0 {
		// The shared renderer stores fixed spacing in eighths of a point.
		return int16(max(value, -4096) * 8)
	}
	return int16(min(value, 32767))
}
