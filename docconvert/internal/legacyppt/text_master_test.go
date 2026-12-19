package legacyppt

import (
	"encoding/binary"
	"reflect"
	"testing"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
)

func TestMainMasterStylesApplyOnlyToPlaceholders(t *testing.T) {
	le := binary.LittleEndian
	const mainID, titleID = -2147483648, -2147483647
	// The main master supplies a bullet, size and indentation. A title
	// master links the presentation slide to this main master.
	style := le.AppendUint16(nil, 1)
	style = le.AppendUint32(style, 1|1<<7|1<<8|1<<10)
	style = le.AppendUint16(style, 1)
	style = le.AppendUint16(style, '•')
	style = le.AppendUint16(style, 176)
	style = le.AppendUint16(style, 32)
	style = le.AppendUint32(style, 1<<17)
	style = le.AppendUint16(style, 22)
	main := pptContainer(rtMainMaster, pptRecord(rtTextMasterStyle, txBody<<4, style))
	title := pptContainer(rtSlide, testAnchor(rtSlideAtom, 0, 0, 0, mainID, 0, 0))
	textShape := func(value string, top int32, placeholder, noBullet bool) []byte {
		fsp := testAnchor(rtArtFSP, top, 0)
		le.PutUint16(fsp, shapeTextBox<<4|2)
		textbox := [][]byte{testAnchor(rtTextHeaderAtom, txBody), pptRecord(rtTextBytesAtom, 0, []byte(value))}
		if noBullet {
			count := uint32(len(value) + 1)
			direct := le.AppendUint32(nil, count)
			direct = le.AppendUint16(direct, 0)
			direct = le.AppendUint32(direct, 1)
			direct = le.AppendUint16(direct, 0)
			direct = le.AppendUint32(direct, count)
			direct = le.AppendUint32(direct, 1<<17)
			direct = le.AppendUint16(direct, 18)
			textbox = append(textbox, pptRecord(rtStyleTextPropAtom, 0, direct))
		}
		art := [][]byte{
			fsp, testAnchor(rtArtClientAnchor, top, 80, 2600, top+320),
			pptContainer(rtArtClientTextbox, textbox...),
		}
		if placeholder {
			art = append(art, pptContainer(rtArtClientData, pptRecord(rtPlaceholderAtom, 0, []byte{0, 0, 0, 0, 14, 0, 0, 0})))
		}
		return pptContainer(rtArtSpContainer, art...)
	}
	slide := pptContainer(rtSlide,
		testAnchor(rtSlideAtom, 0, 0, 0, titleID, 0, 0),
		pptContainer(rtPPDrawing, pptContainer(rtArtDgContainer,
			pptContainer(rtArtSpgrContainer, pptContainer(rtArtSpContainer),
				textShape("Inherited", 100, true, false),
				textShape("Direct", 500, true, true),
				textShape("Plain", 900, false, false),
			))))
	document := pptContainer(rtDocument,
		testAnchor(1001, 7200, 5400),
		pptContainer(rtSlideListWithText, testAnchor(rtSlidePersistAtom, 2, 0, 0, 256)),
		pptRecord(rtSlideListWithText, 1<<4|15, append(
			testAnchor(rtSlidePersistAtom, 3, 0, 0, mainID),
			testAnchor(rtSlidePersistAtom, 4, 0, 0, titleID)...,
		)),
	)
	slideOffset := int32(len(document))
	document = append(document, slide...)
	mainOffset := int32(len(document))
	document = append(document, main...)
	titleOffset := int32(len(document))
	document = append(document, title...)
	directoryOffset := int32(len(document))
	document = append(document, testAnchor(rtPersistDirectory, 4<<20|1, 0, slideOffset, mainOffset, titleOffset)...)
	editOffset := int32(len(document))
	document = append(document, testAnchor(rtUserEditAtom, 0, 0, 0, directoryOffset, 1, 5)...)
	user := make([]byte, 12)
	le.PutUint32(user[4:], tokenPlain)
	le.PutUint32(user[8:], uint32(editOffset))
	source := cfbtest.Build([]cfbtest.Entry{
		{Path: []string{documentStream}, Data: document},
		{Path: []string{currentUserStream}, Data: pptRecord(rtCurrentUserAtom, 0, user)},
	})
	slides, err := Read(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	want := []TextParagraph{
		{Text: "Inherited", Bullet: '•', FontSize: 22, LeftMargin: 22, FirstMargin: 4},
		{Text: "Direct", FontSize: 18, LeftMargin: 22, FirstMargin: 4},
		{Text: "Plain"},
	}
	if len(slides) != 1 || len(slides[0].Elements) != len(want) {
		t.Fatalf("unexpected slides: %+v", slides)
	}
	for i, item := range slides[0].Elements {
		if item.TextBox == nil || !reflect.DeepEqual(item.TextBox.Paragraphs, want[i:i+1]) {
			t.Errorf("shape %d text = %+v, want %+v", i+1, item.TextBox, want[i])
		}
	}
}
