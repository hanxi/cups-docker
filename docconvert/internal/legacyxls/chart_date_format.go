package legacyxls

import (
	"strings"
	"unicode/utf16"
)

// readChartDateFormat reads the category-axis CrtMlFrt chain, including
// continuation records. An unusable extension leaves the ordinary format in
// effect.
func readChartDateFormat(data, stream []byte, offset *int) string {
	const (
		frtHeaderSize = 12
		chainOffset   = frtHeaderSize + 4
		reservedTail  = 4
		maxChainSize  = 64 << 10
	)
	if len(data) < chainOffset+reservedTail || le.Uint16(data) != 0x089e {
		return ""
	}
	size := le.Uint32(data[frtHeaderSize:])
	chain := data[chainOffset : len(data)-reservedTail]
	if size < 4 || size > maxChainSize || uint32(len(chain)) > size {
		return ""
	}
	if len(chain) < int(size) {
		// The first slice aliases the workbook. Assemble split chains in a
		// separate buffer and leave any following non-continuation record
		// for the chart parser.
		chain = append(make([]byte, 0, size), chain...)
		for len(chain) < int(size) {
			next := *offset
			rec, err := nextRecord(stream, &next)
			if err != nil || rec.code != 0x089f || len(rec.data) <= frtHeaderSize || le.Uint16(rec.data) != 0x089f {
				return ""
			}
			part := rec.data[frtHeaderSize:]
			if len(part) > int(size)-len(chain) {
				return ""
			}
			chain = append(chain, part...)
			*offset = next
		}
	}
	return chartDateFormatToken(chain)
}

func chartDateFormatToken(chain []byte) string {
	// XmlTkChain parent 0x0004 identifies a category or series axis.
	if len(chain) < 4 || chain[0] != 0 || le.Uint16(chain[2:]) != 0x0004 {
		return ""
	}
	for tokens := chain[4:]; len(tokens) >= 4; {
		var size int
		switch tokens[0] {
		case 0x02, 0x06: // XmlTkBool or XmlTkToken
			size = 6
		case 0x03: // XmlTkDouble
			size = 16
		case 0x04: // XmlTkDWord
			size = 8
		case 0x05: // XmlTkString
			if len(tokens) < 8 {
				return ""
			}
			length := le.Uint32(tokens[4:])
			if length > uint32((len(tokens)-8)/2) {
				return ""
			}
			size = 8 + 2*int(length)
			if le.Uint16(tokens[2:]) == 0x0064 { // XmlTkFormatCodeFrt
				chars := make([]uint16, int(length))
				for i := range chars {
					chars[i] = le.Uint16(tokens[8+i*2:])
				}
				return strings.TrimRight(string(utf16.Decode(chars)), "\x00")
			}
		default:
			return ""
		}
		if size > len(tokens) {
			return ""
		}
		tokens = tokens[size:]
	}
	return ""
}
