package docconvert

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type sheetBandRun struct {
	text string
	size float64
}

// sheetBandText interprets Excel's shared BIFF and OOXML header/footer codes.
func (sheet *sheetPagination) bandText(value string, page, total int) ([3][]sheetBandRun, error) {
	var bands [3][]sheetBandRun
	defaultSize := sheet.metadata.legacyBandFontSize
	if defaultSize == 0 {
		defaultSize = 11
	}
	sizes := [3]float64{defaultSize, defaultSize, defaultSize}
	section := 1
	// Excel limits each band to 255 UTF-16 code units.
	if len(value) > 3*255 || len(utf16.Encode([]rune(value))) > 255 {
		return bands, ErrInvalidOfficeDocument
	}
	for value != "" {
		literal, rest, command := strings.Cut(value, "&")
		if literal != "" {
			bands[section] = append(bands[section], sheetBandRun{literal, sizes[section]})
		}
		if !command || rest == "" {
			break
		}
		code, width := utf8.DecodeRuneInString(rest)
		value = rest[width:]
		switch code {
		case 'L', 'C', 'R':
			section = strings.IndexRune("LCR", code)
			continue
		case 'P':
			literal = strconv.Itoa(page)
		case 'N':
			offset := 0
			if len(value) > 1 && (value[0] == '+' || value[0] == '-') {
				end := 1
				for end < len(value) && value[end] >= '0' && value[end] <= '9' {
					end++
				}
				if end > 1 {
					n, err := strconv.ParseInt(value[:end], 10, 16)
					if err != nil {
						return bands, ErrInvalidOfficeDocument
					}
					offset, value = int(n), value[end:]
				}
			}
			literal = strconv.Itoa(total + offset)
		case 'A':
			literal = sheet.label
		case 'F':
			if sheet.filename == "" {
				return bands, fmt.Errorf("%w: worksheet header or footer requires the original file name", ErrUnsupportedOffice)
			}
			literal = sheet.filename
		case '&':
			literal = "&"
		case 'B', 'I', 'S', 'U', 'E', 'X', 'Y':
			// The shared PDF font does not implement these style switches.
			continue
		case '"':
			_, after, ok := strings.Cut(value, "\"")
			if !ok {
				return bands, ErrInvalidOfficeDocument
			}
			value = after
			continue
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			n := 1
			for n < 3 && n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
				n++
			}
			size, _ := strconv.Atoi(rest[:n])
			if size == 0 || size > 409 {
				return bands, ErrInvalidOfficeDocument
			}
			sizes[section], value = float64(size), rest[n:]
			continue
		default:
			if sheet.metadata.legacyBandFontSize == 0 || strings.ContainsRune("DTGZ", code) {
				return bands, fmt.Errorf("%w: unsupported worksheet header or footer command &%c", ErrUnsupportedOffice, code)
			}
			// MS-XLS treats unknown escapes as empty tokens. Preserve the
			// following text so legacy workbooks print as they do in Calc.
			if code < ' ' {
				value = rest // Control characters are outside the BIFF token grammar.
			}
			continue
		}
		bands[section] = append(bands[section], sheetBandRun{literal, sizes[section]})
	}
	return bands, nil
}

const sheetBandLineSpacing = 1.25

func (sheet *sheetPagination) furnitureScale() float64 {
	if sheet.furniture.ScaleWithDoc != nil && !*sheet.furniture.ScaleWithDoc {
		return 1
	}
	return sheet.scale
}

// Use the tallest active variant so odd, even, and first-page furniture can
// use different text without changing the planned worksheet body after layout.
func (sheet *sheetPagination) reserveFurniture() error {
	f := sheet.furniture
	if f == nil {
		return nil
	}
	scale := sheet.furnitureScale()
	for _, band := range []struct {
		margin *float64
		offset float64
		odd    string
		even   string
		first  string
	}{
		{&sheet.l.top, sheet.headerOffset, f.OddHeader, f.EvenHeader, f.FirstHeader},
		{&sheet.l.bottom, sheet.footerOffset, f.OddFooter, f.EvenFooter, f.FirstFooter},
	} {
		values := []string{band.odd}
		if f.DifferentOddEven {
			values = append(values, band.even)
		}
		if f.DifferentFirst {
			values = append(values, band.first)
		}
		required := *band.margin
		for _, value := range values {
			runs, err := sheet.bandText(value, 1, 1)
			if err != nil {
				return err
			}
			nominal := bandLinesHeight(splitSheetBandLines(runs))
			if nominal == 0 {
				continue
			}
			height := nominal * sheetBandLineSpacing * scale
			if sheet.metadata.legacyBandFontSize > 0 && *band.margin >= band.offset+nominal {
				// Calc imports the space below a BIFF header (or above a
				// footer) separately from the text's nominal point sizes.
				// Its 7.5 mm minimum applies to the band including this gap.
				const legacyBandMinimum = 7.5 * 72 / 25.4
				gap := *band.margin - band.offset - nominal
				height = max(height+gap, legacyBandMinimum*scale)
			}
			required = max(required, band.offset+height)
		}
		*band.margin = required
	}
	if sheet.l.top+sheet.l.bottom >= sheet.l.height {
		return fmt.Errorf("%w: worksheet header and footer leave no printable body area", ErrUnsupportedOffice)
	}
	return nil
}

