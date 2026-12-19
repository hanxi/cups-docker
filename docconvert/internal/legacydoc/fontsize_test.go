package legacydoc

import (
	"encoding/binary"
	"slices"
	"testing"
)

func TestWordParagraphFontSizeFromCharacterRuns(t *testing.T) {
	text := []rune("Title\rBody\rMixed\r")
	const first = 64
	stream := make([]byte, 2*fkpSize)
	fkp := stream[fkpSize:]
	le := binary.LittleEndian
	// The first two paragraphs each use a single size. The last has two
	// character runs with different sizes.
	for i, cp := range []uint32{0, 6, 11, 13, 17} {
		le.PutUint32(fkp[4*i:], first+cp)
	}
	fkp[fkpSize-1] = 4
	for i, size := range []uint16{36, 28, 24, 22} {
		offset := 100 + 6*i
		fkp[20+i] = byte(offset)
		fkp[2*offset] = 8 // Two CHPX properties.
		le.PutUint16(fkp[2*offset+1:], 0x4a43)
		le.PutUint16(fkp[2*offset+3:], size)
		le.PutUint16(fkp[2*offset+5:], 0x4a4f)
		le.PutUint16(fkp[2*offset+7:], uint16(i%2))
	}
	bte := le.AppendUint32(nil, first)
	bte = le.AppendUint32(bte, first+uint32(len(text)))
	bte = le.AppendUint32(bte, 1)
	doc := document{stream: stream, text: text, bteChpx: bte,
		fontNames: []string{"Arial Narrow", "Courier New"},
		pieces:    []piece{{cpEnd: len(text), fc: first, compressed: true}}}
	blocks, err := doc.paragraphs(t.Context(), 0, len(text), false, false)
	if err != nil {
		t.Fatal(err)
	}
	var got []float64
	for _, block := range blocks {
		got = append(got, block.FontSize)
	}
	if want := []float64{18, 14, 0}; !slices.Equal(got, want) {
		t.Fatalf("font sizes = %v, want %v", got, want)
	}
	if want := []FontSizeRun{{End: 5, Size: 18, Face: DejaVuSans}}; !slices.Equal(blocks[0].FontSizes, want) {
		t.Fatalf("Title runs = %v, want %v", blocks[0].FontSizes, want)
	}
	if want := []FontSizeRun{{End: 2, Size: 12, Face: DejaVuSans}, {End: 5, Size: 11}}; !slices.Equal(blocks[2].FontSizes, want) {
		t.Fatalf("mixed runs = %v, want %v", blocks[2].FontSizes, want)
	}
	if got, want := blocks[0].SingleLineHeightScale, 2384.0/2048; got != want {
		t.Errorf("Title scale = %g, want %g", got, want)
	}
	if got, want := blocks[1].SingleLineHeightScale, 2320.0/2048; got != want {
		t.Errorf("Body scale = %g, want %g", got, want)
	}
	if got := blocks[2].SingleLineHeightScale; got != 0 {
		t.Errorf("Mixed paragraph scale = %g, want fallback", got)
	}
}
