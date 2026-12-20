package legacyppt

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/text/encoding/charmap"
)

const (
	ppt2HeaderSize          = 24
	ppt2ZoneEntrySize       = 8
	ppt2SlideRecordSize     = 64
	ppt2LongSlideRecordSize = 96
	ppt2FrameRecordSize     = 30
	ppt2MaxZones            = 8192
	ppt2MaxSlides           = 1000
	ppt2MaxFrames           = 100_000
	ppt2MaxTextBytes        = 4 << 20
	ppt2MaxTextParagraph    = 4096
)

type ppt2Zone struct{ start, length int }

type ppt2Deck struct {
	data    []byte
	zones   []ppt2Zone
	order   binary.ByteOrder
	width   float64
	height  float64
	users   []byte
	fonts   []ppt4Font
	rulers  map[uint16]ppt2Ruler
	picture func(uint16) officeart.Picture
}

type ppt2SlideRef struct {
	id        uint32
	textID    int
	frameID   int
	frames    int
	useMaster bool
	scheme    int
}

// readPowerPoint2 follows the linked master and slide records used in version 2.
func readPowerPoint2(ctx context.Context, data []byte) ([]Slide, error) {
	deck, documentID, err := parsePowerPoint2(data)
	if err != nil {
		return nil, err
	}
	document, ok := deck.zone(documentID)
	if !ok || len(document) < 54 {
		return nil, malformed("PowerPoint 2.0 document zone is missing or truncated")
	}
	headOffset, pageOffset := 30, 36
	textOffset, frameOffset, masterOffset, schemeOffset := 12, 16, 20, 24
	if deck.order == binary.BigEndian {
		if len(document) != 164 {
			return nil, fmt.Errorf("%w: Macintosh PowerPoint document size %d", ErrUnsupportedLayout, len(document))
		}
		headOffset, pageOffset = 34, 44
		textOffset, frameOffset, masterOffset, schemeOffset = 20, 26, 30, 32
	}
	pageLeft, pageTop, pageRight, pageBottom := deck.rectangle(document[pageOffset:])
	deck.width, deck.height = math.Abs(pageRight-pageLeft), math.Abs(pageBottom-pageTop)
	if deck.width < 36 || deck.width > 3000 || deck.height < 36 || deck.height > 3000 {
		return nil, malformed("invalid PowerPoint 2.0 page dimensions")
	}
	originX, originY := math.Min(pageLeft, pageRight), math.Min(pageTop, pageBottom)
	headID := int(deck.order.Uint16(document[headOffset:]))
	if headID >= len(deck.zones) {
		return nil, malformed("invalid PowerPoint 2.0 slide-chain head %d", headID)
	}
	chain := make([]ppt2SlideRef, 0, 32)
	seen := make(map[uint32]bool)
	for id := uint32(headID); id != 0xffff && id != 0xffffffff; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if id >= uint32(len(deck.zones)) || seen[id] {
			return nil, malformed("invalid or cyclic PowerPoint 2.0 slide chain at zone %d", id)
		}
		if len(chain) >= ppt2MaxSlides+1 {
			return nil, fmt.Errorf("%w: PowerPoint 2.0 slide count exceeds limit", ErrUnsupportedLayout)
		}
		seen[id] = true
		zone, valid := deck.zone(int(id))
		hasSlideSize := len(zone) == ppt2SlideRecordSize || len(zone) == ppt2LongSlideRecordSize
		if deck.order == binary.BigEndian {
			hasSlideSize = len(zone) == 58
		}
		if !valid || !hasSlideSize {
			return nil, malformed("PowerPoint 2.0 slide zone %d has an invalid size", id)
		}
		textID := int(deck.order.Uint16(zone[textOffset:]))
		frameID := int(deck.order.Uint16(zone[frameOffset:]))
		frameCount := int(deck.order.Uint16(zone[frameOffset+2:]))
		if frameCount > ppt2MaxFrames {
			return nil, fmt.Errorf("%w: PowerPoint 2.0 frame count exceeds limit", ErrUnsupportedLayout)
		}
		chain = append(chain, ppt2SlideRef{
			id: id, textID: textID, frameID: frameID,
			frames: frameCount, useMaster: zone[masterOffset] != 0,
			scheme: int(deck.order.Uint16(zone[schemeOffset:])),
		})
		id = deck.order.Uint32(zone)
	}
	if len(chain) < 2 {
		return nil, fmt.Errorf("%w: PowerPoint 2.0 presentation has no slides", ErrUnsupportedLayout)
	}
	// Following the links from the document's head yields the master first,
	// followed by the printable slides in presentation order.
	schemes := deck.readStyleTables(ctx, document)
	master := chain[0]
	var masterElements []Element
	for _, slide := range chain[1:] {
		if slide.useMaster {
			masterElements, err = deck.elements(master, originX, originY, master.frames, true, deck.palette(schemes, master.scheme))
			if err != nil {
				return nil, fmt.Errorf("PowerPoint 2.0 master: %w", err)
			}
			break
		}
	}
	slides := make([]Slide, 0, len(chain)-1)
	for index, ref := range chain[1:] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		page := Slide{Number: index + 1, Width: deck.width, Height: deck.height}
		palette := deck.palette(schemes, ref.scheme)
		if color, ok := ppt4PaletteColor(palette, 0); ok {
			page.Background = &Background{Color: color}
		}
		if ref.useMaster {
			page.MasterElements = masterElements
		}
		elements, err := deck.elements(ref, originX, originY, ref.frames, false, palette)
		if err != nil {
			return nil, fmt.Errorf("PowerPoint 2.0 slide %d: %w", index+1, err)
		}
		page.Elements = append(page.Elements, elements...)
		slides = append(slides, page)
	}
	return slides, nil
}

