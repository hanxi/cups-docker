package docconvert

import (
	"bytes"
	"fmt"

	otfont "github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
	"golang.org/x/image/font/sfnt"
)

type cjkVerticalLookups [][]tables.SingleSubs

func loadCJKVerticalLookups(program []byte) (cjkVerticalLookups, error) {
	face, err := otfont.ParseTTF(bytes.NewReader(program))
	if err != nil {
		return nil, err
	}
	gsub := &face.Font.GSUB
	lang := simplifiedChineseLanguage(gsub)
	if lang == nil {
		return nil, nil
	}
	var result cjkVerticalLookups
	for _, tag := range []opentype.Tag{opentype.NewTag('v', 'e', 'r', 't'), opentype.NewTag('v', 'r', 't', '2')} {
		for _, index := range lang.FeatureIndices {
			if int(index) >= len(gsub.Features) || gsub.Features[index].Tag != tag {
				continue
			}
			for _, id := range gsub.Features[index].LookupListIndices {
				if int(id) >= len(gsub.Lookups) || gsub.Lookups[id].Flag != 0 {
					return nil, fmt.Errorf("unsupported vertical font substitution lookup %d", id)
				}
				var lookup []tables.SingleSubs
				for _, table := range gsub.Lookups[id].Subtables {
					single, ok := table.(tables.SingleSubs)
					if !ok {
						return nil, fmt.Errorf("vertical font lookup %d does not substitute individual glyphs", id)
					}
					lookup = append(lookup, single)
				}
				result = append(result, lookup)
			}
		}
		if len(result) != 0 {
			break
		}
	}
	return result, nil
}

func simplifiedChineseLanguage(gsub *otfont.GSUB) *tables.LangSys {
	if i := gsub.FindScript(opentype.NewTag('h', 'a', 'n', 'i')); i >= 0 {
		script := &gsub.Scripts[i]
		for j, lang := range script.LangSysRecords {
			if lang.Tag == opentype.NewTag('Z', 'H', 'S', ' ') {
				return &script.LangSys[j]
			}
		}
		if script.DefaultLangSys != nil {
			return script.DefaultLangSys
		}
	}
	if i := gsub.FindScript(opentype.NewTag('D', 'F', 'L', 'T')); i >= 0 {
		return gsub.Scripts[i].DefaultLangSys
	}
	return nil
}

func (lookups cjkVerticalLookups) substitute(original sfnt.GlyphIndex) sfnt.GlyphIndex {
	glyph := tables.GlyphID(original)
	for _, lookup := range lookups {
		for _, table := range lookup {
			index, covered := table.Cov().Index(glyph)
			if !covered {
				continue
			}
			switch data := table.Data.(type) {
			case tables.SingleSubstData1:
				glyph += tables.GlyphID(data.DeltaGlyphID)
			case tables.SingleSubstData2:
				if index >= len(data.SubstituteGlyphIDs) {
					return 0
				}
				glyph = data.SubstituteGlyphIDs[index]
			}
			break
		}
	}
	if glyph == tables.GlyphID(original) {
		return 0
	}
	return sfnt.GlyphIndex(glyph)
}
