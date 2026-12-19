package legacyppt

import (
	"strings"
	"time"
)

// PowerPoint's DateTimeMCAtom format IDs depend on the text language.
// Use English for records with no locale or without a matching format table.
var pptDateFormatsUS = [...]string{
	"1/2/06", "Monday, January 2, 2006", "2 January 2006", "January 2, 2006",
	"2-Jan-06", "January 06", "Jan-06", "1/2/06 3:04 PM",
	"1/2/06 3:04:05 PM", "15:04", "15:04:05", "3:04 PM", "3:04:05 PM",
}

var pptDateFormatsUK = [...]string{
	"02/01/2006", "Monday, 2 January 2006", "2 January, 2006", "2 January 2006",
	"2-Jan-06", "January 06", "Jan-06", "02/01/2006 15:04",
	"02/01/2006 15:04:05", "15:04", "15:04:05", "3:04 PM", "3:04:05 PM",
}

var pptDateFormatsCN = [...]string{
	"2006/1/2", "2006年1月2日星期Monday", "2006年1月2日", "2006年1月2日",
	"2006-01-02", "2006年1月", "2006年1月2日", "2006年1月2日3时4分",
	"2006年1月2日星期Monday3时4分5秒", "15:04", "15:04:05", "PM3时4分", "PM3时4分5秒",
}

func formatSlideDate(now time.Time, format, language uint16) string {
	if now.IsZero() {
		return ""
	}
	if int(format) >= len(pptDateFormatsUS) {
		format = 0
	}
	switch language {
	case 0x0809, 0x0c09:
		return now.Format(pptDateFormatsUK[format])
	case 0x0804:
		value := now.Format(pptDateFormatsCN[format])
		weekdays := [...]string{"日", "一", "二", "三", "四", "五", "六"}
		value = strings.ReplaceAll(value, now.Weekday().String(), weekdays[now.Weekday()])
		return strings.NewReplacer("AM", "上午", "PM", "下午").Replace(value)
	default:
		return now.Format(pptDateFormatsUS[format])
	}
}

// TextSIException appears both in the document defaults and in text runs.
func (r *textStyleReader) readTextLanguage() uint16 {
	mask := r.u32()
	r.optional(mask, 1, 2) // Spelling flags.
	language := r.optional16(mask, 1<<1)
	alternate := r.optional16(mask, 1<<2)
	r.optional(mask, 1<<6, 2) // Bidirectional text.
	r.optional(mask, 1<<5, 4) // PowerPoint 10 formatting flags.
	if mask&(1<<9) != 0 {
		count := r.u32()
		if uint64(count) > uint64(len(r.data)/4) {
			r.bad = true
		} else {
			r.skip(4 * int(count))
		}
	}
	if r.bad {
		return 0
	}
	if language <= 0x0400 {
		language = alternate
	}
	if language <= 0x0400 {
		return 0
	}
	return language
}

func applySlideFieldLanguages(fields []textField, info []byte) {
	r := textStyleReader{data: info}
	var end uint64
	next := 0
	for len(r.data) >= 8 && next < len(fields) {
		count := r.u32()
		language := r.readTextLanguage()
		if count == 0 || r.bad {
			return
		}
		end += uint64(count)
		for next < len(fields) && uint64(fields[next].position) < end {
			fields[next].language = language
			next++
		}
	}
}
