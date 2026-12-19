package docconvert

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/LaPingvino/inquire/pdfparse"
	"github.com/benoitkugler/textlayout/fonts/simpleencodings"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

type pdfWinAnsiFallback struct {
	face    *sfnt.Font
	glyphs  map[rune]uint16
	targets []pdfWinAnsiTarget
}

type pdfWinAnsiEncoding [256]struct{ glyph, text rune }

type pdfWinAnsiTarget struct {
	dict, originalDescriptor types.Dict
	encoding                 pdfWinAnsiEncoding
}

func (f *pdfWinAnsiFallback) prepare(doc *model.Context, dict types.Dict) error {
	original, err := doc.DereferenceDict(dict["FontDescriptor"])
	if err != nil {
		return err
	}
	flags, err := doc.DereferenceInteger(original["Flags"])
	if err != nil {
		return err
	}
	if flags != nil && flags.Value()&4 != 0 {
		return errors.New("symbolic simple font cannot be replaced using WinAnsi")
	}

	first, last, err := simpleFontCodeRange(doc, dict)
	if err != nil {
		return err
	}
	if _, err := pdfNumbers(doc, dict["Widths"], last-first+1); err != nil {
		return fmt.Errorf("original WinAnsi widths: %w", err)
	}
	encoding, err := readWinAnsiEncoding(doc, dict["Encoding"])
	if err != nil {
		return err
	}
	if f.face == nil {
		f.face, err = sfnt.Parse(goregular.TTF)
		if err != nil {
			return err
		}
		f.glyphs = make(map[rune]uint16)
	}
	var buf sfnt.Buffer
	// Cover all defined code slots, including text in forms and appearances.
	for code, entry := range encoding {
		if entry.glyph == 0 || f.glyphs[entry.glyph] != 0 {
			continue
		}
		glyph, err := f.face.GlyphIndex(&buf, entry.glyph)
		if err != nil || glyph == 0 {
			return fmt.Errorf("WinAnsi replacement lacks %U at code 0x%02X", entry.glyph, code)
		}
		f.glyphs[entry.glyph] = uint16(glyph)
	}
	f.targets = append(f.targets, pdfWinAnsiTarget{dict, original, encoding})
	return nil
}

func simpleFontCodeRange(doc *model.Context, dict types.Dict) (int, int, error) {
	first, err := doc.DereferenceInteger(dict["FirstChar"])
	if err != nil {
		return 0, 0, err
	}
	last, err := doc.DereferenceInteger(dict["LastChar"])
	if err != nil {
		return 0, 0, err
	}
	if first == nil || last == nil || first.Value() < 0 || first.Value() > last.Value() || last.Value() > 255 {
		return 0, 0, errors.New("invalid WinAnsi font character range")
	}
	return first.Value(), last.Value(), nil
}

