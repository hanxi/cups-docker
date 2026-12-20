package legacyppt

import "encoding/binary"

// Macintosh colors use QuickDraw entries with a two-byte index or flag
// followed by three big-endian 16-bit components.
const ppt4MacColorSize = 8

func ppt4MacUserColors(table []byte) []byte {
	if len(table) < ppt4MacColorSize {
		return nil
	}
	count := int(binary.BigEndian.Uint16(table[6:])) + 1
	if count > 256 || len(table) != (1+count)*ppt4MacColorSize {
		return nil
	}
	palette := make([]byte, count*4)
	for i := range count {
		color := table[(i+1)*ppt4MacColorSize:]
		if binary.BigEndian.Uint16(color) != 0 {
			ppt4MacSetColor(palette[i*4:], color)
		}
	}
	return palette
}

func ppt4MacSlideColors(table []byte, schemeID uint16, zone func(uint32) []byte, userColors []byte) []byte {
	const (
		headerSize = 18
		entrySize  = 6
		colorStart = 54
		colors     = 8
	)
	if len(table) < headerSize || binary.BigEndian.Uint16(table[12:]) != 4 ||
		schemeID >= binary.BigEndian.Uint16(table[6:]) {
		return userColors
	}
	entry := headerSize + int(schemeID)*entrySize
	if entry+entrySize > len(table) || binary.BigEndian.Uint16(table[entry:]) == 0 {
		return userColors
	}
	scheme := zone(binary.BigEndian.Uint32(table[entry+2:]))
	if len(scheme) < colorStart+colors*ppt4MacColorSize {
		return userColors
	}
	palette := make([]byte, max(len(userColors), colors*4))
	copy(palette, userColors)
	for i := range colors {
		ppt4MacSetColor(palette[i*4:], scheme[colorStart+i*ppt4MacColorSize:])
	}
	return palette
}

func ppt4MacSetColor(dst, entry []byte) {
	dst[0], dst[1], dst[2], dst[3] = entry[6], entry[4], entry[2], 1
}

func ppt4MacPaletteColor(palette []byte, index uint16) (uint32, bool) {
	offset := int(index) * 4
	if offset+4 > len(palette) || palette[offset+3] == 0 {
		return 0, false
	}
	return binary.LittleEndian.Uint32(palette[offset:]) & 0xffffff, true
}
