package docconvert

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/F31/go-pdf/displaylist"
	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/hanxi/cups-web/docconvert/internal/slidegeom"
	"golang.org/x/image/font/gofont/goregular"
)

func TestLegacyWordFloatingPicturePrintOrderAndWrapping(t *testing.T) {
	var bitmap bytes.Buffer
	pixel := image.NewRGBA(image.Rect(0, 0, 1, 1))
	pixel.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&bitmap, pixel); err != nil {
		t.Fatal(err)
	}
	picture := legacydoc.FloatingPicture{
		Image: officeart.Picture{Raster: bitmap.Bytes()}, Width: 50, Height: 50,
		HorizontalOrigin: legacydoc.FloatPage, HorizontalAlignment: 2, VerticalOrigin: legacydoc.FloatText,
	}
	topBottom := picture
	topBottom.Y, topBottom.WrapTopBottom = 20, true
	behind := picture
	behind.Behind = true
	behind.VerticalOrigin, behind.Y = legacydoc.FloatPage, 12
	sections := []legacydoc.Section{{
		Width: 240, Height: 240, Left: 20, Right: 20, Top: 20, Bottom: 20,
		Blocks: []legacydoc.Block{
			{Text: "First line\nSecond line", Floating: []legacydoc.FloatingPicture{topBottom}},
			{Text: "Earlier text crosses the picture", PageBreakBefore: true},
			{Text: "Next page", Floating: []legacydoc.FloatingPicture{behind}},
		},
	}}
	ctx := t.Context()
	converter := NewOfficeConverter(goregular.TTF, "")
	l, err := converter.newLayout(ctx, make(map[OfficeWarning]bool))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.renderLegacyWord(sections, 2); err != nil {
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
	if document.NumPages() != 2 {
		t.Fatalf("expected two pages, got %d", document.NumPages())
	}
	for index, wantText := range [][]string{{"First line", "Second line"}, {"Earlier text crosses the picture", "Next page"}} {
		page, err := document.Page(index)
		if err != nil {
			t.Fatal(err)
		}
		list, err := page.DisplayList(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var texts []*displaylist.TextRun
		var pictures []*displaylist.Image
		for _, item := range list.Items {
			switch item := item.(type) {
			case *displaylist.TextRun:
				texts = append(texts, item)
			case *displaylist.Image:
				pictures = append(pictures, item)
			}
		}
		if len(pictures) != 1 || len(texts) != len(wantText) {
			t.Fatalf("page %d has %d images and %d text runs", index+1, len(pictures), len(texts))
		}
		image := pictures[0]
		if image.Bounds.X0 != 95 || image.Bounds.X1 != 145 {
			t.Fatalf("page %d picture was not centered: %v", index+1, image.Bounds)
		}
		if index == 0 {
			if image.Z <= texts[1].Z || texts[0].Bounds.Y1 > image.Bounds.Y0 || texts[1].Bounds.Y0 < image.Bounds.Y1 {
				t.Fatalf("expected the lines above and below the foreground picture: %v, %v, %v",
					texts[0].Bounds, image.Bounds, texts[1].Bounds)
			}
		} else {
			first := texts[0]
			if image.Z >= first.Z || first.Bounds.Y0 >= image.Bounds.Y1 || first.Bounds.Y1 <= image.Bounds.Y0 ||
				first.Bounds.X0 >= image.Bounds.X1 || first.Bounds.X1 <= image.Bounds.X0 {
				t.Fatalf("the background picture must overlap the earlier paragraph from below: picture %v, text %v",
					image.Bounds, first.Bounds)
			}
		}
		extracted, err := page.Text(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range extracted.Lines {
			if i >= len(wantText) || line.Text != wantText[i] {
				t.Fatalf("page %d extracted %q at line %d", index+1, line.Text, i+1)
			}
		}
		if len(extracted.Lines) != len(wantText) {
			t.Fatalf("page %d extracted %d lines", index+1, len(extracted.Lines))
		}
	}
}

func TestLegacyWordPictureTransformsPreserveVectorAndText(t *testing.T) {
	for _, floating := range []bool{false, true} {
		name := "inline"
		if floating {
			name = "floating"
		}
		t.Run(name, func(t *testing.T) {
			img := officeart.Picture{Vector: officeart.VectorPage(100, 100, bytes.NewBufferString(
				"1 0 0 rg 0 0 50 100 re f\n0 1 0 rg 50 50 50 50 re f\n0 0 1 rg 50 0 50 50 re f\n"))}
			style := legacydoc.PictureStyle{Crop: slidegeom.Crop{Left: .25}, Rotation: 90, FlipH: true}
			section := legacydoc.Section{Width: 240, Height: 240, Left: 20, Right: 20, Top: 20, Bottom: 20}
			const text = "Searchable document"
			if floating {
				section.Blocks = []legacydoc.Block{{Text: text, Floating: []legacydoc.FloatingPicture{{
					Image: img, Style: style, X: 60, Y: 55, Width: 80, Height: 40,
					HorizontalOrigin: legacydoc.FloatPage, VerticalOrigin: legacydoc.FloatPage, WrapTopBottom: true,
				}}}}
			} else {
				section.Blocks = []legacydoc.Block{{Image: img, ImageStyle: style, ImageWidth: 80, ImageHeight: 40}, {Text: text}}
			}
			ctx := t.Context()
			l, err := NewOfficeConverter(goregular.TTF, "").newLayout(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := l.renderLegacyWord([]legacydoc.Section{section}, 1); err != nil {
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
			extracted, err := page.Text(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(extracted.Lines) != 1 || extracted.Lines[0].Text != text {
				t.Fatalf("unexpected searchable text: %v", extracted.Lines)
			}
			if images, err := page.Images(ctx); err != nil || len(images) != 0 {
				t.Fatalf("the original artwork must remain vector, got %d images, error %v", len(images), err)
			}
			var preview bytes.Buffer
			if _, err := RenderPDFPagePNG(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()), &preview, 1, 72); err != nil {
				t.Fatal(err)
			}
			raster, err := png.Decode(&preview)
			if err != nil {
				t.Fatal(err)
			}
			left, top := 20, 20
			if floating {
				left, top = 80, 35
			}
			for _, sample := range []struct {
				x, y int
				want color.RGBA
			}{
				{10, 15, color.RGBA{B: 255, A: 255}},
				{30, 15, color.RGBA{G: 255, A: 255}},
				{30, 70, color.RGBA{R: 255, A: 255}},
				{45, 45, color.RGBA{R: 255, G: 255, B: 255, A: 255}},
			} {
				if got := color.RGBAModel.Convert(raster.At(left+sample.x, top+sample.y)); got != sample.want {
					t.Errorf("pixel at frame offset %d,%d = %v, want %v", sample.x, sample.y, got, sample.want)
				}
			}
		})
	}
}
