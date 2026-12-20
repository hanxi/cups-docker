// Adapted from HoLu-Labs/fuzzy_dirstat/pagination v0.1.1 (MIT). See LICENSE-fuzzy-dirstat.

package biff

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// Number formats. A cell style names a format by id: the built-in ids
// below (Excel's own table, in its US English spelling) or a FORMAT record
// the workbook carries. The format code is Excel's mini-language: up to
// four sections split by semicolons (positive; negative; zero; text), date
// and time tokens, digit placeholders, literals in quotes, a percent sign
// that scales by 100. Enough of it is honoured here for a value to read
// back as the number Excel shows: dates as dates, percentages as
// percentages, fixed decimals and thousands separators as written.
// Fractions, accounting alignment and conditional sections fall back to a
// plain rendering of the value.

var builtinFormats = map[uint16]string{
	0: "General", 1: "0", 2: "0.00", 3: "#,##0", 4: "#,##0.00",
	5: "$#,##0_);($#,##0)", 6: "$#,##0_);[Red]($#,##0)", 7: "$#,##0.00_);($#,##0.00)", 8: "$#,##0.00_);[Red]($#,##0.00)",
	9: "0%", 10: "0.00%", 11: "0.00E+00", 12: "# ?/?", 13: "# ??/??",
	14: "m/d/yyyy", 15: "d-mmm-yy", 16: "d-mmm", 17: "mmm-yy", 18: "h:mm AM/PM", 19: "h:mm:ss AM/PM",
	20: "h:mm", 21: "h:mm:ss", 22: "m/d/yyyy h:mm",
	37: "#,##0 ;(#,##0)", 38: "#,##0 ;[Red](#,##0)", 39: "#,##0.00;(#,##0.00)", 40: "#,##0.00;[Red](#,##0.00)",
	41: `_(* #,##0_);_(* (#,##0);_(* "-"_);_(@_)`, 42: `_($* #,##0_);_($* (#,##0);_($* "-"_);_(@_)`,
	43: `_(* #,##0.00_);_(* (#,##0.00);_(* "-"??_);_(@_)`, 44: `_($* #,##0.00_);_($* (#,##0.00);_($* "-"??_);_(@_)`,
	45: "mm:ss", 46: "[h]:mm:ss", 47: "mmss.0", 48: "##0.0E+0", 49: "@",
}

func builtinFormat(id uint16) string { return builtinFormats[id] }

// NumberFormats holds the workbook's custom formats.
type NumberFormats map[uint16]string

// Code looks up a custom or built-in format code by its BIFF identifier.
func (formats NumberFormats) Code(id uint16) string {
	if custom, ok := formats[id]; ok {
		return custom
	}
	return builtinFormat(id)
}

// FormatNumber renders v using an Excel number format and date system.
func FormatNumber(v float64, code string, date1904 bool) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "#NUM!"
	}
	sections := splitSections(code)
	section := ""
	negate := false
	switch {
	case len(sections) == 0:
	case v < 0 && len(sections) > 1:
		section = sections[1]
		v = -v
	case v < 0:
		section = sections[0]
		negate = true
		v = -v
	case v == 0 && len(sections) > 2:
		section = sections[2]
	default:
		section = sections[0]
	}
	toks := tokenize(section)
	var out string
	switch {
	case len(toks) == 0 || isGeneral(toks):
		out = general(v)
	case isDate(toks):
		out = formatDate(v, toks, date1904)
	default:
		out = formatNumeric(v, toks)
	}
	if negate {
		return "-" + out
	}
	return out
}

// general is Excel's General format: an integer as such, otherwise up to
// 15 significant digits with trailing zeros dropped, switching to
// scientific notation (1.5E+20, 1E-05, a two-digit exponent like Excel's)
// for very large and very small magnitudes.
func general(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatFloat(v, 'f', 0, 64)
	}
	return strconv.FormatFloat(v, 'G', 15, 64)
}

