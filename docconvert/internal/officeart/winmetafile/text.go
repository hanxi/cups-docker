// SPDX-License-Identifier: MIT

package winmetafile

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/pdfw"
)

// fontSpec records the requested family, weight (100–900), and slant.
type fontSpec struct {
	Family string
	Weight int
	Italic bool
}

func (f fontSpec) bold() bool { return f.Weight >= 600 }

// textPiece holds a run of text and its natural width.
type textPiece struct {
	Text  string
	File  *pdfw.FontFile
	Width float64 // in ems
}

// pieces measures text with the bundled face. Missing glyphs use a placeholder
// while decoding, before RenderPDF checks glyph coverage.
func pieces(f fontSpec, text string) []textPiece {
	base := f.face()
	if base == nil {
		return nil
	}
	var out []textPiece
	add := func(s string, file *pdfw.FontFile) {
		if s == "" {
			return
		}
		if n := len(out); n > 0 && out[n-1].File == file {
			out[n-1].Text += s
		} else {
			out = append(out, textPiece{Text: s, File: file})
		}
	}
	for _, r := range text {
		s := string(r)
		switch {
		case r < 0x20 && r != '\t':
			continue
		case base.Has(r):
			add(s, base)
		case unicode.IsSpace(r) || unicode.Is(unicode.Co, r): // a private character: no font says what it is
			add(" ", base)
		default:
			add("?", base)
		}
	}
	for i := range out {
		p := &out[i]
		for _, r := range p.Text {
			gid, _ := p.File.GlyphIndex(r)
			p.Width += p.File.Advance(gid) / 1000
		}
	}
	return out
}

// hasTextGlyphs reports whether the embedded face can preserve this run.
func hasTextGlyphs(f fontSpec, text string) bool {
	face := f.face()
	if face == nil {
		return false
	}
	for _, r := range text {
		if r >= 0x20 && !unicode.IsSpace(r) && !face.Has(r) {
			return false
		}
	}
	return true
}

// textWidth is text's natural width in the font, in points at size.
func textWidth(f fontSpec, text string, size float64) float64 {
	w := 0.0
	for _, p := range pieces(f, text) {
		w += p.Width
	}
	return w * size
}

func cleanText(s string, adv []float64, family string) (string, []float64) {
	var b strings.Builder
	var out []float64
	i := 0
	for _, r := range s {
		a := 0.0
		if adv != nil && i < len(adv) {
			a = adv[i]
		}
		i++
		if r < 0x20 || r == 0x7F {
			if len(out) > 0 {
				out[len(out)-1] += a
			}
			continue
		}
		b.WriteRune(symbolRune(family, r))
		out = append(out, a)
	}
	if adv == nil {
		out = nil
	}
	return b.String(), out
}

func naturalWidth(t *textRun, ps []textPiece) float64 {
	w := 0.0
	for _, p := range ps {
		w += p.Width*t.Size + t.Spacing*float64(utf8.RuneCountInString(p.Text))
	}
	return w
}
