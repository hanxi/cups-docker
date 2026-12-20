package legacyppt

import "encoding/binary"

// Colors store a two-byte index or flag followed by three 16-bit RGB
// components in the stream's byte order.
const ppt4ColorSize = 8

func ppt4UserColors(table []byte, order binary.ByteOrder) []byte {
	if len(table) < ppt4ColorSize {
		return nil
	}
	count := int(order.Uint16(table[6:])) + 1
	if count > 256 || len(table) != (1+count)*ppt4ColorSize {
		return nil
	}
	palette := make([]byte, count*4)
	for i := range count {
		color := table[(i+1)*ppt4ColorSize:]
		if order.Uint16(color) != 0 {
			ppt4SetColor(palette[i*4:], color, order)
		}
	}
	return palette
}

func ppt4SlideColors(table []byte, schemeID uint16, zone func(uint32) []byte, userColors []byte, order binary.ByteOrder, version uint32) []byte {
	const (
		entrySize = 6
		colors    = 8
	)
	headerSize, countAt := 18, 6
	if version <= 3 && order == binary.LittleEndian {
		headerSize, countAt = 16, 4
	}
	if len(table) < headerSize || schemeID >= order.Uint16(table[countAt:]) {
		return userColors
	}
	entry := headerSize + int(schemeID)*entrySize
	if entry+entrySize > len(table) || order.Uint16(table[entry:]) == 0 {
		return userColors
	}
	colorStart := 30
	if version >= 4 {
		colorStart = 54
	}
	scheme := zone(order.Uint32(table[entry+2:]))
	if len(scheme) < colorStart+colors*ppt4ColorSize {
		return userColors
	}
	palette := make([]byte, max(len(userColors), colors*4))
	copy(palette, userColors)
	for i := range colors {
		ppt4SetColor(palette[i*4:], scheme[colorStart+i*ppt4ColorSize:], order)
	}
	return palette
}

func ppt4SetColor(dst, entry []byte, order binary.ByteOrder) {
	// The legacy renderer reads red from the low byte of the color word.
	dst[0] = byte(order.Uint16(entry[2:]) >> 8)
	dst[1] = byte(order.Uint16(entry[4:]) >> 8)
	dst[2] = byte(order.Uint16(entry[6:]) >> 8)
	dst[3] = 1
}

func ppt4PaletteColor(palette []byte, index uint16) (uint32, bool) {
	offset := int(index) * 4
	if offset+4 > len(palette) || palette[offset+3] == 0 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(palette[offset:]) & 0xffffff, true
}
