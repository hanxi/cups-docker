package docconvert

import (
	"strconv"
	"strings"
)

type pptNumberedBullet struct {
	Scheme  string `xml:"type,attr"`
	StartAt int    `xml:"startAt,attr"`
}

type pptNumberSequence struct {
	style   pptNumberedBullet
	current int
}

type pptListNumbering struct {
	levels   [9]pptNumberSequence
	previous int
}

func (list *pptListNumbering) label(paragraph pptParagraphStyle) string {
	level := max(0, min(paragraph.Level, len(list.levels)-1))
	previous := list.previous
	list.previous = level
	if paragraph.Numbered == nil {
		// An unnumbered paragraph immediately after a deeper item ends that
		// nested list. A second unnumbered paragraph at this level ends the
		// outer list as well.
		clear(list.levels[max(level, previous):])
		if paragraph.Bullet != nil {
			return paragraph.Bullet.Char
		}
		return ""
	}

	clear(list.levels[level+1:])
	style := *paragraph.Numbered
	style.StartAt = max(1, min(32767, style.StartAt))
	if style.Scheme == "" {
		style.Scheme = "arabicPeriod"
	}
	sequence := &list.levels[level]
	if sequence.style != style {
		*sequence = pptNumberSequence{style: style, current: style.StartAt}
	} else {
		sequence.current++
	}
	return pptNumberLabel(style.Scheme, sequence.current)
}

func pptNumberLabel(scheme string, value int) string {
	digits := strconv.Itoa(value)
	var symbol string
	switch {
	case strings.HasPrefix(scheme, "alphaLc"), strings.HasPrefix(scheme, "alphaUc"):
		first := 'a'
		if strings.HasPrefix(scheme, "alphaUc") {
			first = 'A'
		}
		// DrawingML repeats the letter after each complete alphabet: AA, BB, …
		if value > 32767 {
			return digits + "."
		}
		symbol = strings.Repeat(string(first+rune((value-1)%26)), 1+(value-1)/26)
		scheme = scheme[len("alphaLc"):]
	case strings.HasPrefix(scheme, "romanLc"), strings.HasPrefix(scheme, "romanUc"):
		format := byte(1)
		if strings.HasPrefix(scheme, "romanLc") {
			format = 2
		}
		symbol, _ = wordPageNumber(format, int64(value))
		scheme = scheme[len("romanLc"):]
	case scheme == "arabicDbPeriod", scheme == "arabicDbPlain":
		symbol = pptDigits(digits, '０')
		if scheme == "arabicDbPeriod" {
			return symbol + "．"
		}
		return symbol
	case strings.HasPrefix(scheme, "arabic"):
		symbol = digits
		scheme = scheme[len("arabic"):]
	case strings.HasPrefix(scheme, "thaiNum"):
		symbol = pptDigits(digits, '๐')
		scheme = scheme[len("thaiNum"):]
	case strings.HasPrefix(scheme, "hindiNum"):
		symbol = pptDigits(digits, '०')
		scheme = scheme[len("hindiNum"):]
	case scheme == "circleNumDbPlain":
		if value <= 10 {
			return string('①' + rune(value-1))
		}
		return digits
	}
	if symbol == "" {
		symbol = digits
	}
	switch scheme {
	case "ParenBoth":
		return "(" + symbol + ")"
	case "ParenR":
		return symbol + ")"
	case "Plain":
		return symbol
	default:
		return symbol + "."
	}
}

func pptDigits(digits string, zero rune) string {
	return strings.Map(func(r rune) rune { return zero + r - '0' }, digits)
}
