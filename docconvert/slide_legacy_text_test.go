package docconvert

import (
	"bytes"
	"errors"
	"image/png"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/hanxi/cups-web/docconvert/internal/legacyppt"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacySlideKeepsItalicWithUnmappedFont(t *testing.T) {
	const caption = "This bit is in italic green"
	source, err := os.ReadFile("testdata/legacy/SampleShow.ppt")
	if err != nil {
		t.Fatal(err)
	}
	font, err := os.ReadFile("../cmd/server/assets/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	var output bytes.Buffer
	if _, err := NewOfficeConverter(font, "").Convert(ctx, bytes.NewReader(source), int64(len(source)), &output, "ppt"); err != nil {
		t.Fatal(err)
	}
	doc, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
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
	for _, item := range list.Items {
		run, ok := item.(*displaylist.TextRun)
		if !ok {
			continue
		}
		var text strings.Builder
		for _, glyph := range run.Glyphs {
			text.WriteString(glyph.Text)
		}
		if strings.TrimSpace(text.String()) != caption {
			continue
		}
		if run.Font == nil || !run.Font.Embedded || !strings.HasSuffix(run.Font.BaseFont, "DejaVuSans-Oblique") {
			t.Errorf("expected embedded oblique font, got %+v", run.Font)
		}
		var rgb [3]uint8
		for i := range rgb {
			rgb[i] = uint8(math.Round(run.Fill.RGBA[i] * 255))
		}
		if rgb != [3]uint8{0x92, 0xd0, 0x50} {
			t.Errorf("green text color = %#v", rgb)
		}
		return
	}
	t.Errorf("missing searchable caption %q", caption)
}

func TestLegacySlideTextBoxGrowthKeepsSearchableText(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	box := legacyppt.Element{
		Kind: legacyppt.Rectangle, Width: 130, Height: 25,
		Transform: slidegeom.Translate(30, 20),
		Style:     legacyppt.ShapeStyle{Stroked: true, StrokeWidth: 1},
		Text:      "First line\nSearchable last line",
		TextBox: &legacyppt.TextBox{
			Left: 6, Top: 4, Right: 6, Bottom: 4,
			Paragraphs: []legacyppt.TextParagraph{
				{Text: "First line", FontSize: 18, Alignment: 1, Before: 20, After: 25},
				{Text: "Searchable last line", FontSize: 12, Alignment: 2},
			},
		},
	}
	lines, height, err := l.measureLegacySlideText(box, 1)
	if err != nil || len(lines) != 2 || height <= box.Height {
		t.Fatalf("measured lines = %+v, height = %f, err = %v", lines, height, err)
	}
	if lines[0].y != box.TextBox.Top || lines[0].x <= box.TextBox.Left || lines[1].x <= box.TextBox.Left || lines[1].y <= lines[0].y+lines[0].height {
		t.Fatalf("expected alignment and paragraph spacing, got %+v", lines)
	}
	if err := l.drawLegacySlideElement(box, nil); !errors.Is(err, legacyppt.ErrUnsupportedLayout) {
		t.Fatalf("drawing fixed box: %v", err)
	}
	box.TextBox.Grow = true
	if err := l.drawLegacySlideElement(box, nil); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := l.write(&output); err != nil {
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
	text, err := page.Text(ctx)
	if err != nil || !strings.Contains(text.Text, "Searchable last line") {
		t.Fatalf("page text = %+v, err = %v", text, err)
	}
}

func TestLegacySlideTextPreservesBlankParagraphWithOversizedIndent(t *testing.T) {
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	box := legacyppt.Element{Width: 51, Height: 150, Text: "First\n \nLast", TextBox: &legacyppt.TextBox{
		Paragraphs: []legacyppt.TextParagraph{
			{Text: "First", FontSize: 12},
			{Text: " ", FontSize: 12, LeftMargin: 54, FirstMargin: 36},
			{Text: "Last", FontSize: 12},
		},
	}}
	_, withBlank, err := l.measureLegacySlideText(box, 1)
	if err != nil {
		t.Fatal(err)
	}
	box.TextBox.Paragraphs = []legacyppt.TextParagraph{box.TextBox.Paragraphs[0], box.TextBox.Paragraphs[2]}
	_, withoutBlank, err := l.measureLegacySlideText(box, 1)
	if err != nil || withBlank <= withoutBlank {
		t.Fatalf("blank paragraph height: got %g without blank %g, err %v", withBlank, withoutBlank, err)
	}
}

func TestLegacySlideBulletUsesHangingIndent(t *testing.T) {
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	text := "Words wrap after the marker and maintain the left margin."
	box := legacyppt.Element{
		Width: 100, Height: 90, Text: text,
		TextBox: &legacyppt.TextBox{
			Left: 5,
			Paragraphs: []legacyppt.TextParagraph{
				{Text: text, Bullet: '•', BulletSize: 75, LeftMargin: 20, FirstMargin: 3, FontSize: 12},
			},
		},
	}
	lines, _, err := l.measureLegacySlideText(box, 1)
	if err != nil || len(lines) < 3 {
		t.Fatalf("lines = %+v, err = %v", lines, err)
	}
	if lines[0].text != "•" || lines[0].x != 8 || lines[0].size != 9 || lines[0].y != lines[1].y {
		t.Errorf("bullet = %+v, first line = %+v", lines[0], lines[1])
	}
	for _, line := range lines[1:] {
		if line.x != 25 {
			t.Errorf("line ignores text margin: %+v", line)
		}
	}
}

func TestLegacySlideMixedSizeAndColorRemainSearchable(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	const text = "small BIG tail stays searchable"
	box := legacyppt.Element{
		Width: 110, Height: 90, Text: text, Transform: slidegeom.Translate(40, 40),
		TextBox: &legacyppt.TextBox{Paragraphs: []legacyppt.TextParagraph{
			{Text: text, FontSize: 12, Runs: []legacyppt.TextRun{
				{End: len("small "), Size: 12, Color: legacyppt.TextColor{RGB: 0xff0000, Set: true}},
				{End: len("small BIG"), Size: 30, Color: legacyppt.TextColor{RGB: 0x0000ff, Set: true}},
				{End: len(text), Size: 12},
			}},
		}},
	}
	lines, height, err := l.measureLegacySlideText(box, 1)
	if err != nil || len(lines) != 4 || height <= 30 {
		t.Fatalf("planned lines = %+v, height = %f, err = %v", lines, height, err)
	}
	if lines[0].size != 12 || lines[1].size != 30 || lines[0].y != lines[1].y || !lines[1].useBaseline || lines[3].y <= lines[1].y {
		t.Fatalf("mixed runs did not use the line's shared baseline and height: %+v", lines)
	}
	if err := l.drawLegacySlideElement(box, nil); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := l.write(&output); err != nil {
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
	content, err := page.Text(ctx)
	if err != nil || strings.Join(strings.Fields(content.Text), " ") != text {
		t.Fatalf("searchable slide text = %+v, err = %v", content, err)
	}
	var raster bytes.Buffer
	if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), &raster, 1, 72); err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(&raster)
	if err != nil {
		t.Fatal(err)
	}
	var red, blue bool
	for y := 40; y < 80; y++ {
		for x := 40; x < 150; x++ {
			r, g, b, _ := image.At(x, y).RGBA()
			blue = blue || b > 0xf000 && r < 0x1000 && g < 0x1000
			red = red || r > 0xf000 && b < 0x1000 && g < 0x1000
		}
	}
	if !blue || !red {
		t.Fatalf("rendered text colors: blue = %v, red = %v", blue, red)
	}
}

func TestLegacySlideJustifiesWrappedAndManualLines(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	const text = "First short line\nSeveral words fit on a line, more words then wrap again. Final."
	box := legacyppt.Element{
		Width: 120, Height: 140, Text: text, Transform: slidegeom.Translate(30, 30),
		TextBox: &legacyppt.TextBox{Left: 5, Right: 5, Paragraphs: []legacyppt.TextParagraph{
			{Text: text, FontSize: 12, Alignment: legacyppt.AlignJustify},
		}},
	}
	parts, _, err := l.measureLegacySlideText(box, 1)
	if err != nil {
		t.Fatal(err)
	}
	var edges []float64
	for i, part := range parts {
		if i+1 < len(parts) && part.y == parts[i+1].y {
			continue
		}
		if err := l.setFont(part.size); err != nil {
			t.Fatal(err)
		}
		width, err := l.pdf.MeasureTextWidth(part.text)
		if err != nil {
			t.Fatal(err)
		}
		edges = append(edges, part.x+width)
	}
	if len(edges) < 3 || math.Abs(edges[0]-115) > .01 || math.Abs(edges[1]-115) > .01 || edges[len(edges)-1] >= 110 {
		t.Fatalf("manual and automatic lines should meet the right margin; last line should end naturally: %v", edges)
	}
	if err := l.drawLegacySlideElement(box, nil); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := l.write(&output); err != nil {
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
	content, err := page.Text(ctx)
	if err != nil || strings.Join(strings.Fields(content.Text), " ") != strings.ReplaceAll(text, "\n", " ") {
		t.Fatalf("searchable justified text = %+v, err = %v", content, err)
	}
}

func TestLegacySlideTabStopAlignment(t *testing.T) {
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	const text = "Text\tLeft\tCenter\tRight\t12.3\tDefault"
	box := legacyppt.Element{
		Width: 400, Height: 70, Text: text,
		TextBox: &legacyppt.TextBox{Left: 5, Paragraphs: []legacyppt.TextParagraph{{
			Text: text, FontSize: 16, DefaultTab: 50,
			TabStops: []legacyppt.TextTabStop{
				{Position: 60, Kind: legacyppt.TabLeft},
				{Position: 120, Kind: legacyppt.TabCenter},
				{Position: 200, Kind: legacyppt.TabRight},
				{Position: 250, Kind: legacyppt.TabDecimal},
			},
		}}},
	}
	parts, _, err := l.measureLegacySlideText(box, 1)
	if err != nil || len(parts) != 6 {
		t.Fatalf("tabbed lines = %+v, err = %v", parts, err)
	}
	if err := l.setFont(16); err != nil {
		t.Fatal(err)
	}
	for i, want := range []float64{5, 65, 125, 205, 255, 305} {
		part := parts[i]
		var prefix float64
		switch i {
		case 2:
			prefix, err = l.pdf.MeasureTextWidth(part.text)
			prefix /= 2
		case 3:
			prefix, err = l.pdf.MeasureTextWidth(part.text)
		case 4:
			prefix, err = l.pdf.MeasureTextWidth("12")
		}
		if err != nil || math.Abs(part.x+prefix-want) > .01 || part.y != parts[0].y {
			t.Errorf("tabbed field %q at %f, want %f; err = %v", part.text, part.x+prefix, want, err)
		}
	}
}

func TestPowerPoint2TabPastRulerWrapsTheNextFieldToTheLeft(t *testing.T) {
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	const text = "Ships\tD\t725,000\tTrading Goods\t    \t250,000\tWeapons\t    \t50,000"
	box := legacyppt.Element{
		Width: 540, Height: 180, Text: text,
		TextBox: &legacyppt.TextBox{Paragraphs: []legacyppt.TextParagraph{{
			Text: text, FontSize: 18, WrapTabsPastRuler: true,
			TabStops: []legacyppt.TextTabStop{
				{Position: 366.5, Kind: legacyppt.TabDecimal},
				{Position: 489.5, Kind: legacyppt.TabDecimal},
			},
		}}},
	}
	parts, _, err := l.measureLegacySlideText(box, 1)
	if err != nil {
		t.Fatal(err)
	}
	row, lastY := 0, -1.0
	var label string
	want := [][2]string{{"Ships", "725,000"}, {"Trading Goods", "250,000"}, {"Weapons", "50,000"}}
	for _, part := range parts {
		if part.y != lastY {
			lastY, label = part.y, part.text
			if math.Abs(part.x) > .01 {
				t.Fatalf("row starts with %q at %g", label, part.x)
			}
		}
		if !strings.ContainsRune(part.text, ',') {
			continue
		}
		if row >= len(want) || label != want[row][0] || part.text != want[row][1] {
			t.Fatalf("row %d pairs %q with %q", row, label, part.text)
		}
		width, err := l.pdf.MeasureTextWidth(part.text)
		if err != nil || math.Abs(part.x+width-489.5) > .01 {
			t.Fatalf("%q ends at %g, err = %v", part.text, part.x+width, err)
		}
		row++
	}
	if row != len(want) {
		t.Fatalf("found %d complete rows, want %d", row, len(want))
	}
}

func TestLegacySlideFitsPlaceholderWithSubstitutedFont(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	const heading = "A narrow title with searchable text"
	box := legacyppt.Element{
		Kind: legacyppt.Rectangle, Width: 155, Height: 41, Text: heading,
		Transform: slidegeom.Translate(24, 24),
		TextBox: &legacyppt.TextBox{Left: 4, Right: 4, Top: 4, Bottom: 4, FitPlaceholder: true,
			Paragraphs: []legacyppt.TextParagraph{{Text: heading, FontSize: 34, FontFamily: "Book Antiqua", FontStyle: 1}}},
	}
	if err := l.drawLegacySlideElement(box, nil); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := l.write(&output); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(output.Bytes(), []byte("DomitianTT-Bold")) {
		t.Fatal("PDF should embed the substitute bold face")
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
	content, err := page.Text(ctx)
	if err != nil || strings.Join(strings.Fields(content.Text), " ") != heading {
		t.Fatalf("searchable placeholder = %+v, err = %v", content, err)
	}
}

func TestLegacySlideKeepsFontSizeInTightCenteredLabels(t *testing.T) {
	ctx := t.Context()
	l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.page(); err != nil {
		t.Fatal(err)
	}
	label := legacyppt.TextParagraph{Text: "MODELS 6", FontSize: 14, Alignment: legacyppt.AlignCenter}
	empty := legacyppt.TextParagraph{FontSize: 14}
	for _, tc := range []struct {
		name       string
		height     float64
		paragraphs []legacyppt.TextParagraph
	}{
		{"single line", 12, []legacyppt.TextParagraph{label}},
		{"preserve leading blank line", 44, []legacyppt.TextParagraph{empty, label, label}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			box := legacyppt.Element{
				Kind: legacyppt.Rectangle, Width: 180, Height: tc.height, Text: label.Text,
				Transform: slidegeom.Translate(30, 30+tc.height),
				TextBox:   &legacyppt.TextBox{Top: 3.5, Bottom: 3.5, Anchor: 1, NoWrap: true, Paragraphs: tc.paragraphs},
			}
			lines, needed, err := l.measureLegacySlideText(box, 1)
			if err != nil || needed <= box.Height || len(lines) == 0 {
				t.Fatalf("expected nominal line boxes to overflow: height = %v, lines = %+v, err = %v", needed, lines, err)
			}
			distance := lines[len(lines)-1].y - lines[0].y
			if !l.positionLegacySlideLabel(box, 1, needed, lines) {
				t.Fatal("the glyph ink fits within the saved rectangle")
			}
			for _, line := range lines {
				if line.size != label.FontSize || !line.useBaseline || line.y < 0 || line.y > box.Height {
					t.Fatalf("incorrect size or baseline for label: %+v", line)
				}
			}
			if got := lines[len(lines)-1].y - lines[0].y; math.Abs(got-distance) > .001 {
				t.Fatalf("line distance changed from %v to %v", distance, got)
			}
			if err := l.drawLegacySlideElement(box, nil); err != nil {
				t.Fatal(err)
			}
			box.Height = 2
			if err := l.drawLegacySlideElement(box, nil); !errors.Is(err, legacyppt.ErrUnsupportedLayout) {
				t.Fatalf("genuine glyph overflow should be rejected: %v", err)
			}
		})
	}
	var output bytes.Buffer
	if err := l.write(&output); err != nil {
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
	content, err := page.Text(ctx)
	if err != nil || !strings.Contains(content.Text, label.Text) {
		t.Fatalf("label is missing from extracted text: %+v, %v", content, err)
	}
}
