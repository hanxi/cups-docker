package docconvert

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

func TestRepairPDFEmbedsAdobeGB1CMapWithoutChangingArtwork(t *testing.T) {
	for _, name := range []string{"UniGB-UCS2-H", "UniGB-UTF16-H", "GBK-EUC-H", "GB-EUC-H"} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			source := makeAdobeGB1PDF(t, name)
			var repaired bytes.Buffer
			if err := RepairPDF(ctx, bytes.NewReader(source), &repaired); err != nil {
				t.Fatal(err)
			}
			pageContent := func(data []byte, checkCMaps bool) []byte {
				t.Helper()
				doc, err := api.ReadValidateAndOptimize(ctx, bytes.NewReader(data), model.NewStatelessConfiguration(), nil)
				if err != nil {
					t.Fatal(err)
				}
				page, _, _, err := doc.PageDict(ctx, 1, false)
				if err != nil {
					t.Fatal(err)
				}
				if checkCMaps {
					if len(doc.Optimize.FontObjects) != 1 {
						t.Fatalf("got %d fonts, want one", len(doc.Optimize.FontObjects))
					}
					for _, font := range doc.Optimize.FontObjects {
						for _, key := range []string{"Encoding", "ToUnicode"} {
							cmap, _, err := doc.DereferenceStreamDict(font.FontDict[key])
							if err != nil || cmap == nil {
								t.Fatalf("%s isn't an embedded CMap: %v", key, err)
							}
						}
					}
				}
				content, err := doc.PageContent(page, 1)
				if err != nil {
					t.Fatal(err)
				}
				return content
			}
			if !bytes.Equal(pageContent(source, false), pageContent(repaired.Bytes(), true)) {
				t.Fatal("repair changed PDF drawing or text operators")
			}
			document, err := pdf.Open(ctx, bytes.NewReader(repaired.Bytes()), int64(repaired.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer document.Close()
			page, err := document.Page(0)
			if err != nil {
				t.Fatal(err)
			}
			list, err := page.DisplayList(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var text string
			var paths int
			for _, item := range list.Items {
				switch run := item.(type) {
				case *displaylist.Path:
					paths++
				case *displaylist.TextRun:
					for _, glyph := range run.Glyphs {
						text += glyph.Text
					}
				}
			}
			want := "AB"
			switch name {
			case "UniGB-UTF16-H":
				want += "𣲗"
			case "GBK-EUC-H":
				want += "中文丂"
			case "GB-EUC-H":
				want += "中文"
			}
			if text != want || paths != 1 {
				t.Fatalf("got %q and %d vector paths, want %q and one path", text, paths, want)
			}
		})
	}
}

func makeAdobeGB1PDF(t *testing.T, encoding string) []byte {
	return makeAdobeGB1PDFWithFont(t, encoding, true, "")
}

func TestRepairPDFKeepsVerticalAdobeGB1GlyphsAndPositions(t *testing.T) {
	for _, encoding := range []string{"UniGB-UCS2-V", "UniGB-UTF16-V", "GBK-EUC-V", "GB-EUC-V"} {
		t.Run(encoding, func(t *testing.T) {
			ctx := t.Context()
			source := makeAdobeGB1PDF(t, encoding)
			var output bytes.Buffer
			if err := RepairPDF(ctx, bytes.NewReader(source), &output); err != nil {
				t.Fatal(err)
			}
			readGlyphs := func(data []byte) ([]displaylist.Glyph, int) {
				t.Helper()
				doc, err := pdf.Open(ctx, bytes.NewReader(data), int64(len(data)))
				if err != nil {
					t.Fatal(err)
				}
				defer doc.Close()
				p, err := doc.Page(0)
				if err != nil {
					t.Fatal(err)
				}
				list, err := p.DisplayList(ctx)
				if err != nil {
					t.Fatal(err)
				}
				var glyphs []displaylist.Glyph
				var paths int
				for _, item := range list.Items {
					switch run := item.(type) {
					case *displaylist.TextRun:
						if !run.Vertical || !run.Font.Embedded {
							t.Fatal("expected vertical text with the original embedded font")
						}
						glyphs = append(glyphs, run.Glyphs...)
					case *displaylist.Path:
						paths++
					}
				}
				return glyphs, paths
			}
			before, _ := readGlyphs(source)
			after, paths := readGlyphs(output.Bytes())
			if !reflect.DeepEqual(after, before) || paths != 1 {
				t.Fatalf("vertical glyph positioning or vector path changed after repair: before %v, after %v", before, after)
			}
			var text strings.Builder
			for _, glyph := range after {
				text.WriteString(glyph.Text)
			}
			if text.String() != "A。B" || after[1].CID != 574 || after[0].Origin.Y == after[2].Origin.Y {
				t.Fatalf("vertical CID, text or layout is wrong: %v", after)
			}
		})
	}
}

