package legacyppt

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/text/encoding/charmap"
)

const (
	ppt4Magic          = "\xed\xde\xad\x0b"
	ppt4MacMagic       = "\x0b\xad\xde\xed"
	ppt4HeaderSize     = 24
	ppt4DirectoryItem  = 8
	ppt4MaxZones       = 8192
	ppt4MaxTextBytes   = 4096
	ppt4MaxTextBlocks  = 100_000
	ppt4BlocksPerPage  = 4
	ppt4ZoneLengthMask = 0x1fffffff
)

var ppt4TextPrefix = []byte{0x00, 0xff, 0xff, 0x64, 0, 0, 0, 0, 0}
var ppt4LineBreaks = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\v", "\n")

// readPowerPoint4 reads the PP40 memory-image stream stored inside the OLE
// compound file. It follows the zone directory and the document's slide list,
// then decodes the slide text and its saved text rectangles. Unsupported
// artwork still needs explicit format support.
func readPowerPoint4(ctx context.Context, stream []byte) ([]Slide, error) {
	return readPowerPoint34(ctx, stream, 4)
}

// PowerPoint 3.0 stores this graph as a flat stream; PowerPoint 4.0 wraps the
// same layout in the PP40 stream of an OLE compound file.
func readPowerPoint34(ctx context.Context, stream []byte, version uint32) ([]Slide, error) {
	parsed, err := parsePowerPoint34Stream(stream, version)
	if err != nil {
		return nil, err
	}
	if slides, ok := ppt4DocumentSlides(ctx, stream, parsed); ok {
		return slides, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if parsed.order == binary.BigEndian {
		return nil, fmt.Errorf("%w: could not resolve the Macintosh PowerPoint slide graph", ErrUnsupportedLayout)
	}
	blocks, err := ppt4TextBlocks(ctx, stream[:parsed.end], parsed.dataStart)
	if err != nil {
		return nil, err
	}
	if len(blocks) == 0 {
		return nil, fmt.Errorf("%w: PowerPoint 4.0 contains no readable text blocks", ErrUnsupportedLayout)
	}

	const width, height = 720.0, 540.0 // PowerPoint's standard 10 x 7.5 inch page.
	slides := make([]Slide, 0, (len(blocks)+ppt4BlocksPerPage-1)/ppt4BlocksPerPage)
	for start := 0; start < len(blocks); start += ppt4BlocksPerPage {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		end := min(start+ppt4BlocksPerPage, len(blocks))
		paragraphs := make([]TextParagraph, 0, end-start)
		var text strings.Builder
		for _, block := range blocks[start:end] {
			if text.Len() != 0 {
				text.WriteString("\n\n")
			}
			text.WriteString(block)
			paragraphs = append(paragraphs, TextParagraph{Text: block, FontSize: 18})
		}
		box := &TextBox{Grow: true, AllowOverflow: true, Paragraphs: paragraphs}
		slide := Slide{
			Number: len(slides) + 1,
			Width:  width,
			Height: height,
			Elements: []Element{{
				Text:      text.String(),
				TextBox:   box,
				Kind:      shapeTextBox,
				Width:     width - 72,
				Height:    height - 72,
				Transform: slidegeom.Translate(36, 36),
			}},
		}
		slides = append(slides, slide)
	}
	return slides, nil
}

// ppt4DocumentSlides follows the document zone to the linked slide list and
// each slide's text zone. It avoids treating master text and unrelated strings
// in the PP40 heap as slide content. The older whole-stream text recovery is
// retained for damaged presentations whose zone graph cannot be followed.
func ppt4DocumentSlides(ctx context.Context, stream []byte, file ppt4Stream) ([]Slide, bool) {
	zone := func(id uint32) []byte {
		if uint64(id) >= uint64(len(file.zones)) {
			return nil
		}
		z := file.zones[id]
		if z.length == 0 || z.start > file.end || z.length > file.end-z.start {
			return nil
		}
		return stream[z.start : z.start+z.length]
	}
	readU16 := func(data []byte, offset int) uint16 {
		if offset < 0 || offset+2 > len(data) {
			return 0
		}
		return file.order.Uint16(data[offset : offset+2])
	}
	readU32 := func(data []byte, offset int) uint32 {
		if offset < 0 || offset+4 > len(data) {
			return 0
		}
		return file.order.Uint32(data[offset : offset+4])
	}

	document := zone(uint32(file.docZoneID))
	if len(document) < 106 {
		return nil, false
	}
	pageLeft := float64(int16(readU16(document, 8))) / 8
	pageTop := float64(int16(readU16(document, 10))) / 8
	pageRight := float64(int16(readU16(document, 12))) / 8
	pageBottom := float64(int16(readU16(document, 14))) / 8
	mac := file.order == binary.BigEndian
	if mac {
		pageLeft, pageTop = pageTop, pageLeft
		pageRight, pageBottom = pageBottom, pageRight
	}
	width, height := math.Abs(pageRight-pageLeft), math.Abs(pageBottom-pageTop)
	if width < 36 || width > 3000 || height < 36 || height > 3000 {
		return nil, false
	}
	rootID := readU32(document, 34)
	root := zone(rootID)
	if len(root) < 10 {
		return nil, false
	}
	listID := readU32(root, 6)
	list := zone(listID)
	if len(list) < 16 {
		return nil, false
	}
	count := int(readU16(list, 0))
	if count <= 0 || count > 4096 || 16+count*16 > len(list) {
		return nil, false
	}

	schemeTable := zone(readU32(document, 82))
	version := readU32(stream, 4)
	fonts := ppt4Fonts(zone(readU32(document, 98)), zone, file.order, version)
	rulers := ppt4Rulers(zone(readU32(document, 78)), zone, file.order, version)
	menu := zone(readU32(document, 86))
	var userColors []byte
	if len(menu) >= 48 {
		userColors = ppt4UserColors(zone(readU32(menu, 4)), file.order)
	}
	pictureMain := zone(readU32(document, 74))
	var pictureTable []byte
	if tableID := readU32(pictureMain, 0); len(pictureMain) == 16 && tableID != 0 {
		pictureTable = zone(tableID)
	}
	picture := ppt4PictureReader(ctx, pictureTable, zone, file.order, version)
	originX, originY := -math.Min(pageLeft, pageRight), -math.Min(pageTop, pageBottom)
	var master []Element
	var masterPalette []byte
	if masterID := readU32(document, 42); masterID != 0 && masterID != rootID {
		masterRecord := zone(masterID)
		if len(masterRecord) >= 32 {
			masterContent := zone(readU32(masterRecord, 8))
			if len(masterContent) >= 38 {
				masterPalette = ppt4SlideColors(schemeTable, readU16(masterContent, 20), zone, userColors, file.order, version)
				text := zone(readU32(masterContent, 0))
				blocks, _, err := ppt4StructuredTextBlocks(ctx, text, originX, originY, masterPalette, fonts, rulers, file.order)
				if err != nil {
					return nil, false
				}
				placeholders := [2]uint16{readU16(masterContent, 14), readU16(masterContent, 16)}
				master = ppt4FrameAndTextElements(zone(readU32(masterContent, 4)), zone(readU32(masterContent, 30)), zone(readU32(masterContent, 34)),
					blocks, originX, originY, masterPalette, file.order, version, picture, &placeholders)
			}
		}
	}
	slides := make([]Slide, 0, count)
	for index := 0; index < count; index++ {
		if err := ctx.Err(); err != nil {
			return nil, false
		}
		slideID := readU32(list, 16+index*16+12)
		slideRecord := zone(slideID)
		if len(slideRecord) < 32 {
			return nil, false
		}
		contentID := readU32(slideRecord, 8)
		content := zone(contentID)
		if len(content) < 38 {
			return nil, false
		}
		textID := readU32(content, 0)
		frameID := readU32(content, 4)
		textZone := zone(textID)
		frameZone := zone(frameID)
		colorScheme := ppt4SlideColors(schemeTable, readU16(content, 20), zone, userColors, file.order, version)
		showMaster, inheritScheme := content[18]&1 != 0, content[18]&2 != 0
		if mac {
			showMaster, inheritScheme = content[18]&0x80 != 0, content[18]&0x40 != 0
		}
		if inheritScheme && len(masterPalette) != 0 {
			colorScheme = masterPalette
		}
		blocks := []ppt4TextBlock(nil)
		structured := false
		var err error
		if len(textZone) > 0 {
			blocks, structured, err = ppt4StructuredTextBlocks(ctx, textZone, originX, originY, colorScheme, fonts, rulers, file.order)
			if err != nil {
				return nil, false
			}
		}
		page := Slide{Number: index + 1, Width: width, Height: height}
		if showMaster {
			page.MasterElements = master
		}
		if color, ok := ppt4PaletteColor(colorScheme, 0); ok {
			page.Background = &Background{Color: color}
		}
		formats := zone(readU32(content, 30))
		page.Elements = ppt4FrameAndTextElements(frameZone, formats, zone(readU32(content, 34)), blocks, originX, originY, colorScheme, file.order, version, picture, nil)
		if mac && (textID != 0 && len(textZone) < 14 || !structured && len(textZone) > 14) {
			return nil, false
		}
		if !mac && !structured {
			fallback, fallbackErr := ppt4TextBlocks(ctx, textZone, 0)
			if fallbackErr != nil {
				return nil, false
			}
			if text := strings.Join(fallback, "\n\n"); text != "" {
				page.Elements = append(page.Elements, ppt4TextElement(ppt4TextBlock{
					Text: text, Bounds: ppt4TextBox{left: 36, top: 36, width: width - 72, height: height - 72},
				}))
			}
		}
		slides = append(slides, page)
	}
	return slides, true
}

// ppt4StructuredTextBlocks follows the 3.x/4.x text-zone block grammar. Empty
// blocks are retained while decoding because they delimit records and carry
// their own saved text rectangle even when there is no visible text.
type ppt4TextBlock struct {
	Text       string
	Bounds     ppt4TextBox
	Paragraphs []TextParagraph
	noWrap     bool
	anchor     uint32
}

type ppt4CharacterStyle struct {
	count  uint32
	size   float64
	color  TextColor
	shadow bool
	font   ppt4Font
}

type ppt4ParagraphStyle struct {
	count       uint32
	alignment   uint16
	lineSpacing int16
	before      int16
	after       int16
	left, first float64
	tabs        []TextTabStop
	bullet      rune
	bulletSize  int16
	bulletColor TextColor
}

func ppt4StructuredTextBlocks(ctx context.Context, zone []byte, originX, originY float64, colorScheme []byte, fonts []ppt4Font, rulers map[uint16]ppt4Ruler, order binary.ByteOrder) ([]ppt4TextBlock, bool, error) {
	const (
		maxBlocks    = 512
		maxTextBytes = 128 << 10
	)
	firstBlockOffset, preambleSize, boundsOffset := 12, 60, 10
	rulerOffset := 2 // The Windows parser includes the preceding two bytes in each block.
	codepage := charmap.Windows1252
	mac := order == binary.BigEndian
	if mac {
		firstBlockOffset, preambleSize, boundsOffset = 14, 58, 8
		rulerOffset = 0
		codepage = charmap.Macintosh
	}
	if len(zone) < firstBlockOffset+preambleSize {
		return nil, false, nil
	}
	blocks := make([]ppt4TextBlock, 0, 8)
	for offset := firstBlockOffset; offset+preambleSize <= len(zone); {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		length := uint64(order.Uint32(zone[offset+preambleSize-4 : offset+preambleSize]))
		if length > maxTextBytes || length > uint64(len(zone)-offset-preambleSize) {
			return nil, false, nil
		}
		textEnd := offset + preambleSize + int(length)
		next := textEnd + int(length&1)
		if next > len(zone) {
			return nil, false, nil
		}
		var characterStyles []ppt4CharacterStyle
		var paragraphStyles []ppt4ParagraphStyle
		ruler := rulers[order.Uint16(zone[offset+rulerOffset:])]
		for list := 0; list < 2; list++ {
			if next+12 > len(zone) {
				return nil, false, nil
			}
			header := zone[next : next+12]
			kind := order.Uint16(header)
			stride := uint64(order.Uint16(header[6:8]))
			count := uint64(order.Uint32(header[8:12]))
			wantKind, minStride := uint16(12), uint64(16)
			if list == 1 {
				wantKind, minStride = 24, 28
			}
			if kind != wantKind || stride < minStride || stride > 128 || count > 8192 {
				return nil, false, nil
			}
			extent := stride * count
			if !mac && list == 1 && count > 0 {
				extent -= 2
			}
			if extent > uint64(len(zone)-next-12) {
				return nil, false, nil
			}
			for index := uint64(0); index < count; index++ {
				start := next + 12 + int(index*stride)
				record := zone[start : start+min(int(stride), int(extent-index*stride))]
				if list == 0 {
					characterStyles = append(characterStyles, ppt4CharacterStyleFromRecord(record, colorScheme, fonts, order))
					continue
				}
				paragraphStyles = append(paragraphStyles, ruler.paragraph(record, colorScheme, fonts, order, codepage))
			}
			next += 12 + int(extent)
		}
		decoded, err := codepage.NewDecoder().Bytes(zone[offset+preambleSize : textEnd])
		if err != nil {
			return nil, false, fmt.Errorf("decode PowerPoint 4.0 text block: %w", err)
		}
		text := strings.TrimSpace(ppt4LineBreaks.Replace(string(decoded)))
		left := float64(int16(order.Uint16(zone[offset+boundsOffset:]))) / 8
		top := float64(int16(order.Uint16(zone[offset+boundsOffset+2:]))) / 8
		right := float64(int16(order.Uint16(zone[offset+boundsOffset+4:]))) / 8
		bottom := float64(int16(order.Uint16(zone[offset+boundsOffset+6:]))) / 8
		if mac {
			left, top = top, left
			right, bottom = bottom, right
		}
		boxWidth, boxHeight := math.Abs(right-left), math.Abs(bottom-top)
		// Empty placeholders can have zero area and still occupy a referenced text slot.
		if boxWidth > 3000 || boxHeight > 3000 || (length > 0 && (boxWidth == 0 || boxHeight == 0)) {
			return nil, false, nil
		}
		paragraphs := ppt4TextParagraphs(zone[offset+preambleSize:textEnd], text, characterStyles, paragraphStyles, codepage)
		flags := zone[offset+rulerOffset+2]
		wrap, anchor := flags&2 != 0, uint32(flags>>6)
		if mac {
			wrap, anchor = flags&0x40 != 0, uint32(flags&3)
		}
		if anchor > 2 {
			anchor = 0
		}
		blocks = append(blocks, ppt4TextBlock{
			Text: text, Bounds: ppt4TextBox{left: originX + math.Min(left, right), top: originY + math.Min(top, bottom), width: boxWidth, height: boxHeight},
			Paragraphs: paragraphs,
			noWrap:     !wrap,
			anchor:     anchor,
		})
		if len(blocks) > maxBlocks {
			return nil, false, fmt.Errorf("%w: PowerPoint 4.0 text block budget exceeded", ErrUnsupportedLayout)
		}
		if next <= offset {
			return nil, false, nil
		}
		offset = next
	}
	if len(blocks) == 0 {
		return nil, false, nil
	}
	return blocks, true, nil
}

type ppt4TextBox struct {
	left, top, width, height float64
}

func ppt4CharacterStyleFromRecord(record, colorScheme []byte, fonts []ppt4Font, order binary.ByteOrder) ppt4CharacterStyle {
	if len(record) < 14 {
		return ppt4CharacterStyle{}
	}
	fontSize := order.Uint16(record[6:8])
	flags := order.Uint16(record[8:10])
	style := ppt4CharacterStyle{
		count: order.Uint32(record), size: float64(fontSize),
		shadow: flags&0x10 != 0,
	}
	if id := int(order.Uint16(record[4:6])); id < len(fonts) {
		style.font = fonts[id]
	}
	style.font.style |= flags & 3
	rgb, ok := ppt4PaletteColor(colorScheme, order.Uint16(record[10:12]))
	style.color = TextColor{RGB: rgb, Set: ok}
	if fontSize > 4000 {
		style.size = 0
	}
	return style
}

func ppt4TextParagraphs(raw []byte, text string, characters []ppt4CharacterStyle, styles []ppt4ParagraphStyle, codepage *charmap.Charmap) []TextParagraph {
	var characterCount uint64
	for _, character := range characters {
		characterCount += uint64(character.count)
	}
	if characterCount != uint64(len(raw)) {
		characters = nil
	}
	if len(styles) > 0 {
		var total uint64
		for _, style := range styles {
			total += uint64(style.count)
		}
		if total == uint64(len(raw)) {
			paragraphs := make([]TextParagraph, 0, len(styles))
			charStart := uint64(0)
			styleIndex := 0
			runStart := uint64(0)
			for _, style := range styles {
				charEnd := charStart + uint64(style.count)
				if charEnd > uint64(len(raw)) {
					return nil
				}
				paragraphRaw := bytes.TrimRight(raw[charStart:charEnd], "\r\n")
				paragraphText, offsets := ppt4DecodeParagraph(paragraphRaw, codepage)
				paragraph := TextParagraph{Text: paragraphText, FontSize: 18}
				if style.alignment <= AlignJustify {
					paragraph.Alignment = style.alignment
				}
				paragraph.LineSpacing, paragraph.Before, paragraph.After = style.lineSpacing, style.before, style.after
				paragraph.LeftMargin, paragraph.FirstMargin = style.left, style.first
				paragraph.TabStops = style.tabs
				paragraph.Bullet, paragraph.BulletSize, paragraph.BulletColor = style.bullet, style.bulletSize, style.bulletColor
				// The character runs cover the entire block, including each
				// paragraph terminator. Keep the cursor across paragraphs.
				for styleIndex < len(characters) && runStart < charEnd {
					character := characters[styleIndex]
					runEnd := runStart + uint64(character.count)
					if runEnd > charStart {
						if runStart <= charStart {
							if character.size > 0 {
								paragraph.FontSize = character.size
							}
							paragraph.FontFamily, paragraph.FontStyle = character.font.name, character.font.style
						}
						start := max(runStart, charStart) - charStart
						end := min(runEnd, charEnd) - charStart
						end = min(end, uint64(len(paragraphRaw)))
						if end > start && offsets[end] > offsets[start] {
							paragraph.Runs = append(paragraph.Runs, TextRun{
								End: offsets[end], Size: character.size, FontFamily: character.font.name, FontStyle: character.font.style,
								Color: character.color, Shadow: character.shadow,
							})
						}
					}
					if runEnd > charEnd {
						break
					}
					styleIndex++
					runStart = runEnd
				}
				if len(paragraph.Runs) == 1 && paragraph.Runs[0].End == len(paragraphText) &&
					!paragraph.Runs[0].Color.Set && !paragraph.Runs[0].Shadow &&
					paragraph.Runs[0].FontFamily == paragraph.FontFamily && paragraph.Runs[0].FontStyle == paragraph.FontStyle &&
					(paragraph.Runs[0].Size == 0 || paragraph.Runs[0].Size == paragraph.FontSize) {
					paragraph.Runs = nil
				}
				paragraphs = append(paragraphs, paragraph)
				charStart = charEnd
			}
			joined := strings.Join(func() []string {
				lines := make([]string, len(paragraphs))
				for i := range paragraphs {
					lines[i] = paragraphs[i].Text
				}
				return lines
			}(), "\n")
			if strings.TrimSpace(joined) == text {
				return paragraphs
			}
		}
	}
	paragraphs := make([]TextParagraph, 0, strings.Count(text, "\n")+1)
	fontSize := float64(18)
	var character ppt4CharacterStyle
	if len(characters) == 1 {
		character = characters[0]
		if character.size > 0 {
			fontSize = character.size
		}
	}
	for _, paragraph := range strings.Split(text, "\n") {
		paragraphs = append(paragraphs, TextParagraph{
			Text: paragraph, FontSize: fontSize, FontFamily: character.font.name, FontStyle: character.font.style,
			Color: character.color, Shadow: character.shadow,
		})
	}
	return paragraphs
}

// Character run positions count the original single-byte encoding. Keep
// their offsets aligned with the normalized UTF-8 text.
func ppt4DecodeParagraph(raw []byte, codepage *charmap.Charmap) (string, []int) {
	var text strings.Builder
	text.Grow(len(raw))
	offsets := make([]int, len(raw)+1)
	for i, b := range raw {
		switch b {
		case '\r', '\v':
			text.WriteByte('\n')
		case '\n':
			if i == 0 || raw[i-1] != '\r' {
				text.WriteByte('\n')
			}
		default:
			text.WriteRune(codepage.DecodeByte(b))
		}
		offsets[i+1] = text.Len()
	}
	return text.String(), offsets
}

func ppt4TextElement(block ppt4TextBlock) Element {
	paragraphs := block.Paragraphs
	if len(paragraphs) == 0 {
		paragraphs = ppt4TextParagraphs(nil, block.Text, nil, nil, charmap.Windows1252)
	}
	return Element{
		Text: block.Text, TextBox: &TextBox{AllowOverflow: true, NoWrap: block.noWrap, Anchor: block.anchor, Paragraphs: paragraphs},
		Kind: shapeTextBox, Width: block.Bounds.width, Height: block.Bounds.height,
		Transform: slidegeom.Translate(block.Bounds.left, block.Bounds.top),
	}
}

type ppt4Zone struct {
	start  int
	length int
}

type ppt4Stream struct {
	order     binary.ByteOrder
	zones     []ppt4Zone
	docZoneID int
	dataStart int
	end       int
}

// parsePowerPoint4Stream reads the PP40 zone-directory header. The directory
// offset is a header value; it is not a fixed offset in the stream.
func parsePowerPoint4Stream(stream []byte) (ppt4Stream, error) {
	return parsePowerPoint34Stream(stream, 4)
}

func parsePowerPoint34Stream(stream []byte, version uint32) (ppt4Stream, error) {
	var order binary.ByteOrder = binary.LittleEndian
	if len(stream) >= 4 && string(stream[:4]) == ppt4MacMagic {
		order = binary.BigEndian
	}
	if len(stream) < ppt4HeaderSize || (string(stream[:4]) != ppt4Magic && string(stream[:4]) != ppt4MacMagic) ||
		order.Uint32(stream[4:8]) != version {
		return ppt4Stream{}, malformed("invalid PowerPoint %d zone-stream header", version)
	}
	directoryStart := uint64(order.Uint32(stream[8:12]))
	zoneCount := uint64(order.Uint16(stream[12:14]))
	streamEnd := uint64(order.Uint32(stream[16:20]))
	docZoneID := int(order.Uint16(stream[22:24]))
	if zoneCount == 0 || zoneCount > ppt4MaxZones {
		return ppt4Stream{}, malformed("invalid PowerPoint %d zone count %d", version, zoneCount)
	}
	directoryEnd := directoryStart + zoneCount*uint64(ppt4DirectoryItem)
	if directoryStart < ppt4HeaderSize || directoryEnd < directoryStart || directoryEnd > uint64(len(stream)) {
		return ppt4Stream{}, malformed("PowerPoint %d zone directory exceeds stream", version)
	}
	if docZoneID < 0 || uint64(docZoneID) >= zoneCount {
		return ppt4Stream{}, malformed("PowerPoint %d document zone id %d is outside the zone directory", version, docZoneID)
	}
	end := len(stream)
	if streamEnd >= directoryEnd && streamEnd <= uint64(len(stream)) {
		end = int(streamEnd)
	}
	parsed := ppt4Stream{
		order:     order,
		zones:     make([]ppt4Zone, int(zoneCount)),
		docZoneID: docZoneID,
		dataStart: int(directoryEnd),
		end:       end,
	}
	for i := range parsed.zones {
		entry := int(directoryStart) + i*ppt4DirectoryItem
		rawLength := order.Uint32(stream[entry : entry+4])
		start := uint64(order.Uint32(stream[entry+4 : entry+8]))
		length := uint64(rawLength & ppt4ZoneLengthMask)
		zone := ppt4Zone{}
		if length > 0 && start >= ppt4HeaderSize && start < uint64(end) {
			if length > uint64(end)-start {
				length = uint64(end) - start
			}
			zone.start = int(start)
			zone.length = int(length)
		}
		parsed.zones[i] = zone
	}
	return parsed, nil
}

func ppt4TextBlocks(ctx context.Context, stream []byte, start int) ([]string, error) {
	blocks := make([]string, 0, 128)
	for offset := start; offset+27 <= len(stream); {
		if offset&0x3fff == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if !bytes.Equal(stream[offset:offset+len(ppt4TextPrefix)], ppt4TextPrefix) ||
			!bytes.Equal(stream[offset+19:offset+23], []byte{0, 0, 1, 0}) {
			offset++
			continue
		}
		length := int(binary.LittleEndian.Uint16(stream[offset+23 : offset+25]))
		if length <= 0 || length > ppt4MaxTextBytes || stream[offset+25] != 0 || stream[offset+26] != 0 || offset+27+length > len(stream) {
			offset++
			continue
		}
		raw := stream[offset+27 : offset+27+length]
		if !ppt4PrintableText(raw) {
			offset++
			continue
		}
		decoded, err := charmap.Windows1252.NewDecoder().Bytes(raw)
		if err != nil {
			return nil, fmt.Errorf("decode PowerPoint 4.0 text: %w", err)
		}
		text := strings.TrimSpace(ppt4LineBreaks.Replace(string(decoded)))
		if text != "" {
			blocks = append(blocks, text)
			if len(blocks) > ppt4MaxTextBlocks {
				return nil, fmt.Errorf("%w: PowerPoint 4.0 text block budget exceeded", ErrUnsupportedLayout)
			}
		}
		offset += 27 + length
	}
	return blocks, nil
}

func ppt4PrintableText(raw []byte) bool {
	var visible int
	for _, b := range raw {
		if b == '\r' || b == '\n' || b == '\v' || b == '\t' || b >= 0x20 {
			visible++
			continue
		}
		return false
	}
	if visible == 0 {
		return false
	}
	decoded, err := charmap.Windows1252.NewDecoder().Bytes(raw)
	if err != nil {
		return false
	}
	for _, r := range string(decoded) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return true
		}
	}
	return false
}
