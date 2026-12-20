// Adapted from HoLu-Labs/fuzzy_dirstat/pagination (MIT). See LICENSE-fuzzy-dirstat.

package legacyppt

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb"
	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/officebinary"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
)

const (
	maxStreamBytes    = 64 << 20
	documentStream    = "PowerPoint Document"
	currentUserStream = "Current User"
)

var ErrUnsupportedLayout = errors.New("unsupported legacy PowerPoint drawing")

type Element struct {
	Text          string
	TextColor     uint32
	TextBox       *TextBox
	Image         officeart.Picture
	Crop          slidegeom.Crop
	Width, Height float64
	Transform     slidegeom.Matrix
	Kind          uint16
	Style         ShapeStyle
	Line          *LineStyle
	Paths         []slidegeom.Path
	SlideFill     bool
	Gradient      *LinearGradient
	Rectangular   *RectangularGradient
	Tile          *TileFill
	Shadows       []ShapeShadow
	// FillTransparency is the fraction of underlying artwork visible through
	// a solid fill. Line and text paint retain their own opacity.
	FillTransparency float64
}

// ShapeShadow is a silhouette offset in slide points, before the shape paints.
type ShapeShadow struct {
	Offset    slidegeom.Point
	Color     uint32
	EdgesOnly bool // An embossed edge leaves the original shape interior intact.
}

type ShapeStyle struct {
	Fill, Stroke    uint32
	Filled, Stroked bool
	StrokeWidth     float64
	StrokeDashes    []float64
}

type Slide struct {
	Number         int
	Width, Height  float64
	Background     *Background
	MasterElements []Element // Inherited artwork, drawn before Elements.
	Elements       []Element
}

// Read returns printable slide geometry, text boxes, and embedded pictures.
// A presentation with no slides can print one blank page at its saved size.
// Complex OfficeArt drawings are refused to avoid missing printed content.
func Read(ctx context.Context, data []byte) ([]Slide, error) {
	return readAt(ctx, data, time.Now())
}