func TestRepairPDFRefusesMissingVerticalPunctuationOutline(t *testing.T) {
	source := makeAdobeGB1PDFWithFont(t, "UniGB-UTF16-V", false, "")
	var output bytes.Buffer
	err := RepairPDFWithCJKFallback(t.Context(), bytes.NewReader(source), int64(len(source)), &output, goregular.TTF)
	if !errors.Is(err, ErrPDFNeedsFontRepair) || output.Len() != 0 {
		t.Fatalf("expected vertical substitution to fail before writing a PDF, got %v", err)
	}
}

func TestRepairPDFEmbedsVerticalPunctuationSubstitution(t *testing.T) {
	replacement, err := os.ReadFile("../cmd/server/assets/fonts/NotoSansSC.ttf")
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("repository application font is unavailable")
	}
	if err != nil {
		t.Fatal(err)
	}
	originalFont, err := sfnt.Parse(replacement)
	if err != nil {
		t.Fatal(err)
	}
	wantGlyph, err := originalFont.GlyphIndex(nil, '︒')
	if err != nil || wantGlyph == 0 {
		t.Fatalf("replacement lacks the vertical ideographic period: %v", err)
	}
	horizontal, err := originalFont.GlyphIndex(nil, '。')
	if err != nil || horizontal == wantGlyph {
		t.Fatalf("fixture requires distinct punctuation forms: %v", err)
	}
	verticalDash, err := originalFont.GlyphIndex(nil, '︱')
	if err != nil || verticalDash == 0 {
		t.Fatalf("replacement lacks the vertical em dash: %v", err)
	}
	for _, encoding := range []string{"UniGB-UCS2-V", "UniGB-UTF16-V", "GBK-EUC-V", "GB-EUC-V"} {
		t.Run(encoding, func(t *testing.T) {
			ctx := t.Context()
			dashCode := "2014"
			if strings.HasPrefix(encoding, "GB") {
				dashCode = "A1AA"
			}
			source := makeAdobeGB1PDFWithFont(t, encoding, false, dashCode)
			baseline, err := pdf.Open(ctx, bytes.NewReader(source), int64(len(source)))
			if err != nil {
				t.Fatal(err)
			}
			defer baseline.Close()
			baselinePage, err := baseline.Page(0)
			if err != nil {
				t.Fatal(err)
			}
			baselineList, err := baselinePage.DisplayList(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var baselineGlyphs []displaylist.Glyph
			for _, item := range baselineList.Items {
				if run, ok := item.(*displaylist.TextRun); ok {
					baselineGlyphs = append(baselineGlyphs, run.Glyphs...)
				}
			}
			var repaired bytes.Buffer
			if err := RepairPDFWithCJKFallback(ctx, bytes.NewReader(source), int64(len(source)), &repaired, replacement); err != nil {
				t.Fatal(err)
			}
			doc, err := pdf.Open(ctx, bytes.NewReader(repaired.Bytes()), int64(repaired.Len()))
			if err != nil {
				t.Fatal(err)
			}
			defer doc.Close()
			page, err := doc.Page(0)
			if err != nil {
				t.Fatal(err)
			}
			list, err := page.DisplayList(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var text strings.Builder
			for _, item := range list.Items {
				run, ok := item.(*displaylist.TextRun)
				if !ok {
					continue
				}
				if !run.Vertical || !run.Font.Embedded || len(run.Glyphs) != 4 || len(baselineGlyphs) != 4 {
					t.Fatalf("expected four vertical glyphs from an embedded font")
				}
				subset, err := sfnt.ParseReaderAt(run.Font.Source)
				if err != nil {
					t.Fatal(err)
				}
				for i, glyph := range run.Glyphs {
					text.WriteString(glyph.Text)
					if glyph.Advance != baselineGlyphs[i].Advance || glyph.Origin != baselineGlyphs[i].Origin {
						t.Errorf("glyph %d moved from %+v to %+v after embedding", i, baselineGlyphs[i], glyph)
					}
				}
				verticalOutline, err := subset.LoadGlyph(nil, wantGlyph, fixed.I(1000), nil)
				if err != nil || len(verticalOutline) == 0 {
					t.Fatalf("subset omitted the vertical punctuation outline: %v", err)
				}
				dashOutline, err := subset.LoadGlyph(nil, verticalDash, fixed.I(1000), nil)
				if err != nil || len(dashOutline) == 0 {
					t.Fatalf("subset omitted the vertical em dash outline: %v", err)
				}
				horizontalOutline, err := subset.LoadGlyph(nil, horizontal, fixed.I(1000), nil)
				if err != nil || len(horizontalOutline) != 0 {
					t.Fatalf("subset unexpectedly included the horizontal punctuation outline: %v", err)
				}
			}
			if text.String() != "A。B—" {
				t.Fatalf("searchable vertical text = %q", text.String())
			}
		})
	}
}

func makeAdobeGB1PDFWithFont(t *testing.T, encoding string, embedded bool, extraCode string) []byte {
	t.Helper()
	return makeImpositionPDF(t, "AB", func(_ context.Context, doc *model.Context, page types.Dict) {
		ttf, err := sfnt.Parse(goregular.TTF)
		if err != nil {
			t.Fatal(err)
		}
		firstCID := 34
		encodedText := "00410042"
		var extraCIDs []int
		switch encoding {
		case "UniGB-UTF16-H":
			encodedText, extraCIDs = encodedText+"D84FDC97", []int{30382}
		case "GBK-EUC-H", "GB-EUC-H":
			firstCID, encodedText = 846, "4142"
			if embedded {
				encodedText, extraCIDs = encodedText+"D6D0CEC4", []int{4559, 3795}
				if encoding == "GBK-EUC-H" {
					encodedText, extraCIDs = encodedText+"8140", append(extraCIDs, 10072)
				}
			}
		case "UniGB-UCS2-V", "UniGB-UTF16-V":
			encodedText, extraCIDs = "004130020042", []int{574}
		case "GBK-EUC-V", "GB-EUC-V":
			firstCID, encodedText, extraCIDs = 846, "41A1A342", []int{574}
		}
		highest := firstCID + 1
		for _, cid := range extraCIDs {
			highest = max(highest, cid)
		}
		gidMap := make([]byte, 2*(highest+1))
		for i, ch := range "AB" {
			gid, err := ttf.GlyphIndex(nil, ch)
			if err != nil || gid == 0 {
				t.Fatalf("could not find glyph %c: %v", ch, err)
			}
			binary.BigEndian.PutUint16(gidMap[2*(firstCID+i):], uint16(gid))
			if i == 0 {
				// Extra codes share the outline of A. Their extraction must
				// follow the CMap independently of the glyph they select.
				for _, cid := range extraCIDs {
					binary.BigEndian.PutUint16(gidMap[2*cid:], uint16(gid))
				}
			}
		}
		mapping, err := storeCMapStream(doc, gidMap, nil)
		if err != nil {
			t.Fatal(err)
		}
		resources, _ := doc.DereferenceDict(page["Resources"])
		fonts, _ := doc.DereferenceDict(resources["Font"])
		for resource, ref := range fonts {
			font, _ := doc.DereferenceDict(ref)
			font.Update("Encoding", types.Name(encoding))
			font.Delete("ToUnicode")
			descendants, _ := doc.DereferenceArray(font["DescendantFonts"])
			descendant, _ := doc.DereferenceDict(descendants[0])
			descendant.Update("CIDSystemInfo", types.Dict{
				"Registry": types.StringLiteral("Adobe"), "Ordering": types.StringLiteral("GB1"), "Supplement": types.Integer(6),
			})
			if embedded {
				descendant.Update("CIDToGIDMap", mapping)
			} else {
				descendant.Delete("CIDToGIDMap")
				descendant.Update("Subtype", types.Name("CIDFontType0"))
				descriptor, _ := doc.DereferenceDict(descendant["FontDescriptor"])
				descriptor.Delete("FontFile2")
			}
			descendant.Update("W", types.Array{types.Integer(firstCID), types.Array{types.Integer(600), types.Integer(620)}})
			if strings.HasSuffix(encoding, "-V") {
				descendant.Update("DW2", types.NewIntegerArray(880, -950))
				descendant.Update("W2", types.Array{types.Integer(574), types.NewIntegerArray(-700, 250, 650)})
			}
			content := []byte("BT /" + resource + " 18 Tf 90 130 Td <" + encodedText + extraCode + "> Tj ET 1 0 0 rg 20 100 70 40 re f")
			stream, err := storeCMapStream(doc, content, nil)
			if err != nil {
				t.Fatal(err)
			}
			page.Update("Contents", stream)
		}
	})
}

func TestCJKFontRepairKeepsWidthsTextAndVectors(t *testing.T) {
	for _, name := range []string{"UniGB-UCS2-H", "GBK-EUC-H", "GB-EUC-H"} {
		t.Run(name, func(t *testing.T) {
			testCJKFontRepair(t, name)
		})
	}
}

func testCJKFontRepair(t *testing.T, name string) {
	t.Helper()
	ctx := t.Context()
	source := makeAdobeGB1PDFWithFont(t, name, false, "")
	var output bytes.Buffer
	if err := RepairPDF(ctx, bytes.NewReader(source), &output); !errors.Is(err, ErrPDFNeedsFontRepair) || output.Len() != 0 {
		t.Fatalf("ordinary repair accepted a missing font: %v", err)
	}
	if err := RepairPDFWithCJKFallback(ctx, bytes.NewReader(source), int64(len(source)), &output, goregular.TTF); err != nil {
		t.Fatal(err)
	}
	document, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer document.Close()
	page, err := document.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := page.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var text string
	var glyphs, paths int
	for _, item := range list.Items {
		switch run := item.(type) {
		case *displaylist.Path:
			paths++
		case *displaylist.TextRun:
			if !run.Font.Embedded || run.Font.Kind != "CIDFontType2" {
				t.Fatalf("incorrect replacement font metadata: %+v", run.Font)
			}
			assertSubsetOutlines(t, run.Font.Source)
			for i, glyph := range run.Glyphs {
				text += glyph.Text
				glyphs++
				want := 18 * []float64{.600, .620}[i]
				if delta := glyph.Advance - want; delta > .001 || delta < -.001 {
					t.Fatalf("replacement changed glyph advance from %g to %g", want, glyph.Advance)
				}
			}
		}
	}
	if text != "AB" || glyphs != 2 || paths != 1 {
		t.Fatalf("got %q, %d glyphs and %d vector paths", text, glyphs, paths)
	}
}

func assertSubsetOutlines(t *testing.T, embedded displaylist.FontSource) {
	t.Helper()
	if embedded == nil || embedded.Size() >= int64(len(goregular.TTF)) {
		t.Fatal("repaired PDF did not reduce the replacement font program")
	}
	original, err := sfnt.Parse(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	subset, err := sfnt.ParseReaderAt(embedded)
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range "ABC" {
		gid, err := original.GlyphIndex(nil, ch)
		if err != nil {
			t.Fatal(err)
		}
		outline, err := subset.LoadGlyph(nil, gid, fixed.I(1000), nil)
		if err != nil {
			t.Fatal(err)
		}
		if (len(outline) > 0) != (ch != 'C') {
			t.Errorf("unexpected presence of glyph outline for %c", ch)
		}
	}
}

func TestCJKFontRepairRejectsUncoveredGlyph(t *testing.T) {
	for _, candidate := range []struct{ encoding, code string }{
		{"UniGB-UCS2-H", "4E2D"},
		{"GBK-EUC-H", "D6D0"},
		{"GB-EUC-H", "D6D0"},
	} {
		t.Run(candidate.encoding, func(t *testing.T) {
			source := makeAdobeGB1PDFWithFont(t, candidate.encoding, false, candidate.code)
			var output bytes.Buffer
			err := RepairPDFWithCJKFallback(t.Context(), bytes.NewReader(source), int64(len(source)), &output, goregular.TTF)
			if !errors.Is(err, ErrPDFNeedsFontRepair) || output.Len() != 0 {
				t.Fatalf("expected replacement without U+4E2D to fail before writing, got %v", err)
			}
		})
	}
}
