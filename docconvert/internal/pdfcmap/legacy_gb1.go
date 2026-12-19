package pdfcmap

import (
	"fmt"
	"strings"
	"sync"
)

func isLegacyGB1(name string) bool {
	return name == "GBK-EUC-H" || name == "GB-EUC-H"
}

// Both encodings share the code-to-Unicode mapping on the subset of codes
// defined by their individual code-to-CID CMaps. The trusted Adobe resource
// contains scalar bfranges and is parsed once for native and WASM callers.
var gbkUnicode = sync.OnceValues(func() ([]rune, error) {
	program, err := adobeGB1Program("GBK-EUC-UCS2")
	if err != nil {
		return nil, err
	}
	values := make([]rune, 1<<16)
	inRange := false
	for line := range strings.SplitSeq(string(program), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasSuffix(line, " beginbfrange"):
			inRange = true
		case line == "endbfrange":
			inRange = false
		case inRange:
			var first, last, start uint16
			if n, _ := fmt.Sscanf(line, "<%x> <%x> <%x>", &first, &last, &start); n != 3 || last < first {
				return nil, fmt.Errorf("invalid bundled GBK Unicode range %q", line)
			}
			for code := int(first); code <= int(last); code++ {
				values[code] = rune(int(start) + code - int(first))
			}
		}
	}
	return values, nil
})

func legacyGB1Characters(encoding []byte, visit func(code uint32, cid uint16, character rune)) error {
	values, err := gbkUnicode()
	if err != nil {
		return err
	}
	characterCIDs(encoding, func(code uint32, cid uint16) {
		if code < uint32(len(values)) && values[code] != 0 && values[code] != '\uFFFD' {
			visit(code, cid, values[code])
		}
	})
	return nil
}

func unicodeFromLegacyGB1(name string, encoding []byte) ([]byte, error) {
	var spaces, ranges []string
	inSpace := false
	for line := range strings.SplitSeq(string(encoding), "\n") {
		switch {
		case strings.HasSuffix(line, " begincodespacerange"):
			inSpace = true
		case line == "endcodespacerange":
			inSpace = false
		case inSpace:
			spaces = append(spaces, strings.TrimSpace(line)+"\n")
		}
	}
	var first, last uint32
	var start rune
	flush := func() {
		if start == 0 {
			return
		}
		width := 2
		if first > 0xFF {
			width = 4
		}
		ranges = append(ranges, fmt.Sprintf("<%0*X> <%0*X> <%04X>\n", width, first, width, last, start))
	}
	err := legacyGB1Characters(encoding, func(code uint32, _ uint16, character rune) {
		if start != 0 && code == last+1 && code>>8 == first>>8 && character == start+rune(code-first) {
			last = code
			return
		}
		flush()
		first, last, start = code, code, character
	})
	if err != nil {
		return nil, err
	}
	flush()
	return writeUnicodeCMap(name, spaces, ranges), nil
}
