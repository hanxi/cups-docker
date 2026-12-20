// Adapted from HoLu-Labs/fuzzy_dirstat/pagination (MIT). See LICENSE-fuzzy-dirstat.

package legacydoc

// The Word binary format (MS-DOC). A .doc is a compound file whose
// WordDocument stream starts with the File Information Block (FIB). The
// document's characters live in that stream too, but not contiguously and
// not in one encoding: the piece table (the Clx, in the 0Table or 1Table
// stream) maps character positions (CPs) to file offsets (FCs), each piece
// either 8-bit Windows-1252 or UTF-16LE. The main document is the first
// ccpText characters; footnotes, headers, comments, endnotes and text boxes
// follow it in that order.
//
// Word 6 and Word 95 (nFib 101-104) have a shorter FIB with the same first
// 32 bytes, keep the Clx inside WordDocument itself, and store every piece
// in the document's legacy character set. Their non-fast-saved files
// have the text contiguous at fcMin.
//
// Special characters in the text are Word's own: 0x0D ends a paragraph,
// 0x07 ends a table cell and, on its own paragraph, a table row, 0x0C is a
// page or section break, 0x0B a line break, 0x13/0x14/0x15 delimit a field's
// code and result, and 0x01 is an inline picture. Whether a 0x07 ends a
// cell or a row is a paragraph property (sprmPFTtp); rowEnd looks it up
// through the paragraph-property pages (PAPX FKPs) so tables come back as
// rows of cells rather than a guess from the marks alone.

import (
	"context"
	"encoding/binary"
	"fmt"
	"image/color"
	"slices"
	"sort"
	"unicode/utf16"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb"
	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"
	"github.com/hanxi/cups-web/docconvert/internal/officebinary"
	"golang.org/x/text/encoding/charmap"
)

const (
	wIdent       = 0xA5EC
	wIdentWord6  = 0xA5DC
	wIdentFE     = 0xA697 // A697 through A699 identify Word 6/95 Far East variants.
	nFibWord6    = 101    // Word 6.0; Word 95 is 104
	nFibWord97   = 193
	fibFlags     = 0x0A
	flagComplex  = 1 << 2
	flagEncrypt  = 1 << 8
	flagWhichTbl = 1 << 9
	flagExtChar  = 1 << 12 // Word 6/95 stores one packed code unit per CP.
	flagObfusc   = 1 << 15

	// Word 97+ FIB offsets (FibRgLw97 and FibRgFcLcb97).
	fib97CcpText   = 0x4C
	fib97CcpFtn    = 0x50
	fib97CcpHdd    = 0x54
	fib97CcpAtn    = 0x5C
	fib97CcpEdn    = 0x60
	fib97CcpTxbx   = 0x64
	fib97FtnRef    = 0xAA
	fib97FtnText   = 0xB2
	fib97EdnRef    = 0x20A
	fib97EdnText   = 0x212
	fib97PlcfSed   = 0xCA
	fib97PlcfHdd   = 0xF2
	fib97Dop       = 0x192
	fib97BteChpx   = 0xFA
	fib97BtePapx   = 0x102
	fib97Fonts     = 0x112
	fib97Clx       = 0x1A2
	fib97PlfLst    = 0x2E2
	fib97PlfLfo    = 0x2EA
	fib97MinLength = 0x1AA

	// Word 6/95 FIB offsets.
	fib6Lid         = 0x06
	fib6Charset     = 0x14
	fib6FcMin       = 0x18
	fib6FcMac       = 0x1C
	fib6CcpText     = 0x34
	fib6CcpFtn      = 0x38
	fib6CcpHdd      = 0x3C
	fib6CcpMcr      = 0x40
	fib6CcpAtn      = 0x44
	fib6CcpEdn      = 0x48
	fib6Styles      = 0x60
	fib6FtnRef      = 0x68
	fib6FtnText     = 0x70
	fib6PlcfSed     = 0x88
	fib6PlcfHdd     = 0xB0
	fib6PlcfBteChpx = 0xB8
	fib6PlcfBtePapx = 0xC0
	fib6Fonts       = 0xD0
	fib6Dop         = 0x150
	fib6Clx         = 0x160
	fib6MinLength   = 0x168
	fib6EdnRef      = 0x1D2
	fib6EdnText     = 0x1DA

	// Paragraph sprms (Word 97+) that place a paragraph in a table
	// (sprmPFInTable, sprmPFInnerTableCell for a nested one), that mark a
	// table row end (sprmPFTtp, sprmPFInnerTtp), and that start the
	// paragraph on a new page (sprmPPageBreakBefore).
	sprmPPageBreakBefore = 0x2407
	sprmPFInTable        = 0x2416
	sprmPFTtp            = 0x2417
	sprmPFInnerTableCell = 0x244B
	sprmPFInnerTtp       = 0x244C
	// Sprms whose variable-length operand starts with a 2-byte size.
	sprmTDefTable10 = 0xD606
	sprmTDefTable   = 0xD608

	fkpSize = 512
)

// piece is one entry of the piece table: characters [cpStart, cpEnd) are at
// fc in the WordDocument stream, one byte each when compressed
// (Windows-1252) and two (UTF-16LE) otherwise.
type piece struct {
	cpStart, cpEnd int
	fc             int
	compressed     bool
}

