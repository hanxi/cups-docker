package docconvert

import (
	"bytes"
	"context"
	"errors"
	"math"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"golang.org/x/image/font/gofont/goregular"
)

func TestRepairPDFEmbedsMissingWinAnsiFontWithOriginalTextAndWidths(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		subtype    types.Name
		encoding   types.Object
	}{
		{"predefined encoding", "Café € À", types.Name("TrueType"), types.Name("WinAnsiEncoding")},
		{"glyph differences", "Vafé $ À", types.Name("TrueType"), types.Dict{
			"Type":         types.Name("Encoding"),
			"BaseEncoding": types.Name("WinAnsiEncoding"),
			"Differences":  types.Array{types.Integer(67), types.Name("V"), types.Integer(128), types.Name("dollar")},
		}},
		{"consecutive Type 1 differences", "DAfé € À", types.Name("Type1"), types.Dict{
			"BaseEncoding": types.Name("WinAnsiEncoding"),
			"Differences":  types.Array{types.Integer(67), types.Name("D"), types.Name("E"), types.Integer(97), types.Name("A")},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testRepairWinAnsi(t, tc.subtype, tc.encoding, tc.text)
		})
	}
}

func testRepairWinAnsi(t *testing.T, subtype types.Name, encoding types.Object, expectedText string) {
	t.Helper()
	ctx := t.Context()
	source := winAnsiPDF(t, subtype, encoding, 32)
	var output bytes.Buffer
	if err := RepairPDF(ctx, bytes.NewReader(source), &output); !errors.Is(err, ErrPDFNeedsFontRepair) || output.Len() != 0 {
		t.Fatalf("repair without font substitution authorization returned %v and %d bytes", err, output.Len())
	}
	if err := RepairPDFWithFontFallback(ctx, bytes.NewReader(source), int64(len(source)), &output, goregular.TTF); err != nil {
		t.Fatal(err)
	}

	glyphs := func(data []byte, wantEmbedded bool) []displaylist.Glyph {
		t.Helper()
		document, err := pdf.Open(ctx, bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		defer document.Close()
		page, err := document.Page(0)
		if err != nil {
			t.Fatal(err)
		}
		display, err := page.DisplayList(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var glyphs []displaylist.Glyph
		var text string
		paths := 0
		for _, item := range display.Items {
			switch v := item.(type) {
			case *displaylist.Path:
				paths++
			case *displaylist.Image:
				t.Fatal("vector PDF repair produced an image")
			case *displaylist.TextRun:
				if v.Font.Embedded != wantEmbedded {
					t.Fatalf("embedded font = %t, want %t", v.Font.Embedded, wantEmbedded)
				}
				for _, glyph := range v.Glyphs {
					if !glyph.UnicodeOK {
						t.Fatalf("missing Unicode for %02X", glyph.Code)
					}
					text += glyph.Text
				}
				glyphs = append(glyphs, v.Glyphs...)
			}
		}
		if text != expectedText || paths != 1 {
			t.Fatalf("got %q and %d paths", text, paths)
		}
		return glyphs
	}
	before, after := glyphs(source, false), glyphs(output.Bytes(), true)
	for i, glyph := range before {
		if got := after[i]; got.Code != glyph.Code || got.Origin != glyph.Origin || math.Abs(got.Advance-glyph.Advance) > .001 {
			t.Fatalf("glyph %d moved or changed character code from %+v to %+v", i+1, glyph, got)
		}
	}
	var second bytes.Buffer
	if err := RepairPDF(ctx, bytes.NewReader(output.Bytes()), &second); err != nil {
		t.Fatalf("repair did not leave a fully embedded font: %v", err)
	}
}

func TestRepairPDFRejectsAmbiguousSimpleFontReplacement(t *testing.T) {
	for _, tc := range []struct {
		name     string
		encoding types.Object
		flags    int
	}{
		{"unrecognized glyph", types.Dict{
			"Type":         types.Name("Encoding"),
			"BaseEncoding": types.Name("WinAnsiEncoding"),
			"Differences":  types.Array{types.Integer(65), types.Name("UnknownGlyphNotInAdobeGlyphList")},
		}, 32},
		{"alternate outline", types.Dict{
			"Type":         types.Name("Encoding"),
			"BaseEncoding": types.Name("WinAnsiEncoding"),
			"Differences":  types.Array{types.Integer(65), types.Name("a.sc")},
		}, 32},
		{"difference outside byte range", types.Dict{
			"BaseEncoding": types.Name("WinAnsiEncoding"),
			"Differences":  types.Array{types.Integer(255), types.Name("A"), types.Name("B")},
		}, 32},
		{"symbolic", types.Name("WinAnsiEncoding"), 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := winAnsiPDF(t, types.Name("TrueType"), tc.encoding, tc.flags)
			var output bytes.Buffer
			err := RepairPDFWithFontFallback(t.Context(), bytes.NewReader(source), int64(len(source)), &output, goregular.TTF)
			if !errors.Is(err, ErrPDFNeedsFontRepair) || output.Len() != 0 {
				t.Fatalf("expected a font repair error and no PDF, got %v and %d bytes", err, output.Len())
			}
		})
	}
}

func winAnsiPDF(t *testing.T, subtype types.Name, encoding types.Object, flags int) []byte {
	t.Helper()
	return makeImpositionPDF(t, "", func(_ context.Context, doc *model.Context, page types.Dict) {
		fontName := types.Name("OfficeMissingLatin")
		descriptor, err := doc.IndRefForNewObject(types.Dict{
			"Type": types.Name("FontDescriptor"), "FontName": fontName, "Flags": types.Integer(flags),
			"FontBBox": types.NewNumberArray(-100, -200, 1000, 900), "ItalicAngle": types.Integer(0),
			"Ascent": types.Integer(800), "Descent": types.Integer(-200), "CapHeight": types.Integer(700),
			"StemV": types.Integer(80), "MissingWidth": types.Integer(700),
		})
		if err != nil {
			t.Fatal(err)
		}
		widths := make(types.Array, 256-32)
		for i := range widths {
			widths[i] = types.Integer(555 + i%16)
		}
		font, err := doc.IndRefForNewObject(types.Dict{
			"Type": types.Name("Font"), "Subtype": subtype, "BaseFont": fontName,
			"FontDescriptor": *descriptor, "FirstChar": types.Integer(32), "LastChar": types.Integer(255),
			"Widths": widths, "Encoding": encoding,
		})
		if err != nil {
			t.Fatal(err)
		}
		page.Update("Resources", types.Dict{"Font": types.Dict{"F1": *font}})
		stream, err := newPDFContentStream(doc, "q 1 0 0 rg 20 20 70 40 re f Q\nBT /F1 18 Tf 70 110 Td <436166E9208020C0> Tj ET\n")
		if err != nil {
			t.Fatal(err)
		}
		page.Update("Contents", *stream)
	})
}