func readAt(ctx context.Context, data []byte, now time.Time) ([]Slide, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) >= 8 && string(data[:4]) == ppt4Magic {
		switch version := binary.LittleEndian.Uint32(data[4:8]); version {
		case 2:
			return readPowerPoint2(ctx, data)
		case 3:
			return readPowerPoint34(ctx, data, 3)
		}
	}
	if len(data) >= 8 && string(data[:4]) == ppt4MacMagic && binary.BigEndian.Uint32(data[4:8]) == 3 {
		return readPowerPoint34(ctx, data, 3)
	}
	const macBinaryHeaderSize = 128
	if len(data) >= macBinaryHeaderSize && data[0] == 0 && data[1] >= 1 && data[1] <= 63 &&
		string(data[65:73]) == "SLD3PPT3" {
		start := uint64(macBinaryHeaderSize)
		if data[122] >= 129 {
			// MacBinary II and III align the data fork after any secondary header.
			secondary := uint64(binary.BigEndian.Uint16(data[120:122]))
			start += (secondary + macBinaryHeaderSize - 1) &^ (macBinaryHeaderSize - 1)
		}
		size := uint64(binary.BigEndian.Uint32(data[83:87]))
		if size < ppt4HeaderSize || start+size > uint64(len(data)) {
			return nil, malformed("invalid MacBinary PowerPoint 3.0 data fork bounds")
		}
		return readPowerPoint34(ctx, data[start:start+size], 3)
	}
	container, err := cfb.Open(data)
	if err != nil {
		return nil, err
	}
	stream, err := readStream(container, documentStream)
	if err != nil {
		legacyStream, ok := officebinary.RootStream(container, "PP40")
		if !ok {
			return nil, err
		}
		legacyData, readErr := legacyStream.Read(maxStreamBytes, "PP40")
		if readErr != nil {
			return nil, readErr
		}
		return readPowerPoint4(ctx, legacyData)
	}
	if isPowerPoint95(stream) {
		return readPowerPoint95(ctx, stream)
	}
	d, err := open(container, stream)
	if err != nil {
		return nil, err
	}
	if len(d.slides) > 1000 {
		return nil, errors.New("legacy presentation exceeds the slide budget")
	}
	slideWidth, slideHeight := float64(d.width)*pointsPerMasterUnit, float64(d.height)*pointsPerMasterUnit
	if slideWidth < 36 || slideWidth > 3000 || slideHeight < 36 || slideHeight > 3000 {
		return nil, errors.New("invalid legacy presentation dimensions")
	}
	if len(d.slides) == 0 {
		return []Slide{{Width: slideWidth, Height: slideHeight}}, nil
	}
	slides := make([]Slide, 0, len(d.slides))
	for index, ref := range d.slides {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		container, err := d.container(ref.persistID, rtSlide)
		if err != nil {
			return nil, err
		}
		if info, ok := find(container, rtSlideShowInfo); ok {
			if len(info.body) != 16 {
				return nil, malformed("slide %d: invalid slide show info", index+1)
			}
			const hiddenFlag = 1 << 2
			if binary.LittleEndian.Uint16(info.body[10:])&hiddenFlag != 0 && !d.printHidden {
				continue
			}
		}
		slide := Slide{Number: index + 1, Width: slideWidth, Height: slideHeight}
		slide.Background, err = d.background(container)
		if err != nil {
			return nil, fmt.Errorf("slide %d: %w", index+1, err)
		}
		shapes, err := drawingShapes(ctx, container, ref.texts)
		if err != nil {
			return nil, fmt.Errorf("slide %d: %w", index+1, err)
		}
		scheme := d.slideColors(container)
		textStyles := d.slideTextMaster(container)
		masters := d.masterChain(container)
		if err := d.inheritShapePaint(ctx, masters, shapes); err != nil {
			return nil, fmt.Errorf("slide %d shape style: %w", index+1, err)
		}
		footer := d.footerForSlide(container, index, masters, now)
		slide.Elements, err = d.masterArtwork(ctx, masters, footer, textStyles)
		if err != nil {
			return nil, fmt.Errorf("slide %d master artwork: %w", index+1, err)
		}
		inherited, err := d.masterFooterShapes(ctx, masters, shapes, footer)
		if err != nil {
			return nil, fmt.Errorf("slide %d footer: %w", index+1, err)
		}
		shapes = append(inherited, shapes...)
		for _, shape := range shapes {
			if isFooterPlaceholder(shape.placeholder) {
				if footer.set && !footer.enabled(shape.placeholder) {
					continue
				}
				if footer.visible(shape.placeholder) {
					shape = shape.withFooterText()
				}
			}
			item, err := d.element(shape, scheme, textStyles, footer.values)
			if err != nil {
				return nil, fmt.Errorf("slide %d: %w", index+1, err)
			}
			slide.Elements = append(slide.Elements, item)
		}
		if len(shapes) == len(inherited) && len(ref.texts) > 0 {
			return nil, fmt.Errorf("slide %d: %w: unresolved slide text", index+1, ErrUnsupportedLayout)
		}
		slides = append(slides, slide)
	}
	if len(slides) == 0 {
		return nil, fmt.Errorf("%w: presentation contains no printable slides", ErrUnsupportedLayout)
	}
	return slides, nil
}