// document is the parsed file: the text regions the renderer lays out, and
// what is needed to classify a cell mark.
type document struct {
	// Text stories retain their file CPs.
	text                    []rune
	filename                string
	ccpText, ccpFtn, ccpHdd int
	headerTable             []byte
	facingPages             bool
	notes                   map[int]*Note
	noteStories             []noteStory
	noteDop                 []byte
	noteVersion             uint16
	word6                   bool
	word6Text               oldTextEncoding

	stream  []byte // WordDocument
	data    []byte // Data stream with embedded pictures and paragraph properties
	bteChpx []byte
	pieces  []piece // sorted by cpStart
	// btePapx is the PlcfBtePapx: fcs (n+1) and page numbers (n) of the
	// paragraph-property FKPs. Nil when unavailable (Word 6/95, or a file
	// without one), in which case rowEnd reports !ok.
	bteFc                []uint32
	btePn                []uint32
	flatParagraphStyles  *[256]paraProps
	flatWord1            bool
	flatChpFc, flatChpPn []uint32

	floating    map[int]FloatingPicture
	textboxes   []textBoxRange
	styles      []wordStyle
	fontNames   []string
	defaultFont uint16 // One-based ASCII font index.
	sections    []sectionRange
	lists       []wordListOverride
	listError   error
	listState   wordListState
}