func parsePowerPoint2(data []byte) (*ppt2Deck, int, error) {
	if len(data) < ppt2HeaderSize+4 {
		return nil, 0, malformed("invalid PowerPoint 2.0 zone-stream header")
	}
	magic := string(data[:4])
	var order binary.ByteOrder = binary.LittleEndian
	if magic == ppt4MacMagic {
		order = binary.BigEndian
	}
	if (magic != ppt4Magic && magic != ppt4MacMagic) || order.Uint32(data[4:8]) != 2 {
		return nil, 0, malformed("invalid PowerPoint 2.0 zone-stream header")
	}
	if string(data[len(data)-4:]) != magic {
		return nil, 0, malformed("PowerPoint 2.0 stream is missing its trailer")
	}
	directoryStart := uint64(order.Uint32(data[8:]))
	zoneCount := uint64(order.Uint16(data[12:]))
	streamEnd := uint64(order.Uint32(data[16:]))
	documentID := int(order.Uint16(data[22:]))
	if zoneCount == 0 || zoneCount > ppt2MaxZones {
		return nil, 0, malformed("invalid PowerPoint 2.0 zone count %d", zoneCount)
	}
	directoryEnd := directoryStart + zoneCount*ppt2ZoneEntrySize
	if directoryStart < ppt2HeaderSize || directoryEnd < directoryStart || directoryEnd > uint64(len(data)) {
		return nil, 0, malformed("PowerPoint 2.0 zone directory exceeds stream")
	}
	if documentID < 0 || uint64(documentID) >= zoneCount {
		return nil, 0, malformed("invalid PowerPoint 2.0 document zone %d", documentID)
	}
	end := uint64(len(data) - 4)
	if streamEnd >= directoryEnd && streamEnd <= uint64(len(data)-4) {
		end = streamEnd
	}
	deck := &ppt2Deck{data: data, order: order, zones: make([]ppt2Zone, int(zoneCount))}
	for id := range deck.zones {
		entry := int(directoryStart) + id*ppt2ZoneEntrySize
		length := uint64(order.Uint32(data[entry:])) & 0x7fffffff
		start := uint64(order.Uint32(data[entry+4:]))
		if length == 0 {
			if order == binary.BigEndian && start >= directoryEnd && start <= end {
				deck.zones[id].start = int(start)
			}
			continue
		}
		if start < ppt2HeaderSize || start > end || length > end-start ||
			start < directoryEnd && start+length > directoryStart {
			return nil, 0, malformed("PowerPoint 2.0 zone %d exceeds the stream", id)
		}
		deck.zones[id] = ppt2Zone{start: int(start), length: int(length)}
	}
	return deck, documentID, nil
}

func (d *ppt2Deck) zone(id int) ([]byte, bool) {
	if id < 0 || id >= len(d.zones) {
		return nil, false
	}
	z := d.zones[id]
	if z.length == 0 || z.start < 0 || z.start > len(d.data) || z.length > len(d.data)-z.start {
		return nil, false
	}
	return d.data[z.start : z.start+z.length], true
}

