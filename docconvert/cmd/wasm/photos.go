//go:build js && wasm

package main

import (
	"bytes"
	"errors"
	"image"
	_ "image/gif"
	"image/png"
	"strings"
	"syscall/js"

	"github.com/hanxi/cups-web/docconvert/photopdf"
	"golang.org/x/image/draw"
)

func convertPhotos(_ js.Value, args []js.Value) any {
	if len(args) != 3 || !js.Global().Get("Array").Call("isArray", args[0]).Bool() ||
		args[1].Type() != js.TypeObject || args[1].IsNull() || !isByteArray(args[2]) {
		return map[string]any{"error": "expected photos, page layout and optional date font"}
	}
	files, settings, fontArray := args[0], args[1], args[2]
	w, h := settings.Get("width"), settings.Get("height")
	orient, perPage := settings.Get("orientation"), settings.Get("perPage")
	if files.Length() < 1 || files.Length() > 100 || fontArray.Length() > 24<<20 ||
		w.Type() != js.TypeNumber || h.Type() != js.TypeNumber ||
		!(w.Float() > 0 && w.Float() <= 2500 && h.Float() > 0 && h.Float() <= 2500) ||
		orient.Type() != js.TypeString || perPage.Type() != js.TypeNumber {
		return map[string]any{"error": "photos exceed browser layout limits"}
	}

	font := make([]byte, fontArray.Length())
	js.CopyBytesToGo(font, fontArray)
	width, height := w.Float(), h.Float()
	if paper := settings.Get("paper"); paper.Type() == js.TypeString && !strings.HasPrefix(paper.String(), "custom:") {
		_, size := photopdf.StandardPaper(paper.String())
		width, height = size.Wd, size.Ht
	}
	doc, err := photopdf.New(photopdf.Options{
		WidthMM: width, HeightMM: height, Orientation: orient.String(), PerPage: perPage.Int(),
		Borderless: settings.Get("borderless").Truthy(), Fill: settings.Get("fill").Truthy(), Font: font,
	})
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	invert := settings.Get("invert").Truthy()
	compress := settings.Get("compress").Truthy()
	showDate := settings.Get("photoDate").Truthy()
	remaining := 64 << 20
	remainingPixels := 120_000_000
	for i := 0; i < files.Length(); i++ {
		file := files.Index(i)
		if file.Type() != js.TypeObject || file.IsNull() {
			return map[string]any{"error": "invalid photo"}
		}
		raw, rotation := file.Get("bytes"), file.Get("rotation")
		if !isByteArray(raw) || raw.Length() < 1 || raw.Length() > remaining || rotation.Type() != js.TypeNumber {
			return map[string]any{"error": "invalid photo or browser upload size exceeded"}
		}
		data := make([]byte, raw.Length())
		js.CopyBytesToGo(data, raw)
		remaining -= len(data)
		if err := addBrowserPhoto(doc, data, rotation.Int(), invert, compress, showDate, &remainingPixels); err != nil {
			return map[string]any{"error": err.Error()}
		}
	}
	var output bytes.Buffer
	if err := doc.Output(&output); err != nil {
		return map[string]any{"error": err.Error()}
	}
	return documentResult(output.Bytes(), 0)
}

func addBrowserPhoto(doc *photopdf.Document, data []byte, rotation int, invert, compress, showDate bool, remainingPixels *int) error {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > min(48_000_000, *remainingPixels)/cfg.Height {
		return errors.New("photo dimensions exceed the browser decoding limit")
	}
	*remainingPixels -= cfg.Width * cfg.Height
	date := ""
	if showDate {
		date = photopdf.ReadDate(bytes.NewReader(data))
	}
	if invert {
		src, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return err
		}
		rgba := image.NewRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
		draw.Draw(rgba, rgba.Bounds(), src, src.Bounds().Min, draw.Src)
		photopdf.InvertRGBA(rgba)
		var pngBytes bytes.Buffer
		if err := png.Encode(&pngBytes, rgba); err != nil {
			return err
		}
		data, format = pngBytes.Bytes(), "png"
	}
	if compress && photopdf.NeedsCompression(int64(len(data)), cfg) {
		data, cfg, err = photopdf.Compress(bytes.NewReader(data), cfg)
		if err != nil {
			return err
		}
		format = "jpeg"
	}
	return doc.Add(bytes.NewReader(data), cfg, format, rotation, date)
}