// splitSections splits a format code at semicolons outside quotes and
// brackets.
func splitSections(code string) []string {
	var out []string
	var cur strings.Builder
	inQuote, inBracket := false, false
	for i := 0; i < len(code); i++ {
		c := code[i]
		switch {
		case c == '\\' && i+1 < len(code):
			cur.WriteByte(c)
			cur.WriteByte(code[i+1])
			i++
			continue
		case c == '"':
			inQuote = !inQuote
		case c == '[' && !inQuote:
			inBracket = true
		case c == ']' && !inQuote:
			inBracket = false
		case c == ';' && !inQuote && !inBracket:
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	out = append(out, cur.String())
	return out
}

// token kinds of a format section.
type tokKind int

const (
	tokLiteral tokKind = iota // text to copy: quoted, escaped, or punctuation
	tokDigits                 // a run of 0 # ? , . placeholders
	tokPercent
	tokExp     // E+ or E-
	tokDate    // y m d h s tokens, ampm, elapsed [h]
	tokGeneral // the word General
)

type token struct {
	kind tokKind
	text string
}

// tokenize cuts a section into literals, placeholder runs and date tokens.
// Colour and condition brackets are dropped; elapsed-time brackets kept.
func tokenize(section string) []token {
	var toks []token
	lit := func(s string) {
		if n := len(toks); n > 0 && toks[n-1].kind == tokLiteral {
			toks[n-1].text += s
			return
		}
		toks = append(toks, token{tokLiteral, s})
	}
	s := section
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '"':
			j := strings.IndexByte(s[i+1:], '"')
			if j < 0 {
				lit(s[i+1:])
				i = len(s)
			} else {
				lit(s[i+1 : i+1+j])
				i += j + 2
			}
		case c == '\\' && i+1 < len(s):
			lit(s[i+1 : i+2])
			i += 2
		case c == '_' && i+1 < len(s): // pad by the width of the next char: a space
			lit(" ")
			i += 2
		case c == '*' && i+1 < len(s): // repeat to fill: nothing
			i += 2
		case c == '[':
			// [Red], [>=100] and the like are dropped; [h], [mm], [ss] are
			// elapsed-time tokens. An unclosed bracket ends the section.
			j := strings.IndexByte(s[i:], ']')
			if j < 0 {
				return toks
			}
			inner := strings.ToLower(s[i+1 : i+j])
			switch inner {
			case "h", "hh", "m", "mm", "s", "ss":
				toks = append(toks, token{tokDate, "[" + inner + "]"})
			}
			i += j + 1
		case strings.HasPrefix(strings.ToUpper(s[i:]), "GENERAL"):
			toks = append(toks, token{tokGeneral, "General"})
			i += len("General")
		case c == '@': // the text placeholder: a number shows as General
			toks = append(toks, token{tokGeneral, "@"})
			i++
		case (c == 'E' || c == 'e') && i+1 < len(s) && (s[i+1] == '+' || s[i+1] == '-'):
			toks = append(toks, token{tokExp, s[i : i+2]})
			i += 2
		case strings.HasPrefix(strings.ToUpper(s[i:]), "AM/PM"):
			toks = append(toks, token{tokDate, "AM/PM"})
			i += 5
		case strings.HasPrefix(strings.ToUpper(s[i:]), "A/P"):
			toks = append(toks, token{tokDate, "A/P"})
			i += 3
		case strings.IndexByte("0#?,.", c) >= 0:
			j := i
			for j < len(s) && strings.IndexByte("0#?,.", s[j]) >= 0 {
				j++
			}
			toks = append(toks, token{tokDigits, s[i:j]})
			i = j
		case c == '%':
			toks = append(toks, token{tokPercent, "%"})
			i++
		case strings.IndexByte("ymdhsYMDHS", c) >= 0:
			j := i
			for j < len(s) && strings.ToLower(s[j:j+1]) == strings.ToLower(s[i:i+1]) {
				j++
			}
			toks = append(toks, token{tokDate, strings.ToLower(s[i:j])})
			i = j
		default:
			lit(s[i : i+1])
			i++
		}
	}
	return toks
}

