package legacyppt

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"strings"
	"unicode"

	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/text/encoding/charmap"
)

const (
	ppt4Magic         = "\xed\xde\xad\x0b"
	ppt4Directory     = 0x1748
	ppt4DirectoryItem = 8
	ppt4HeaderSize    = 0x84
	ppt4MaxZones      = 8192
	ppt4MaxTextBytes  = 4096
	ppt4MaxTextBlocks = 100_000
	ppt4BlocksPerPage = 4
)

var ppt4TextPrefix = []byte{0x00, 0xff, 0xff, 0x64, 0, 0, 0, 0, 0}

// readPowerPoint4 extracts printable ANSI text from the undocumented PP40
// memory image. Windows PP40 files are not MS-PPT record streams: the stream
// starts with a fixed header, an eight-byte zone directory and a sequence of
// in-memory slide zones. The recovered text-run signature is described in the
// public reverse-engineering notes cited in docs/docker-build.md.
//
// PowerPoint 4 did not record enough stable geometry in the recovered public
// format description to reproduce every drawing safely. This first renderer
// retains all recovered text in reading order on printable slide pages. It
// deliberately avoids guessing at drawing coordinates or rasterizing content.
func readPowerPoint4(ctx context.Context, stream []byte) ([]Slide, error) {
	if len(stream) < ppt4HeaderSize || string(stream[:4]) != ppt4Magic || binary.LittleEndian.Uint32(stream[4:8]) != 4 {
		return nil, malformed("invalid PowerPoint 4.0 PP40 header")
	}
	zoneCount := int(binary.LittleEndian.Uint16(stream[12:14]))
	streamSize := int(binary.LittleEndian.Uint32(stream[16:20]))
	if zoneCount <= 0 || zoneCount > ppt4MaxZones {
		return nil, malformed("invalid PowerPoint 4.0 zone count %d", zoneCount)
	}
	directoryBytes := zoneCount * ppt4DirectoryItem
	textStart := ppt4Directory + directoryBytes
	if textStart < ppt4Directory || textStart > len(stream) || streamSize < textStart || streamSize > len(stream) {
		return nil, malformed("PowerPoint 4.0 zone directory exceeds PP40 stream")
	}
	blocks, err := ppt4TextBlocks(ctx, stream[:streamSize], textStart)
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
		text := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(string(decoded), "\r\n", "\n"), "\r", "\n"))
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
		if b == '\r' || b == '\n' || b == '\t' || b >= 0x20 {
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
