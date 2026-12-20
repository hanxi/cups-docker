package legacydoc

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hanxi/cups-web/docconvert/internal/officeart/winmetafile"
	"golang.org/x/text/encoding/charmap"
)

// Flat Word commonly stores SYMBOL fields without a cached result.
func flatWordSymbol(code []rune, family string) (symbol rune, size float64, ignoreLineHeight bool) {
	parts := strings.Fields(string(code))
	if len(parts) < 2 || !strings.EqualFold(parts[0], "SYMBOL") {
		return 0, 0, false
	}
	base, number := 10, parts[1]
	if strings.HasPrefix(strings.ToLower(number), "0x") {
		base, number = 16, number[2:]
	}
	value, err := strconv.ParseUint(number, base, 16)
	if err != nil {
		return 0, 0, false
	}
	isUnicode := false
	for i := 2; i < len(parts); i++ {
		switch strings.ToLower(parts[i]) {
		case `\a`:
			isUnicode = false
		case `\u`:
			isUnicode = true
		case `\h`:
			ignoreLineHeight = true
		case `\f`:
			i++
			if i == len(parts) {
				return 0, 0, false
			}
			family = parts[i]
			for strings.HasPrefix(family, `"`) && !strings.HasSuffix(family[1:], `"`) {
				i++
				if i == len(parts) {
					return 0, 0, false
				}
				family += " " + parts[i]
			}
			family = strings.Trim(family, `"`)
		case `\s`:
			i++
			if i == len(parts) {
				return 0, 0, false
			}
			n, err := strconv.ParseUint(parts[i], 10, 16)
			if err != nil || n == 0 || n > 1638 {
				return 0, 0, false
			}
			size = float64(n)
		default:
			return 0, 0, false
		}
	}
	symbol = rune(value)
	if !isUnicode {
		converted := winmetafile.SymbolRune(family, symbol)
		if converted != symbol {
			symbol = converted
		} else if value <= 255 {
			symbol = charmap.Windows1252.DecodeByte(byte(value))
		} else {
			return 0, 0, false
		}
	}
	if !utf8.ValidRune(symbol) || unicode.IsControl(symbol) {
		return 0, 0, false
	}
	return symbol, size, ignoreLineHeight
}