func (d *deck) element(s shape, scheme []byte, styles slideTextStyles, values slideFieldValues) (Element, error) {
	if s.box.W <= 0 || s.box.H <= 0 {
		return Element{}, fmt.Errorf("%w: shape %d", ErrUnsupportedLayout, s.kind)
	}
	// An OLE picture frame can carry the slide's printable appearance as a
	// BLIP. Only resolve that image through the normal picture path.
	if s.flags&flagOLE != 0 && (s.kind != shapePictureFrame || s.picture.empty() && s.printPicture.empty()) {
		return Element{}, fmt.Errorf("%w: embedded object without a picture preview", ErrUnsupportedLayout)
	}
	item := Element{Width: s.box.W, Height: s.box.H, Transform: s.matrix, Kind: s.kind, Style: s.style}
	var err error
	if s.fillType != 0 && s.kind != shapePictureFrame {
		if !s.style.Filled || len(s.path.Vertices) != 0 || len(s.path.Segments) != 0 {
			return Element{}, fmt.Errorf("%w: shape %d fill type %d", ErrUnsupportedLayout, s.kind, s.fillType)
		}
		switch {
		case s.kind == Rectangle && (s.fillType == 2 || s.fillType == 3) && !s.pictureFillOffsets:
			if s.gradient.opacity != 65536 {
				return Element{}, fmt.Errorf("%w: picture fill opacity", ErrUnsupportedLayout)
			}
			item.Image, err = d.resolvePicture(s.fillPicture)
			if s.fillType == 2 {
				item.Tile = &TileFill{}
			}
			item.Style.Filled = false
		case solidPrimitive(s.kind) && s.fillType == 9:
			if s.gradient.opacity != 65536 {
				return Element{}, fmt.Errorf("%w: background fill opacity", ErrUnsupportedLayout)
			}
			item.SlideFill = true
			item.Style.Filled = false
		case solidPrimitive(s.kind) && !s.gradientBounds && (s.fillType == 4 || s.fillType == 7):
			item.Gradient, err = s.gradient.linear(s.style.Fill, scheme, s.fillType == 7)
			item.Style.Filled = false
		default:
			return Element{}, fmt.Errorf("%w: shape %d fill type %d", ErrUnsupportedLayout, s.kind, s.fillType)
		}
		if err != nil {
			return Element{}, err
		}
	}
	switch {
	case s.kind == shapePictureFrame:
		item.Crop = s.crop
		item.Image, err = d.framePicture(s)
	case len(s.path.Vertices) != 0 || len(s.path.Segments) != 0:
		if s.unsupportedArtwork {
			return Element{}, fmt.Errorf("%w: custom shape styling", ErrUnsupportedLayout)
		}
		item.Paths, err = s.freeformPaths()
		if err == nil {
			paintFill, paintStroke := false, false
			for _, path := range item.Paths {
				paintFill = paintFill || !path.NoFill
				paintStroke = paintStroke || !path.NoStroke
			}
			item.Style.Filled = item.Style.Filled && paintFill
			item.Style.Stroked = item.Style.Stroked && paintStroke
			if item.Style.Filled && s.gradient.opacity != 65536 {
				return Element{}, fmt.Errorf("%w: custom shape fill opacity", ErrUnsupportedLayout)
			}
			err = item.Style.resolveColors(scheme)
		}
	default:
		switch s.kind {
		case Rectangle, RoundRectangle, Ellipse, Diamond, Triangle, RightTriangle, Line, StraightConnector, shapeTextBox, shapeRightArrow:
			if s.unsupportedArtwork {
				return Element{}, fmt.Errorf("%w: shape %d styling", ErrUnsupportedLayout, s.kind)
			}
			err = item.Style.resolveColors(scheme)
			if item.Style.Filled && s.fillType == 0 {
				if s.gradient.opacity > 65536 {
					return Element{}, fmt.Errorf("%w: shape %d fill opacity", ErrUnsupportedLayout, s.kind)
				}
				item.FillTransparency = 1 - float64(s.gradient.opacity)/65536
			}
			switch s.kind {
			case RoundRectangle:
				item.Paths = []slidegeom.Path{s.roundedRectangle()}
				inset := s.cornerRadius() * (1 - 1/math.Sqrt2)
				s.textBox.Left += inset
				s.textBox.Right += inset
				s.textBox.Top += inset
				s.textBox.Bottom += inset
			case shapeRightArrow:
				item.Paths = s.rightArrow()
			}
		default:
			if s.text == nil {
				return Element{}, fmt.Errorf("%w: shape %d", ErrUnsupportedLayout, s.kind)
			}
		}
	}
	if err != nil {
		return Element{}, err
	}
	if item.Style.Stroked {
		if err := s.line.apply(&item); err != nil {
			return Element{}, err
		}
		if item.Line != nil {
			item.Line.Horizontal = s.box.H == minLineExtent
			item.Line.Vertical = s.box.W == minLineExtent
		}
	}
	if s.text != nil {
		text := strings.NewReplacer("\r\n", "\n", "\r", "\n", "\v", "\n").Replace(s.text.chars)
		item.Text = strings.TrimRight(text, "\n")
		if item.Text != "" {
			const maxTextBytes = 4 << 20
			if len(s.text.chars) > maxTextBytes {
				return Element{}, fmt.Errorf("%w: slide text exceeds the render budget", ErrUnsupportedLayout)
			}
			var err error
			if s.placeholder == 0 {
				styles = slideTextStyles{}
			}
			s.textBox.Paragraphs, err = slideTextParagraphs(*s.text, d.fontNames, styles, scheme, values)
			if err != nil {
				return Element{}, err
			}
			item.TextBox = &s.textBox
			if len(s.text.fields) != 0 {
				var paragraphs []string
				for _, paragraph := range item.TextBox.Paragraphs {
					paragraphs = append(paragraphs, paragraph.Text)
				}
				item.Text = strings.Join(paragraphs, "\n")
			}
		}
		if len(scheme) >= 8 {
			item.TextColor = binary.LittleEndian.Uint32(scheme[4:]) & 0xffffff
		}
	}
	return item, nil
}

