package docconvert

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	subsetfont "github.com/gpdf-dev/gpdf/pdf/font"
	"github.com/hanxi/cups-web/docconvert/internal/pdfcmap"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

type pdfCJKEncoding struct {
	codes    map[uint32]pdfCJKGlyph
	glyphs   map[uint16]uint16 // Original CID to replacement glyph for used codes.
	vertical bool
	targets  []pdfCJKTarget
}

type pdfCJKGlyph struct{ cid, glyph uint16 }

type pdfCJKTarget struct {
	parent, child types.Dict
}

type pdfCJKFallback struct {
	input           io.ReaderAt
	size            int64
	program         []byte
	font            *sfnt.Font
	encodings       map[string]*pdfCJKEncoding
	verticalLookups cjkVerticalLookups
	verticalLoaded  bool
}

func (f *pdfCJKFallback) load() error {
	if f.font != nil {
		return nil
	}
	if len(f.program) < 12 || binary.BigEndian.Uint32(f.program) != 0x00010000 {
		return errors.New("CJK replacement requires a standalone TrueType font")
	}
	parsed, err := sfnt.Parse(f.program)
	if err != nil {
		return err
	}
	f.font = parsed
	f.encodings = make(map[string]*pdfCJKEncoding)
	return nil
}

func fontSubsetDescriptor(doc *model.Context, program []byte, face *sfnt.Font, glyphIDs []uint16, flags int) (types.Dict, error) {
	name, err := face.Name(nil, sfnt.NameIDPostScript)
	if err != nil || name == "" {
		return nil, errors.New("replacement font lacks a PostScript name")
	}
	bounds, err := face.Bounds(nil, fixed.I(1000), font.HintingNone)
	if err != nil {
		return nil, err
	}
	metrics, err := face.Metrics(nil, fixed.I(1000), font.HintingNone)
	if err != nil {
		return nil, err
	}
	// Check the selected outlines before passing the TrueType data to the
	// subsetter. The subset retains glyph IDs, including composite components.
	var buf sfnt.Buffer
	for _, id := range glyphIDs {
		if _, err := face.LoadGlyph(&buf, sfnt.GlyphIndex(id), fixed.I(1000), nil); err != nil {
			return nil, fmt.Errorf("read replacement glyph %d: %w", id, err)
		}
	}
	subset, err := subsetfont.SubsetTrueType(program, glyphIDs)
	if err != nil {
		return nil, err
	}
	stream, err := storeCMapStream(doc, subset, types.Dict{"Length1": types.Integer(len(subset))})
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(subset)
	var prefix [6]byte
	for i := range prefix {
		prefix[i] = 'A' + digest[i]%26
	}
	fontName := types.Name(string(prefix[:]) + "+" + name)
	return types.Dict{
		"Type": types.Name("FontDescriptor"), "FontName": fontName, "Flags": types.Integer(flags),
		"FontBBox":  types.NewNumberArray(float64(bounds.Min.X.Floor()), float64(-bounds.Max.Y.Ceil()), float64(bounds.Max.X.Ceil()), float64(-bounds.Min.Y.Floor())),
		"Ascent":    types.Integer(metrics.Ascent.Ceil()),
		"Descent":   types.Integer(-metrics.Descent.Ceil()),
		"CapHeight": types.Integer(metrics.CapHeight.Round()),
		"StemV":     types.Integer(80), "ItalicAngle": types.Integer(0), "FontFile2": stream,
	}, nil
}

