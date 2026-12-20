package docconvert

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"strings"
	"sync"
	"unicode"

	"codeberg.org/go-fonts/liberation/liberationsansbold"
	"codeberg.org/go-fonts/liberation/liberationsansbolditalic"
	"codeberg.org/go-fonts/liberation/liberationsansitalic"
	"codeberg.org/go-fonts/liberation/liberationsansregular"
	"codeberg.org/go-fonts/liberation/liberationserifbold"
	"codeberg.org/go-fonts/liberation/liberationserifbolditalic"
	"codeberg.org/go-fonts/liberation/liberationserifitalic"
	"codeberg.org/go-fonts/liberation/liberationserifregular"
	"github.com/go-fonts/dejavu/dejavusans"
	"github.com/go-fonts/dejavu/dejavusansbold"
	"github.com/go-fonts/dejavu/dejavusansboldoblique"
	"github.com/go-fonts/dejavu/dejavusansmono"
	"github.com/go-fonts/dejavu/dejavusansoblique"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/signintech/gopdf"
	"golang.org/x/image/font/sfnt"
)

// The font and its OFL come from google/fonts at
// 8b0a1d0f5983c89bc2b93f1b5fb55f9e252744b5.
//
//go:embed assets/NotoSansGothic-Regular.ttf
var notoSansGothic []byte

//go:embed assets/Domitian-Roman.ttf
var domitianRoman []byte

//go:embed assets/Domitian-Bold.ttf
var domitianBold []byte

//go:embed assets/Domitian-Italic.ttf
var domitianItalic []byte

//go:embed assets/Domitian-BoldItalic.ttf
var domitianBoldItalic []byte

//go:embed assets/HerosCondensed-Regular.ttf
var herosCondensed []byte

//go:embed assets/HerosCondensed-Bold.ttf
var herosCondensedBold []byte

//go:embed assets/HerosCondensed-Italic.ttf
var herosCondensedItalic []byte

//go:embed assets/HerosCondensed-BoldItalic.ttf
var herosCondensedBoldItalic []byte

// Regular glyph subset from Noto Sans CJK JP 2.004 at
// 165c01b46ea533872e002e0785ff17e44f6d97d8, excluding Noto Sans SC's cmap.
//
//go:embed assets/CUPSWebCJKFallback-Regular.ttf.gz
var cjkFallbackGzip []byte

type officeFont struct {
	name    string
	load    func() (*gopdf.FontContainer, error)
	metrics func() (*sfnt.Font, error)
}

var officeFonts = map[legacydoc.FontFace]officeFont{
	legacydoc.DejaVuSans:               newOfficeFont("DejaVuSans", dejavusans.TTF),
	legacydoc.DejaVuSansBold:           newOfficeFont("DejaVuSans-Bold", dejavusansbold.TTF),
	legacydoc.DejaVuSansOblique:        newOfficeFont("DejaVuSans-Oblique", dejavusansoblique.TTF),
	legacydoc.DejaVuSansBoldOblique:    newOfficeFont("DejaVuSans-BoldOblique", dejavusansboldoblique.TTF),
	legacydoc.DejaVuSansMono:           newOfficeFont("DejaVuSansMono", dejavusansmono.TTF),
	legacydoc.NotoSansGothic:           newOfficeFont("NotoSansGothic", notoSansGothic),
	legacydoc.DomitianRoman:            newOfficeFont("DomitianTT-Roman", domitianRoman),
	legacydoc.DomitianBold:             newOfficeFont("DomitianTT-Bold", domitianBold),
	legacydoc.DomitianItalic:           newOfficeFont("DomitianTT-Italic", domitianItalic),
	legacydoc.DomitianBoldItalic:       newOfficeFont("DomitianTT-BoldItalic", domitianBoldItalic),
	legacydoc.HerosCondensed:           newOfficeFont("HerosTTCondensed-Regular", herosCondensed),
	legacydoc.HerosCondensedBold:       newOfficeFont("HerosTTCondensed-Bold", herosCondensedBold),
	legacydoc.HerosCondensedItalic:     newOfficeFont("HerosTTCondensed-Italic", herosCondensedItalic),
	legacydoc.HerosCondensedBoldItalic: newOfficeFont("HerosTTCondensed-BoldItalic", herosCondensedBoldItalic),
	legacydoc.CJKFallback:              newOfficeFontLoader("CUPSWebCJKFallback-Regular", loadCJKFallback),

	legacydoc.LiberationSerif:           newOfficeFont("LiberationSerif", liberationserifregular.TTF),
	legacydoc.LiberationSerifBold:       newOfficeFont("LiberationSerif-Bold", liberationserifbold.TTF),
	legacydoc.LiberationSerifItalic:     newOfficeFont("LiberationSerif-Italic", liberationserifitalic.TTF),
	legacydoc.LiberationSerifBoldItalic: newOfficeFont("LiberationSerif-BoldItalic", liberationserifbolditalic.TTF),

	legacydoc.LiberationSans:           newOfficeFont("LiberationSans", liberationsansregular.TTF),
	legacydoc.LiberationSansBold:       newOfficeFont("LiberationSans-Bold", liberationsansbold.TTF),
	legacydoc.LiberationSansItalic:     newOfficeFont("LiberationSans-Italic", liberationsansitalic.TTF),
	legacydoc.LiberationSansBoldItalic: newOfficeFont("LiberationSans-BoldItalic", liberationsansbolditalic.TTF),
}

func newOfficeFont(name string, data []byte) officeFont {
	return newOfficeFontLoader(name, func() ([]byte, error) { return data, nil })
}

var loadCJKFallback = sync.OnceValues(func() ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(cjkFallbackGzip))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
})

func newOfficeFontLoader(name string, data func() ([]byte, error)) officeFont {
	return officeFont{
		name: name,
		load: sync.OnceValues(func() (*gopdf.FontContainer, error) {
			raw, err := data()
			if err != nil {
				return nil, err
			}
			font := new(gopdf.FontContainer)
			if err := font.AddTTFFontData(name, raw); err != nil {
				return nil, err
			}
			return font, nil
		}),
		metrics: sync.OnceValues(func() (*sfnt.Font, error) {
			raw, err := data()
			if err != nil {
				return nil, err
			}
			return sfnt.Parse(raw)
		}),
	}
}

func (l *layout) setWordFont(face legacydoc.FontFace, size float64) error {
	source, ok := officeFonts[face]
	if !ok {
		return l.setFont(size)
	}
	name := source.name
	if !l.wordFonts[name] {
		font, err := source.load()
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

func (l *layout) officeFontMetrics(face legacydoc.FontFace) (*sfnt.Font, error) {
	if source, ok := officeFonts[face]; ok {
		return source.metrics()
	}
	if l.fontMetrics == nil {
		metrics, err := sfnt.Parse(l.fontData)
		if err != nil {
			return nil, err
		}
		l.fontMetrics = metrics
	}
	return l.fontMetrics, nil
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
