package legacyppt

import (
	"context"
	"encoding/binary"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	placeholderDate   = 7
	placeholderNumber = 8
	placeholderFooter = 9

	showDate          = 1 << 0
	showToday         = 1 << 1
	showUserDate      = 1 << 2
	showNumber        = 1 << 3
	showFooter        = 1 << 5
	flagMasterObjects = 1
)

type textField struct {
	position uint32 // Offset in UTF-16 code units.
	kind     uint16
	format   uint8
	language uint16
}

func appendTextField(fields []textField, atom record) []textField {
	size := 4
	if atom.typ == rtDateTimeField {
		size = 8
	}
	if len(atom.body) != size {
		return fields
	}
	field := textField{position: binary.LittleEndian.Uint32(atom.body), kind: atom.typ}
	if size == 8 {
		field.format = atom.body[4]
	}
	return append(fields, field)
}

type slideHeadersFooters struct {
	set          bool
	flags        uint16
	format       uint16
	date, footer string
}

func readSlideHeadersFooters(r record) slideHeadersFooters {
	atom, ok := find(r, rtHeadersFootersAtom)
	if !ok || len(atom.body) != 4 {
		return slideHeadersFooters{}
	}
	hf := slideHeadersFooters{set: true, flags: binary.LittleEndian.Uint16(atom.body[2:]), format: binary.LittleEndian.Uint16(atom.body)}
	for _, child := range children(r) {
		if child.typ != rtCString || len(child.body)%2 != 0 || len(child.body) > 4<<20 {
			continue
		}
		switch child.instance {
		case 0, 2:
			value := strings.TrimRight(decodeText(record{typ: rtTextCharsAtom, body: child.body}), "\x00")
			if child.instance == 0 {
				hf.date = value
			} else {
				hf.footer = value
			}
		}
	}
	return hf
}

type slideFieldValues struct {
	number       string
	date, footer string
	now          time.Time
	language     uint16
	dateFormat   uint16
	autoDate     bool
}

func (v slideFieldValues) value(field textField) string {
	language := field.language
	if language == 0 {
		language = v.language
	}
	switch field.kind {
	case rtSlideNumberField:
		return v.number
	case rtGenericDateField:
		if v.autoDate {
			return formatSlideDate(v.now, v.dateFormat, language)
		}
		return v.date
	case rtDateTimeField:
		return formatSlideDate(v.now, uint16(field.format), language)
	case rtFooterField:
		return v.footer
	}
	return ""
}

type slideFooter struct {
	slideHeadersFooters
	values       slideFieldValues
	omit         bool
	masterShapes bool
}

func (d *deck) footerForSlide(slide record, index int, masters []record, now time.Time) slideFooter {
	info := d.documentFooter
	for i := len(masters) - 1; i >= 0; i-- {
		if container, ok := find(masters[i], rtHeadersFooters); ok {
			if local := readSlideHeadersFooters(container); local.set {
				info = local
			}
		}
	}
	if container, ok := find(slide, rtHeadersFooters); ok {
		if local := readSlideHeadersFooters(container); local.set {
			info = local
		}
	}
	atom, _ := find(slide, rtSlideAtom)
	omit := d.omitTitleFooter && len(atom.body) >= 4 && binary.LittleEndian.Uint32(atom.body) == 0
	values := slideFieldValues{
		number: strconv.Itoa(d.firstSlideNumber + index), footer: info.footer, date: info.date,
		now: now, language: d.documentLanguage, dateFormat: info.format, autoDate: info.flags&showToday != 0,
	}
	masterShapes := showsMasterObjects(slide)
	return slideFooter{slideHeadersFooters: info, values: values, omit: omit, masterShapes: masterShapes}
}

func (d *deck) masterChain(slide record) []record {
	var masters []record
	for len(masters) < 8 {
		atom, ok := find(slide, rtSlideAtom)
		if !ok || len(atom.body) < 16 {
			break
		}
		id := binary.LittleEndian.Uint32(atom.body[12:])
		master, ok := d.master(id)
		if id == 0 || !ok || master.offset == slide.offset {
			break
		}
		masters = append(masters, master)
		if master.typ == rtMainMaster {
			break
		}
		slide = master
	}
	return masters
}

func showsMasterObjects(slide record) bool {
	atom, _ := find(slide, rtSlideAtom)
	return len(atom.body) >= 22 && binary.LittleEndian.Uint16(atom.body[20:])&flagMasterObjects != 0
}

func (f slideFooter) enabled(placeholder uint8) bool {
	if f.omit {
		return false
	}
	switch placeholder {
	case placeholderNumber:
		return f.flags&showNumber != 0
	case placeholderFooter:
		return f.flags&showFooter != 0
	case placeholderDate:
		return f.flags&showDate != 0
	}
	return false
}

func (f slideFooter) visible(placeholder uint8) bool {
	if !f.enabled(placeholder) {
		return false
	}
	switch placeholder {
	case placeholderFooter:
		return f.values.footer != ""
	case placeholderDate:
		return f.values.autoDate || f.flags&showUserDate != 0 && f.values.date != ""
	}
	return true
}

func isFooterPlaceholder(id uint8) bool {
	return id >= placeholderDate && id <= placeholderFooter
}