func (f *pdfCJKFallback) prepare(doc *model.Context, parent types.Dict) error {
	value, err := doc.Dereference(parent["Encoding"])
	if err != nil {
		return err
	}
	name, ok := value.(types.Name)
	if !ok || !pdfcmap.SupportsAdobeGB1(name.Value()) {
		return errors.New("unsupported CJK font encoding for replacement")
	}
	descendants, err := doc.DereferenceArray(parent["DescendantFonts"])
	if err != nil || len(descendants) != 1 {
		return errors.New("CJK replacement requires one descendant font")
	}
	source, err := doc.DereferenceDict(descendants[0])
	if err != nil || source == nil {
		return errors.New("CJK descendant font is unreadable")
	}
	info, err := doc.DereferenceDict(source["CIDSystemInfo"])
	if err != nil {
		return err
	}
	registry, _, registryErr := doc.DereferenceStringEntry(info, "Registry")
	ordering, _, orderingErr := doc.DereferenceStringEntry(info, "Ordering")
	if registryErr != nil || orderingErr != nil || registry == nil || ordering == nil || *registry != "Adobe" || *ordering != "GB1" {
		return errors.New("font does not declare Adobe-GB1 character IDs")
	}
	if err := f.load(); err != nil {
		return err
	}
	encoding, ok := f.encodings[name.Value()]
	if !ok {
		encoding, err = f.buildEncoding(name.Value())
		if err != nil {
			return err
		}
		f.encodings[name.Value()] = encoding
	}

	// A descendant can be shared by fonts with distinct encodings. Give this
	// parent its own dictionary and retain the original advance widths.
	child := source.Clone().(types.Dict)
	child.Update("Type", types.Name("Font"))
	child.Update("Subtype", types.Name("CIDFontType2"))
	encoding.targets = append(encoding.targets, pdfCJKTarget{parent, child})
	return nil
}

func (f *pdfCJKFallback) buildEncoding(name string) (*pdfCJKEncoding, error) {
	vertical := strings.HasSuffix(name, "-V")
	if vertical && !f.verticalLoaded {
		lookups, err := loadCJKVerticalLookups(f.program)
		if err != nil {
			return nil, err
		}
		f.verticalLookups, f.verticalLoaded = lookups, true
	}
	codes := make(map[uint32]pdfCJKGlyph)
	var buf sfnt.Buffer
	err := pdfcmap.AdobeGB1Characters(name, func(code uint32, cid uint16, r rune, alternate bool) {
		glyph, err := f.font.GlyphIndex(&buf, r)
		if err != nil || glyph == 0 {
			return
		}
		if alternate {
			glyph = f.verticalLookups.substitute(glyph)
			if glyph == 0 && r == '\u2014' {
				// Some CJK fonts encode the vertical em dash separately
				// without listing it as a 'vert' substitution.
				glyph, err = f.font.GlyphIndex(&buf, '\uFE31')
				if err != nil {
					return
				}
			}
			if glyph == 0 || int(glyph) >= f.font.NumGlyphs() {
				return
			}
		}
		codes[code] = pdfCJKGlyph{cid, uint16(glyph)}
	})
	if err != nil {
		return nil, err
	}
	if len(codes) == 0 {
		return nil, errors.New("replacement font has no glyphs for the CJK encoding")
	}
	return &pdfCJKEncoding{codes: codes, glyphs: make(map[uint16]uint16), vertical: vertical}, nil
}

func (f *pdfCJKFallback) embedSubset(doc *model.Context) error {
	glyphIDs := []uint16{0} // .notdef
	for _, encoding := range f.encodings {
		for _, glyph := range encoding.glyphs {
			glyphIDs = append(glyphIDs, glyph)
		}
	}
	slices.Sort(glyphIDs)
	fontDict, err := fontSubsetDescriptor(doc, f.program, f.font, slices.Compact(glyphIDs), 4)
	if err != nil {
		return err
	}
	descriptor, err := doc.IndRefForNewObject(fontDict)
	if err != nil {
		return err
	}
	for _, encoding := range f.encodings {
		var highest uint16
		for cid := range encoding.glyphs {
			highest = max(highest, cid)
		}
		glyphs := make([]byte, 2*(int(highest)+1))
		for cid, glyph := range encoding.glyphs {
			binary.BigEndian.PutUint16(glyphs[2*int(cid):], glyph)
		}
		mapping, err := storeCMapStream(doc, glyphs, nil)
		if err != nil {
			return err
		}
		for _, target := range encoding.targets {
			target.child.Update("BaseFont", fontDict["FontName"])
			target.child.Update("FontDescriptor", *descriptor)
			target.child.Update("CIDToGIDMap", mapping)
			ref, err := doc.IndRefForNewObject(target.child)
			if err != nil {
				return err
			}
			target.parent.Update("BaseFont", fontDict["FontName"])
			target.parent.Update("DescendantFonts", types.Array{*ref})
		}
	}
	return nil
}

