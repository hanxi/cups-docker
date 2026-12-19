// SPDX-License-Identifier: MIT

package winmetafile

import "strings"

// Symbol fonts: Symbol's and Wingdings' characters are not Unicode's
// (in an EMF, they are at U+F020–U+F0FF, their codes plus F000). The
// Symbol font's Greek and the Wingdings bullets and arrows that slides
// use are mapped to Unicode; the rest of a symbol font's characters print
// as they are.

// symbolGreek maps the Symbol font's letters to Greek.
var symbolGreek = map[rune]rune{
	'A': 'Α', 'B': 'Β', 'C': 'Χ', 'D': 'Δ', 'E': 'Ε', 'F': 'Φ', 'G': 'Γ', 'H': 'Η', 'I': 'Ι', 'J': 'ϑ',
	'K': 'Κ', 'L': 'Λ', 'M': 'Μ', 'N': 'Ν', 'O': 'Ο', 'P': 'Π', 'Q': 'Θ', 'R': 'Ρ', 'S': 'Σ', 'T': 'Τ',
	'U': 'Υ', 'V': 'ς', 'W': 'Ω', 'X': 'Ξ', 'Y': 'Ψ', 'Z': 'Ζ',
	'a': 'α', 'b': 'β', 'c': 'χ', 'd': 'δ', 'e': 'ε', 'f': 'φ', 'g': 'γ', 'h': 'η', 'i': 'ι', 'j': 'ϕ',
	'k': 'κ', 'l': 'λ', 'm': 'μ', 'n': 'ν', 'o': 'ο', 'p': 'π', 'q': 'θ', 'r': 'ρ', 's': 'σ', 't': 'τ',
	'u': 'υ', 'v': 'ϖ', 'w': 'ω', 'x': 'ξ', 'y': 'ψ', 'z': 'ζ',
	0xB7: '•', 0xB4: '×', 0xB8: '÷', 0xB1: '±', 0xA3: '≤', 0xB3: '≥', 0xB9: '≠', 0xBB: '≈', 0xA5: '∞',
	0xAE: '→', 0xAC: '←', 0xAD: '↑', 0xAF: '↓', 0xD6: '√', 0xE5: '∑', 0xF2: '∫', 0xB6: '∂', 0xC6: '∅',
	0xCE: '∈', 0xC7: '∩', 0xC8: '∪', 0xA2: '′', 0xB2: '″', 0xB0: '°', 0x22: '∀', 0x24: '∃', 0x27: '∋',
	0x2D: '−', 0x2A: '∗', 0x40: '≅', 0x5E: '⊥', 0xBC: '…', 0xD7: '⋅', 0xD8: '¬', 0xD9: '∧', 0xDA: '∨',
}

// wingdings maps Wingdings' bullets and arrows to Unicode.
var wingdings = map[rune]rune{
	'l': '●', 'm': '❍', 'n': '■', 'o': '□', 'p': '◻', 'q': '❑', 'r': '❒', 's': '⬧', 't': '⧫', 'u': '◆',
	'v': '❖', 'w': '⬥', 'x': '⌧', 0x9F: '•', 0xA7: '▪', 0xA8: '◻', 0xD8: '➢', 0xE0: '→', 0xE8: '➔',
	0xF0: '⇨', 0xFC: '✓', 0xFB: '✗', 0xFE: '☑', 0xFD: '☒', 0xA1: '○', 0xA4: '◉', 0xAB: '★', 0xA2: '⭘',
	0xD7: '⮚', 0x46: '☞', 0x4A: '☺', 0x4C: '☹', 0x4B: '😐', 0x22: '✂', 0x28: '☎', 0x3F: '✍',
	0xEF: '⇦', 0xF1: '⇧', 0xF2: '⇩', 0xE7: '←', 0xE9: '↑', 0xEA: '↓',
}

// openSymbol maps OpenSymbol's (StarSymbol's) private characters that
// LibreOffice's formulas use to Unicode.
var openSymbol = map[rune]rune{0xE083: '+'}

// symbolRune is r of a face as Unicode: a symbol font's character mapped,
// any other as it is.
func symbolRune(family string, r rune) rune {
	f := strings.ToLower(family)
	sym := strings.HasPrefix(f, "symbol") || strings.HasPrefix(f, "opensymbol") || strings.HasPrefix(f, "starsymbol")
	wing := strings.HasPrefix(f, "wingdings")
	if !sym && !wing {
		return r
	}
	if r >= 0xF020 && r <= 0xF0FF {
		r -= 0xF000
	}
	if strings.HasPrefix(f, "opensymbol") || strings.HasPrefix(f, "starsymbol") {
		if u, ok := openSymbol[r]; ok {
			return u
		}
		return r // OpenSymbol's characters are Unicode's, but for a few
	}
	m := symbolGreek
	if wing {
		m = wingdings
	}
	if u, ok := m[r]; ok {
		return u
	}
	if wing {
		return '•'
	}
	return r
}

// SymbolRune converts common legacy Symbol and Wingdings font code points to
// Unicode so they can be embedded as searchable PDF text with ordinary fonts.
func SymbolRune(family string, r rune) rune {
	return symbolRune(family, r)
}
