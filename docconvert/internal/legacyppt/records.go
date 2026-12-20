// Adapted from HoLu-Labs/fuzzy_dirstat/pagination (MIT). See LICENSE-fuzzy-dirstat.

package legacyppt

// The PowerPoint 97-2003 binary format (MS-PPT). The "PowerPoint Document"
// stream is a sequence of records, each an 8-byte header (version and
// instance, type, length) and a body; a container record's body is more
// records. The top-level containers are reached through a persist
// directory: the "Current User" stream points at the newest UserEditAtom,
// each UserEditAtom points at its PersistDirectoryAtom and at the previous
// edit, and the directories map persist ids to stream offsets. The
// DocumentContainer lists the slides and notes in order (SlidePersistAtom
// records naming persist ids), and each SlideContainer or NotesContainer
// holds its shapes as an OfficeArt drawing.
//
// Text lives in two places. PowerPoint keeps placeholder text (titles,
// bodies) in the document's SlideListWithText, where each slide's
// SlidePersistAtom is followed by its TextHeaderAtom/TextCharsAtom pairs,
// and the shape on the slide refers to it with an OutlineTextRefAtom;
// other text boxes carry their text inline in an OfficeArtClientTextbox.
// Other writers (LibreOffice) put every text inline. Both are read.

import (
	"context"
	"encoding/binary"
	"fmt"
	"unicode/utf16"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

// Record types this reader looks at.
const (
	rtDocument           = 0x03E8
	rtEndDocumentAtom    = 0x03EA
	rtSlide              = 0x03EE
	rtSlideAtom          = 0x03EF
	rtNotes              = 0x03F0
	rtNotesAtom          = 0x03F1
	rtDocInfoList        = 0x03F2
	rtSlidePersistAtom   = 0x03F3
	rtMainMaster         = 0x03F8
	rtSlideShowInfo      = 0x03F9
	rtPPDrawing          = 0x040C
	rtFontCollection     = 0x07D5
	rtColorScheme        = 0x07F0
	rtPlaceholderAtom    = 0x0BC3
	rtOutlineTextRefAtom = 0x0F9E
	rtTextHeaderAtom     = 0x0F9F
	rtTextCharsAtom      = 0x0FA0
	rtStyleTextPropAtom  = 0x0FA1
	rtTextMasterStyle    = 0x0FA3
	rtTextRulerAtom      = 0x0FA6
	rtTextBytesAtom      = 0x0FA8
	rtTextInfoDefault    = 0x0FA9
	rtTextInfo           = 0x0FAA
	rtFontEntityAtom     = 0x0FB7
	rtCString            = 0x0FBA
	rtSlideNumberField   = 0x0FD8
	rtHeadersFooters     = 0x0FD9
	rtHeadersFootersAtom = 0x0FDA
	rtSlideListWithText  = 0x0FF0
	rtUserEditAtom       = 0x0FF5
	rtCurrentUserAtom    = 0x0FF6
	rtDateTimeField      = 0x0FF7
	rtGenericDateField   = 0x0FF8
	rtFooterField        = 0x0FFA
	rtPrintOptions       = 0x1770
	rtPersistDirectory   = 0x1772
	rtCryptSession10     = 0x2F14

	rtArtDgContainer   = 0xF002
	rtArtSpgrContainer = 0xF003
	rtArtSpContainer   = 0xF004
	rtArtFSPGR         = 0xF009
	rtArtFSP           = 0xF00A
	rtArtChildAnchor   = 0xF00F
	rtArtClientTextbox = 0xF00D
	rtArtClientAnchor  = 0xF010
	rtArtClientData    = 0xF011

	// TextHeaderAtom text types.
	txTitle       = 0
	txBody        = 1
	txNotes       = 2
	txOther       = 4
	txCenterBody  = 5
	txCenterTitle = 6
	txHalfBody    = 7
	txQuarterBody = 8

	// OfficeArtFSP shape types.
	Rectangle         = officeart.Rectangle
	RoundRectangle    = officeart.RoundRectangle
	Ellipse           = officeart.Ellipse
	Diamond           = officeart.Diamond
	Triangle          = officeart.Triangle
	RightTriangle     = officeart.RightTriangle
	shapeRightArrow   = 13
	Line              = officeart.Line
	StraightConnector = officeart.StraightConnector
	shapePictureFrame = 75
	shapeTextBox      = 202

	flagDeleted    = 1 << 3
	flagOLE        = 1 << 4
	flagHaveMaster = 1 << 5
	flagFlipH      = 1 << 6
	flagFlipV      = 1 << 7

	// CurrentUserAtom header tokens.
	tokenPlain     = 0xE391C05F
	tokenEncrypted = 0xF3D1C4DF

	// Slide list instances.
	listSlides = 0
	listNotes  = 2

	// masterUnitsPerInch is the unit of OfficeArtClientAnchor in a deck.
	masterUnitsPerInch = 576
	minLineExtent      = .05
)

// record is one parsed record header with its body.
type record struct {
	typ      uint16
	version  uint8
	instance uint16
	body     []byte
	// offset of the header in the stream, for error messages.
	offset int
}

func (r record) isContainer() bool { return r.version == 0xF }

func malformed(format string, args ...any) error {
	return fmt.Errorf("%w: ppt: "+format, append([]any{extraction.ErrMalformedDocument}, args...)...)
}

// readRecord parses the record starting at off. A header that runs past
// the data, or a body that does, is a malformed stream.
func readRecord(data []byte, off int) (record, error) {
	if off < 0 || off > len(data)-8 {
		return record{}, malformed("record header at %d runs past the stream", off)
	}
	verInst := binary.LittleEndian.Uint16(data[off:])
	typ := binary.LittleEndian.Uint16(data[off+2:])
	n := int(binary.LittleEndian.Uint32(data[off+4:]))
	if n < 0 || n > len(data)-off-8 {
		return record{}, malformed("record 0x%04X at %d claims %d bytes past the stream", typ, off, n)
	}
	return record{
		typ:      typ,
		version:  uint8(verInst & 0xF),
		instance: verInst >> 4,
		body:     data[off+8 : off+8+n],
		offset:   off,
	}, nil
}

// children parses a container's body into its records. A trailing partial
// record is dropped rather than refused: writers pad containers.
func children(r record) []record {
	var out []record
	for off := 0; off+8 <= len(r.body); {
		c, err := readRecord(r.body, off)
		if err != nil {
			break
		}
		c.offset += r.offset + 8
		out = append(out, c)
		off += 8 + len(c.body)
	}
	return out
}

// find returns the first child of the given type, or false.
func find(r record, typ uint16) (record, bool) {
	for _, c := range children(r) {
		if c.typ == typ {
			return c, true
		}
	}
	return record{}, false
}

// currentUser is the "Current User" stream's atom.
type currentUser struct {
	offsetToCurrentEdit int
	encrypted           bool
}

func parseCurrentUser(data []byte) (currentUser, error) {
	r, err := readRecord(data, 0)
	if err != nil {
		return currentUser{}, err
	}
	if r.typ != rtCurrentUserAtom || len(r.body) < 12 {
		return currentUser{}, malformed("Current User stream does not start with a CurrentUserAtom")
	}
	token := binary.LittleEndian.Uint32(r.body[4:])
	return currentUser{
		offsetToCurrentEdit: int(binary.LittleEndian.Uint32(r.body[8:])),
		encrypted:           token == tokenEncrypted,
	}, nil
}

// persistDirectory follows the user-edit chain from the current edit back
// to the first, reading each edit's persist directory. Later edits win, so
// the walk records an id only the first time it sees it.
func persistDirectory(data []byte, offsetToCurrentEdit int) (map[uint32]int, uint32, error) {
	dir := map[uint32]int{}
	var docPersistID uint32
	seen := map[int]bool{}
	for off := offsetToCurrentEdit; off != 0; {
		if seen[off] {
			return nil, 0, malformed("user edit chain loops at %d", off)
		}
		seen[off] = true
		r, err := readRecord(data, off)
		if err != nil {
			return nil, 0, err
		}
		if r.typ != rtUserEditAtom || len(r.body) < 24 {
			return nil, 0, malformed("no UserEditAtom at %d", off)
		}
		if docPersistID == 0 {
			docPersistID = binary.LittleEndian.Uint32(r.body[16:])
		}
		dirOff := int(binary.LittleEndian.Uint32(r.body[12:]))
		d, err := readRecord(data, dirOff)
		if err != nil {
			return nil, 0, err
		}
		if d.typ != rtPersistDirectory {
			return nil, 0, malformed("no PersistDirectoryAtom at %d", dirOff)
		}
		for i := 0; i+4 <= len(d.body); {
			head := binary.LittleEndian.Uint32(d.body[i:])
			id, count := head&0xFFFFF, int(head>>20)
			i += 4
			for j := 0; j < count && i+4 <= len(d.body); j++ {
				if _, ok := dir[id+uint32(j)]; !ok {
					dir[id+uint32(j)] = int(binary.LittleEndian.Uint32(d.body[i:]))
				}
				i += 4
			}
		}
		off = int(binary.LittleEndian.Uint32(r.body[8:]))
	}
	return dir, docPersistID, nil
}

// text is one text run as stored: its TextHeaderAtom type and characters.
type text struct {
	kind   uint32
	chars  string
	style  []byte
	ruler  []byte
	fields []textField
	info   []byte
}

// slideRef is one entry of a slide list: which persisted container holds
// the slide, the slide's id, and the placeholder texts stored beside it.
type slideRef struct {
	persistID uint32
	slideID   uint32
	texts     []text
}

// slideList reads a SlideListWithText container into its entries.
func slideList(r record) []slideRef {
	var refs []slideRef
	var cur *slideRef
	var pending *text
	for _, c := range children(r) {
		switch c.typ {
		case rtSlidePersistAtom:
			if len(c.body) < 16 {
				continue
			}
			refs = append(refs, slideRef{
				persistID: binary.LittleEndian.Uint32(c.body[0:]),
				slideID:   binary.LittleEndian.Uint32(c.body[12:]),
			})
			cur = &refs[len(refs)-1]
			pending = nil
		case rtTextHeaderAtom:
			if cur == nil || len(c.body) < 4 {
				continue
			}
			cur.texts = append(cur.texts, text{kind: binary.LittleEndian.Uint32(c.body)})
			pending = &cur.texts[len(cur.texts)-1]
		case rtTextCharsAtom, rtTextBytesAtom:
			if pending != nil {
				pending.chars = decodeText(c)
			}
		case rtStyleTextPropAtom:
			if pending != nil {
				pending.style = c.body
			}
		case rtTextRulerAtom:
			if pending != nil {
				pending.ruler = c.body
			}
		case rtTextInfo:
			if pending != nil {
				pending.info = c.body
			}
		case rtSlideNumberField, rtDateTimeField, rtGenericDateField, rtFooterField:
			if pending != nil {
				pending.fields = appendTextField(pending.fields, c)
			}
		}
	}
	return refs
}

// decodeText decodes a TextCharsAtom (UTF-16LE) or TextBytesAtom (each
// byte the low half of a UTF-16 unit, so Latin-1).
func decodeText(r record) string {
	if r.typ == rtTextCharsAtom {
		u := make([]uint16, len(r.body)/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(r.body[2*i:])
		}
		return string(utf16.Decode(u))
	}
	runes := make([]rune, len(r.body))
	for i, b := range r.body {
		runes[i] = rune(b)
	}
	return string(runes)
}

// shape carries the OfficeArt records needed for rendering and placement.
type shape struct {
	path               officeart.Freeform
	kind               uint16
	flags              uint32
	shapeID, masterID  uint32
	picture            pictureRef
	printPicture       pictureRef
	fillType           uint32
	fillPicture        pictureRef
	pictureFillOffsets bool
	gradient           gradientProperties
	gradientBounds     bool
	crop               slidegeom.Crop
	rotation           float64
	text               *text
	placeholder        uint8
	textBox            TextBox
	groupBox           *anchor
	client, child      *anchor
	matrix             slidegeom.Matrix
	box                slidegeom.Rect
	adjustments        [2]int32
	adjustmentPresent  [2]bool
	style              ShapeStyle
	fillDefined        bool
	strokeDefined      bool
	line               lineProperties
	unsupportedArtwork bool
}

type anchor struct{ left, top, right, bottom int32 }

func (a anchor) rect() slidegeom.Rect {
	const factor = 72.0 / masterUnitsPerInch
	return slidegeom.Rect{
		X: float64(a.left) * factor, Y: float64(a.top) * factor,
		W: (float64(a.right) - float64(a.left)) * factor, H: (float64(a.bottom) - float64(a.top)) * factor,
	}
}

// drawingShapes keeps leaf shapes in paint order and resolves each group's
// coordinate system before visiting its members.
func drawingShapes(ctx context.Context, container record, outline []text) ([]shape, error) {
	drawing, _ := find(container, rtPPDrawing)
	dg, _ := find(drawing, rtArtDgContainer)
	root, ok := find(dg, rtArtSpgrContainer)
	if !ok {
		return nil, nil
	}
	var shapes []shape
	count := 0
	err := walkGroup(ctx, root, outline, slidegeom.Translate(0, 0), 0, &count, &shapes)
	return shapes, err
}

func walkGroup(ctx context.Context, group record, outline []text, parent slidegeom.Matrix, depth int, count *int, out *[]shape) error {
	if depth > slidegeom.MaxGroupDepth {
		return fmt.Errorf("%w: group nesting limit", ErrUnsupportedLayout)
	}
	if len(group.body) == 0 {
		return malformed("empty group container")
	}
	for off := 0; off < len(group.body); {
		if err := ctx.Err(); err != nil {
			return err
		}
		part, err := readRecord(group.body, off)
		if err != nil {
			return err
		}
		isFrame := off == 0
		off += 8 + len(part.body)
		(*count)++
		if *count > 8192 {
			return fmt.Errorf("%w: too many shapes", ErrUnsupportedLayout)
		}
		if part.typ == rtArtSpgrContainer && !isFrame {
			if err := walkGroup(ctx, part, outline, parent, depth+1, count, out); err != nil {
				return err
			}
			continue
		}
		if part.typ != rtArtSpContainer {
			return malformed("unexpected group member 0x%04X", part.typ)
		}
		s, err := parseShape(part, outline)
		if err != nil {
			return err
		}
		if (isFrame && depth == 0) || (!isFrame && s.flags&flagDeleted != 0) {
			continue
		}
		outer := s.client
		if s.child != nil {
			outer = s.child
		}
		if outer == nil {
			return fmt.Errorf("%w: missing shape anchor", ErrUnsupportedLayout)
		}
		box := outer.rect()
		if box.W < 0 || box.H < 0 {
			return malformed("negative shape bounds")
		}
		if !isFrame && (box.W == 0 || box.H == 0) &&
			s.kind == Rectangle && s.text == nil && s.placeholder == 0 && s.fillType == 0 &&
			!s.style.Filled && !s.style.Stroked && !s.unsupportedArtwork && s.flags&flagOLE == 0 &&
			len(s.path.Vertices) == 0 && len(s.path.Segments) == 0 {
			continue
		}
		flipH, flipV := s.flags&flagFlipH != 0, s.flags&flagFlipV != 0
		if isFrame {
			if s.groupBox == nil {
				return malformed("missing group coordinate system")
			}
			inner := s.groupBox.rect()
			if inner.W < 0 || inner.H < 0 {
				return malformed("negative group bounds")
			}
			sx, sy := 1.0, 1.0
			if inner.W != 0 {
				sx = box.W / inner.W
			}
			if inner.H != 0 {
				sy = box.H / inner.H
			}
			frame := slidegeom.Around(box.X+box.W/2, box.Y+box.H/2, inner.W, inner.H, sx, sy, s.rotation, flipH, flipV)
			parent = parent.Then(frame.Then(slidegeom.Translate(-inner.X, -inner.Y)))
			continue
		}
		if s.kind == Line || s.kind == StraightConnector {
			box.W, box.H = max(minLineExtent, box.W), max(minLineExtent, box.H)
		}
		s.box, s.matrix = box, parent.Then(slidegeom.Shape(box, s.rotation, flipH, flipV))
		*out = append(*out, s)
	}
	return nil
}

func longAnchor(b []byte, client bool) *anchor {
	if len(b) != 16 {
		return nil
	}
	x := int32(binary.LittleEndian.Uint32(b))
	y := int32(binary.LittleEndian.Uint32(b[4:]))
	if client {
		x, y = y, x
	}
	return &anchor{left: x, top: y, right: int32(binary.LittleEndian.Uint32(b[8:])), bottom: int32(binary.LittleEndian.Uint32(b[12:]))}
}

func parseShape(c record, outline []text) (shape, error) {
	s := shape{
		path:     officeart.Freeform{Right: 21600, Bottom: 21600},
		gradient: gradientProperties{opacity: 65536, backColor: 0xffffff, backOpacity: 65536, shadeType: 0x40000003},
		line:     lineProperties{start: arrowProperties{width: 1, length: 1}, end: arrowProperties{width: 1, length: 1}},
	}
	records := children(c)
	for _, r := range records {
		if r.typ == rtArtFSP && len(r.body) >= 8 {
			s.kind = r.instance
			s.shapeID = binary.LittleEndian.Uint32(r.body)
			s.flags = binary.LittleEndian.Uint32(r.body[4:])
		}
	}
	switch s.kind {
	case 0, Rectangle, RoundRectangle, Ellipse, Diamond, Triangle, RightTriangle, shapeRightArrow:
		s.style.Filled, s.style.Stroked = true, true
	case Line, StraightConnector:
		s.style.Stroked = true
	}
	s.style.Fill = 0xffffff
	s.style.StrokeWidth = 1
	var hasPrimaryOptions bool
	for _, r := range records {
		switch r.typ {
		case rtArtFSPGR:
			s.groupBox = longAnchor(r.body, false)
		case rtArtChildAnchor:
			s.child = longAnchor(r.body, false)
		case rtArtClientAnchor:
			if len(r.body) == 8 {
				short := func(i int) int32 { return int32(int16(binary.LittleEndian.Uint16(r.body[i:]))) }
				s.client = &anchor{left: short(2), top: short(0), right: short(4), bottom: short(6)}
			} else {
				s.client = longAnchor(r.body, true)
			}
		case 0xF00B: // OfficeArtFOPT
			hasPrimaryOptions = true
			if err := s.readProperties(r); err != nil {
				return shape{}, err
			}
		case rtArtClientTextbox:
			s.text = textboxText(r, outline)
		case rtArtClientData:
			if placeholder, ok := find(r, rtPlaceholderAtom); ok && len(placeholder.body) == 8 {
				// The placement ID identifies the placeholder kind. Some writers
				// retain this ID after detaching the shape from its layout slot.
				s.placeholder = placeholder.body[4]
				if binary.LittleEndian.Uint32(placeholder.body) != 0xffffffff {
					switch s.placeholder {
					case 0x0d, 0x0e, 0x0f, 0x10: // Title, Body, CenterTitle, SubTitle.
						s.textBox.FitPlaceholder = true
					}
				}
			}
		}
	}
	if s.kind == Rectangle && s.placeholder != 0 && s.text != nil && !hasPrimaryOptions {
		// An unstyled text placeholder is transparent. Rectangle defaults
		// would otherwise draw a visible frame around its text.
		s.style.Filled, s.style.Stroked = false, false
	}
	return s, nil
}

func (s *shape) setProperty(id uint16, value uint32) {
	switch id {
	case 0x0004: // rotation, signed 16.16 degrees
		s.rotation = float64(int32(value)) / 65536
	case 0x0081:
		s.textBox.Left = float64(int32(value)) / 12700
	case 0x0082:
		s.textBox.Top = float64(int32(value)) / 12700
	case 0x0083:
		s.textBox.Right = float64(int32(value)) / 12700
	case 0x0084:
		s.textBox.Bottom = float64(int32(value)) / 12700
	case 0x0085: // WrapText: msowrapNone.
		s.textBox.NoWrap = value == 2
	case 0x0087:
		s.textBox.Anchor = value
	case 0x00bf: // Text Boolean Properties.
		if value&(1<<17) != 0 {
			s.textBox.Grow = value&(1<<1) != 0
		}
	case 0x0100:
		s.crop.Top = float64(int32(value)) / 65536
	case 0x0101:
		s.crop.Bottom = float64(int32(value)) / 65536
	case 0x0102:
		s.crop.Left = float64(int32(value)) / 65536
	case 0x0103:
		s.crop.Right = float64(int32(value)) / 65536
	case 0x0140:
		s.path.Left = int32(value)
	case 0x0141:
		s.path.Top = int32(value)
	case 0x0142:
		s.path.Right = int32(value)
	case 0x0143:
		s.path.Bottom = int32(value)
	case geometryPath:
		s.path.Mode = value
	case 0x0147, 0x0148: // adjustValue, adjust2Value
		index := id - 0x0147
		s.adjustments[index], s.adjustmentPresent[index] = int32(value), true
	case 0x0180:
		s.fillType = value
	case 0x0183:
		s.gradient.backColor = value
	case 0x0184:
		s.gradient.backOpacity = value
	case 0x018b:
		s.gradient.angle = int32(value)
	case 0x018c:
		s.gradient.focus = int32(value)
	case 0x0189, 0x018a, 0x0195, 0x0198, 0x0199, 0x019a, 0x019b:
		s.pictureFillOffsets = s.pictureFillOffsets || value != 0
	case 0x019c:
		s.gradient.shadeType = value
	case 0x01c4: // Non-solid line fill.
		s.unsupportedArtwork = s.unsupportedArtwork || value != 0
	case 0x01cd:
		s.line.compound = value
	case 0x01ce:
		s.line.dash = value
	case 0x01d0:
		s.line.start.kind = value
	case 0x01d1:
		s.line.end.kind = value
	case 0x01d2:
		s.line.start.width = value
	case 0x01d3:
		s.line.start.length = value
	case 0x01d4:
		s.line.end.width = value
	case 0x01d5:
		s.line.end.length = value
	case 0x0182:
		s.gradient.opacity = value
	case 0x01c1: // line opacity
		s.unsupportedArtwork = s.unsupportedArtwork || value != 65536
	case 0x0181:
		s.style.Fill = value
	case 0x01c0:
		s.style.Stroke = value
	case 0x01cb:
		s.style.StrokeWidth = float64(value) / 12700
	case 0x01bf:
		if value&(1<<20) != 0 {
			s.fillDefined = true
			s.style.Filled = value&(1<<4) != 0
		}
		// Explicit fill bounds need a separate gradient coordinate system.
		if value&(1<<22) != 0 {
			s.gradientBounds = value&(1<<6) != 0
		}
	case 0x01ff:
		if value&(1<<19) != 0 {
			s.strokeDefined = true
			s.style.Stroked = value&(1<<3) != 0
		}
	case 0x0301: // hspMaster, the format source for unspecified properties.
		s.masterID = value
	}
}

// textboxText reads an OfficeArtClientTextbox: a TextHeaderAtom followed
// by the characters inline, or an OutlineTextRefAtom naming one of the
// slide's stored texts.
func textboxText(tb record, outline []text) *text {
	var t *text
	var ruler []byte
	var info []byte
	var fields []textField
	for _, r := range children(tb) {
		switch r.typ {
		case rtTextHeaderAtom:
			if len(r.body) >= 4 {
				t = &text{kind: binary.LittleEndian.Uint32(r.body)}
			}
		case rtTextCharsAtom, rtTextBytesAtom:
			if t == nil {
				t = &text{kind: txOther}
			}
			t.chars = decodeText(r)
		case rtStyleTextPropAtom:
			if t != nil {
				t.style = r.body
			}
		case rtTextRulerAtom:
			ruler = r.body
		case rtTextInfo:
			info = r.body
		case rtSlideNumberField, rtDateTimeField, rtGenericDateField, rtFooterField:
			fields = appendTextField(fields, r)
		case rtOutlineTextRefAtom:
			if len(r.body) >= 4 {
				i := int(binary.LittleEndian.Uint32(r.body))
				if i >= 0 && i < len(outline) {
					kind := outline[i].kind
					if t != nil {
						kind = t.kind
					}
					ref := outline[i]
					ref.kind = kind
					t = &ref
				}
			}
		}
	}
	if t != nil && ruler != nil {
		t.ruler = ruler
	}
	if t != nil && len(fields) != 0 {
		t.fields = append(append([]textField(nil), t.fields...), fields...)
	}
	if t != nil && info != nil {
		t.info = info
	}
	return t
}