func solidPrimitive(kind uint16) bool {
	switch kind {
	case Rectangle, Ellipse, Diamond, Triangle, RightTriangle:
		return true
	default:
		return false
	}
}

func (s *ShapeStyle) resolveColors(scheme []byte) error {
	var err error
	if s.Filled {
		s.Fill, err = drawingColor(s.Fill, scheme)
	}
	if err == nil && s.Stroked {
		if s.StrokeWidth > 100 {
			return fmt.Errorf("%w: invalid shape line width", ErrUnsupportedLayout)
		}
		s.Stroke, err = drawingColor(s.Stroke, scheme)
	}
	return err
}

func (d *deck) slideColors(slide record) []byte {
	atom, _ := find(slide, rtSlideAtom)
	if len(atom.body) >= 22 && binary.LittleEndian.Uint16(atom.body[20:])&flagMasterScheme != 0 {
		masterID := binary.LittleEndian.Uint32(atom.body[12:])
		if master, ok := d.master(masterID); ok {
			if scheme, ok := find(master, rtColorScheme); ok {
				return scheme.body
			}
		}
	}
	scheme, _ := find(slide, rtColorScheme)
	return scheme.body
}

func (d *deck) master(id uint32) (record, bool) {
	persistID, ok := d.masters[id]
	if !ok {
		return record{}, false
	}
	off, ok := d.dir[persistID]
	if !ok {
		return record{}, false
	}
	master, err := readRecord(d.data, off)
	return master, err == nil && (master.typ == rtMainMaster || master.typ == rtSlide) && master.isContainer()
}

// Some writers leave the default master out of the master list, or give it
// a stale persist ID. Recover its reference only when the current directory
// contains exactly one main master.
func (d *deck) recoverDefaultMaster() {
	const defaultMaster = 0x80000000
	if _, ok := d.master(defaultMaster); ok {
		return
	}
	var candidate uint32
	for id, offset := range d.dir {
		master, err := readRecord(d.data, offset)
		if err == nil && master.typ == rtMainMaster && master.isContainer() {
			if candidate != 0 {
				return
			}
			candidate = id
		}
	}
	if candidate != 0 {
		d.masters[defaultMaster] = candidate
	}
}

func drawingColor(ref uint32, scheme []byte) (uint32, error) {
	switch ref >> 24 {
	case 0, 2, 4: // literal RGB, palette RGB, system RGB
		return ref & 0xffffff, nil
	case 8: // index into the slide's color scheme
		index := int(ref & 0xff)
		if index < 8 && (index+1)*4 <= len(scheme) {
			return binary.LittleEndian.Uint32(scheme[index*4:]) & 0xffffff, nil
		}
	}
	return 0, fmt.Errorf("%w: shape color reference 0x%08x", ErrUnsupportedLayout, ref)
}

// deck contains the presentation stream and persisted slide references.
type deck struct {
	data              []byte
	dir               map[uint32]int
	slides            []slideRef
	masters           map[uint32]uint32
	width, height     int32
	printHidden       bool
	blips             []record
	pictures          []byte
	imageCache        map[uint32]officeart.Picture
	fontNames         map[uint16]string
	documentTextStyle []masterTextLevel
	masterTextStyles  map[uint32]masterTextKinds
	firstSlideNumber  int
	omitTitleFooter   bool
	documentFooter    slideHeadersFooters
	documentLanguage  uint16
	masterShapes      map[int][]shape
}