// parse reads the FIB, the piece table and the text regions.
func parse(ctx context.Context, c *cfb.Container, limit int64) (*document, error) {
	entry, ok := officebinary.RootStream(c, "WordDocument")
	if !ok {
		return nil, fmt.Errorf("%w: no WordDocument stream", extraction.ErrMalformedDocument)
	}
	stream, err := entry.Read(limit, "WordDocument")
	if err != nil {
		return nil, err
	}
	if len(stream) < 0x20 {
		return nil, fmt.Errorf("%w: WordDocument stream has no FIB", extraction.ErrMalformedDocument)
	}
	nFib := int(binary.LittleEndian.Uint16(stream[2:]))
	ident := binary.LittleEndian.Uint16(stream)
	oldIdent := ident == wIdentWord6 || ident >= wIdentFE && ident <= wIdentFE+2
	if ident != wIdent && !(oldIdent && nFib < nFibWord97) {
		return nil, fmt.Errorf("%w: WordDocument stream has no FIB", extraction.ErrMalformedDocument)
	}
	flags := binary.LittleEndian.Uint16(stream[fibFlags:])
	if flags&(flagEncrypt|flagObfusc) != 0 {
		return nil, fmt.Errorf("%w: password-protected Word document", extraction.ErrEncrypted)
	}
	d := &document{stream: stream}
	switch {
	case nFib >= nFibWord97:
		err = d.parseWord97(ctx, c, flags, limit)
	case nFib >= nFibWord6:
		d.word6 = true
		err = d.parseWord6(flags)
	default:
		return nil, fmt.Errorf("%w: Word document version nFib=%d predates Word 6 and is not supported", extraction.ErrRenderFailed, nFib)
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (d *document) parseWord97(ctx context.Context, c *cfb.Container, flags uint16, limit int64) error {
	s := d.stream
	if len(s) < fib97MinLength {
		return fmt.Errorf("%w: FIB truncated", extraction.ErrMalformedDocument)
	}
	name := "0Table"
	if flags&flagWhichTbl != 0 {
		name = "1Table"
	}
	entry, ok := officebinary.RootStream(c, name)
	if !ok {
		return fmt.Errorf("%w: no %s stream", extraction.ErrMalformedDocument, name)
	}
	table, err := entry.Read(limit, name)
	if err != nil {
		return err
	}
	const fibStyles = 0xa2
	if styles, err := slice(table, int(binary.LittleEndian.Uint32(s[fibStyles:])), int(binary.LittleEndian.Uint32(s[fibStyles+4:])), "STSH"); err == nil {
		d.styles = wordStyles(styles)
		if len(styles) >= 18 && binary.LittleEndian.Uint16(styles) >= 16 {
			if ascii := binary.LittleEndian.Uint16(styles[14:]); ascii < 0x8000 {
				d.defaultFont = ascii + 1
			}
		}
	}
	if size := int(binary.LittleEndian.Uint32(s[fib97Fonts+4:])); size > 0 {
		if fonts, err := slice(table, int(binary.LittleEndian.Uint32(s[fib97Fonts:])), size, "SttbfFfn"); err == nil {
			d.fontNames = wordFontNames(fonts)
		}
	}

	fcClx := int(binary.LittleEndian.Uint32(s[fib97Clx:]))
	lcbClx := int(binary.LittleEndian.Uint32(s[fib97Clx+4:]))
	clx, err := slice(table, fcClx, lcbClx, "Clx")
	if err != nil {
		return err
	}
	if d.pieces, err = parseClx(clx, false); err != nil {
		return err
	}

	fcBte := int(binary.LittleEndian.Uint32(s[fib97BtePapx:]))
	lcbBte := int(binary.LittleEndian.Uint32(s[fib97BtePapx+4:]))
	if bte, err := slice(table, fcBte, lcbBte, "PlcfBtePapx"); err == nil && lcbBte >= 12 {
		n := (lcbBte - 4) / 8
		d.bteFc = make([]uint32, n+1)
		d.btePn = make([]uint32, n)
		for i := range d.bteFc {
			d.bteFc[i] = binary.LittleEndian.Uint32(bte[4*i:])
		}
		for i := range d.btePn {
			d.btePn[i] = binary.LittleEndian.Uint32(bte[4*(n+1)+4*i:]) & 0x3FFFFF
		}
	}

	if entry, ok := officebinary.RootStream(c, "Data"); ok {
		d.data, err = entry.Read(limit, "Data")
		if err != nil {
			return err
		}
	}
	if size := int(binary.LittleEndian.Uint32(s[fib97BteChpx+4:])); size != 0 {
		fc := int(binary.LittleEndian.Uint32(s[fib97BteChpx:]))
		d.bteChpx, err = slice(table, fc, size, "PlcfBteChpx")
		if err != nil {
			return err
		}
	}

	ccpText := int(int32(binary.LittleEndian.Uint32(s[fib97CcpText:])))
	ccpFtn := int(int32(binary.LittleEndian.Uint32(s[fib97CcpFtn:])))
	ccpHdd := int(int32(binary.LittleEndian.Uint32(s[fib97CcpHdd:])))
	ccpAtn := int(int32(binary.LittleEndian.Uint32(s[fib97CcpAtn:])))
	ccpEdn := int(int32(binary.LittleEndian.Uint32(s[fib97CcpEdn:])))
	if n := int(binary.LittleEndian.Uint32(s[fib97PlcfSed+4:])); n != 0 {
		plc, err := slice(table, int(binary.LittleEndian.Uint32(s[fib97PlcfSed:])), n, "PlcfSed")
		if err != nil {
			return err
		}
		if d.sections, err = parseSections(s, plc, ccpText, false); err != nil {
			return err
		}
	}
	if ccpHdd > 0 {
		fc := int(binary.LittleEndian.Uint32(s[fib97PlcfHdd:]))
		size := int(binary.LittleEndian.Uint32(s[fib97PlcfHdd+4:]))
		d.headerTable, err = slice(table, fc, size, "PlcfHdd")
		if err != nil {
			return err
		}
	}
	if size := int(binary.LittleEndian.Uint32(s[fib97Dop+4:])); size != 0 {
		dop, err := slice(table, int(binary.LittleEndian.Uint32(s[fib97Dop:])), size, "Dop")
		if err == nil {
			d.facingPages = dop[0]&1 != 0
			d.noteDop = dop
		} else if ccpHdd > 0 || ccpFtn > 0 || ccpEdn > 0 || slices.ContainsFunc(d.sections, hasWordColumns) {
			return err
		}
	}
	if err := d.readRegions(ccpText, ccpFtn, ccpHdd, 0, ccpAtn, ccpEdn); err != nil {
		return err
	}
	d.noteVersion = binary.LittleEndian.Uint16(s[2:])
	// FibRgCswNew can override the base FIB version.
	fcLcbCount := int(binary.LittleEndian.Uint16(s[0x98:]))
	if fcLcbCount >= 75 && len(s) >= fib97PlfLfo+8 {
		d.readLists(s, table)
	}
	cswNew := 0x9a + 8*fcLcbCount
	if fcLcbCount >= 93 && cswNew+4 <= len(s) && binary.LittleEndian.Uint16(s[cswNew:]) != 0 {
		d.noteVersion = binary.LittleEndian.Uint16(s[cswNew+2:])
	}
	if ccpFtn > 0 {
		if err := d.readNoteStory(table, fib97FtnRef, fib97FtnText, ccpText, ccpFtn, false); err != nil {
			return err
		}
	}
	if ccpEdn > 0 {
		if err := d.readNoteStory(table, fib97EdnRef, fib97EdnText, len(d.text)-ccpEdn, ccpEdn, true); err != nil {
			return err
		}
	}
	boxStart := int64(ccpText) + int64(ccpFtn) + int64(ccpHdd) + int64(ccpAtn) + int64(ccpEdn)
	boxLength := int(int32(binary.LittleEndian.Uint32(s[fib97CcpTxbx:])))
	if err := d.readTextBoxes(table, boxStart, boxLength); err != nil {
		return err
	}
	return d.readFloatingPictures(ctx, table)
}

func (d *document) parseWord6(flags uint16) error {
	s := d.stream
	if len(s) < fib6MinLength {
		return fmt.Errorf("%w: FIB truncated", extraction.ErrMalformedDocument)
	}
	ccpText := int(int32(binary.LittleEndian.Uint32(s[fib6CcpText:])))
	ccpFtn := int(int32(binary.LittleEndian.Uint32(s[fib6CcpFtn:])))
	ccpHdd := int(int32(binary.LittleEndian.Uint32(s[fib6CcpHdd:])))
	ccpMcr := int(int32(binary.LittleEndian.Uint32(s[fib6CcpMcr:])))
	ccpAtn := int(int32(binary.LittleEndian.Uint32(s[fib6CcpAtn:])))
	ccpEdn := int(int32(binary.LittleEndian.Uint32(s[fib6CcpEdn:])))
	var err error
	d.word6Text, err = word6Encoding(binary.LittleEndian.Uint16(s[fib6Charset:]),
		binary.LittleEndian.Uint16(s[fib6Lid:]), flags&flagExtChar != 0)
	if err != nil {
		return err
	}
	if flags&flagComplex == 0 {
		// Not fast-saved: the text is one run from fcMin to fcMac.
		fcMin := int(binary.LittleEndian.Uint32(s[fib6FcMin:]))
		fcMac := int(binary.LittleEndian.Uint32(s[fib6FcMac:]))
		if fcMin < 0 || fcMac < fcMin || fcMac > len(s) {
			return fmt.Errorf("%w: text run outside the WordDocument stream", extraction.ErrMalformedDocument)
		}
		size := fcMac - fcMin
		if d.word6Text.packed {
			size /= 2
		}
		d.pieces = []piece{{cpStart: 0, cpEnd: size, fc: fcMin, compressed: !d.word6Text.packed}}
	} else {
		fcClx := int(binary.LittleEndian.Uint32(s[fib6Clx:]))
		lcbClx := int(binary.LittleEndian.Uint32(s[fib6Clx+4:]))
		clx, err := slice(s, fcClx, lcbClx, "Clx")
		if err != nil {
			return err
		}
		if d.pieces, err = parseClx(clx, true); err != nil {
			return err
		}
		for i := range d.pieces {
			d.pieces[i].compressed = !d.word6Text.packed
		}
	}
	d.noteVersion = binary.LittleEndian.Uint16(s[2:])
	if lcb := int(binary.LittleEndian.Uint32(s[fib6PlcfBtePapx+4:])); lcb >= 10 && (lcb-4)%6 == 0 {
		fc := int(binary.LittleEndian.Uint32(s[fib6PlcfBtePapx:]))
		plc, err := slice(s, fc, lcb, "Word 6 PlcfBtePapx")
		if err != nil {
			return err
		}
		n := (lcb - 4) / 6
		d.bteFc, d.btePn = make([]uint32, n+1), make([]uint32, n)
		for i := range d.bteFc {
			d.bteFc[i] = binary.LittleEndian.Uint32(plc[4*i:])
		}
		for i := range d.btePn {
			d.btePn[i] = uint32(binary.LittleEndian.Uint16(plc[4*(n+1)+2*i:]))
		}
	}
	readTable := func(field int, name string) ([]byte, error) {
		size := int(binary.LittleEndian.Uint32(s[field+4:]))
		if size == 0 {
			return nil, nil
		}
		return slice(s, int(binary.LittleEndian.Uint32(s[field:])), size, name)
	}
	if d.bteChpx, err = readTable(fib6PlcfBteChpx, "Word 6 PlcfBteChpx"); err != nil {
		return err
	}
	if fonts, err := readTable(fib6Fonts, "Word 6 SttbFfn"); err == nil {
		d.fontNames = d.word6FontNames(fonts)
		if len(d.fontNames) != 0 {
			d.defaultFont = 1
		}
	}
	if styles, err := readTable(fib6Styles, "Word 6 STSH"); err == nil {
		d.styles = readWordStyles(styles, true)
		if len(styles) >= 16 && binary.LittleEndian.Uint16(styles) >= 14 {
			if ascii := binary.LittleEndian.Uint16(styles[14:]); ascii < 0x8000 {
				d.defaultFont = ascii + 1
			}
		}
	}
	plc, err := readTable(fib6PlcfSed, "Word 6 PlcfSed")
	if err != nil {
		return err
	}
	if len(plc) != 0 {
		if d.sections, err = parseSections(s, plc, ccpText, true); err != nil {
			return err
		}
	}
	if ccpHdd > 0 {
		if d.headerTable, err = readTable(fib6PlcfHdd, "Word 6 PlcfHdd"); err != nil {
			return err
		}
	}
	if ccpFtn > 0 || ccpHdd > 0 || ccpEdn > 0 || slices.ContainsFunc(d.sections, hasWordColumns) {
		if d.noteDop, err = readTable(fib6Dop, "Word 6 document properties"); err != nil {
			return err
		}
		d.facingPages = len(d.noteDop) > 0 && d.noteDop[0]&1 != 0
	}
	if err := d.readRegions(ccpText, ccpFtn, ccpHdd, ccpMcr, ccpAtn, ccpEdn); err != nil {
		return err
	}
	if ccpFtn > 0 {
		if err := d.readNoteStory(s, fib6FtnRef, fib6FtnText, ccpText, ccpFtn, false); err != nil {
			return err
		}
	}
	if ccpEdn > 0 {
		return d.readNoteStory(s, fib6EdnRef, fib6EdnText, len(d.text)-ccpEdn, ccpEdn, true)
	}
	return nil
}

// readRegions decodes only the prefix needed to address printable stories.
func (d *document) readRegions(ccpText, ccpFtn, ccpHdd, ccpMcr, ccpAtn, ccpEdn int) error {
	if ccpText < 0 || ccpFtn < 0 || ccpHdd < 0 || ccpMcr < 0 || ccpAtn < 0 || ccpEdn < 0 {
		return fmt.Errorf("%w: negative region length in the FIB", extraction.ErrMalformedDocument)
	}
	length := int64(ccpText) + int64(ccpFtn) + int64(ccpHdd)
	if ccpEdn > 0 {
		length += int64(ccpMcr) + int64(ccpAtn) + int64(ccpEdn)
	}
	if length > 16<<20 {
		return fmt.Errorf("%w: Word text exceeds the character budget", extraction.ErrMalformedDocument)
	}
	d.ccpText, d.ccpFtn, d.ccpHdd = ccpText, ccpFtn, ccpHdd
	d.text = make([]rune, 0, int(length))
	return d.decode(0, int(length))
}

// decode appends the n characters starting at CP cp to d.text.
func (d *document) decode(cp, n int) error {
	end := cp + n
	for cp < end {
		p, ok := d.pieceAt(cp)
		if !ok {
			return fmt.Errorf("%w: CP %d is outside the piece table", extraction.ErrMalformedDocument, cp)
		}
		count := min(end, p.cpEnd) - cp
		fc, _ := d.fcOf(cp)
		if d.word6 {
			width := 1
			if d.word6Text.packed {
				width = 2
			}
			b, err := slice(d.stream, fc, width*count, "Word 6/95 text piece")
			if err != nil {
				return err
			}
			if d.text, err = d.word6Text.appendRunes(d.text, b); err != nil {
				return fmt.Errorf("Word 6/95 text at CP %d: %w", cp, err)
			}
			cp += count
			continue
		}
		if p.compressed {
			b, err := slice(d.stream, fc, count, "text piece")
			if err != nil {
				return err
			}
			for _, c := range b {
				d.text = append(d.text, charmap.Windows1252.DecodeByte(c))
			}
		} else {
			b, err := slice(d.stream, fc, 2*count, "text piece")
			if err != nil {
				return err
			}
			for i := 0; i < count; i++ {
				lead := rune(binary.LittleEndian.Uint16(b[2*i:]))
				if utf16.IsSurrogate(lead) && i+1 < count {
					trail := rune(binary.LittleEndian.Uint16(b[2*(i+1):]))
					if decoded := utf16.DecodeRune(lead, trail); decoded != '\uFFFD' {
						// Preserve the file's CP indexing for paragraph runs.
						d.text = append(d.text, decoded, 0)
						i++
						continue
					}
				}
				if utf16.IsSurrogate(lead) {
					lead = '\uFFFD'
				}
				d.text = append(d.text, lead)
			}
		}
		cp += count
	}
	return nil
}

func (d *document) pieceAt(cp int) (piece, bool) {
	// Pieces are in CP order: the first whose end is past cp is the
	// candidate.
	k := sort.Search(len(d.pieces), func(k int) bool { return d.pieces[k].cpEnd > cp })
	if k < len(d.pieces) && cp >= d.pieces[k].cpStart {
		return d.pieces[k], true
	}
	return piece{}, false
}

// fcOf maps a CP to its file offset in the WordDocument stream.
func (d *document) fcOf(cp int) (int, bool) {
	p, ok := d.pieceAt(cp)
	if !ok {
		return 0, false
	}
	if p.compressed {
		return p.fc + (cp - p.cpStart), true
	}
	return p.fc + 2*(cp-p.cpStart), true
}

// parseClx walks the Clx (a run of Prc property blocks followed by the
// Pcdt) and returns the pieces. Word 6/95 file offsets carry no compression flag.
func parseClx(clx []byte, word6 bool) ([]piece, error) {
	i := 0
	for i < len(clx) {
		switch clx[i] {
		case 1: // Prc: 1 byte clxt, 2 bytes cb, cb bytes grpprl
			if i+3 > len(clx) {
				return nil, fmt.Errorf("%w: Clx truncated", extraction.ErrMalformedDocument)
			}
			i += 3 + int(binary.LittleEndian.Uint16(clx[i+1:]))
		case 2: // Pcdt: 1 byte clxt, 4 bytes lcb, then the PlcPcd
			if i+5 > len(clx) {
				return nil, fmt.Errorf("%w: Clx truncated", extraction.ErrMalformedDocument)
			}
			lcb := int(binary.LittleEndian.Uint32(clx[i+1:]))
			plc, err := slice(clx, i+5, lcb, "PlcPcd")
			if err != nil {
				return nil, err
			}
			return parsePlcPcd(plc, word6)
		default:
			return nil, fmt.Errorf("%w: unexpected Clx block type %d", extraction.ErrMalformedDocument, clx[i])
		}
	}
	return nil, fmt.Errorf("%w: Clx has no piece table", extraction.ErrMalformedDocument)
}

// parsePlcPcd reads a PlcPcd: n+1 CPs then n 8-byte Pcds, whose bytes 2-5
// hold the fc with bit 30 set when the piece is 8-bit text, in which case
// the text starts at half the fc. A Word 6/95 Pcd holds a plain offset to
// text whose width is set by the FIB.
func parsePlcPcd(plc []byte, word6 bool) ([]piece, error) {
	if len(plc) < 4+4+8 || (len(plc)-4)%12 != 0 {
		return nil, fmt.Errorf("%w: PlcPcd has an impossible length %d", extraction.ErrMalformedDocument, len(plc))
	}
	n := (len(plc) - 4) / 12
	pieces := make([]piece, n)
	for k := range pieces {
		cpStart := int(binary.LittleEndian.Uint32(plc[4*k:]))
		cpEnd := int(binary.LittleEndian.Uint32(plc[4*(k+1):]))
		pcd := plc[4*(n+1)+8*k:]
		fc := binary.LittleEndian.Uint32(pcd[2:])
		if cpEnd < cpStart {
			return nil, fmt.Errorf("%w: piece table CPs are not increasing", extraction.ErrMalformedDocument)
		}
		p := piece{cpStart: cpStart, cpEnd: cpEnd, fc: int(fc), compressed: true}
		if !word6 {
			p.compressed = fc&0x40000000 != 0
			p.fc = int(fc & 0x3FFFFFFF)
			if p.compressed {
				p.fc /= 2
			}
		}
		pieces[k] = p
	}
	return pieces, nil
}

// paraProps are the paragraph properties the layout acts on.
type paraProps struct {
	// inTable: the paragraph is in a table cell (or is a row mark).
	inTable bool
	// rowEnd: the paragraph holds only a table row mark.
	rowEnd                    bool
	innerCellEnd, innerRowEnd bool
	tableDepth                int64
	pagination                paragraphPagination
	cellEdges                 []int
	alignment                 string
	paragraphIndents
	paragraphRules
	spacing    paragraphSpacing
	tabs       []TabStop
	tabChanges []tabChange
	list       listProperties
	fontSize   uint16 // half-points
	font       uint16 // One-based ASCII font index.
	emphasis   byte
	foreground color.NRGBA
}

// paraPropsAt returns the properties of the paragraph containing index i.
func (d *document) paraPropsAt(i int) (paraProps, error) {
	if d.flatParagraphStyles != nil {
		return d.flatParagraphAt(i)
	}
	var grpprl []byte
	var style uint16
	found := false
	if fc, ok := d.fcOf(i); ok && d.bteFc != nil {
		grpprl, style, found = d.papx(uint32(fc))
	}
	if !found && !d.word6 {
		return paraProps{}, nil
	}
	var props paraProps
	var err error
	if d.word6 {
		props, err = scanWord6ParaSprms(grpprl)
	} else {
		props, err = scanParaSprms(grpprl, d.data)
	}
	if err != nil {
		return paraProps{}, err
	}
	if int(style) < len(d.styles) && d.styles[style].kind == wordParagraphStyle {
		props.spacing.inherit(d.styles[style].spacing)
		props.pagination.inherit(d.styles[style].pagination)
		props.paragraphRules.inherit(d.styles[style].paragraphRules)
		props.paragraphIndents.inherit(d.styles[style].paragraphIndents)
		props.list.inherit(d.styles[style].list)
		props.tabs = d.styles[style].tabs
		props.fontSize = d.styles[style].size
		props.font = d.styles[style].font
		props.foreground = d.styles[style].foreground
		if d.word6 {
			props.emphasis = d.styles[style].emphasis
			if props.alignment == "" {
				props.alignment = d.styles[style].alignment
			}
		}
	}
	props.tabs = applyTabChanges(props.tabs, props.tabChanges)
	return props, nil
}

func scanWord6ParaSprms(grl []byte) (paraProps, error) {
	var p paraProps
	for i := 0; i < len(grl); {
		op := grl[i]
		i++
		n := 0
		switch op {
		case 5, 6, 7, 8, 9, 10, 11, 13, 14, 24, 25, 29, 37, 44, 50, 51:
			n = 1
		case 23:
			if i >= len(grl) {
				return p, nil
			}
			if grl[i] == 0xff {
				n = extendedTabSize(grl[i:])
				if n == 0 {
					return p, nil
				}
			} else {
				n = int(grl[i]) + 1
			}
		case 12, 15, 52:
			if i >= len(grl) {
				return p, nil
			}
			n = int(grl[i]) + 1
		case 16, 17, 18, 19, 20, 21, 22, 26, 27, 28, 36, 45, 46, 47, 48, 49, 182, 183, 184, 189, 195, 197, 198:
			n = 2
		case 30, 31, 32, 33, 34, 35, 38, 39, 40, 41, 42, 43:
			n = 2 // Word 6 stores both BRC10 and BRC in two bytes.
		case 187:
			n = 12
		case 192:
			n = 4
		case 193, 199:
			n = 5
		case 194, 196:
			n = 4
		case 188, 190:
			if i+2 > len(grl) {
				return p, nil
			}
			n = int(binary.LittleEndian.Uint16(grl[i:])) + 1
		default:
			// Unknown Word 6 sprms must not be guessed as variable length;
			// stop rather than desynchronize the following table properties.
			return p, nil
		}
		if n < 0 || i+n > len(grl) {
			return p, nil
		}
		v := grl[i : i+n]
		set := v[0] != 0
		switch op {
		case 5:
			switch v[0] {
			case 1:
				p.alignment = "center"
			case 2:
				p.alignment = "right"
			default:
				p.alignment = "left"
			}
		case 7:
			p.pagination.override(keepParagraphLines, set)
		case 8:
			p.pagination.override(keepWithFollowingParagraph, set)
		case 9:
			p.pagination.override(startParagraphOnNewPage, set)
		case 16:
			p.rightIndent, p.hasRightIndent = int16(binary.LittleEndian.Uint16(v)), true
		case 17:
			p.leftIndent, p.hasLeftIndent = int16(binary.LittleEndian.Uint16(v)), true
		case 19:
			p.firstLineIndent, p.hasFirstLineIndent = int16(binary.LittleEndian.Uint16(v)), true
		case 20:
			p.spacing.line = LineSpacing{Amount: int16(binary.LittleEndian.Uint16(v)), Set: true}
		case 21:
			p.spacing.before, p.spacing.hasBefore = binary.LittleEndian.Uint16(v), true
		case 22:
			p.spacing.after, p.spacing.hasAfter = binary.LittleEndian.Uint16(v), true
		case 24:
			p.inTable = p.inTable || set
		case 25:
			p.rowEnd = p.rowEnd || set
		case 30:
			p.topRule, p.hasTopRule = flatWordRule10(binary.LittleEndian.Uint16(v)), true
		case 32:
			p.bottomRule, p.hasBottomRule = flatWordRule10(binary.LittleEndian.Uint16(v)), true
		case 38:
			p.topRule, p.hasTopRule = flatWordRule(binary.LittleEndian.Uint16(v)), true
		case 40:
			p.bottomRule, p.hasBottomRule = flatWordRule(binary.LittleEndian.Uint16(v)), true
		case 31, 33, 34, 39, 41, 42:
			p.hasOtherBorder = p.hasOtherBorder || binary.LittleEndian.Uint16(v) != 0
		case 188, 190:
			p.cellEdges = tableEdges(v)
		}
		i += n
	}
	return p, nil
}

// papx returns the paragraph property sprms and style index at file offset fc.
func (d *document) papx(fc uint32) ([]byte, uint16, bool) {
	// bteFc is ascending; the page is the last entry at or below fc.
	page := sort.Search(len(d.bteFc), func(j int) bool { return d.bteFc[j] > fc }) - 1
	if page < 0 || page >= len(d.btePn) {
		return nil, 0, false
	}
	off := int(d.btePn[page]) * fkpSize
	if off < 0 || off+fkpSize > len(d.stream) {
		return nil, 0, false
	}
	fkp := d.stream[off : off+fkpSize]
	crun := int(fkp[fkpSize-1])
	if d.word6 {
		if crun == 0 || 4*(crun+1)+7*crun > fkpSize-1 {
			return nil, 0, false
		}
		for r := 0; r < crun; r++ {
			lo, hi := binary.LittleEndian.Uint32(fkp[4*r:]), binary.LittleEndian.Uint32(fkp[4*(r+1):])
			if fc < lo || fc >= hi {
				continue
			}
			p := 2 * int(fkp[4*(crun+1)+7*r])
			if p == 0 {
				return nil, 0, true
			}
			if p+2 > fkpSize {
				return nil, 0, false
			}
			start, size := p+1, int(fkp[p])*2
			if fkp[p] == 0 {
				if p+2 > fkpSize {
					return nil, 0, false
				}
				size = int(fkp[p+1]) * 2
				start++
			}
			if size < 2 || start+size > fkpSize {
				return nil, 0, false
			}
			record := fkp[start : start+size]
			return record[2:], binary.LittleEndian.Uint16(record), true
		}
		return nil, 0, false
	}
	if crun == 0 || 4*(crun+1)+13*crun > fkpSize-1 {
		return nil, 0, false
	}
	for r := 0; r < crun; r++ {
		lo := binary.LittleEndian.Uint32(fkp[4*r:])
		hi := binary.LittleEndian.Uint32(fkp[4*(r+1):])
		if fc < lo || fc >= hi {
			continue
		}
		bOffset := int(fkp[4*(crun+1)+13*r])
		if bOffset == 0 {
			return nil, 0, true
		}
		p := 2 * bOffset
		if p >= fkpSize {
			return nil, 0, false
		}
		cb := int(fkp[p])
		var grpprl []byte
		if cb == 0 {
			if p+2 > fkpSize {
				return nil, 0, false
			}
			cb = int(fkp[p+1])
			grpprl = fkp[min(p+2, fkpSize):min(p+2+2*cb, fkpSize)]
		} else {
			grpprl = fkp[min(p+1, fkpSize):min(p+1+2*cb-1, fkpSize)]
		}
		if len(grpprl) < 2 {
			return nil, 0, true
		}
		return grpprl[2:], binary.LittleEndian.Uint16(grpprl), true
	}
	return nil, 0, false
}

// scanParaSprms walks a Word 97+ grpprl for the paragraph sprms the layout
// acts on, each set by a non-zero operand. Operand sizes follow the sprm's
// spra bits; it stops at the first sprm it cannot size.
func scanParaSprms(grpprl, data []byte) (props paraProps, err error) {
	const (
		sprmPHugePapx   = 0x6646
		sprmPTableProps = 0x646b
		maxPapxLinks    = 64
	)
	links := 0
	rowLeft, halfGap := 0, 0
	insertedRow := false
	i := 0
scan:
	for i+2 <= len(grpprl) {
		sprm := binary.LittleEndian.Uint16(grpprl[i:])
		i += 2
		if sprm == sprmPTableProps || sprm == sprmPHugePapx && i == 2 {
			// These links replace the rest of the current property array.
			// Bound the chain so cyclic or long chains cannot stall layout.
			if len(grpprl)-i < 4 || links == maxPapxLinks {
				return props, fmt.Errorf("%w: invalid paragraph property link", extraction.ErrMalformedDocument)
			}
			offset := int(binary.LittleEndian.Uint32(grpprl[i:]))
			sizeBytes, err := slice(data, offset, 2, "paragraph property length")
			if err != nil {
				return props, err
			}
			size := int(binary.LittleEndian.Uint16(sizeBytes))
			if size < 10 || size > 0x3fa2 {
				return props, fmt.Errorf("%w: invalid paragraph property length %d", extraction.ErrMalformedDocument, size)
			}
			grpprl, err = slice(data, offset+2, size, "paragraph properties")
			if err != nil {
				return props, err
			}
			links++
			i = 0
			continue
		}
		var size int
		switch sprm >> 13 {
		case 0, 1:
			size = 1
		case 2, 4, 5:
			size = 2
		case 3:
			size = 4
		case 7:
			size = 3
		case 6:
			if i >= len(grpprl) {
				break scan
			}
			if sprm == sprmTDefTable || sprm == sprmTDefTable10 {
				if i+2 > len(grpprl) {
					break scan
				}
				size = int(binary.LittleEndian.Uint16(grpprl[i:])) + 1
			} else if sprm == 0xc615 && grpprl[i] == 255 {
				size = extendedTabSize(grpprl[i:])
				if size == 0 {
					break scan
				}
			} else {
				size = int(grpprl[i]) + 1
			}
		}
		if i+size > len(grpprl) {
			break
		}
		set := grpprl[i] != 0
		switch sprm {
		case 0x260a: // sprmPIlvl
			props.list.level, props.list.hasLevel = int(grpprl[i]), true
		case 0x460b: // sprmPIlfo
			props.list.index, props.list.hasIndex = int(int16(binary.LittleEndian.Uint16(grpprl[i:]))), true
		case 0x840f, 0x845e: // sprmPDxaLeft80, sprmPDxaLeft
			props.list.left, props.list.hasLeft = int16(binary.LittleEndian.Uint16(grpprl[i:])), true
		case 0x8411, 0x8460: // sprmPDxaLeft180, sprmPDxaLeft1
			props.list.first, props.list.hasFirst = int16(binary.LittleEndian.Uint16(grpprl[i:])), true
		case 0xc60d, 0xc615: // sprmPChgTabsPapx, sprmPChgTabs
			if change, ok := readTabChange(grpprl[i+1:i+size], sprm == 0xc615); ok {
				props.tabChanges = append(props.tabChanges, change)
			}
		case 0x2403, 0x2461: // Physical or logical paragraph justification.
			switch grpprl[i] {
			case 1:
				props.alignment = "center"
			case 2:
				props.alignment = "right"
			default:
				props.alignment = ""
			}
		case sprmPFInTable:
			props.inTable = props.inTable || set
		case sprmPFTtp:
			props.rowEnd = props.rowEnd || set
		case sprmPFInnerTableCell:
			props.innerCellEnd = set
		case sprmPFInnerTtp:
			props.innerRowEnd = set
		case 0x6649: // sprmPItap, absolute table depth.
			props.tableDepth = int64(int32(binary.LittleEndian.Uint32(grpprl[i:])))
		case 0x664A: // sprmPDtap, adjustment to the table depth.
			props.tableDepth += int64(int32(binary.LittleEndian.Uint32(grpprl[i:])))
		case 0x2405: // sprmPFKeep
			props.pagination.override(keepParagraphLines, set)
		case 0x2406: // sprmPFKeepFollow
			props.pagination.override(keepWithFollowingParagraph, set)
		case sprmPPageBreakBefore:
			props.pagination.override(startParagraphOnNewPage, set)
		case 0x2431: // sprmPFWidowControl
			props.pagination.override(controlWidowsAndOrphans, set)
		case 0x6412: // sprmPDyaLine, an LSPD operand
			amount := int16(binary.LittleEndian.Uint16(grpprl[i:]))
			multiple := binary.LittleEndian.Uint16(grpprl[i+2:])
			if amount >= -31680 && amount <= 31680 && multiple <= 1 {
				props.spacing.line = LineSpacing{Amount: amount, Multiple: multiple == 1, Set: true}
			}
		case 0xa413: // sprmPDyaBefore, in twips
			if before := binary.LittleEndian.Uint16(grpprl[i:]); before <= 31680 {
				props.spacing.before, props.spacing.hasBefore = before, true
			}
		case 0xa414: // sprmPDyaAfter, in twips
			props.spacing.hasAfter = true
			props.spacing.after = binary.LittleEndian.Uint16(grpprl[i:])
		case sprmTDefTable, sprmTDefTable10:
			props.cellEdges = tableEdges(grpprl[i : i+size])
			insertedRow = false // TDefTable already stores the horizontal origin.
		case 0x9601: // sprmTDxaLeft
			rowLeft = int(int16(binary.LittleEndian.Uint16(grpprl[i:])))
		case 0x9602: // sprmTDxaGapHalf
			halfGap = int(int16(binary.LittleEndian.Uint16(grpprl[i:])))
		case 0x7621: // sprmTInsert
			if len(props.cellEdges) == 0 {
				props.cellEdges = []int{0}
				insertedRow = true
			}
			first, count := int(grpprl[i]), int(grpprl[i+1])
			width := int(binary.LittleEndian.Uint16(grpprl[i+2:]))
			if first >= len(props.cellEdges) || count == 0 || len(props.cellEdges)-1+count > 63 || width > 31680 {
				return props, fmt.Errorf("%w: invalid Word table cell insertion", extraction.ErrMalformedDocument)
			}
			props.cellEdges = insertTableCells(props.cellEdges, first, count, width)
		case 0x7623: // sprmTDxaCol
			first, end := int(grpprl[i]), int(grpprl[i+1])
			width := int(binary.LittleEndian.Uint16(grpprl[i+2:]))
			if end >= len(props.cellEdges) || first >= end || width > 31680 {
				return props, fmt.Errorf("%w: invalid Word table cell width", extraction.ErrMalformedDocument)
			}
			resizeTableCells(props.cellEdges, first, end, width)
		case 0x5622: // sprmTDelete
			first, end := int(grpprl[i]), int(grpprl[i+1])
			if end >= len(props.cellEdges) || first >= end || end-first == len(props.cellEdges)-1 {
				return props, fmt.Errorf("%w: invalid Word table cell deletion", extraction.ErrMalformedDocument)
			}
			width := props.cellEdges[end] - props.cellEdges[first]
			props.cellEdges = slices.Delete(props.cellEdges, first+1, end+1)
			for edge := first + 1; edge < len(props.cellEdges); edge++ {
				props.cellEdges[edge] -= width
			}
		}
		i += size
	}
	for edge := range props.cellEdges {
		if insertedRow {
			props.cellEdges[edge] += rowLeft - halfGap
		}
		if edge > 0 && props.cellEdges[edge] <= props.cellEdges[edge-1] {
			return props, fmt.Errorf("%w: invalid Word table column boundaries", extraction.ErrMalformedDocument)
		}
	}
	return props, nil
}

func insertTableCells(edges []int, first, count, width int) []int {
	newEdges := make([]int, len(edges)+count)
	copy(newEdges, edges[:first+1])
	for cell := 1; cell <= count; cell++ {
		newEdges[first+cell] = edges[first] + cell*width
	}
	for edge := first + 1; edge < len(edges); edge++ {
		newEdges[edge+count] = edges[edge] + count*width
	}
	return newEdges
}

func resizeTableCells(edges []int, first, end, width int) {
	shift := edges[first] + (end-first)*width - edges[end]
	for edge := first + 1; edge <= end; edge++ {
		edges[edge] = edges[first] + (edge-first)*width
	}
	for edge := end + 1; edge < len(edges); edge++ {
		edges[edge] += shift
	}
}

// tableEdges reads the relative column boundaries (in twips) of TDefTableOperand.
func tableEdges(operand []byte) []int {
	if len(operand) < 3 {
		return nil
	}
	columns := int(operand[2])
	if columns < 1 || columns > 63 || len(operand) < 3+2*(columns+1) {
		return nil
	}
	edges := make([]int, columns+1)
	for i := range edges {
		edges[i] = int(int16(binary.LittleEndian.Uint16(operand[3+2*i:])))
		if i > 0 && edges[i] <= edges[i-1] {
			return nil
		}
	}
	return edges
}

// slice bounds-checks b[off:off+n].
func slice(b []byte, off, n int, what string) ([]byte, error) {
	if off < 0 || n < 0 || off > len(b) || n > len(b)-off {
		return nil, fmt.Errorf("%w: %s at %d+%d lies outside its stream of %d bytes", extraction.ErrMalformedDocument, what, off, n, len(b))
	}
	return b[off : off+n], nil
}
