package legacydoc

import (
	"encoding/binary"
	"testing"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
)

func TestWord6LocalTextKeepsNotePositions(t *testing.T) {
	tests := []struct {
		name                 string
		charset, lid         uint16
		packed               bool
		bodyBytes, noteBytes string
		body, note           string
	}{
		{"GBK from locale", 0, 0x0804, false, "\xd6\xd0\xce\xc4", "\xbd\xc5\xd7\xa2", "中文", "脚注"},
		{"packed GBK", 134, 0x0409, true, "\xd0\xd6\xc4\xce", "\xc5\xbd\xa2\xd7", "中文", "脚注"},
		{"Big5", 136, 0x0404, false, "\xc1\x63\xc5\xe9", "\xb5\xf9\xb8\x7d", "繁體", "註腳"},
		{"packed Shift-JIS", 128, 0x0411, true, "\xfa\x93\x7b\x96", "\x8d\x92\x4c\x8b", "日本", "注記"},
		{"Korean from locale", 0, 0x0412, false, "\xc7\xd1\xb1\xdb", "\xb0\xa2\xc1\xd6", "한글", "각주"},
		{"Cyrillic from locale", 0, 0x0419, false, "\xd1\xeb\xee\xe2\xee", "\xd1\xed\xee\xf1\xea\xe0", "Слово", "Сноска"},
		{"Mac Roman", 0x100, 0x0409, false, "Caf\x8e", "R\x8esum\x8e", "Café", "Résumé"},
		{"Central European", 238, 0x0409, false, "\xc8esky", "Pozn\xe1mka", "Česky", "Poznámka"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := word6LocalNote(tc.charset, tc.lid, tc.packed, tc.bodyBytes, tc.noteBytes)
			sections, err := Read(t.Context(), data)
			if err != nil {
				t.Fatal(err)
			}
			paragraph := sections[0].Blocks[0]
			if paragraph.Text != tc.body+"!" || len(paragraph.Notes) != 1 {
				t.Fatalf("incorrect text or note count: %#v", paragraph)
			}
			ref := paragraph.Notes[0]
			if ref.Offset != len(tc.body) || len(ref.Note.Blocks) != 1 || ref.Note.Blocks[0].Text != tc.note {
				t.Fatalf("incorrect note at offset %d: %#v", ref.Offset, ref.Note)
			}
		})
	}
}

func word6LocalNote(charset, lid uint16, packed bool, body, note string) []byte {
	const textOffset = 0x800
	word := make([]byte, 4096)
	binary.LittleEndian.PutUint16(word, 0xA5DC)
	binary.LittleEndian.PutUint16(word[2:], 105)
	binary.LittleEndian.PutUint16(word[6:], lid)
	binary.LittleEndian.PutUint16(word[0x14:], charset)
	binary.LittleEndian.PutUint32(word[0x18:], textOffset)
	mainStory, footStory := body+"\x02!\r", "\x02\t"+note+"\r"
	anchorCP, bodyCPs, footCPs := len(body), len(mainStory), len(footStory)
	if packed {
		binary.LittleEndian.PutUint16(word, 0xA697)
		binary.LittleEndian.PutUint16(word[0x0A:], flagExtChar|flagComplex)
		mainStory, footStory = body+"\x02\x00!\x00\r\x00", "\x02\x00\t\x00"+note+"\r\x00"
		anchorCP, bodyCPs, footCPs = len(body)/2, len(mainStory)/2, len(footStory)/2
	}
	binary.LittleEndian.PutUint32(word[0x34:], uint32(bodyCPs))
	binary.LittleEndian.PutUint32(word[0x38:], uint32(footCPs))
	putPositions := func(dst []byte, cps ...int) {
		for i, cp := range cps {
			binary.LittleEndian.PutUint32(dst[4*i:], uint32(cp))
		}
	}
	putPositions(word[0x68:], 0x300, 10, 0x310, 8)
	putPositions(word[0x300:], anchorCP, bodyCPs)
	binary.LittleEndian.PutUint16(word[0x308:], 1)
	putPositions(word[0x310:], 0, footCPs)

	copy(word[textOffset:], mainStory)
	if packed {
		// Fast save moved the footnote to a separate physical piece.
		const noteOffset = 0x900
		copy(word[noteOffset:], footStory)
		putPositions(word[0x160:], 0x320, 33)
		copy(word[0x320:], []byte{2, 28, 0, 0, 0})
		putPositions(word[0x325:], 0, bodyCPs, bodyCPs+footCPs)
		putPositions(word[0x333:], textOffset)
		putPositions(word[0x33B:], noteOffset)
		putPositions(word[0x1C:], noteOffset+len(footStory))
	} else {
		copy(word[textOffset+len(mainStory):], footStory)
		putPositions(word[0x1C:], textOffset+len(mainStory)+len(footStory))
	}
	return cfbtest.Build([]cfbtest.Entry{{Path: []string{"WordDocument"}, Data: word}})
}
