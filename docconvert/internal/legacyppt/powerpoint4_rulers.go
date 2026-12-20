package legacyppt

import (
	"cmp"
	"encoding/binary"
	"slices"

	"golang.org/x/text/encoding/charmap"
)

type ppt4Ruler struct {
	left, first [5]int16
	tabs        []TextTabStop
}

func ppt4Rulers(table []byte, zone func(uint32) []byte, order binary.ByteOrder, version uint32) map[uint16]ppt4Ruler {
	const entrySize = 6
	header, countOffset := 18, 6
	if order == binary.LittleEndian && version <= 3 {
		header, countOffset = 16, 4
	}
	if len(table) < header || order.Uint16(table) != 0x8001 || order.Uint16(table[countOffset+6:]) != 4 {
		return nil
	}
	count := int(order.Uint16(table[countOffset:]))
	if count > ppt4MaxZones || count > (len(table)-header)/entrySize {
		return nil
	}
	rulers := make(map[uint16]ppt4Ruler)
	for slot := range count {
		entry := table[header+slot*entrySize:]
		if order.Uint16(entry) == 0 {
			continue
		}
		record := zone(order.Uint32(entry[2:]))
		if len(record) < 26 {
			continue
		}
		var ruler ppt4Ruler
		for level := range ruler.left {
			ruler.left[level] = int16(order.Uint16(record[level*4:]))
			ruler.first[level] = int16(order.Uint16(record[level*4+2:]))
		}
		ruler.tabs = earlySlideTabStops(record[26:], int(order.Uint16(record[24:])), order, 32767)
		rulers[uint16(slot)] = ruler
	}
	return rulers
}

func earlySlideTabStops(data []byte, count int, order binary.ByteOrder, maxPosition uint16) []TextTabStop {
	if count > 256 || count > len(data)/4 {
		return nil
	}
	kinds := [...]uint16{TabDecimal, TabRight, TabCenter, TabLeft}
	var tabs []TextTabStop
	for i := range count {
		tab := data[i*4:]
		pos, kind := order.Uint16(tab), order.Uint16(tab[2:])
		if pos <= maxPosition && int(kind) < len(kinds) {
			tabs = append(tabs, TextTabStop{Position: float64(pos) / 8, Kind: kinds[kind]})
		}
	}
	slices.SortStableFunc(tabs, func(a, b TextTabStop) int { return cmp.Compare(a.Position, b.Position) })
	return tabs
}

func (r ppt4Ruler) paragraph(record, palette []byte, fonts []ppt4Font, order binary.ByteOrder, codepage *charmap.Charmap) ppt4ParagraphStyle {
	style := ppt4ParagraphStyle{
		count: order.Uint32(record), alignment: order.Uint16(record[18:]),
		lineSpacing: ppt4ParagraphSpacing(record[20:], order),
		before:      ppt4ParagraphSpacing(record[22:], order),
		after:       ppt4ParagraphSpacing(record[24:], order),
		tabs:        r.tabs,
	}
	level := int(order.Uint16(record[16:]) & 0xff)
	if level >= len(r.left) {
		level = 0
	}
	style.left, style.first = float64(r.left[level])/8, float64(r.first[level])/8
	bulletFlag := byte(1)
	if order == binary.BigEndian {
		bulletFlag = 0x40
	}
	if mark := record[6]; record[4]&bulletFlag != 0 && mark != 0 && mark != 0xff {
		var family string
		if index := int(order.Uint16(record[8:])); index < len(fonts) {
			family = fonts[index].name
		}
		if family == "" && order == binary.LittleEndian {
			family = "Monotype Sorts"
		}
		if bullet, ok := dingbatListBullet(mark, family); ok {
			style.bullet = bullet
		} else {
			style.bullet = ListBullet(codepage.DecodeByte(mark), family)
		}
		style.bulletSize = int16(order.Uint16(record[10:]))
		rgb, ok := ppt4PaletteColor(palette, uint16(record[5]))
		style.bulletColor = TextColor{RGB: rgb, Set: ok && record[5] != 0xff}
	}
	return style
}

func ppt4ParagraphSpacing(field []byte, order binary.ByteOrder) int16 {
	value := int16(order.Uint16(field))
	if value < 0 {
		// PP40 stores fixed spacing in points. TextParagraph uses eighths
		// of a point for the negative measurements of later PPT formats.
		return max(value, -4096) * 8
	}
	return value
}