func isGeneral(toks []token) bool {
	for _, t := range toks {
		if t.kind == tokGeneral {
			return true
		}
	}
	return false
}

// isDate is true when the section has a date or time token; the digit
// placeholders such a section may carry are fractional seconds.
func isDate(toks []token) bool {
	for _, t := range toks {
		if t.kind == tokDate {
			return true
		}
	}
	return false
}

// formatDate renders a serial date. An "m" is a minute when it follows an
// hour token or precedes a seconds token, a month otherwise.
func formatDate(v float64, toks []token, date1904 bool) string {
	t, err := excelize.ExcelDateToTime(v, date1904)
	if err != nil {
		return general(v)
	}
	// Round to the millisecond so 0.5 comes out as 12:00:00, not 11:59:59.
	t = t.Round(time.Millisecond)
	twelveHour := false
	for _, tk := range toks {
		if tk.kind == tokDate && (tk.text == "AM/PM" || tk.text == "A/P") {
			twelveHour = true
		}
	}
	var b strings.Builder
	for i, tk := range toks {
		switch tk.kind {
		case tokLiteral:
			b.WriteString(tk.text)
		case tokDigits:
			// Fractional seconds: ".0" after ss.
			if strings.HasPrefix(tk.text, ".") && i > 0 && toks[i-1].kind == tokDate && strings.HasPrefix(toks[i-1].text, "s") {
				digits := len(tk.text) - 1
				frac := float64(t.Nanosecond()) / 1e9
				b.WriteString(strconv.FormatFloat(frac, 'f', digits, 64)[1:])
			} else {
				b.WriteString(tk.text)
			}
		case tokDate:
			b.WriteString(dateToken(t, v, tk.text, minuteContext(toks, i), twelveHour))
		}
	}
	return b.String()
}

// minuteContext says whether the m-token at index i means minutes.
func minuteContext(toks []token, i int) bool {
	if !strings.HasPrefix(toks[i].text, "m") {
		return false
	}
	for j := i - 1; j >= 0; j-- {
		if toks[j].kind == tokDate {
			return strings.HasPrefix(toks[j].text, "h") || strings.HasPrefix(toks[j].text, "[h")
		}
	}
	for j := i + 1; j < len(toks); j++ {
		if toks[j].kind == tokDate {
			return strings.HasPrefix(toks[j].text, "s")
		}
	}
	return false
}