func (f *pdfCJKFallback) checkGlyphs(ctx context.Context, source *model.Context) error {
	catalog, err := source.Catalog()
	if err != nil {
		return err
	}
	if catalog["OCProperties"] != nil || catalog["AcroForm"] != nil {
		return errors.New("CJK font coverage cannot be verified in optional layers or form fields")
	}
	doc, err := pdf.Open(ctx, f.input, f.size, pdf.WithDisplayListCache(false))
	if err != nil {
		return err
	}
	defer doc.Close()
	if doc.NumPages() != source.PageCount {
		return errors.New("CJK font verification could not match the PDF page tree")
	}
	found := false
	for i := range doc.NumPages() {
		pageDict, _, _, err := source.PageDict(ctx, i+1, false)
		if err != nil {
			return err
		}
		annotations, err := source.DereferenceArray(pageDict["Annots"])
		if err != nil {
			return err
		}
		for _, annot := range annotations {
			dict, err := source.DereferenceDict(annot)
			if err != nil {
				return err
			}
			if dict["AP"] != nil {
				return errors.New("CJK font coverage cannot be verified in annotation appearances")
			}
		}
		page, err := doc.Page(i)
		if err != nil {
			return err
		}
		if err := page.Walk(ctx, func(item displaylist.Item) error {
			return f.checkItem(item, &found, 0)
		}); err != nil {
			return err
		}
	}
	if !found {
		return errors.New("no source CJK glyphs could be verified")
	}
	return nil
}

func (f *pdfCJKFallback) checkItem(item displaylist.Item, found *bool, depth int) error {
	if depth > 64 {
		return errors.New("CJK glyph verification exceeded drawing depth")
	}
	if mask := item.Base().SoftMask; mask != nil {
		for _, child := range mask.Items {
			if err := f.checkItem(child, found, depth+1); err != nil {
				return err
			}
		}
	}
	var fill, stroke *displaylist.Paint
	switch item := item.(type) {
	case *displaylist.Group:
		for _, child := range item.Items {
			if err := f.checkItem(child, found, depth+1); err != nil {
				return err
			}
		}
	case *displaylist.Path:
		fill, stroke = item.Fill, item.Stroke
	case *displaylist.TextRun:
		fill, stroke = &item.Fill, item.Stroke
		if item.Font == nil || item.Font.Kind == "Type3" {
			return errors.New("CJK font coverage cannot be verified inside a Type 3 glyph program")
		}
		if !item.Font.Embedded && strings.HasPrefix(item.Font.Kind, "CIDFontType") {
			for _, glyph := range item.Glyphs {
				if !f.recordGlyph(glyph, item.Vertical) {
					return fmt.Errorf("replacement font lacks verified glyph for %s code 0x%X", item.Font.BaseFont, glyph.Code)
				}
				*found = true
			}
		}
	}
	for _, paint := range []*displaylist.Paint{fill, stroke} {
		if paint == nil || paint.Pattern == nil {
			continue
		}
		if len(paint.Pattern.Content) > 0 && len(paint.Pattern.Items) == 0 {
			return errors.New("CJK font coverage cannot be verified in an unreadable pattern")
		}
		for _, child := range paint.Pattern.Items {
			if err := f.checkItem(child, found, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func (f *pdfCJKFallback) recordGlyph(glyph displaylist.Glyph, vertical bool) bool {
	found := false
	for _, encoding := range f.encodings {
		candidate, ok := encoding.codes[glyph.Code]
		if ok && uint32(candidate.cid) == glyph.CID && encoding.vertical == vertical {
			if previous := encoding.glyphs[candidate.cid]; previous != 0 && previous != candidate.glyph {
				return false
			}
			encoding.glyphs[candidate.cid] = candidate.glyph
			found = true
		}
	}
	return found
}
