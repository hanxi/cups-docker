//go:build !web_lite

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hanxi/cups-web/docconvert"
)

func TestComposeAPIImposesMixedPDFAndImage(t *testing.T) {
	s, _ := scheduledTestStore(t)
	previous := appStore
	appStore = s
	t.Cleanup(func() { appStore = previous })
	t.Setenv("PATH", t.TempDir())
	original := twoPagePDF(t)
	img := image.NewRGBA(image.Rect(0, 0, 120, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 120; x++ {
			img.SetRGBA(x, y, color.RGBA{B: 255, A: 255})
		}
	}
	var photo bytes.Buffer
	if err := png.Encode(&photo, img); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mode, paper string
		wantPages   int
		x, y        int
	}{
		{"invoice", "A4", 1, 297, 631},
		{"id_card", "A5", 1, 210, 446},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			var body bytes.Buffer
			w := multipart.NewWriter(&body)
			for _, file := range []struct {
				name    string
				content []byte
			}{
				{"scan.png", photo.Bytes()}, {"source.pdf", original},
			} {
				part, err := w.CreateFormFile("files", file.name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := part.Write(file.content); err != nil {
					t.Fatal(err)
				}
			}
			if err := w.WriteField("mode", tc.mode); err != nil {
				t.Fatal(err)
			}
			if err := w.WriteField("paper", tc.paper); err != nil {
				t.Fatal(err)
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/api/compose", &body)
			req.Header.Set("Content-Type", w.FormDataContentType())
			rec := httptest.NewRecorder()
			composeHandler(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("compose status %d: %s", rec.Code, rec.Body)
			}
			result := rec.Body.Bytes()
			var output bytes.Buffer
			pages, err := docconvert.RenderPDFPagePNG(t.Context(), bytes.NewReader(result), int64(len(result)), &output, 1, 72)
			if err != nil {
				t.Fatal(err)
			}
			if pages != tc.wantPages {
				t.Errorf("got %d pages, want %d", pages, tc.wantPages)
			}
			rendered, err := png.Decode(&output)
			if err != nil {
				t.Fatal(err)
			}
			pixel := color.RGBAModel.Convert(rendered.At(tc.x, rendered.Bounds().Dy()-tc.y)).(color.RGBA)
			if pixel.B < 250 || pixel.R > 3 || pixel.G > 3 {
				t.Errorf("missing original picture in the first slot: %v", pixel)
			}
		})
	}
}
