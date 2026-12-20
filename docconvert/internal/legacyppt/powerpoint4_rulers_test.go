package legacyppt

import (
	"encoding/binary"
	"os"
	"reflect"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

func TestPowerPoint34RulerTabsAndBullet(t *testing.T) {
	for _, tc := range []struct {
		name        string
		order       binary.ByteOrder
		version     uint32
		header      int
		countOffset int
		bulletFlag  byte
	}{
		{"Windows 3", binary.LittleEndian, 3, 16, 4, 1},
		{"Macintosh 4", binary.BigEndian, 4, 18, 6, 0x40},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := make([]byte, tc.header+12)
			tc.order.PutUint16(table, 0x8001)
			tc.order.PutUint16(table[tc.countOffset:], 2)
			tc.order.PutUint16(table[tc.countOffset+6:], 4)
			tc.order.PutUint16(table[tc.header+6:], 1)
			tc.order.PutUint32(table[tc.header+8:], 42)
			ruler := make([]byte, 42)
			tc.order.PutUint16(ruler[8:], 640)
			tc.order.PutUint16(ruler[10:], 400)
			tc.order.PutUint16(ruler[24:], 4)
			for i, pos := range []uint16{960, 640, 320, 160} {
				tc.order.PutUint16(ruler[26+4*i:], pos)
				tc.order.PutUint16(ruler[28+4*i:], uint16(i))
			}
			rulers := ppt4Rulers(table, func(id uint32) []byte {
				if id == 42 {
					return ruler
				}
				return nil
			}, tc.order, tc.version)
			if _, exists := rulers[0]; exists {
				t.Fatal("empty ruler slot was populated")
			}
			para := make([]byte, 28)
			para[4], para[5], para[6] = tc.bulletFlag, 1, 'u'
			tc.order.PutUint32(para, 5)
			tc.order.PutUint16(para[10:], 75)
			tc.order.PutUint16(para[16:], 0x1102)
			tc.order.PutUint16(para[20:], 0xfff0) // Fixed 16-point line spacing.
			tc.order.PutUint16(para[22:], 20)
			tc.order.PutUint16(para[24:], 0xfffc) // Four points below the paragraph.
			p := rulers[1].paragraph(para, []byte{0, 0, 0, 0, 1, 2, 3, 1},
				[]ppt4Font{{name: "Wingdings 3"}}, tc.order, charmap.Windows1252)
			if p.count != 5 || p.left != 80 || p.first != 50 || p.bullet != '►' ||
				p.bulletSize != 75 || p.bulletColor != (TextColor{RGB: 0x030201, Set: true}) ||
				p.lineSpacing != -128 || p.before != 20 || p.after != -32 {
				t.Fatalf("wrong paragraph fields: %+v", p)
			}
			wantTabs := []TextTabStop{{20, TabLeft}, {40, TabCenter}, {80, TabRight}, {120, TabDecimal}}
			if !reflect.DeepEqual(p.tabs, wantTabs) {
				t.Fatalf("tabs = %+v, want %+v", p.tabs, wantTabs)
			}
			para[6] = 0xa2
			square := rulers[1].paragraph(para, nil, []ppt4Font{{name: "Wingdings 2"}}, tc.order, charmap.Windows1252)
			if square.bullet != '■' {
				t.Fatalf("Wingdings 2 square marker = %q", square.bullet)
			}
			tc.order.PutUint16(ruler[24:], 5)
			recovered := ppt4Rulers(table, func(uint32) []byte { return ruler }, tc.order, tc.version)[1]
			if len(recovered.tabs) != 0 || recovered.left[2] != 640 {
				t.Fatalf("truncated tabs should preserve the margins: %+v", recovered)
			}
		})
	}
}

func TestPowerPoint4ParisListLevels(t *testing.T) {
	data, err := os.ReadFile("../../testdata/legacy/ecdl-paris.ppt")
	if err != nil {
		t.Fatal(err)
	}
	slides, err := Read(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		slide       int
		text        string
		left, first float64
		bullet      rune
		size        int16
	}{
		{1, "Background", 27, 0, '●', 75},
		{2, "sub-committee of funding councils", 58.5, 36, '•', 100},
	}
	for _, item := range want {
		found := false
		for _, element := range slides[item.slide].Elements {
			if element.TextBox == nil {
				continue
			}
			for _, paragraph := range element.TextBox.Paragraphs {
				if paragraph.Text != item.text {
					continue
				}
				found = true
				if paragraph.LeftMargin != item.left || paragraph.FirstMargin != item.first ||
					paragraph.Bullet != item.bullet || paragraph.BulletSize != item.size || !paragraph.BulletColor.Set {
					t.Errorf("page %d paragraph %q has wrong list style: %+v", item.slide+1, item.text, paragraph)
				}
			}
		}
		if !found {
			t.Errorf("page %d paragraph %q missing", item.slide+1, item.text)
		}
	}
}