func dateToken(t time.Time, serial float64, tok string, minute, twelveHour bool) string {
	hour := t.Hour()
	if twelveHour {
		hour = hour % 12
		if hour == 0 {
			hour = 12
		}
	}
	switch tok {
	case "yyyy", "yyy":
		return strconv.Itoa(t.Year())
	case "yy", "y":
		return pad2(t.Year() % 100)
	case "mmmmm":
		return t.Month().String()[:1]
	case "mmmm":
		return t.Month().String()
	case "mmm":
		return t.Month().String()[:3]
	case "mm":
		if minute {
			return pad2(t.Minute())
		}
		return pad2(int(t.Month()))
	case "m":
		if minute {
			return strconv.Itoa(t.Minute())
		}
		return strconv.Itoa(int(t.Month()))
	case "dddd":
		return t.Weekday().String()
	case "ddd":
		return t.Weekday().String()[:3]
	case "dd":
		return pad2(t.Day())
	case "d":
		return strconv.Itoa(t.Day())
	case "hh":
		return pad2(hour)
	case "h":
		return strconv.Itoa(hour)
	case "ss":
		return pad2(t.Second())
	case "s":
		return strconv.Itoa(t.Second())
	case "AM/PM":
		if t.Hour() < 12 {
			return "AM"
		}
		return "PM"
	case "A/P":
		if t.Hour() < 12 {
			return "A"
		}
		return "P"
	case "[h]", "[hh]":
		return strconv.Itoa(int(math.Floor(serial * 24)))
	case "[m]", "[mm]":
		return strconv.Itoa(int(math.Floor(serial * 24 * 60)))
	case "[s]", "[ss]":
		return strconv.Itoa(int(math.Floor(serial * 24 * 60 * 60)))
	}
	return tok
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// formatNumeric renders v through digit placeholders: decimals as written
// after the point, a thousands separator when a comma sits between
// placeholders, scaling by a thousand per trailing comma, percent scaling,
// scientific notation, and the literals around them.
func formatNumeric(v float64, toks []token) string {
	// Gather the numeric shape from the digit runs before any exponent
	// token: the integer part, then decimals after the first point. Digit
	// runs after the exponent token size the exponent.
	pattern, expDigits := "", 0
	exp := false
	for _, t := range toks {
		switch t.kind {
		case tokDigits:
			if exp {
				expDigits += len(t.text)
			} else {
				pattern += t.text
			}
		case tokPercent:
			v *= 100
		case tokExp:
			exp = true
		}
	}
	if math.IsInf(v, 0) {
		return "#NUM!"
	}
	// A pattern like "# ?/?" (a fraction) has placeholders on both sides
	// of a literal; render those plainly.
	if strings.Contains(pattern, "?") && !strings.Contains(pattern, ".") {
		return general(v)
	}
	intPart, fracPart, hasPoint := strings.Cut(pattern, ".")
	for strings.HasSuffix(intPart, ",") {
		v /= 1000
		intPart = strings.TrimSuffix(intPart, ",")
	}
	thousands := strings.Contains(intPart, ",")
	intPart = strings.ReplaceAll(intPart, ",", "")
	decimals := len(fracPart)
	minInt := strings.Count(intPart, "0")

	if exp {
		mant, e, _ := strings.Cut(strconv.FormatFloat(v, 'E', decimals, 64), "E")
		sign := e[:1]
		e = strings.TrimLeft(e[1:], "0")
		for len(e) < max(expDigits, 1) {
			e = "0" + e
		}
		return placeLiterals(toks, mant, "E"+sign+e)
	}
	num := strconv.FormatFloat(v, 'f', decimals, 64)
	ip, fp, _ := strings.Cut(num, ".")
	if minInt == 0 && ip == "0" && hasPoint {
		ip = ""
	}
	for len(ip) < minInt {
		ip = "0" + ip
	}
	if thousands {
		ip = groupThousands(ip)
	}
	if fp != "" {
		// Trailing '#' or '?' decimals drop zeros.
		keep := decimals
		for keep > 0 && fracPart[keep-1] != '0' && fp[keep-1] == '0' {
			keep--
		}
		fp = fp[:keep]
	}
	num = ip
	if hasPoint {
		// Excel keeps the point even when every decimal is dropped: "0.#"
		// shows 2 as "2.".
		num = ip + "." + fp
	}
	return placeLiterals(toks, num, "")
}

// placeLiterals writes the section's literals around the rendered number:
// everything before the first digit run, the number, then everything after
// the last digit run (an exponent token, when present, is replaced by the
// rendered exponent). A section with no digit run shows only its literals,
// as Excel does for a zero section of "-".
func placeLiterals(toks []token, num, exp string) string {
	first, last := -1, -1
	for i, t := range toks {
		if t.kind == tokDigits {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	var b strings.Builder
	for i, t := range toks {
		switch {
		case t.kind == tokLiteral && (first < 0 || i < first || i > last):
			b.WriteString(t.text)
		case t.kind == tokPercent:
			b.WriteString("%")
		case t.kind == tokExp:
			b.WriteString(exp)
		case i == first:
			b.WriteString(num)
		}
	}
	return b.String()
}

func groupThousands(digits string) string {
	if len(digits) <= 3 {
		return digits
	}
	var b strings.Builder
	pre := len(digits) % 3
	if pre > 0 {
		b.WriteString(digits[:pre])
	}
	for i := pre; i < len(digits); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}