func (s shape) withFooterText() shape {
	if s.text != nil && len(s.text.fields) != 0 {
		return s
	}
	var field uint16
	switch s.placeholder {
	case placeholderDate:
		field = rtGenericDateField
	case placeholderNumber:
		field = rtSlideNumberField
	case placeholderFooter:
		field = rtFooterField
	}
	content := text{kind: txOther, chars: "*", fields: []textField{{position: 0, kind: field}}}
	if s.text != nil {
		content.kind = s.text.kind
		if utf16Length(s.text.chars) <= 1 {
			content.style = s.text.style
		}
		content.ruler = s.text.ruler
		content.info = s.text.info
	}
	s.text = &content
	return s
}

func (d *deck) masterFooterShapes(ctx context.Context, masters []record, slideShapes []shape, footer slideFooter) ([]shape, error) {
	if !footer.masterShapes || !footer.visible(placeholderNumber) && !footer.visible(placeholderFooter) && !footer.visible(placeholderDate) {
		return nil, nil
	}
	var covered [placeholderFooter + 1]bool
	for _, s := range slideShapes {
		if isFooterPlaceholder(s.placeholder) {
			covered[s.placeholder] = true
		}
	}
	var result []shape
	for _, master := range masters {
		shapes, err := d.masterDrawing(ctx, master)
		if err != nil {
			return nil, err
		}
		for _, s := range shapes {
			if isFooterPlaceholder(s.placeholder) && !covered[s.placeholder] && footer.visible(s.placeholder) {
				covered[s.placeholder] = true
				result = append(result, s.withFooterText())
			}
		}
	}
	return result, nil
}

func (d *deck) masterDrawing(ctx context.Context, master record) ([]shape, error) {
	if shapes, ok := d.masterShapes[master.offset]; ok {
		return shapes, nil
	}
	shapes, err := drawingShapes(ctx, master, nil)
	if err != nil {
		return nil, err
	}
	d.masterShapes[master.offset] = shapes
	return shapes, nil
}

func (d *deck) inheritShapePaint(ctx context.Context, masters []record, shapes []shape) error {
	if len(masters) == 0 {
		return nil
	}
	var byID map[uint32]*shape
	for i := range shapes {
		s := &shapes[i]
		if !s.hasPaintMaster() || s.fillDefined && s.strokeDefined {
			continue
		}
		if byID == nil {
			byID = make(map[uint32]*shape)
			for _, record := range masters {
				masterShapes, err := d.masterDrawing(ctx, record)
				if err != nil {
					return err
				}
				for i := range masterShapes {
					byID[masterShapes[i].shapeID] = &masterShapes[i]
				}
			}
		}
		fillKnown, strokeKnown := s.fillDefined, s.strokeDefined
		id := s.masterID
		for range len(masters) {
			master := byID[id]
			if master == nil {
				break
			}
			inherited := master.hasPaintMaster()
			if !fillKnown && (master.fillDefined || !inherited) {
				s.style.Filled = master.style.Filled
				fillKnown = true
			}
			if !strokeKnown && (master.strokeDefined || !inherited) {
				s.style.Stroked = master.style.Stroked
				strokeKnown = true
			}
			if fillKnown && strokeKnown || !inherited {
				break
			}
			id = master.masterID
		}
	}
	return nil
}

func (s shape) hasPaintMaster() bool {
	return s.masterID != 0 && s.flags&flagHaveMaster != 0
}

func (d *deck) masterArtwork(ctx context.Context, masters []record, footer slideFooter, styles slideTextStyles) ([]Element, error) {
	if !footer.masterShapes {
		return nil, nil
	}
	displayed := 0
	for _, master := range masters {
		displayed++
		if !showsMasterObjects(master) {
			break
		}
	}
	var result []Element
	for _, master := range slices.Backward(masters[:displayed]) {
		shapes, err := d.masterDrawing(ctx, master)
		if err != nil {
			return nil, err
		}
		scheme := d.slideColors(master)
		for _, s := range shapes {
			if s.placeholder != 0 {
				continue
			}
			element, err := d.element(s, scheme, styles, footer.values)
			if err != nil {
				return nil, err
			}
			result = append(result, element)
		}
	}
	return result, nil
}

// Replace each field while copying its original character style onto the
// replacement text. UTF-16 offsets still address the unexpanded text runs.
func expandSlideFields(p *TextParagraph, start int, fields []textField, values slideFieldValues) error {
	if len(fields) == 0 {
		return nil
	}
	var out strings.Builder
	var runs []TextRun
	var run, next int
	for offset, r := range p.Text {
		if next < len(fields) && fields[next].position == uint32(start) {
			value := values.value(fields[next])
			if out.Len()+len(value) > 4<<20 {
				return fmt.Errorf("%w: slide footer text exceeds the render budget", ErrUnsupportedLayout)
			}
			out.WriteString(value)
			next++
		} else {
			out.WriteRune(r)
		}
		start++
		if r >= 0x10000 {
			start++
		}
		for next < len(fields) && fields[next].position < uint32(start) {
			next++
		}
		if run < len(p.Runs) && offset+utf8.RuneLen(r) == p.Runs[run].End {
			if out.Len() > 0 && (len(runs) == 0 || out.Len() > runs[len(runs)-1].End) {
				styled := p.Runs[run]
				styled.End = out.Len()
				runs = append(runs, styled)
			}
			run++
		}
	}
	p.Text, p.Runs = out.String(), runs
	return nil
}