func (d *ppt2Deck) rectangle(record []byte) (left, top, right, bottom float64) {
	if d.order == binary.BigEndian {
		be := binary.BigEndian
		return float64(int16(be.Uint16(record[2:]))), float64(int16(be.Uint16(record))),
			float64(int16(be.Uint16(record[6:]))), float64(int16(be.Uint16(record[4:])))
	}
	le := binary.LittleEndian
	return float64(int16(le.Uint16(record))) / 8, float64(int16(le.Uint16(record[2:]))) / 8,
		float64(int16(le.Uint16(record[4:]))) / 8, float64(int16(le.Uint16(record[6:]))) / 8
}

func (d *ppt2Deck) elements(ref ppt2SlideRef, originX, originY float64, frameCount int, master bool, palette []byte) ([]Element, error) {
	var order binary.ByteOrder = binary.LittleEndian
	frameSize := ppt2FrameRecordSize
	lineOffset, pictureOffset := 16, 20
	mac := d.order == binary.BigEndian
	if mac {
		order = binary.BigEndian
		frameSize, lineOffset, pictureOffset = 28, 14, 18
	}
	frames := []byte(nil)
	if ref.frameID != 0xffff {
		var ok bool
		frames, ok = d.zone(ref.frameID)
		if !ok {
			return nil, malformed("missing PowerPoint 2.0 frame zone %d", ref.frameID)
		}
	}
	if ref.textID == 0xffff || (mac && ref.textID >= 0 && ref.textID < len(d.zones) &&
		d.zones[ref.textID].length == 0 && d.zones[ref.textID].start != 0) {
		ref.textID = -1
	}
	if ref.textID < 0 {
		// A slide or master may have no text zone.
	} else if _, ok := d.zone(ref.textID); !ok {
		return nil, malformed("missing PowerPoint 2.0 text zone %d", ref.textID)
	}
	if ref.frameID == 0xffff && frameCount != 0 {
		return nil, malformed("PowerPoint 2.0 frame count has no frame zone")
	}
	if frameCount > len(frames)/frameSize {
		return nil, malformed("PowerPoint 2.0 slide %d declares %d frames but stores %d", ref.id, frameCount, len(frames)/frameSize)
	}
	count := frameCount
	if count > ppt2MaxFrames {
		return nil, fmt.Errorf("%w: PowerPoint 2.0 frame zone exceeds limit", ErrUnsupportedLayout)
	}
	var texts []ppt2TextBlock
	if ref.textID >= 0 {
		var err error
		texts, err = d.textBlocks(ref.textID, palette)
		if err != nil {
			return nil, err
		}
	}
	elements := make([]Element, 0, count)
	textIndex := 0
	for i := 0; i < count; i++ {
		record := frames[i*frameSize : (i+1)*frameSize]
		left, top, right, bottom := d.rectangle(record)
		kind := record[8]
		textCount := 1
		if mac && kind == 2 {
			textCount = int(order.Uint16(record[22:]))
		}
		if mac && kind == 1 && order.Uint16(record[24:]) != 0 && order.Uint16(record[pictureOffset:]) == 0xffff {
			kind = 3
		}
		box := slidegeom.Rect{X: min(left, right) - originX, Y: min(top, bottom) - originY, W: math.Abs(right - left), H: math.Abs(bottom - top)}
		if kind == 0 {
			if left == right && top == bottom {
				continue
			}
			box.W, box.H = max(box.W, minLineExtent), max(box.H, minLineExtent)
		}
		if box.W <= 0 || box.H <= 0 {
			if mac && (kind == 2 || kind == 3) && textIndex <= len(texts) && textCount <= len(texts)-textIndex {
				// Empty Macintosh placeholders can use the remaining dimension for automatic sizing.
				box.W, box.H = max(box.W, 1), max(box.H, 1)
			} else {
				return nil, malformed("PowerPoint 2.0 frame %d has invalid bounds", i)
			}
		}
		paintFlags := record[10]
		stroke, alternate, fill := record[12], record[13], record[15]
		if mac {
			flags := record[9]
			paintFlags = (flags&0x01)<<3 | flags&0x02 | (flags&0x04)>>2 | flags&0x10
			stroke, fill, alternate = record[10], record[11], record[13]
		}
		style := ShapeStyle{Stroke: 0, Fill: 0xffffff, StrokeWidth: 1}
		style.Filled = paintFlags&0x01 != 0 || paintFlags&0x08 != 0
		style.Stroked = paintFlags&0x02 != 0 || kind == 0
		style.Fill = ppt2Color(palette, alternate)
		patternID, lineID := record[lineOffset+1], record[lineOffset]
		patterned := patternID > 1 && paintFlags&0x01 != 0
		if paintFlags&0x08 != 0 && paintFlags&0x01 == 0 {
			style.Fill = ppt2Color(palette, fill)
		}
		style.Stroke = ppt2Color(palette, stroke)
		if lineID > 10 {
			return nil, fmt.Errorf("%w: PowerPoint 2.0 line style %d", ErrUnsupportedLayout, lineID)
		}
		if lineID > 0 {
			style.StrokeWidth = []float64{0, 1, 2, 4, 8, 12, 16, 3, 4, 4, 6}[lineID]
		}
		item := Element{Width: box.W, Height: box.H, Transform: slidegeom.Shape(box, 0, right < left, bottom < top), Style: style}
		if patterned {
			mask, err := ppt2Pattern(patternID)
			if err != nil {
				return nil, err
			}
			item.Tile = &TileFill{Pattern: true, Mask: &mask, Foreground: ppt2Color(palette, alternate), Back: ppt2Color(palette, fill)}
			item.Style.Filled = false
		}
		switch kind {
		case 0:
			item.Kind = Line
			item.Transform = slidegeom.Translate(box.X, box.Y)
			item.Line = ppt2Line(lineID, record[lineOffset+2], item.Style.StrokeWidth, right-left, bottom-top)
		case 1:
			item.Kind = Rectangle
			if d.picture != nil {
				item.Image = d.picture(order.Uint16(record[pictureOffset:]))
				if !item.Image.Empty() {
					item.Style, item.Tile = ShapeStyle{}, nil
				}
			}
		case 2, 3:
			item.Kind = shapeTextBox
			if item.Style.Filled || item.Style.Stroked || item.Tile != nil {
				item.Kind = Rectangle
			}
			if textCount > 0 && textIndex < len(texts) && (!master || i != 0) {
				text := texts[textIndex]
				if mac && textCount > 1 {
					text = joinMacPowerPoint2Text(texts[textIndex:min(textIndex+textCount, len(texts))])
				}
				if kind == 2 {
					if ruler, ok := d.rulers[order.Uint16(record[pictureOffset+2:])]; ok {
						ruler.apply(text)
					}
				}
				assignPPT2Text(&item, text, palette)
				if item.TextBox != nil {
					item.TextBox.NoWrap = kind == 3 && paintFlags&0x10 != 0
				}
			}
			textIndex += textCount
		default:
			return nil, fmt.Errorf("%w: PowerPoint 2.0 frame type %d", ErrUnsupportedLayout, kind)
		}
		if item.Kind != shapeTextBox && item.Tile == nil && item.Image.Empty() && !item.Style.Filled && !item.Style.Stroked {
			continue
		}
		elements = append(elements, item)
	}
	if !master {
		var unmatched ppt2TextBlock
		var text strings.Builder
		for _, block := range texts[min(textIndex, len(texts)):] {
			if block.text == "" {
				continue
			}
			if text.Len() != 0 {
				text.WriteString("\n\n")
				unmatched.paragraphs = append(unmatched.paragraphs, TextParagraph{FontSize: 18})
			}
			text.WriteString(block.text)
			unmatched.paragraphs = append(unmatched.paragraphs, block.paragraphs...)
		}
		if text.Len() != 0 {
			unmatched.text = text.String()
			item := Element{Kind: shapeTextBox, Width: max(36, d.width-72), Height: max(36, d.height-72), Transform: slidegeom.Translate(36, 36)}
			assignPPT2Text(&item, unmatched, palette)
			elements = append(elements, item)
		}
	}
	return elements, nil
}

