package pdfcmap

import (
	"bytes"
	"compress/gzip"
	"embed"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"
)

// The archives contain Adobe's unmodified CMap resources, including their
// copyright and redistribution terms.
//
//go:embed UniGB-UCS2-H.gz UniGB-UTF16-H.gz GBK-EUC-H.gz GB-EUC-H.gz GBK-EUC-UCS2.gz
//go:embed UniGB-UCS2-V.gz UniGB-UTF16-V.gz GBK-EUC-V.gz GB-EUC-V.gz
var adobeGB1Files embed.FS

func adobeGB1Supplement(name string) (int, bool) {
	switch name {
	case "GB-EUC-H", "GB-EUC-V":
		return 0, true
	case "GBK-EUC-H", "GBK-EUC-V":
		return 2, true
	case "UniGB-UCS2-H", "UniGB-UCS2-V":
		return 4, true
	case "UniGB-UTF16-H", "UniGB-UTF16-V":
		return 6, true
	}
	return 0, false
}

func SupportsAdobeGB1(name string) bool {
	_, ok := adobeGB1Supplement(name)
	return ok
}

// AdobeGB1 returns the self-contained encoding program and a Unicode
// extraction map for a supported Adobe-GB1 encoding.
func AdobeGB1(name string) (encoding, unicode []byte, supplement, writingMode int, err error) {
	supplement, supported := adobeGB1Supplement(name)
	if !supported {
		return nil, nil, 0, 0, nil
	}
	base := horizontalGB1Name(name)
	if base != name {
		writingMode = 1
	}
	horizontal, err := adobeGB1Program(base)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	encoding = horizontal
	if writingMode == 1 {
		encoding, err = verticalAdobeGB1(name, base, horizontal)
		if err != nil {
			return nil, nil, 0, 0, err
		}
	}
	// Vertical glyph alternates change CIDs, not the text encoded by the
	// character codes. The same source code extracts as the same character.
	if isLegacyGB1(base) {
		unicode, err = unicodeFromLegacyGB1(name, encoding)
	} else {
		unicode = unicodeFromAdobeGB1(name, string(encoding))
	}
	return encoding, unicode, supplement, writingMode, err
}

func adobeGB1Program(name string) ([]byte, error) {
	compressed, err := adobeGB1Files.ReadFile(name + ".gz")
	if err != nil {
		return nil, err
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

func horizontalGB1Name(name string) string {
	if strings.HasSuffix(name, "-V") {
		return strings.TrimSuffix(name, "-V") + "-H"
	}
	return name
}

// AdobeGB1Characters reports codes, CIDs, and Unicode characters for
// replacement font matching. alternate identifies a vertical CID substituted
// by Adobe's vertical CMap, for which the font needs a vertical outline.
func AdobeGB1Characters(name string, visit func(code uint32, cid uint16, character rune, alternate bool)) error {
	base := horizontalGB1Name(name)
	program, err := adobeGB1Program(base)
	if err != nil {
		return err
	}
	var alternates map[uint32]uint16
	if base != name {
		vertical, err := adobeGB1Program(name)
		if err != nil {
			return err
		}
		alternates = make(map[uint32]uint16)
		characterCIDs(vertical, func(code uint32, cid uint16) { alternates[code] = cid })
	}
	emit := func(code uint32, cid uint16, character rune) {
		override, alternate := alternates[code]
		if alternate && override != cid {
			visit(code, override, character, true)
		} else {
			visit(code, cid, character, false)
		}
	}
	if isLegacyGB1(base) {
		return legacyGB1Characters(program, emit)
	}
	characterCIDs(program, func(code uint32, cid uint16) {
		character := rune(code)
		if code > 0xFFFF {
			character = utf16.DecodeRune(rune(code>>16), rune(code&0xFFFF))
		}
		if character != 0 && character != '\uFFFD' && !utf16.IsSurrogate(character) {
			emit(code, cid, character)
		}
	})
	return nil
}

// characterCIDs reports the character codes and CID numbers in a
// bundled CMap program. Nonprinting fallback ranges are excluded.
func characterCIDs(encoding []byte, visit func(code uint32, cid uint16)) {
	var section string
	for line := range strings.SplitSeq(string(encoding), "\n") {
		fields := strings.Fields(line)
		switch {
		case len(fields) == 2 && strings.HasPrefix(fields[1], "begin"):
			section = fields[1]
		case len(fields) == 1 && strings.HasPrefix(fields[0], "end"):
			section = ""
		case section == "begincidchar" && len(fields) == 2:
			var code uint32
			var cid uint16
			if n, _ := fmt.Sscanf(line, "<%x> %d", &code, &cid); n == 2 {
				visit(code, cid)
			}
		case section == "begincidrange" && len(fields) == 3:
			var first, last uint32
			var cid uint16
			if n, _ := fmt.Sscanf(line, "<%x> <%x> %d", &first, &last, &cid); n == 3 {
				if first <= last {
					for offset := range uint64(last) - uint64(first) + 1 {
						visit(first+uint32(offset), cid+uint16(offset))
					}
				}
			}
		}
	}
}

// The Unicode encodings already use UCS-2 or UTF-16BE as their character codes.
// Emit an identity mapping for their defined characters. The CID numbers are
// relevant only to the encoding, since they select glyphs and advance widths.
func unicodeFromAdobeGB1(name, encoding string) []byte {
	var spaces, ranges []string
	var section string
	for line := range strings.SplitSeq(encoding, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 1 && strings.HasPrefix(fields[0], "end") {
			section = ""
			continue
		}
		if len(fields) == 2 && strings.HasPrefix(fields[1], "begin") {
			section = fields[1]
			continue
		}
		if len(fields) < 2 || !strings.HasPrefix(fields[0], "<") {
			continue
		}
		switch section {
		case "begincodespacerange":
			spaces = append(spaces, fields[0]+" "+fields[1]+"\n")
		case "begincidchar":
			ranges = append(ranges, fields[0]+" "+fields[0]+" "+fields[0]+"\n")
		case "begincidrange":
			ranges = append(ranges, fields[0]+" "+fields[1]+" "+fields[0]+"\n")
		}
	}
	return writeUnicodeCMap(name, spaces, ranges)
}

func writeUnicodeCMap(name string, spaces, ranges []string) []byte {
	var code bytes.Buffer
	fmt.Fprintf(&code, "/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n"+
		"/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n"+
		"/CMapName /%s-Unicode def\n/CMapType 2 def\n%d begincodespacerange\n", name, len(spaces))
	for _, line := range spaces {
		code.WriteString(line)
	}
	code.WriteString("endcodespacerange\n")
	for len(ranges) > 0 {
		n := min(100, len(ranges))
		fmt.Fprintf(&code, "%d beginbfrange\n", n)
		for _, line := range ranges[:n] {
			code.WriteString(line)
		}
		code.WriteString("endbfrange\n")
		ranges = ranges[n:]
	}
	code.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return code.Bytes()
}
