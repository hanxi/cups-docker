package legacyxls

import (
	"math"
	"strings"
	"unicode/utf16"

	"github.com/hanxi/cups-web/docconvert/internal/sheetplot"
)

// readChartDateFormat reads the category-axis CrtMlFrt chain, including
// continuation records. An unusable extension leaves the ordinary format in
// effect.
func readChartDateFormat(data, stream []byte, offset *int) string {
	return chartDateFormatToken(readChartExtension(data, stream, offset))
}

func readChartExtension(data, stream []byte, offset *int) []byte {
	const (
		frtHeaderSize = 12
		chainOffset   = frtHeaderSize + 4
		reservedTail  = 4
		maxChainSize  = 64 << 10
	)
	if len(data) < chainOffset+reservedTail || le.Uint16(data) != 0x089e {
		return nil
	}
	size := le.Uint32(data[frtHeaderSize:])
	chain := data[chainOffset : len(data)-reservedTail]
	if size < 4 || size > maxChainSize || uint32(len(chain)) > size {
		return nil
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
				return nil
			}
			part := rec.data[frtHeaderSize:]
			if len(part) > int(size)-len(chain) {
				return nil
			}
			chain = append(chain, part...)
			*offset = next
		}
	}
	return chain
}

func applyChartLogExtension(axis *sheetplot.ChartAxis, chain []byte) {
	// Parent 0x0001 contains up to three XmlTkDouble tokens for a value axis.
	if len(chain) < 20 || chain[0] != 0 || le.Uint16(chain[2:]) != 1 || (len(chain)-4)%16 != 0 {
		return
	}
	minimum, maximum, base := 0.0, 0.0, 0.0
	for token := chain[4:]; len(token) >= 16; token = token[16:] {
		if token[0] != 3 {
			return
		}
		value := math.Float64frombits(le.Uint64(token[8:]))
		switch le.Uint16(token[2:]) {
		case 0x0000: // XmlTkLogBaseFrt
			base = value
		case 0x0055: // XmlTkMaxFrt
			maximum = value
		case 0x0056: // XmlTkMinFrt
			minimum = value
		}
	}
	if !(base >= 2 && base <= 1000) || base == 10 {
		return
	}
	axis.LogBase = base
	if axis.FixedMin && minimum > 0 && !math.IsInf(minimum, 0) {
		axis.Min = minimum
	}
	if axis.FixedMax && maximum > 0 && !math.IsInf(maximum, 0) {
		axis.Max = maximum
	}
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