func ppt2Color(palette []byte, index byte) uint32 {
	if color, ok := ppt4PaletteColor(palette, uint16(index)); ok {
		return color
	}
	if index == 4 {
		return 0xffffff
	}
	return 0
}

// ppt2Patterns is the 8×8 monochrome pattern table used by Windows
// PowerPoint 2.0. Each entry stores four words in display byte order.
var ppt2Patterns = [][4]uint16{
	{0xffff, 0xffff, 0xffff, 0xffff}, {0x0000, 0x0000, 0x0000, 0x0000},
	{0xddff, 0x77ff, 0xddff, 0x77ff}, {0x8000, 0x0800, 0x8000, 0x0800},
	{0xdd77, 0xdd77, 0xdd77, 0xdd77}, {0x8800, 0x2200, 0x8800, 0x2200},
	{0xaa55, 0xaa55, 0xaa55, 0xaa55}, {0x8822, 0x8822, 0x8822, 0x8822},
	{0x8844, 0x2211, 0x8844, 0x2211}, {0x1122, 0x4488, 0x1122, 0x4488},
	{0xaaaa, 0xaaaa, 0xaaaa, 0xaaaa}, {0xff00, 0xff00, 0xff00, 0xff00},
	{0x81c0, 0x6030, 0x180c, 0x0603}, {0x8103, 0x060c, 0x1830, 0x60c0},
	{0x8888, 0x8888, 0x8888, 0x8888}, {0xff00, 0x0000, 0xff00, 0x0000},
	{0xb130, 0x031b, 0xd8c0, 0x0c8d}, {0x8010, 0x0220, 0x0108, 0x4004},
	{0xff80, 0x8080, 0x8080, 0x8080}, {0xff88, 0x8888, 0xff88, 0x8888},
	{0xff80, 0x8080, 0xff08, 0x0808}, {0xeedd, 0xbb77, 0xeedd, 0xbb77},
	{0x8040, 0x2000, 0x0204, 0x0800}, {0x8000, 0x0000, 0x0000, 0x0000},
	{0x8244, 0x3944, 0x8201, 0x0101}, {0xf874, 0x2247, 0x8f17, 0x2271},
	{0x55a0, 0x4040, 0x550a, 0x0404}, {0x2050, 0x8888, 0x8888, 0x0502},
	{0xbf00, 0xbfbf, 0xb0b0, 0xb0b0}, {0x0102, 0x0408, 0x1020, 0x4080},
	{0xaa00, 0x8000, 0x8800, 0x8000}, {0x081c, 0x22c1, 0x8001, 0x0204},
	{0x8814, 0x2241, 0x8800, 0xaa00}, {0x40a0, 0x0000, 0x040a, 0x0000},
	{0x0384, 0x4830, 0x0c02, 0x0101}, {0x8080, 0x413e, 0x0808, 0x14e3},
	{0x1020, 0x54aa, 0xff02, 0x0408}, {0x7789, 0x8f8f, 0x7798, 0xf8f8},
	{0x0008, 0x142a, 0x552a, 0x1408},
}