func (sheet *sheetPagination) drawFurniture(index, total int) error {
	f := sheet.furniture
	header, footer := f.OddHeader, f.OddFooter
	if index == 1 && f.DifferentFirst {
		header, footer = f.FirstHeader, f.FirstFooter
	} else if index%2 == 0 && f.DifferentOddEven {
		header, footer = f.EvenHeader, f.EvenFooter
	}
	left, right := sheet.l.left, sheet.l.width-sheet.l.right
	if f.AlignWithMargins != nil && !*f.AlignWithMargins {
		left, right = 18, sheet.l.width-18
	}
	scale := sheet.furnitureScale()
	number := sheet.firstPageNumber + index - 1
	sheet.l.pdf.SetTextColor(0, 0, 0)
	for i, value := range []string{header, footer} {
		if value == "" {
			continue
		}
		bands, err := sheet.bandText(value, number, total)
		if err != nil {
			return err
		}
		if err := sheet.drawBand(bands, left, right, scale, i == 1); err != nil {
			return err
		}
	}
	return nil
}

type sheetBandLine struct {
	runs          []sheetBandRun
	width, height float64
}

func splitSheetBandLines(bands [3][]sheetBandRun) [3][]sheetBandLine {
	var lines [3][]sheetBandLine
	for i, runs := range bands {
		for _, run := range runs {
			text := strings.ReplaceAll(run.text, "\r\n", "\n")
			for j, part := range strings.Split(text, "\n") {
				if j > 0 || len(lines[i]) == 0 {
					lines[i] = append(lines[i], sheetBandLine{})
				}
				line := &lines[i][len(lines[i])-1]
				line.height = max(line.height, run.size)
				line.runs = append(line.runs, sheetBandRun{part, run.size})
			}
		}
	}
	return lines
}

func bandLinesHeight(lines [3][]sheetBandLine) float64 {
	var tallest float64
	for _, band := range lines {
		var height float64
		for _, line := range band {
			height += line.height
		}
		tallest = max(tallest, height)
	}
	return tallest
}

func (sheet *sheetPagination) drawBand(bands [3][]sheetBandRun, left, right, scale float64, footer bool) error {
	l := sheet.l
	lines := splitSheetBandLines(bands)
	for _, band := range lines {
		for i := range band {
			line := &band[i]
			line.height *= scale * sheetBandLineSpacing
			for j := range line.runs {
				run := &line.runs[j]
				run.size *= scale
				run.text = l.printableOfficeText(run.text)
				if err := l.setFont(run.size); err != nil {
					return err
				}
				width, err := l.pdf.MeasureTextWidth(run.text)
				if err != nil {
					return err
				}
				line.width += width
			}
		}
	}
	height := bandLinesHeight(lines)
	y := sheet.headerOffset
	if footer {
		y = l.height - sheet.footerOffset - height
	}
	if !(y >= 0 && y+height <= l.height) || (!footer && y+height > l.top) || (footer && y < l.y) {
		return fmt.Errorf("%w: worksheet header or footer overlaps the printed data", ErrUnsupportedOffice)
	}
	// Check line rectangles in draw order so overlapping sections never print
	// on top of each other.
	type occupiedLine struct{ x, y, width, height float64 }
	var occupied []occupiedLine
	for i, band := range lines {
		top := y
		for _, line := range band {
			x := [...]float64{left, (left + right - line.width) / 2, right - line.width}[i]
			if x < left-0.01 || x+line.width > right+0.01 {
				return fmt.Errorf("%w: worksheet header or footer is wider than the page", ErrUnsupportedOffice)
			}
			for _, prev := range occupied {
				if x < prev.x+prev.width && x+line.width > prev.x && top < prev.y+prev.height && top+line.height > prev.y {
					return fmt.Errorf("%w: worksheet header or footer sections overlap", ErrUnsupportedOffice)
				}
			}
			occupied = append(occupied, occupiedLine{x, top, line.width, line.height})
			for _, run := range line.runs {
				if err := l.setFont(run.size); err != nil {
					return err
				}
				if err := l.line(run.text, x, top, line.height); err != nil {
					return err
				}
				width, err := l.pdf.MeasureTextWidth(run.text)
				if err != nil {
					return err
				}
				x += width
			}
			top += line.height
		}
	}
	return nil
}
