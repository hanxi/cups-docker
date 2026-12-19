package docconvert

import (
	"fmt"

	"github.com/hanxi/cups-web/docconvert/internal/pdfcmap"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

type embeddedCMap struct {
	encoding    types.IndirectRef
	unicode     *types.IndirectRef
	unicodeData []byte
	writingMode int
}

// embedPDFCMap makes the encoding self-contained without changing character
// codes, glyph IDs, widths, or an existing extraction map.
func embedPDFCMap(doc *model.Context, font types.Dict, cache map[string]embeddedCMap) error {
	value, err := doc.Dereference(font["Encoding"])
	if err != nil {
		return err
	}
	encodingName, named := value.(types.Name)
	if !named {
		return nil
	}
	name := encodingName.Value()
	if !pdfcmap.SupportsAdobeGB1(name) {
		return nil
	}
	mapping, ok := cache[name]
	if !ok {
		encoding, unicode, supplement, writingMode, err := pdfcmap.AdobeGB1(name)
		if err != nil {
			return err
		}
		encodingEntries := types.Dict{
			"Type": types.Name("CMap"), "CMapName": types.Name(name), "WMode": types.Integer(writingMode),
			"CIDSystemInfo": types.Dict{
				"Registry": types.StringLiteral("Adobe"), "Ordering": types.StringLiteral("GB1"), "Supplement": types.Integer(supplement),
			},
		}
		mapping.encoding, err = storeCMapStream(doc, encoding, encodingEntries)
		if err != nil {
			return err
		}
		mapping.unicodeData = unicode
		mapping.writingMode = writingMode
	}
	font.Update("Encoding", mapping.encoding)
	if mapping.writingMode == 1 {
		// go-pdf v0.6.0 reads this hint on the Type0 font but misses
		// /WMode in an embedded CMap. The CMap carries the required value
		// for other PDF consumers.
		font.Update("WMode", types.Integer(1))
	}
	if _, found := font.Find("ToUnicode"); !found {
		if mapping.unicode == nil {
			ref, err := storeCMapStream(doc, mapping.unicodeData, nil)
			if err != nil {
				return err
			}
			mapping.unicode = &ref
			mapping.unicodeData = nil
		}
		font.Insert("ToUnicode", *mapping.unicode)
	}
	cache[name] = mapping
	return nil
}

func storeCMapStream(doc *model.Context, data []byte, entries types.Dict) (types.IndirectRef, error) {
	stream, err := doc.NewStreamDictForBuf(data)
	if err != nil {
		return types.IndirectRef{}, err
	}
	for key, entry := range entries {
		stream.Insert(key, entry)
	}
	if err := stream.Encode(); err != nil {
		return types.IndirectRef{}, err
	}
	ref, err := doc.IndRefForNewObject(*stream)
	if err != nil {
		return types.IndirectRef{}, fmt.Errorf("store PDF CMap: %w", err)
	}
	return *ref, nil
}
