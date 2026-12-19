package legacyppt

import (
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"
)

func TestPrintEmptyPresentation(t *testing.T) {
	endDocument := pptRecord(rtEndDocumentAtom, 0, nil)
	for _, tc := range []struct {
		name string
		tail [][]byte
		ok   bool
	}{
		{name: "no slide list", tail: [][]byte{endDocument}, ok: true},
		{name: "empty slide list", tail: [][]byte{pptContainer(rtSlideListWithText), endDocument}},
		{name: "missing document end"},
		{name: "truncated record", tail: [][]byte{endDocument, []byte{0, 0, 0}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			atoms := append([][]byte{testAnchor(1001, 5760, 4320)}, tc.tail...)
			document := pptContainer(rtDocument, atoms...)
			dirOffset := int32(len(document))
			document = append(document, testAnchor(rtPersistDirectory, 1<<20|1, 0)...)
			editOffset := int32(len(document))
			document = append(document, testAnchor(rtUserEditAtom, 0, 0, 0, dirOffset, 1, 2)...)
			user := make([]byte, 12)
			binary.LittleEndian.PutUint32(user[4:], tokenPlain)
			binary.LittleEndian.PutUint32(user[8:], uint32(editOffset))
			source := cfbtest.Build([]cfbtest.Entry{
				{Path: []string{documentStream}, Data: document},
				{Path: []string{currentUserStream}, Data: pptRecord(rtCurrentUserAtom, 0, user)},
			})
			slides, err := Read(t.Context(), source)
			if !tc.ok {
				if !errors.Is(err, extraction.ErrMalformedDocument) {
					t.Fatalf("Read error = %v, want ErrMalformedDocument", err)
				}
				return
			}
			if err != nil || len(slides) != 1 {
				t.Fatalf("Read = %v, %v, want one blank page", slides, err)
			}
			slide := slides[0]
			if slide.Width != 720 || slide.Height != 540 || slide.Background != nil || len(slide.Elements) != 0 {
				t.Fatalf("page = %+v, want a blank page of 720 x 540 pt", slide)
			}
		})
	}
}

func TestPrintHiddenSlides(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options []byte
		want    []int
		hideAll bool
	}{
		{name: "default", want: []int{1, 3}},
		{name: "excluded", options: []byte{0, 0, 0, 0, 0}, want: []int{1, 3}},
		{name: "included", options: []byte{0, 0, 1, 0, 0}, want: []int{1, 2, 3}},
		{name: "malformed", options: []byte{0, 0, 1}},
		{name: "all hidden", hideAll: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			le := binary.LittleEndian
			parts := [][]byte{
				testAnchor(1001, 7200, 5400),
				pptRecord(rtSlideListWithText, listSlides<<4|15, slices.Concat(
					testAnchor(rtSlidePersistAtom, 2, 0, 0, 256),
					testAnchor(rtSlidePersistAtom, 3, 0, 0, 257),
					testAnchor(rtSlidePersistAtom, 4, 0, 0, 258),
				)),
			}
			if tc.options != nil {
				parts = append(parts, pptRecord(rtPrintOptions, 0, tc.options))
			}
			document := pptContainer(rtDocument, parts...)
			offsets := []int32{0}
			for i := 0; i < 3; i++ {
				info := make([]byte, 16)
				if i == 1 || tc.hideAll {
					info[10] = 1 << 2
				}
				offsets = append(offsets, int32(len(document)))
				document = append(document, pptContainer(rtSlide, pptRecord(rtSlideShowInfo, 0, info))...)
			}
			dirOffset := int32(len(document))
			directory := testAnchor(rtPersistDirectory, 4<<20|1, offsets[0], offsets[1], offsets[2], offsets[3])
			document = append(document, directory...)
			editOffset := int32(len(document))
			document = append(document, testAnchor(rtUserEditAtom, 0, 0, 0, dirOffset, 1, 5)...)
			user := make([]byte, 12)
			le.PutUint32(user[4:], tokenPlain)
			le.PutUint32(user[8:], uint32(editOffset))
			source := cfbtest.Build([]cfbtest.Entry{
				{Path: []string{documentStream}, Data: document},
				{Path: []string{currentUserStream}, Data: pptRecord(rtCurrentUserAtom, 0, user)},
			})
			slides, err := Read(t.Context(), source)
			if tc.want == nil {
				if err == nil {
					t.Fatal("expected no printable presentation")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var got []int
			for _, slide := range slides {
				got = append(got, slide.Number)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("printable slides = %v, want %v", got, tc.want)
			}
		})
	}
}
