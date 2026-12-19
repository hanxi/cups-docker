package legacyxls

import (
	"errors"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb"
	"github.com/xuri/excelize/v2"
)

var errPrintBand = errors.New("invalid BIFF header or footer")

func (s *sink) printBand(data []byte) (string, error) {
	if len(data) == 0 {
		return "", nil
	}
	if !s.biff8 {
		if int(data[0]) != len(data)-1 {
			return "", errPrintBand
		}
		text, err := cfb.CodePageDecoder(s.codePage).Bytes(data[1:])
		return string(text), err
	}
	text, rest, err := printBandUnicode(data)
	if err != nil || len(rest) != 0 {
		return "", errPrintBand
	}
	return text, nil
}

func printBandUnicode(data []byte) (string, []byte, error) {
	if len(data) < 3 || data[2] > 1 {
		return "", nil, errPrintBand
	}
	count := int(le.Uint16(data))
	end := 3 + count*(1+int(data[2]))
	if count > 255 || end > len(data) {
		return "", nil, errPrintBand
	}
	text, err := chartUnicode(data[2:end], count)
	return text, data[end:], err
}

func printBandVariants(data []byte, opts *excelize.HeaderFooterOptions) error {
	if len(data) < 38 || le.Uint16(data) != 0x089c {
		return errPrintBand
	}
	// A nonzero GUID identifies an inactive custom sheet view.
	for _, value := range data[12:28] {
		if value != 0 {
			return nil
		}
	}
	flags := le.Uint16(data[28:])
	opts.DifferentOddEven = flags&1 != 0
	opts.DifferentFirst = flags&2 != 0
	scale, align := flags&4 != 0, flags&8 != 0
	opts.ScaleWithDoc, opts.AlignWithMargins = &scale, &align
	tail := data[38:]
	for i, dest := range []*string{&opts.EvenHeader, &opts.EvenFooter, &opts.FirstHeader, &opts.FirstFooter} {
		count := le.Uint16(data[30+i*2:])
		if count == 0 {
			*dest = ""
			continue
		}
		if len(tail) < 2 || le.Uint16(tail) != count {
			return errPrintBand
		}
		value, rest, err := printBandUnicode(tail)
		if err != nil {
			return err
		}
		*dest, tail = value, rest
	}
	if len(tail) != 0 {
		return errPrintBand
	}
	return nil
}
