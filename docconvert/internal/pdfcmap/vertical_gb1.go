package pdfcmap

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// verticalAdobeGB1 resolves Adobe's usecmap reference into one CMap stream.
// Keeping disjoint ranges lets readers use the stream without external CMaps.
func verticalAdobeGB1(name, base string, horizontal []byte) ([]byte, error) {
	vertical, err := adobeGB1Program(name)
	if err != nil {
		return nil, err
	}
	const verticalMode = "/WMode 1 def\n"
	header, _, ok := strings.Cut(string(vertical), verticalMode)
	inherited := "/" + base + " usecmap\n"
	if !ok || !strings.Contains(header, inherited) {
		return nil, fmt.Errorf("bundled %s does not inherit %s", name, base)
	}
	chars := make(map[uint32]uint16)
	add := func(code uint32, cid uint16) { chars[code] = cid }
	characterCIDs(horizontal, add)
	characterCIDs(vertical, add)

	var result bytes.Buffer
	result.WriteString(strings.Replace(header, inherited, "", 1))
	result.WriteString(verticalMode)
	var inBlock bool
	for line := range strings.SplitSeq(string(horizontal), "\n") {
		switch {
		case strings.HasSuffix(line, " begincodespacerange"), strings.HasSuffix(line, " beginnotdefrange"):
			inBlock = true
		}
		if inBlock {
			result.WriteString(line)
			result.WriteByte('\n')
		}
		if line == "endcodespacerange" || line == "endnotdefrange" {
			inBlock = false
		}
	}

	var ranges []string
	keys := slices.Sorted(maps.Keys(chars))
	for len(keys) > 0 {
		first, last := keys[0], keys[0]
		cid := chars[first]
		n := 1
		for n < len(keys) && keys[n] == last+1 && keys[n]>>8 == first>>8 && int(chars[keys[n]]) == int(cid)+n {
			last, n = keys[n], n+1
		}
		width := 4
		switch {
		case isLegacyGB1(base) && first <= 0xFF:
			width = 2
		case first > 0xFFFF:
			width = 8
		}
		ranges = append(ranges, fmt.Sprintf("<%0*X> <%0*X> %d\n", width, first, width, last, cid))
		keys = keys[n:]
	}
	for len(ranges) > 0 {
		n := min(100, len(ranges))
		fmt.Fprintf(&result, "%d begincidrange\n", n)
		for _, line := range ranges[:n] {
			result.WriteString(line)
		}
		result.WriteString("endcidrange\n")
		ranges = ranges[n:]
	}
	result.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return result.Bytes(), nil
}
