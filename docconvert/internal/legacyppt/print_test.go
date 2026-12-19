package legacyppt

import (
	"encoding/binary"
	"slices"
	"testing"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb/cfbtest"
)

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