func ppt2Pattern(id byte) ([8]byte, error) {
	var mask [8]byte
	if id == 0 || int(id) > len(ppt2Patterns) {
		return mask, fmt.Errorf("%w: PowerPoint 2.0 pattern %d", ErrUnsupportedLayout, id)
	}
	for i, word := range ppt2Patterns[id-1] {
		mask[2*i], mask[2*i+1] = byte(word>>8), byte(word)
	}
	return mask, nil
}

type ppt2TextBlock struct {
	text       string
	paragraphs []TextParagraph
	levels     []uint16
}

func assignPPT2Text(item *Element, text ppt2TextBlock, palette []byte) {
	if text.text == "" {
		return
	}
	item.Text = text.text
	item.TextColor, _ = ppt4PaletteColor(palette, 1)
	item.TextBox = &TextBox{AllowOverflow: true, Paragraphs: text.paragraphs}
}

func (d *ppt2Deck) textBlocks(zoneID int, palette []byte) ([]ppt2TextBlock, error) {
	data, ok := d.zone(zoneID)
	if !ok {
		return nil, malformed("missing PowerPoint 2.0 text zone %d", zoneID)
	}
	if len(data) > ppt2MaxTextBytes {
		return nil, fmt.Errorf("%w: PowerPoint 2.0 text zone exceeds limit", ErrUnsupportedLayout)
	}
	if d.order == binary.BigEndian {
		return macPowerPoint2TextBlocks(data, palette)
	}
	var blocks []ppt2TextBlock
	for offset := 0; offset < len(data); {
		if len(data)-offset < 32 {
			break // allocator padding at the end of a zone
		}
		if len(blocks) >= ppt2MaxTextParagraph {
			return nil, fmt.Errorf("%w: PowerPoint 2.0 text block count exceeds limit", ErrUnsupportedLayout)
		}
		if len(data)-offset <= 48 {
			break // empty final text-frame slot
		}
		cursor := offset + 40 // fixed text frame metadata and reserved words
		textLength := int(binary.LittleEndian.Uint16(data[cursor:]))
		cursor += 2
		if textLength > len(data)-cursor {
			return nil, malformed("truncated PowerPoint 2.0 text block")
		}
		raw := data[cursor : cursor+textLength]
		cursor += textLength
		if cursor+8 > len(data) {
			return nil, malformed("truncated PowerPoint 2.0 character-format header")
		}
		fontCount := int(binary.LittleEndian.Uint16(data[cursor+6:]))
		cursor += 8
		if fontCount > (len(data)-cursor)/14 {
			return nil, malformed("PowerPoint 2.0 character-format list exceeds text zone")
		}
		characters := make([]ppt4CharacterStyle, 0, fontCount)
		for i := range fontCount {
			record := data[cursor+i*14:]
			flags := binary.LittleEndian.Uint16(record[6:])
			run := ppt4CharacterStyle{
				count:  uint32(binary.LittleEndian.Uint16(record)),
				size:   float64(binary.LittleEndian.Uint16(record[4:])),
				shadow: flags&0x10 != 0,
			}
			if id := int(binary.LittleEndian.Uint16(record[2:])); id < len(d.fonts) {
				run.font = d.fonts[id]
			}
			run.font.style |= flags & 3
			if color, ok := ppt4PaletteColor(palette, uint16(record[8])); ok {
				run.color = TextColor{RGB: color, Set: true}
			}
			if run.size > 4000 {
				run.size = 0
			}
			characters = append(characters, run)
		}
		cursor += fontCount * 14
		if cursor+8 > len(data) {
			return nil, malformed("truncated PowerPoint 2.0 ruler header")
		}
		rulerCount := int(binary.LittleEndian.Uint16(data[cursor+6:]))
		cursor += 8
		if rulerCount > (len(data)-cursor)/6 {
			return nil, malformed("PowerPoint 2.0 ruler list exceeds text zone")
		}
		runs := data[cursor : cursor+rulerCount*6]
		cursor += len(runs)
		decoded, err := charmap.Windows1252.NewDecoder().Bytes(raw)
		if err != nil {
			return nil, fmt.Errorf("decode PowerPoint 2.0 text: %w", err)
		}
		text := strings.TrimSpace(ppt4LineBreaks.Replace(string(decoded)))
		align := binary.LittleEndian.Uint16(data[offset+26:])
		styles, levels := ppt2TextParagraphStyles(raw, align, runs)
		paragraphs := ppt4TextParagraphs(raw, text, characters, styles, charmap.Windows1252)
		blocks = append(blocks, ppt2TextBlock{text: text, paragraphs: paragraphs, levels: levels})
		if cursor <= offset {
			return nil, malformed("PowerPoint 2.0 text zone did not advance")
		}
		offset = cursor
	}
	return blocks, nil
}

