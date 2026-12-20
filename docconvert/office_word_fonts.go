package docconvert

import (
	_ "embed"
	"strings"
	"sync"
	"unicode"

	"github.com/go-fonts/dejavu/dejavusans"
	"github.com/go-fonts/dejavu/dejavusansbold"
	"github.com/go-fonts/dejavu/dejavusansboldoblique"
	"github.com/go-fonts/dejavu/dejavusansmono"
	"github.com/go-fonts/dejavu/dejavusansoblique"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/signintech/gopdf"
)

// The font and its OFL come from google/fonts at
// 8b0a1d0f5983c89bc2b93f1b5fb55f9e252744b5.
//
//go:embed assets/NotoSansGothic-Regular.ttf
var notoSansGothic []byte

var loadWordSans = wordFontLoader("DejaVuSans", dejavusans.TTF)
var loadWordSansBold = wordFontLoader("DejaVuSans-Bold", dejavusansbold.TTF)
var loadWordSansOblique = wordFontLoader("DejaVuSans-Oblique", dejavusansoblique.TTF)
var loadWordSansBoldOblique = wordFontLoader("DejaVuSans-BoldOblique", dejavusansboldoblique.TTF)
var loadWordSansMono = wordFontLoader("DejaVuSansMono", dejavusansmono.TTF)
var loadGothic = wordFontLoader("NotoSansGothic", notoSansGothic)

//go:embed assets/Domitian-Roman.ttf
var domitianRoman []byte

//go:embed assets/Domitian-Bold.ttf
var domitianBold []byte

//go:embed assets/Domitian-Italic.ttf
var domitianItalic []byte

//go:embed assets/Domitian-BoldItalic.ttf
var domitianBoldItalic []byte

var loadDomitianRoman = wordFontLoader("DomitianTT-Roman", domitianRoman)
var loadDomitianBold = wordFontLoader("DomitianTT-Bold", domitianBold)
var loadDomitianItalic = wordFontLoader("DomitianTT-Italic", domitianItalic)
var loadDomitianBoldItalic = wordFontLoader("DomitianTT-BoldItalic", domitianBoldItalic)

//go:embed assets/HerosCondensed-Regular.ttf
var herosCondensed []byte

//go:embed assets/HerosCondensed-Bold.ttf
var herosCondensedBold []byte

//go:embed assets/HerosCondensed-Italic.ttf
var herosCondensedItalic []byte

//go:embed assets/HerosCondensed-BoldItalic.ttf
var herosCondensedBoldItalic []byte

var loadHerosCondensed = wordFontLoader("HerosTTCondensed-Regular", herosCondensed)
var loadHerosCondensedBold = wordFontLoader("HerosTTCondensed-Bold", herosCondensedBold)
var loadHerosCondensedItalic = wordFontLoader("HerosTTCondensed-Italic", herosCondensedItalic)
var loadHerosCondensedBoldItalic = wordFontLoader("HerosTTCondensed-BoldItalic", herosCondensedBoldItalic)

func wordFontLoader(name string, data []byte) func() (*gopdf.FontContainer, error) {
	return sync.OnceValues(func() (*gopdf.FontContainer, error) {
		font := new(gopdf.FontContainer)
		if err := font.AddTTFFontData(name, data); err != nil {
			return nil, err
		}
		return font, nil
	})
}

func (l *layout) setWordFont(face legacydoc.FontFace, size float64) error {
	var name string
	var load func() (*gopdf.FontContainer, error)
	switch face {
	case legacydoc.DejaVuSans:
		name, load = "DejaVuSans", loadWordSans
	case legacydoc.DejaVuSansBold:
		name, load = "DejaVuSans-Bold", loadWordSansBold
	case legacydoc.DejaVuSansOblique:
		name, load = "DejaVuSans-Oblique", loadWordSansOblique
	case legacydoc.DejaVuSansBoldOblique:
		name, load = "DejaVuSans-BoldOblique", loadWordSansBoldOblique
	case legacydoc.DejaVuSansMono:
		name, load = "DejaVuSansMono", loadWordSansMono
	case legacydoc.DomitianRoman:
		name, load = "DomitianTT-Roman", loadDomitianRoman
	case legacydoc.DomitianBold:
		name, load = "DomitianTT-Bold", loadDomitianBold
	case legacydoc.DomitianItalic:
		name, load = "DomitianTT-Italic", loadDomitianItalic
	case legacydoc.DomitianBoldItalic:
		name, load = "DomitianTT-BoldItalic", loadDomitianBoldItalic
	case legacydoc.HerosCondensed:
		name, load = "HerosTTCondensed-Regular", loadHerosCondensed
	case legacydoc.HerosCondensedBold:
		name, load = "HerosTTCondensed-Bold", loadHerosCondensedBold
	case legacydoc.HerosCondensedItalic:
		name, load = "HerosTTCondensed-Italic", loadHerosCondensedItalic
	case legacydoc.HerosCondensedBoldItalic:
		name, load = "HerosTTCondensed-BoldItalic", loadHerosCondensedBoldItalic
	case legacydoc.NotoSansGothic:
		name, load = "NotoSansGothic", loadGothic
	default:
		return l.setFont(size)
	}
	if !l.wordFonts[name] {
		font, err := load()
		if err != nil {
			return err
		}
		if err := l.pdf.AddTTFFontFromFontContainer(name, font); err != nil {
			return err
		}
		if l.wordFonts == nil {
			l.wordFonts = make(map[string]bool)
		}
		l.wordFonts[name] = true
	}
	return l.setTextFont(name, size)
}

func hasGothicText(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Gothic, r) })
}

func (l *layout) appendWordText(body *wordRunBuilder, text string, points float64, preferred legacydoc.FontFace) error {
	if err := l.setWordFont(preferred, points); err != nil {
		return err
	}
	start := 0
	face := preferred
	for offset, r := range text {
		selected := preferred
		if exists, _ := l.pdf.IsCurrFontContainGlyph(r); !exists {
			if fallback, supported := l.officeGlyphFallback(r); supported {
				selected = fallback
			} else if preferred != legacydoc.DefaultFont {
				selected = legacydoc.DefaultFont
			}
		}
		if selected == face {
			continue
		}
		if offset > start {
			if err := l.setWordFont(face, points); err != nil {
				return err
			}
			if err := body.append(l.printableOfficeText(text[start:offset]), points, 0, face); err != nil {
				return err
			}
			if err := l.setWordFont(preferred, points); err != nil {
				return err
			}
		}
		start, face = offset, selected
	}
	if err := l.setWordFont(face, points); err != nil {
		return err
	}
	return body.append(l.printableOfficeText(text[start:]), points, 0, face)
}
