package legacyppt

import (
	"encoding/binary"
	"reflect"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
)

func TestSlideFieldsPreserveFormattingAcrossUTF16Offsets(t *testing.T) {
	p := TextParagraph{
		Text: "📄* / *",
		Runs: []TextRun{
			{End: len("📄"), Size: 11},
			{End: len("📄*"), Size: 24},
			{End: len("📄* / *"), Size: 11},
		},
	}
	err := expandSlideFields(&p, 10, []textField{{position: 12, kind: rtSlideNumberField}, {position: 16, kind: rtFooterField}}, slideFieldValues{number: "42", footer: "审阅"})
	want := []TextRun{
		{End: len("📄"), Size: 11},
		{End: len("📄42"), Size: 24},
		{End: len("📄42 / 审阅"), Size: 11},
	}
	if err != nil || p.Text != "📄42 / 审阅" || !reflect.DeepEqual(p.Runs, want) {
		t.Fatalf("expanded paragraph = %+v, err = %v", p, err)
	}
}

func TestSlideDateFieldsReadFormatsAndTextRunLanguages(t *testing.T) {
	le := binary.LittleEndian
	spec := func(position uint32, format uint8) []byte {
		return pptRecord(rtDateTimeField, 0, append(le.AppendUint32(nil, position), format, 0, 0, 0))
	}
	var info []byte
	for _, lang := range []uint16{0x0804, 0x0809, 0x0409} {
		info = le.AppendUint32(info, 2)
		info = le.AppendUint32(info, 1<<1)
		info = le.AppendUint16(info, lang)
	}
	data := pptContainer(rtArtClientTextbox, testAnchor(rtTextHeaderAtom, txOther),
		pptRecord(rtTextBytesAtom, 0, []byte("* * *")), spec(0, 8), spec(2, 3),
		testAnchor(rtGenericDateField, 4), pptRecord(rtTextInfo, 0, info))
	tb, err := readRecord(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	source := textboxText(tb, nil)
	if source == nil {
		t.Fatal("missing text with date fields")
	}
	now := time.Date(2026, time.December, 19, 21, 14, 53, 0, time.UTC)
	result, err := slideTextParagraphs(*source, nil, slideTextStyles{}, nil, slideFieldValues{
		now: now, autoDate: true, dateFormat: 12,
	})
	const want = "2026年12月19日星期六9时14分53秒 19 December 2026 9:14:53 PM"
	if err != nil || len(result) != 1 || result[0].Text != want {
		t.Fatalf("expanded dates = %+v, want %q, err = %v", result, want, err)
	}
}

func TestSlideFooterOverridesAndNumberingAfterHiddenSlide(t *testing.T) {
	le := binary.LittleEndian
	const masterID = -2147483648
	atom := make([]byte, 40)
	le.PutUint32(atom, 5760)
	le.PutUint32(atom[4:], 4320)
	le.PutUint16(atom[32:], 40)
	footerRecord := func(instance, flags uint16, text string) []byte {
		var textBytes []byte
		for _, unit := range utf16.Encode([]rune(text)) {
			textBytes = le.AppendUint16(textBytes, unit)
		}
		return pptRecord(rtHeadersFooters, instance<<4|15, append(
			pptRecord(rtHeadersFootersAtom, 0, le.AppendUint16([]byte{0, 0}, flags)),
			pptRecord(rtCString, 2<<4, textBytes)...,
		))
	}
	document := pptContainer(rtDocument, pptRecord(1001, 0, atom),
		footerRecord(3, showFooter|showNumber, "Document footer"),
		pptContainer(rtSlideListWithText,
			testAnchor(rtSlidePersistAtom, 2, 0, 0, 256),
			testAnchor(rtSlidePersistAtom, 3, 0, 0, 257),
			testAnchor(rtSlidePersistAtom, 4, 0, 0, 258),
			testAnchor(rtSlidePersistAtom, 5, 0, 0, 259),
		),
		pptRecord(rtSlideListWithText, 1<<4|15, testAnchor(rtSlidePersistAtom, 6, 0, 0, masterID)),
	)
	makeShape := func(id byte, left int32, field uint16) []byte {
		fsp := testAnchor(rtArtFSP, left, 0)
		le.PutUint16(fsp, shapeTextBox<<4|2)
		text := []byte("*")
		if field == 0 {
			text = []byte("Master label")
		}
		box := [][]byte{testAnchor(rtTextHeaderAtom, txOther), pptRecord(rtTextBytesAtom, 0, text)}
		if field != 0 {
			box = append(box, testAnchor(field, 0))
		}
		records := [][]byte{
			fsp, testAnchor(rtArtClientAnchor, 3800, left, left+1000, 4072),
			pptContainer(rtArtClientTextbox, box...),
		}
		if id != 0 {
			records = append(records, pptContainer(rtArtClientData, pptRecord(rtPlaceholderAtom, 0, []byte{0, 0, 0, 0, id, 0, 0, 0})))
		}
		return pptContainer(rtArtSpContainer, records...)
	}
	drawing := func(shapes ...[]byte) []byte {
		group := pptContainer(rtArtSpgrContainer, append([][]byte{pptContainer(rtArtSpContainer)}, shapes...)...)
		return pptContainer(rtPPDrawing, pptContainer(rtArtDgContainer, group))
	}
	offsets := []int32{0}
	for i := 0; i < 4; i++ {
		info := make([]byte, 16)
		if i == 1 {
			info[10] = 1 << 2 // Hidden.
		}
		var flags int32 = flagMasterObjects
		if i == 3 {
			flags = 0
		}
		records := [][]byte{
			testAnchor(rtSlideAtom, 1, 0, 0, masterID, 0, flags),
			pptRecord(rtSlideShowInfo, 0, info),
		}
		switch i {
		case 2:
			records = append(records, footerRecord(0, showFooter|showNumber, "Local footer"),
				drawing(makeShape(placeholderFooter, 70, rtFooterField)))
		case 3:
			records = append(records, footerRecord(0, 0, ""), drawing(makeShape(0, 500, rtSlideNumberField)))
		}
		offsets = append(offsets, int32(len(document)))
		document = append(document, pptContainer(rtSlide, records...)...)
	}
	offsets = append(offsets, int32(len(document)))
	document = append(document, pptContainer(rtMainMaster, drawing(
		makeShape(0, 80, 0),
		makeShape(placeholderNumber, 3900, rtSlideNumberField),
		makeShape(placeholderFooter, 2200, rtFooterField),
	))...)
	directory := int32(len(document))
	document = append(document, testAnchor(rtPersistDirectory, append([]int32{6<<20 | 1}, offsets...)...)...)
	edit := int32(len(document))
	document = append(document, testAnchor(rtUserEditAtom, 0, 0, 0, directory, 1, 7)...)
	user := make([]byte, 12)
	le.PutUint32(user[4:], tokenPlain)
	le.PutUint32(user[8:], uint32(edit))
	source := cfbtest.Build([]cfbtest.Entry{
		{Path: []string{documentStream}, Data: document},
		{Path: []string{currentUserStream}, Data: pptRecord(rtCurrentUserAtom, 0, user)},
	})
	slides, err := Read(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	var got [][]string
	for _, slide := range slides {
		var text []string
		for _, element := range slide.Elements {
			text = append(text, element.Text)
		}
		got = append(got, text)
	}
	want := [][]string{{"Master label", "40", "Document footer"}, {"Master label", "42", "Local footer"}, {"43"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("footers = %q, want %q", got, want)
	}
}