func ppt2TextParagraphStyles(raw []byte, align uint16, runs []byte) ([]ppt4ParagraphStyle, []uint16) {
	var styles []ppt4ParagraphStyle
	start := 0
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '\r', '\n':
			if raw[i] == '\r' && i+1 < len(raw) && raw[i+1] == '\n' {
				i++
			}
			styles = append(styles, ppt4ParagraphStyle{count: uint32(i + 1 - start), alignment: align})
			start = i + 1
		}
	}
	if start < len(raw) {
		styles = append(styles, ppt4ParagraphStyle{count: uint32(len(raw) - start), alignment: align})
	}
	var coverage int
	for pos := 0; pos < len(runs); pos += 6 {
		coverage += int(binary.LittleEndian.Uint16(runs[pos:]))
		if coverage > len(raw) {
			return styles, nil
		}
	}
	if coverage != len(raw) {
		return styles, nil
	}
	levels := make([]uint16, len(styles))
	var paragraphStart, runStart int
	for i := range styles {
		for len(runs) != 0 {
			runEnd := runStart + int(binary.LittleEndian.Uint16(runs))
			if runEnd > paragraphStart {
				levels[i] = binary.LittleEndian.Uint16(runs[2:])
				if alignment := binary.LittleEndian.Uint16(runs[4:]); alignment <= AlignJustify {
					styles[i].alignment = alignment
				}
				break
			}
			runStart, runs = runEnd, runs[6:]
		}
		paragraphStart += int(styles[i].count)
	}
	return styles, levels
}
