package legacyppt

import (
	"context"
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"golang.org/x/text/encoding/charmap"
)

func (d *ppt2Deck) readMacStyleTables(ctx context.Context, document []byte) []byte {
	be := binary.BigEndian
	zone := func(slot int) []byte {
		id := be.Uint32(document[112+slot*4:])
		data, _ := d.zone(int(id))
		return data
	}
	if menu := zone(4); len(menu) >= 48 {
		colors, _ := d.zone(int(be.Uint32(menu[4:])))
		d.users = ppt4UserColors(colors, be)
	}
	d.rulers = macPowerPoint2Rulers(zone(1))
	pictureList := zone(0)
	pictures := make(map[uint16]officeart.Picture)
	var vectorBytes int
	d.picture = func(number uint16) officeart.Picture {
		if cached, ok := pictures[number]; ok {
			return cached
		}
		id, ok := macPowerPoint2TableZone(pictureList, int(number))
		if !ok || ctx.Err() != nil || vectorBytes >= maxStreamBytes {
			return officeart.Picture{}
		}
		definition, _ := d.zone(id)
		if len(definition) < 28 || be.Uint16(definition[12:]) != 2 {
			return officeart.Picture{}
		}
		data, _ := d.zone(int(be.Uint16(definition[14:])))
		picture, err := officeart.DecodePICT(ctx, data)
		if err != nil || len(picture.Vector) > maxStreamBytes-vectorBytes {
			picture = officeart.Picture{}
		}
		vectorBytes += len(picture.Vector)
		pictures[number] = picture
		return picture
	}
	return zone(3)
}

func macPowerPoint2TableZone(table []byte, slot int) (int, bool) {
	if slot < 0 || slot >= len(table)/6 {
		return 0, false
	}
	entry := table[slot*6:]
	id := int32(binary.BigEndian.Uint32(entry[2:]))
	return int(id), binary.BigEndian.Uint16(entry) != 0 && id > 0
}

func macPowerPoint2Rulers(data []byte) map[uint16]ppt2Ruler {
	const size = 66
	if len(data)%size != 0 || len(data)/size > ppt2MaxZones {
		return nil
	}
	be := binary.BigEndian
	rulers := make(map[uint16]ppt2Ruler)
	for index := range len(data) / size {
		record := data[index*size : (index+1)*size]
		var ruler ppt2Ruler
		centerTabs := be.Uint16(record[24:])
		for tab := range min(10, int(be.Uint16(record[2:]))) {
			kind := uint16(TabLeft)
			if centerTabs&(1<<tab) != 0 {
				kind = TabCenter
			}
			ruler.tabs = append(ruler.tabs, TextTabStop{Position: float64(be.Uint16(record[4+tab*2:])), Kind: kind})
		}
		for level := range ruler.outlines {
			item := record[26+level*8:]
			outline := &ruler.outlines[level]
			outline.first, outline.left = float64(be.Uint16(item)), float64(be.Uint16(item[2:]))
			line, gap := int(item[4])*10, int(item[5])*10
			outline.line = int16(line)
			outline.after = int16(-max(0, gap-line) * 96 / 100)
		}
		rulers[uint16(index+1)] = ruler
	}
	return rulers
}

var macPowerPoint2Fonts = map[uint16]string{
	0: "Chicago", 2: "New York", 3: "Geneva", 4: "Monaco",
	16: "Palatino", 20: "Times", 21: "Helvetica", 22: "Courier", 23: "Symbol",
}

func macPowerPoint2TextBlocks(data, palette []byte) ([]ppt2TextBlock, error) {
	be := binary.BigEndian
	var blocks []ppt2TextBlock
	for len(data) != 0 {
		if len(blocks) >= ppt2MaxTextParagraph {
			return nil, fmt.Errorf("%w: Macintosh PowerPoint 2.0 text block budget exceeded", ErrUnsupportedLayout)
		}
		if len(data) < 6 {
			return nil, malformed("truncated Macintosh PowerPoint 2.0 text block")
		}
		size := int(be.Uint16(data[2:]))
		formatStart := 4 + size + size%2
		if formatStart+2 > len(data) {
			return nil, malformed("invalid Macintosh PowerPoint 2.0 text length")
		}
		formatSize := int(be.Uint16(data[formatStart:]))
		end := formatStart + 2 + formatSize
		if end > len(data) || formatSize%8 != 0 {
			return nil, malformed("invalid Macintosh PowerPoint 2.0 character styles")
		}
		raw := data[4 : 4+size]
		decoded, _ := charmap.Macintosh.NewDecoder().Bytes(raw)
		text := strings.TrimRight(ppt4LineBreaks.Replace(string(decoded)), "\n")
		formats := data[formatStart+2 : end]
		var characters []ppt4CharacterStyle
		for offset := 0; offset < len(formats); offset += 8 {
			entry := formats[offset : offset+8]
			start := int(be.Uint16(entry))
			limit := len(raw)
			if offset+8 < len(formats) {
				limit = int(be.Uint16(formats[offset+8:]))
			}
			if start >= limit || limit > len(raw) {
				continue
			}
			if len(characters) == 0 && start != 0 {
				characters = append(characters, ppt4CharacterStyle{count: uint32(start)})
			}
			rgb, ok := ppt4PaletteColor(palette, uint16(entry[6]))
			characters = append(characters, ppt4CharacterStyle{
				count: uint32(limit - start), size: float64(entry[2]), shadow: entry[3]&0x10 != 0,
				font:  ppt4Font{name: macPowerPoint2Fonts[be.Uint16(entry[4:])], style: uint16(entry[3] & 3)},
				color: TextColor{RGB: rgb, Set: ok},
			})
		}
		paragraphs := ppt4TextParagraphs(raw, text, characters, nil, charmap.Macintosh)
		levels := make([]uint16, len(paragraphs))
		for i := range paragraphs {
			if data[0] <= AlignJustify {
				paragraphs[i].Alignment = uint16(data[0])
			}
			levels[i] = uint16(data[1])
		}
		blocks = append(blocks, ppt2TextBlock{text: text, paragraphs: paragraphs, levels: levels})
		data = data[end:]
	}
	return blocks, nil
}

func joinMacPowerPoint2Text(blocks []ppt2TextBlock) ppt2TextBlock {
	var joined ppt2TextBlock
	var text strings.Builder
	for i, block := range blocks {
		if i != 0 {
			text.WriteByte('\n')
		}
		text.WriteString(block.text)
		joined.paragraphs = append(joined.paragraphs, block.paragraphs...)
		joined.levels = append(joined.levels, block.levels...)
	}
	joined.text = text.String()
	return joined
}
