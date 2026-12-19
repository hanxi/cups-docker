package legacyppt

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/text/encoding/charmap"
)

const (
	ppt2HeaderSize       = 24
	ppt2ZoneEntrySize    = 8
	ppt2SlideRecordSize  = 64
	ppt2FrameRecordSize  = 30
	ppt2MaxZones         = 8192
	ppt2MaxSlides        = 1000
	ppt2MaxFrames        = 100_000
	ppt2MaxTextBytes     = 4 << 20
	ppt2MaxTextParagraph = 4096
)

type ppt2Zone struct{ start, length int }

type ppt2Deck struct {
	data   []byte
	zones  []ppt2Zone
	width  float64
	height float64
}

type ppt2SlideRef struct {
	id        int
	previous  int
	textID    int
	frameID   int
	frames    int
	useMaster bool
	scheme    int
}

// readPowerPoint2 reads the Windows PowerPoint 2.0 linked-slide format. It is
// intentionally separate from the PowerPoint 3/4 graph reader: v2 stores the
// slide chain in 64-byte slide zones and uses 30-byte frame records.
func readPowerPoint2(ctx context.Context, data []byte) ([]Slide, error) {
	deck, documentID, err := parsePowerPoint2(data)
	if err != nil {
		return nil, err
	}
	document, ok := deck.zone(documentID)
	if !ok || len(document) < 54 {
		return nil, malformed("PowerPoint 2.0 document zone is missing or truncated")
	}
	// Windows 2.0 stores rectangles as top, left, bottom, right in eighths
	// of a point. The page rectangle begins at byte 36 in the document zone.
	pageTop := float64(int16(binary.LittleEndian.Uint16(document[36:]))) / 8
	pageLeft := float64(int16(binary.LittleEndian.Uint16(document[38:]))) / 8
	pageBottom := float64(int16(binary.LittleEndian.Uint16(document[40:]))) / 8
	pageRight := float64(int16(binary.LittleEndian.Uint16(document[42:]))) / 8
	deck.width, deck.height = math.Abs(pageRight-pageLeft), math.Abs(pageBottom-pageTop)
	if deck.width < 36 || deck.width > 3000 || deck.height < 36 || deck.height > 3000 {
		return nil, malformed("invalid PowerPoint 2.0 page dimensions")
	}
	originX, originY := math.Min(pageLeft, pageRight), math.Min(pageTop, pageBottom)
	lastID := int(binary.LittleEndian.Uint16(document[30:]))
	if lastID < 0 || lastID >= len(deck.zones) {
		return nil, malformed("invalid PowerPoint 2.0 slide-chain head %d", lastID)
	}
	chain := make([]ppt2SlideRef, 0, 32)
	seen := make(map[int]bool)
	for id := lastID; id != 0xffff; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if id < 0 || id >= len(deck.zones) || seen[id] {
			return nil, malformed("invalid or cyclic PowerPoint 2.0 slide chain at zone %d", id)
		}
		if len(chain) >= ppt2MaxSlides+1 {
			return nil, fmt.Errorf("%w: PowerPoint 2.0 slide count exceeds limit", ErrUnsupportedLayout)
		}
		seen[id] = true
		zone, valid := deck.zone(id)
		if !valid || len(zone) != ppt2SlideRecordSize {
			return nil, malformed("PowerPoint 2.0 slide zone %d has an invalid size", id)
		}
		previous := int(binary.LittleEndian.Uint32(zone))
		textID := int(binary.LittleEndian.Uint16(zone[12:]))
		frameID := int(binary.LittleEndian.Uint16(zone[16:]))
		frameCount := int(binary.LittleEndian.Uint16(zone[18:]))
		if frameCount > ppt2MaxFrames {
			return nil, fmt.Errorf("%w: PowerPoint 2.0 frame count exceeds limit", ErrUnsupportedLayout)
		}
		chain = append(chain, ppt2SlideRef{
			id: id, previous: previous, textID: textID, frameID: frameID,
			frames: frameCount, useMaster: zone[20] != 0,
			scheme: int(binary.LittleEndian.Uint16(zone[24:])),
		})
		if previous == 0xffffffff {
			break
		}
		id = previous
	}
	if len(chain) < 2 {
		return nil, fmt.Errorf("%w: PowerPoint 2.0 presentation has no slides", ErrUnsupportedLayout)
	}
	// The chain points backward from the last slide. Its first item is the
	// master page; the printable slides follow it in presentation order.
	for left, right := 0, len(chain)-1; left < right; left, right = left+1, right-1 {
		chain[left], chain[right] = chain[right], chain[left]
	}
	master := chain[0]
	slides := make([]Slide, 0, len(chain)-1)
	for index, ref := range chain[1:] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		page := Slide{Number: index + 1, Width: deck.width, Height: deck.height}
		if ref.useMaster {
			masterElements, err := deck.elements(master, originX, originY, 0, true)
			if err != nil {
				return nil, fmt.Errorf("PowerPoint 2.0 master: %w", err)
			}
			page.Elements = append(page.Elements, masterElements...)
		}
		elements, err := deck.elements(ref, originX, originY, ref.frames, false)
		if err != nil {
			return nil, fmt.Errorf("PowerPoint 2.0 slide %d: %w", index+1, err)
		}
		page.Elements = append(page.Elements, elements...)
		slides = append(slides, page)
	}
	return slides, nil
}