func readWinAnsiEncoding(doc *model.Context, value types.Object) (pdfWinAnsiEncoding, error) {
	var encoding pdfWinAnsiEncoding
	for code, glyph := range simpleencodings.WinAnsi.ByteToRune() {
		encoding[code].glyph, encoding[code].text = glyph, glyph
	}
	// The default glyph names alias space and hyphen. Explicit differences
	// below can replace those aliases along with any other code.
	encoding[0xa0].text, encoding[0xad].text = '\u00a0', '\u00ad'
	value, err := doc.Dereference(value)
	if err != nil {
		return encoding, err
	}
	if value == types.Name("WinAnsiEncoding") {
		return encoding, nil
	}
	dict, ok := value.(types.Dict)
	if !ok {
		return encoding, errors.New("simple font replacement requires an explicit WinAnsi base encoding")
	}
	base, err := doc.Dereference(dict["BaseEncoding"])
	if err != nil {
		return encoding, err
	}
	if base != types.Name("WinAnsiEncoding") {
		return encoding, errors.New("simple font replacement requires an explicit WinAnsi base encoding")
	}
	differences, err := doc.DereferenceArray(dict["Differences"])
	if err != nil {
		return encoding, err
	}
	code := -1
	needsGlyph := false
	for _, item := range differences {
		item, err := doc.Dereference(item)
		if err != nil {
			return encoding, err
		}
		switch v := item.(type) {
		case types.Integer:
			if needsGlyph {
				return encoding, errors.New("WinAnsi difference range has no glyphs")
			}
			code = v.Value()
			if code < 0 || code >= len(encoding) {
				return encoding, fmt.Errorf("WinAnsi difference starts at invalid code %d", code)
			}
			needsGlyph = true
		case types.Name:
			if code < 0 || code >= len(encoding) {
				return encoding, errors.New("WinAnsi difference is outside the one-byte code range")
			}
			name := v.Value()
			glyph := pdfparse.GlyphRune(name)
			// A suffix can select a distinct outline, such as small caps.
			// Keep that case in the compatibility path.
			if glyph == 0 || strings.ContainsAny(name, "._") || !unicode.IsGraphic(glyph) || unicode.Is(unicode.Co, glyph) {
				return encoding, fmt.Errorf("WinAnsi difference /%s does not identify a supported character", name)
			}
			encoding[code].glyph, encoding[code].text = glyph, glyph
			code++
			needsGlyph = false
		default:
			return encoding, errors.New("invalid WinAnsi differences array")
		}
	}
	if needsGlyph {
		return encoding, errors.New("WinAnsi difference range has no glyphs")
	}
	return encoding, nil
}

func (f *pdfWinAnsiFallback) embed(doc *model.Context) error {
	glyphs := make([]uint16, 1, len(f.glyphs)+1)
	for _, id := range f.glyphs {
		glyphs = append(glyphs, id)
	}
	slices.Sort(glyphs)
	descriptor, err := fontSubsetDescriptor(doc, goregular.TTF, f.face, slices.Compact(glyphs), 32)
	if err != nil {
		return err
	}
	toUnicode := make(map[pdfWinAnsiEncoding]types.IndirectRef)
	for _, target := range f.targets {
		replacement := descriptor.Clone().(types.Dict)
		if width := target.originalDescriptor["MissingWidth"]; width != nil {
			replacement.Update("MissingWidth", width)
		}
		ref, err := doc.IndRefForNewObject(replacement)
		if err != nil {
			return err
		}
		target.dict.Update("Subtype", types.Name("TrueType"))
		target.dict.Update("BaseFont", replacement["FontName"])
		target.dict.Update("FontDescriptor", *ref)
		if target.dict["ToUnicode"] != nil {
			continue
		}
		mapping, ok := toUnicode[target.encoding]
		if !ok {
			mapping, err = storeCMapStream(doc, winAnsiToUnicode(target.encoding), nil)
			if err != nil {
				return err
			}
			toUnicode[target.encoding] = mapping
		}
		target.dict.Update("ToUnicode", mapping)
	}
	return nil
}

func winAnsiToUnicode(encoding pdfWinAnsiEncoding) []byte {
	var out strings.Builder
	out.WriteString(`/CIDInit /ProcSet findresource begin
12 dict begin
begincmap
/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def
/CMapName /WinAnsi-UCS def
/CMapType 2 def
1 begincodespacerange
<00> <FF>
endcodespacerange
`)
	for start := 0; start < 256; start += 64 {
		var entries strings.Builder
		count := 0
		for code := start; code < start+64; code++ {
			value := encoding[code].text
			if value == 0 {
				continue
			}
			fmt.Fprintf(&entries, "<%02X> <", code)
			for _, unit := range utf16.Encode([]rune{value}) {
				fmt.Fprintf(&entries, "%04X", unit)
			}
			entries.WriteString(">\n")
			count++
		}
		if count > 0 {
			fmt.Fprintf(&out, "%d beginbfchar\n%sendbfchar\n", count, entries.String())
		}
	}
	out.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return []byte(out.String())
}
