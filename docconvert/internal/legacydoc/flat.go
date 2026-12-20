package legacydoc

import (
	"context"
	"encoding/binary"
	"fmt"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"
)

const (
	flatWordHeaderSize = 0x180
	flatWord1Signature = 0xa59b
	flatWord2Signature = 0xa5db
)

// Word for Windows 1/2 stored the FIB and text in a flat file. See
// https://old-file-viewer.bobpritchett.com/docs/microsoft-word-windows2-format.
func readFlatWord(ctx context.Context, data []byte, filename string) ([]Section, error) {
	le := binary.LittleEndian
	if len(data) < flatWordHeaderSize {
		return nil, fmt.Errorf("%w: truncated flat Word header", extraction.ErrMalformedDocument)
	}
	version, clxSlot := uint16(45), 0x11e
	if le.Uint16(data) == flatWord1Signature {
		version, clxSlot = 33, 0x112
	}
	if got := le.Uint16(data[2:]); got != version {
		return nil, fmt.Errorf("%w: flat Word FIB version %d", ErrUnsupportedLayout, got)
	}
	flags := le.Uint16(data[fibFlags:])
	if flags&flagEncrypt != 0 {
		return nil, fmt.Errorf("%w: password-protected Word document", extraction.ErrEncrypted)
	}
	first, last := le.Uint32(data[fib6FcMin:]), le.Uint32(data[fib6FcMac:])
	count := le.Uint32(data[fib6CcpText:])
	footnotes, headers := le.Uint32(data[fib6CcpFtn:]), le.Uint32(data[fib6CcpHdd:])
	storyEnd := uint64(count)
	if headers > 0 {
		storyEnd += uint64(footnotes) + uint64(headers)
	} else {
		footnotes = 0
	}
	if first < flatWordHeaderSize || last < first || uint64(last) > uint64(len(data)) || storyEnd > 16<<20 {
		return nil, fmt.Errorf("%w: invalid flat Word text bounds", extraction.ErrMalformedDocument)
	}
	doc := document{filename: printableFileBase(filename), stream: data, word6: true, flatWord1: version == 33,
		word6Text: oldTextEncoding{codePage: word6LocaleEncoding(le.Uint16(data[fib6Lid:]))}}
	if flags&flagComplex != 0 {
		offset := le.Uint32(data[clxSlot:])
		length := uint32(le.Uint16(data[clxSlot+4:]))
		if uint64(offset)+uint64(length) > uint64(len(data)) || offset < flatWordHeaderSize {
			return nil, fmt.Errorf("%w: invalid flat Word CLX bounds", extraction.ErrMalformedDocument)
		}
		pieces, err := flatWordPieces(data[offset : offset+length])
		if err != nil {
			return nil, err
		}
		if pieces[0].cpStart != 0 || pieces[len(pieces)-1].cpEnd < int(storyEnd) {
			return nil, fmt.Errorf("%w: flat Word pieces do not cover printable stories", extraction.ErrMalformedDocument)
		}
		for _, piece := range pieces {
			if piece.fc < flatWordHeaderSize || uint64(piece.fc)+uint64(piece.cpEnd-piece.cpStart) > uint64(len(data)) {
				return nil, fmt.Errorf("%w: invalid flat Word piece bounds", extraction.ErrMalformedDocument)
			}
		}
		doc.pieces = pieces
	} else {
		if storyEnd > uint64(last-first) {
			return nil, fmt.Errorf("%w: flat Word stories exceed text stream", extraction.ErrMalformedDocument)
		}
		doc.pieces = []piece{{cpEnd: int(storyEnd), fc: int(first), compressed: true}}
	}
	if err := doc.readRegions(int(count), int(footnotes), int(headers), 0, 0, 0); err != nil {
		return nil, err
	}
	if err := doc.readFlatCharacters(data); err != nil {
		return nil, err
	}
	if err := doc.readFlatParagraphs(data); err != nil {
		return nil, err
	}
	dopSlot := 0x112
	if doc.flatWord1 {
		dopSlot = 0x106
	}
	dop, err := flatWordTable(data, dopSlot)
	if err != nil {
		return nil, err
	}
	doc.noteDop = dop
	ranges, err := flatWordSections(data, dop, int(count), doc.flatWord1)
	if err != nil {
		return nil, err
	}
	sections := make([]Section, 0, len(ranges))
	for i, span := range ranges {
		end := span.end
		if i+1 < len(ranges) {
			if end <= span.start || doc.text[end-1] != '\f' {
				return nil, fmt.Errorf("%w: missing early Word section mark", extraction.ErrMalformedDocument)
			}
			end-- // The next section starts the next page when its break calls for it.
		}
		page := span.page
		page.Blocks, err = doc.paragraphs(ctx, span.start, end, false, len(page.Columns) > 1)
		if err != nil {
			return nil, err
		}
		sections = append(sections, page)
	}
	if err := doc.readFlatWordHeaders(ctx, data, sections); err != nil {
		return nil, err
	}
	return sections, nil
}

func flatWordPieces(clx []byte) ([]piece, error) {
	for len(clx) >= 3 {
		kind := clx[0]
		length := int(binary.LittleEndian.Uint16(clx[1:3]))
		clx = clx[3:]
		if length > len(clx) {
			break
		}
		switch kind {
		case 1:
			clx = clx[length:]
		case 2:
			return parsePlcPcd(clx[:length], true)
		default:
			return nil, fmt.Errorf("%w: unexpected flat Word CLX block %d", extraction.ErrMalformedDocument, kind)
		}
	}
	return nil, fmt.Errorf("%w: missing flat Word piece table", extraction.ErrMalformedDocument)
}