func parsePowerPoint2(data []byte) (*ppt2Deck, int, error) {
	if len(data) < ppt2HeaderSize+4 || string(data[:4]) != ppt4Magic || binary.LittleEndian.Uint32(data[4:8]) != 2 {
		return nil, 0, malformed("invalid PowerPoint 2.0 zone-stream header")
	}
	if string(data[len(data)-4:]) != ppt4Magic {
		return nil, 0, malformed("PowerPoint 2.0 stream is missing its trailer")
	}
	directoryStart := uint64(binary.LittleEndian.Uint32(data[8:]))
	zoneCount := uint64(binary.LittleEndian.Uint16(data[12:]))
	streamEnd := uint64(binary.LittleEndian.Uint32(data[16:]))
	documentID := int(binary.LittleEndian.Uint16(data[22:]))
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
	deck := &ppt2Deck{data: data, zones: make([]ppt2Zone, int(zoneCount))}
	for id := range deck.zones {
		entry := int(directoryStart) + id*ppt2ZoneEntrySize
		length := uint64(binary.LittleEndian.Uint32(data[entry:])) & 0x7fffffff
		start := uint64(binary.LittleEndian.Uint32(data[entry+4:]))
		if length == 0 {
			continue
		}
		if start < directoryEnd || start > end || length > end-start {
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

func (d *ppt2Deck) elements(ref ppt2SlideRef, originX, originY float64, frameCount int, master bool) ([]Element, error) {
	frames := []byte(nil)
	if ref.frameID != 0xffff {
		var ok bool
		frames, ok = d.zone(ref.frameID)
		if !ok {
			return nil, malformed("missing PowerPoint 2.0 frame zone %d", ref.frameID)
		}
	}
	if ref.textID == 0xffff {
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
	if frameCount > len(frames)/ppt2FrameRecordSize {
		return nil, malformed("PowerPoint 2.0 slide %d declares %d frames but stores %d", ref.id, frameCount, len(frames)/ppt2FrameRecordSize)
	}
	count := frameCount
	if count > ppt2MaxFrames {
		return nil, fmt.Errorf("%w: PowerPoint 2.0 frame zone exceeds limit", ErrUnsupportedLayout)
	}
	var texts []string
	if ref.textID >= 0 {
		var err error
		texts, err = d.textBlocks(ref.textID)
		if err != nil {
			return nil, err
		}
	}
	elements := make([]Element, 0, count)
	textIndex := 0
	for i := 0; i < count; i++ {
		record := frames[i*ppt2FrameRecordSize : (i+1)*ppt2FrameRecordSize]
		top := float64(int16(binary.LittleEndian.Uint16(record[0:]))) / 8
		left := float64(int16(binary.LittleEndian.Uint16(record[2:]))) / 8
		bottom := float64(int16(binary.LittleEndian.Uint16(record[4:]))) / 8
		right := float64(int16(binary.LittleEndian.Uint16(record[6:]))) / 8
		kind := record[8]
		box := slidegeom.Rect{X: left - originX, Y: top - originY, W: right - left, H: bottom - top}
		if kind == 0 {
			box.W, box.H = max(box.W, minLineExtent), max(box.H, minLineExtent)
		}
		if box.W <= 0 || box.H <= 0 {
			return nil, malformed("PowerPoint 2.0 frame %d has invalid bounds", i)
		}
		paintFlags := record[10]
		style := ShapeStyle{Stroke: 0, Fill: 0xffffff, StrokeWidth: 1}
		style.Filled = paintFlags&0x01 != 0 || paintFlags&0x08 != 0
		style.Stroked = paintFlags&0x02 != 0
		style.Fill = ppt2Color(record[13])
		if record[17] > 1 && paintFlags&0x01 != 0 {
			// PowerPoint 2.0 patterns are 8×8 monochrome masks. Keep their
			// vector fill visible by using the mask's neutral tone until the
			// bitmap pattern painter is available.
			style.Fill = ppt2AverageColor(ppt2Color(record[13]), ppt2Color(record[15]))
		}
		if paintFlags&0x08 != 0 && paintFlags&0x01 == 0 {
			style.Fill = ppt2Color(record[15])
		}
		style.Stroke = ppt2Color(record[12])
		if record[16] > 10 {
			return nil, fmt.Errorf("%w: PowerPoint 2.0 line style %d", ErrUnsupportedLayout, record[16])
		}
		if record[16] > 0 {
			style.StrokeWidth = []float64{0, 1, 2, 4, 8, 12, 16, 3, 4, 4, 6}[record[16]]
		}
		item := Element{Width: box.W, Height: box.H, Transform: slidegeom.Shape(box, 0, right < left, bottom < top), Style: style}
		switch kind {
		case 0:
			item.Kind = Line
			item.Paths = []slidegeom.Path{{Segments: []slidegeom.Segment{
				{Op: slidegeom.MoveTo, Points: [3]slidegeom.Point{slidegeom.Point{X: 0, Y: 0}}},
				{Op: slidegeom.LineTo, Points: [3]slidegeom.Point{slidegeom.Point{X: box.W, Y: box.H}}},
			}}}
		case 1:
			item.Kind = Rectangle
		case 2, 3:
			item.Kind = shapeTextBox
			if textIndex < len(texts) && texts[textIndex] != "" {
				text := texts[textIndex]
				item.Text = text
				item.TextBox = &TextBox{AllowOverflow: true, Paragraphs: []TextParagraph{{Text: text, FontSize: 18}}}
			}
			textIndex++
		default:
			return nil, fmt.Errorf("%w: PowerPoint 2.0 frame type %d", ErrUnsupportedLayout, kind)
		}
		if item.Kind != shapeTextBox && !item.Style.Filled && !item.Style.Stroked {
			continue
		}
		elements = append(elements, item)
	}
	if !master {
		var unmatched []string
		for _, text := range texts[textIndex:] {
			if text != "" {
				unmatched = append(unmatched, text)
			}
		}
		if len(unmatched) != 0 {
			text := strings.Join(unmatched, "\n\n")
			elements = append(elements, Element{
				Text: text, TextBox: &TextBox{AllowOverflow: true, Paragraphs: []TextParagraph{{Text: text, FontSize: 18}}},
				Kind: shapeTextBox, Width: max(36, d.width-72), Height: max(36, d.height-72),
				Transform: slidegeom.Translate(36, 36),
			})
		}
	}
	return elements, nil
}

func ppt2Color(index byte) uint32 {
	// PowerPoint 2.0 stores scheme indices in frames. Until a slide scheme is
	// available, map the two invariant palette entries and use black otherwise.
	if index == 4 {
		return 0xffffff
	}
	return 0
}

func ppt2AverageColor(a, b uint32) uint32 {
	red := (((a >> 16) & 0xff) + ((b >> 16) & 0xff)) / 2
	green := (((a >> 8) & 0xff) + ((b >> 8) & 0xff)) / 2
	blue := ((a & 0xff) + (b & 0xff)) / 2
	return red<<16 | green<<8 | blue
}

func (d *ppt2Deck) textBlocks(zoneID int) ([]string, error) {
	data, ok := d.zone(zoneID)
	if !ok {
		return nil, malformed("missing PowerPoint 2.0 text zone %d", zoneID)
	}
	if len(data) > ppt2MaxTextBytes {
		return nil, fmt.Errorf("%w: PowerPoint 2.0 text zone exceeds limit", ErrUnsupportedLayout)
	}
	var blocks []string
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
		cursor += fontCount * 14
		if cursor+8 > len(data) {
			return nil, malformed("truncated PowerPoint 2.0 ruler header")
		}
		rulerCount := int(binary.LittleEndian.Uint16(data[cursor+6:]))
		cursor += 8
		if rulerCount > (len(data)-cursor)/6 {
			return nil, malformed("PowerPoint 2.0 ruler list exceeds text zone")
		}
		cursor += rulerCount * 6
		decoded, err := charmap.Windows1252.NewDecoder().Bytes(raw)
		if err != nil {
			return nil, fmt.Errorf("decode PowerPoint 2.0 text: %w", err)
		}
		text := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(string(decoded), "\r\n", "\n"), "\r", "\n"))
		blocks = append(blocks, text)
		if cursor <= offset {
			return nil, malformed("PowerPoint 2.0 text zone did not advance")
		}
		offset = cursor
	}
	return blocks, nil
}
