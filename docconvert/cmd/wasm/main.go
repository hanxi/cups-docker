//go:build js && wasm

package main

import (
	"bytes"
	"context"
	"errors"
	"syscall/js"

	"github.com/go-fonts/dejavu/dejavusansbold"
	"github.com/go-fonts/dejavu/dejavusansoblique"
	"github.com/hanxi/cups-web/docconvert"
	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func main() {
	// PDF watermark imports open a nested pdfcpu context. Use in-memory
	// defaults in the worker, where there is no writable configuration path.
	api.DisableConfigDir()
	js.Global().Set("cupsWebConvertOFD", js.FuncOf(convertOFD))
	js.Global().Set("cupsWebConvertOffice", js.FuncOf(convertOffice))
	js.Global().Set("cupsWebDOCXStyleFonts", js.FuncOf(docxStyleFonts))
	js.Global().Set("cupsWebPreparePDF", js.FuncOf(preparePDF))
	js.Global().Set("cupsWebScalePDF", js.FuncOf(scalePDF))
	js.Global().Set("cupsWebConvertText", js.FuncOf(convertText))
	js.Global().Set("cupsWebConvertPhotos", js.FuncOf(convertPhotos))
	js.Global().Set("cupsWebReverseEvenPDF", js.FuncOf(reverseEvenPDF))
	js.Global().Set("cupsWebWatermarkPDF", js.FuncOf(watermarkPDF))
	js.Global().Set("cupsWebComposeDocuments", js.FuncOf(composeDocuments))
	js.Global().Set("cupsWebRenderPDFPage", js.FuncOf(renderPDFPage))
	select {}
}

func watermarkPDF(_ js.Value, args []js.Value) any {
	if len(args) != 3 || !isByteArray(args[0]) || args[1].Type() != js.TypeString || !isByteArray(args[2]) {
		return map[string]any{"error": "expected PDF bytes, watermark text and font"}
	}
	length, fontLength := args[0].Length(), args[2].Length()
	if length < 1 || length > 64<<20 || fontLength < 1 || fontLength > 24<<20 {
		return map[string]any{"error": "PDF or watermark font exceeds browser limits"}
	}
	source, font := make([]byte, length), make([]byte, fontLength)
	js.CopyBytesToGo(source, args[0])
	js.CopyBytesToGo(font, args[2])
	var output bytes.Buffer
	if err := docconvert.WatermarkPDF(context.Background(), bytes.NewReader(source), &output, args[1].String(), font); err != nil {
		return map[string]any{"error": err.Error()}
	}
	return documentResult(output.Bytes(), 0)
}

func reverseEvenPDF(_ js.Value, args []js.Value) any {
	if len(args) != 3 || !isByteArray(args[0]) || args[1].Type() != js.TypeNumber || args[2].Type() != js.TypeNumber {
		return map[string]any{"error": "expected PDF bytes and paper dimensions"}
	}
	length := args[0].Length()
	width, height := args[1].Float(), args[2].Float()
	if length < 1 || length > 64<<20 || !(width > 0 && width <= 2500 && height > 0 && height <= 2500) {
		return map[string]any{"error": "PDF or paper size exceeds browser limits"}
	}
	data := make([]byte, length)
	js.CopyBytesToGo(data, args[0])
	var output bytes.Buffer
	if err := docconvert.ReverseEvenPDF(context.Background(), bytes.NewReader(data), &output, width, height); err != nil {
		return map[string]any{"error": err.Error()}
	}
	return documentResult(output.Bytes(), 0)
}

func convertText(_ js.Value, args []js.Value) any {
	if len(args) != 4 || !isByteArray(args[0]) || !isByteArray(args[1]) ||
		args[2].Type() != js.TypeNumber || args[3].Type() != js.TypeNumber {
		return map[string]any{"error": "expected text bytes, font and page dimensions"}
	}
	size, fontSize := args[0].Get("byteLength").Int(), args[1].Get("byteLength").Int()
	w, h := args[2].Float(), args[3].Float()
	if size > 64<<20 || fontSize < 1 || fontSize > 24<<20 || !(w > 0 && w <= 2500 && h > 0 && h <= 2500) {
		return map[string]any{"error": "text, font or paper exceeds browser conversion limits"}
	}
	source, font := make([]byte, size), make([]byte, fontSize)
	js.CopyBytesToGo(source, args[0])
	js.CopyBytesToGo(font, args[1])
	var output bytes.Buffer
	if err := docconvert.ConvertTextPDF(context.Background(), bytes.NewReader(source), &output, font, w, h); err != nil {
		return map[string]any{"error": err.Error()}
	}
	return documentResult(output.Bytes(), 0)
}

func docxStyleFonts(_ js.Value, _ []js.Value) any {
	bold := js.Global().Get("Uint8Array").New(len(dejavusansbold.TTF))
	js.CopyBytesToJS(bold, dejavusansbold.TTF)
	italic := js.Global().Get("Uint8Array").New(len(dejavusansoblique.TTF))
	js.CopyBytesToJS(italic, dejavusansoblique.TTF)
	return map[string]any{"bold": bold, "italic": italic}
}

func convertOFD(_ js.Value, args []js.Value) any {
	const maxInput = 64 << 20
	if len(args) < 1 || len(args) > 2 || !isByteArray(args[0]) {
		return map[string]any{"error": "expected document bytes and optional font"}
	}
	size := args[0].Get("byteLength").Int()
	if size < 1 || size > maxInput {
		return map[string]any{"error": "OFD input must be between 1 byte and 64 MiB"}
	}
	source := make([]byte, size)
	js.CopyBytesToGo(source, args[0])

	var font []byte
	if len(args) == 2 {
		if !isByteArray(args[1]) || args[1].Get("byteLength").Int() > 24<<20 {
			return map[string]any{"error": "invalid OFD fallback font"}
		}
		font = make([]byte, args[1].Get("byteLength").Int())
		js.CopyBytesToGo(font, args[1])
	}
	var output bytes.Buffer
	pages, err := docconvert.ConvertOFDWithFallbackFont(context.Background(), bytes.NewReader(source), int64(size), &output, font)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return documentResult(output.Bytes(), pages)
}

func renderPDFPage(_ js.Value, args []js.Value) any {
	if len(args) != 2 || !args[0].InstanceOf(js.Global().Get("Uint8Array")) || args[1].Type() != js.TypeNumber {
		return map[string]any{"error": "expected PDF bytes and page number"}
	}
	size := args[0].Get("byteLength").Int()
	if size < 1 || size > 64<<20 {
		return map[string]any{"error": "PDF input must be between 1 byte and 64 MiB"}
	}
	source := make([]byte, size)
	js.CopyBytesToGo(source, args[0])
	var output bytes.Buffer
	pages, err := docconvert.RenderPDFPagePNG(context.Background(), bytes.NewReader(source), int64(size), &output, args[1].Int(), 140)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return documentResult(output.Bytes(), pages)
}

func documentResult(output []byte, pages int) map[string]any {
	data := js.Global().Get("Uint8Array").New(len(output))
	js.CopyBytesToJS(data, output)
	return map[string]any{"data": data, "pages": pages}
}

func convertOffice(_ js.Value, args []js.Value) any {
	const maxInput = 64 << 20
	const maxFontSize = 24 << 20
	if (len(args) != 3 && len(args) != 4) || args[1].Type() != js.TypeString ||
		len(args) == 4 && args[3].Type() != js.TypeString ||
		args[0].Type() != js.TypeObject || args[2].Type() != js.TypeObject ||
		!args[0].InstanceOf(js.Global().Get("Uint8Array")) || !args[2].InstanceOf(js.Global().Get("Uint8Array")) {
		return map[string]any{"error": "expected Office bytes, format, font and optional file name"}
	}
	size := args[0].Get("byteLength").Int()
	fontSize := args[2].Get("byteLength").Int()
	if size < 1 || size > maxInput || fontSize < 1 || fontSize > maxFontSize {
		return map[string]any{"error": "Office input or font exceeds size limits"}
	}
	source := make([]byte, size)
	font := make([]byte, fontSize)
	js.CopyBytesToGo(source, args[0])
	js.CopyBytesToGo(font, args[2])

	converter := docconvert.NewOfficeConverterWithFallbackFontPath(font, "/cups-web-office.ttf", "/cups-web-fallback.ttf")
	var output bytes.Buffer
	filename := ""
	if len(args) == 4 {
		filename = args[3].String()
	}
	warnings, err := converter.ConvertNamed(context.Background(), bytes.NewReader(source), int64(size), &output, args[1].String(), filename)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	result := documentResult(output.Bytes(), 0)
	for _, warning := range warnings {
		if warning != docconvert.OfficeLayoutChanged {
			return map[string]any{"error": "office conversion requires review: " + string(warning)}
		}
		result["layoutChanged"] = true
	}
	return result
}

func preparePDF(_ js.Value, args []js.Value) any {
	if len(args) < 2 || len(args) > 3 || args[0].Type() != js.TypeObject ||
		!args[0].InstanceOf(js.Global().Get("Uint8Array")) || args[1].Type() != js.TypeString {
		return map[string]any{"error": "expected PDF bytes and preparation mode"}
	}
	size := args[0].Get("byteLength").Int()
	if size < 1 || size > 64<<20 {
		return map[string]any{"error": "PDF input must be between 1 byte and 64 MiB"}
	}
	source := make([]byte, size)
	js.CopyBytesToGo(source, args[0])
	input := bytes.NewReader(source)
	var output bytes.Buffer
	var pages int
	var err error
	switch args[1].String() {
	case "repair":
		err = docconvert.RepairPDF(context.Background(), input, &output)
	case "repair-fonts":
		if len(args) != 3 || !isByteArray(args[2]) {
			return map[string]any{"error": "expected a TrueType replacement font"}
		}
		fontSize := args[2].Get("byteLength").Int()
		if fontSize < 1 || fontSize > 24<<20 {
			return map[string]any{"error": "PDF replacement font exceeds size limits"}
		}
		font := make([]byte, fontSize)
		js.CopyBytesToGo(font, args[2])
		err = docconvert.RepairPDFWithFontFallback(context.Background(), input, int64(size), &output, font)
	case "image":
		pages, err = docconvert.RasterizePDF(context.Background(), input, int64(size), &output)
	default:
		return map[string]any{"error": "unsupported PDF preparation mode"}
	}
	if err != nil {
		if errors.Is(err, docconvert.ErrPDFNeedsFontRepair) {
			return map[string]any{"error": err.Error(), "code": "PDF_MISSING_FONT"}
		}
		return map[string]any{"error": err.Error()}
	}
	return documentResult(output.Bytes(), pages)
}

func composeDocuments(_ js.Value, args []js.Value) any {
	if len(args) != 4 || !js.Global().Get("Array").Call("isArray", args[0]).Bool() ||
		args[1].Type() != js.TypeString || args[2].Type() != js.TypeString ||
		args[3].Type() != js.TypeObject || !args[3].InstanceOf(js.Global().Get("Uint8Array")) {
		return map[string]any{"error": "expected composition inputs, mode, paper and font"}
	}
	files := args[0]
	if files.Length() < 1 || files.Length() > 100 || args[3].Get("byteLength").Int() > 24<<20 {
		return map[string]any{"error": "invalid browser print composition size"}
	}
	remaining := 64 << 20
	documents := make([]docconvert.CompositionInput, files.Length())
	for i := range documents {
		file := files.Index(i)
		if file.Type() != js.TypeObject || file.IsNull() {
			return map[string]any{"error": "invalid browser print source"}
		}
		format, raw := file.Get("format"), file.Get("bytes")
		if format.Type() != js.TypeString || raw.Type() != js.TypeObject || !raw.InstanceOf(js.Global().Get("Uint8Array")) {
			return map[string]any{"error": "invalid browser print source"}
		}
		size := raw.Get("byteLength").Int()
		if size < 1 || size > remaining {
			return map[string]any{"error": "composition inputs exceed the browser size limit"}
		}
		remaining -= size
		data := make([]byte, size)
		js.CopyBytesToGo(data, raw)
		documents[i] = docconvert.CompositionInput{Format: format.String(), Data: data}
		if filename := file.Get("filename"); filename.Type() == js.TypeString {
			documents[i].Filename = filename.String()
		}
	}
	font := make([]byte, args[3].Get("byteLength").Int())
	js.CopyBytesToGo(font, args[3])
	converter := docconvert.NewOfficeConverterWithFallbackFontPath(font, "/cups-web-office.ttf", "/cups-web-fallback.ttf")
	var output bytes.Buffer
	changed, err := converter.ComposeDocuments(context.Background(), documents, args[1].String(), args[2].String(), &output)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	result := documentResult(output.Bytes(), 0)
	result["layoutChanged"] = changed
	return result
}

func isByteArray(value js.Value) bool {
	return value.Type() == js.TypeObject && !value.IsNull() && value.InstanceOf(js.Global().Get("Uint8Array"))
}

func scalePDF(_ js.Value, args []js.Value) any {
	if len(args) != 2 || !isByteArray(args[0]) || args[1].Type() != js.TypeNumber {
		return map[string]any{"error": "expected PDF bytes and scale percentage"}
	}
	length := args[0].Get("byteLength").Int()
	if length < 1 || length > 64<<20 {
		return map[string]any{"error": "PDF input must be between 1 byte and 64 MiB"}
	}
	percent := args[1].Int()
	if float64(percent) != args[1].Float() {
		return map[string]any{"error": "expected an integer scale percentage"}
	}
	input := make([]byte, length)
	js.CopyBytesToGo(input, args[0])
	var output bytes.Buffer
	if err := docconvert.ScalePDF(context.Background(), bytes.NewReader(input), &output, percent); err != nil {
		return map[string]any{"error": err.Error()}
	}
	return documentResult(output.Bytes(), 0)
}