func open(c *cfb.Container, data []byte) (*deck, error) {
	cu, err := readStream(c, currentUserStream)
	if err != nil {
		return nil, err
	}
	user, err := parseCurrentUser(cu)
	if err != nil {
		return nil, err
	}
	if user.encrypted {
		return nil, fmt.Errorf("%w: password-protected presentation", extraction.ErrEncrypted)
	}
	dir, docID, err := persistDirectory(data, user.offsetToCurrentEdit)
	if err != nil {
		return nil, err
	}
	d := &deck{
		data: data, dir: dir,
		masters: make(map[uint32]uint32), masterTextStyles: make(map[uint32]masterTextKinds),
		firstSlideNumber: 1, masterShapes: make(map[int][]shape),
	}
	document, err := d.container(docID, rtDocument)
	if err != nil {
		return nil, err
	}
	atoms := children(document)
	endDocument := false
	for _, atom := range atoms {
		switch {
		case atom.typ == rtCryptSession10:
			return nil, fmt.Errorf("%w: password-protected presentation", extraction.ErrEncrypted)
		case atom.typ == 1001 && len(atom.body) >= 8: // DocumentAtom / slideSize
			d.width = int32(binary.LittleEndian.Uint32(atom.body))
			d.height = int32(binary.LittleEndian.Uint32(atom.body[4:]))
			if len(atom.body) >= 34 {
				d.firstSlideNumber = int(binary.LittleEndian.Uint16(atom.body[32:]))
			}
			if len(atom.body) >= 38 {
				d.omitTitleFooter = atom.body[37] != 0
			}
		case atom.typ == rtHeadersFooters && atom.instance == 3:
			d.documentFooter = readSlideHeadersFooters(atom)
		case atom.typ == rtPrintOptions:
			if len(atom.body) != 5 || atom.body[2] > 1 {
				return nil, malformed("invalid presentation print options")
			}
			d.printHidden = atom.body[2] == 1
		case atom.typ == 1035: // PPDrawingGroup
			drawing, _ := find(atom, 0xF000)  // OfficeArtDggContainer
			store, _ := find(drawing, 0xF001) // OfficeArtBStoreContainer
			d.blips = children(store)
		case atom.typ == rtDocInfoList:
			if defaults, ok := find(atom, rtTextInfoDefault); ok {
				reader := textStyleReader{data: defaults.body}
				d.documentLanguage = reader.readTextLanguage()
			}
			if fonts, ok := find(atom, rtFontCollection); ok {
				d.fontNames = make(map[uint16]string)
				for _, font := range children(fonts) {
					if font.typ == rtFontEntityAtom && len(font.body) >= 64 {
						name := decodeText(record{typ: rtTextCharsAtom, body: font.body[:64]})
						d.fontNames[font.instance], _, _ = strings.Cut(name, "\x00")
					}
				}
			}
			if defaults, ok := find(atom, rtTextMasterStyle); ok {
				d.documentTextStyle = readMasterTextStyle(defaults, d.fontNames)
			}
		case atom.typ == rtSlideListWithText && atom.instance == listSlides:
			refs := slideList(atom)
			if len(refs) == 0 {
				return nil, malformed("invalid slide list")
			}
			d.slides = append(d.slides, refs...)
		case atom.typ == rtSlideListWithText && atom.instance == 1:
			for _, master := range slideList(atom) {
				d.masters[master.slideID] = master.persistID
			}
		case atom.typ == rtEndDocumentAtom:
			endDocument = atom.version == 0 && atom.instance == 0 && len(atom.body) == 0
		}
	}
	if d.width <= 0 || d.height <= 0 {
		return nil, malformed("missing slide dimensions")
	}
	if len(d.slides) == 0 {
		// The slide list is optional, but a truncated container cannot
		// establish that it was intentionally omitted.
		if !endDocument {
			return nil, malformed("incomplete empty presentation")
		}
		last := atoms[len(atoms)-1]
		if last.offset+8+len(last.body) != document.offset+8+len(document.body) {
			return nil, malformed("truncated empty presentation")
		}
	}
	d.recoverDefaultMaster()
	if pictures, ok := officebinary.RootStream(c, "Pictures"); ok && len(d.blips) > 0 {
		d.pictures, err = pictures.Read(maxStreamBytes, "Pictures")
		if err != nil {
			return nil, err
		}
	}
	return d, nil
}

func readStream(c *cfb.Container, name string) ([]byte, error) {
	entry, ok := officebinary.RootStream(c, name)
	if !ok {
		return nil, malformed("no %s stream", name)
	}
	return entry.Read(maxStreamBytes, name)
}

// container reads the persisted container with the given id, checking its
// type.
func (d *deck) container(id uint32, typ uint16) (record, error) {
	off, ok := d.dir[id]
	if !ok {
		return record{}, malformed("persist id %d is not in the directory", id)
	}
	r, err := readRecord(d.data, off)
	if err != nil {
		return record{}, err
	}
	if r.typ != typ {
		return record{}, malformed("persist id %d is record 0x%04X, not 0x%04X", id, r.typ, typ)
	}
	return r, nil
}
