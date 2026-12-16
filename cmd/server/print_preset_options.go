package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"cups-web/internal/ipp"
	"cups-web/internal/store"
)

func applyRequestedPrintPreset(w http.ResponseWriter, r *http.Request) bool {
	names := r.MultipartForm.Value["preset_name"]
	if len(names) == 0 {
		return true
	}
	name, msg := validatePrintPresetName(names[0])
	if msg != "" {
		writeJSONError(w, http.StatusBadRequest, msg)
		return false
	}
	session, ok := printPresetSession(w, r)
	if !ok {
		return false
	}
	ctx := r.Context()
	var preset store.PrintPreset
	err := appStore.WithTx(ctx, true, func(tx *sql.Tx) error {
		var err error
		preset, err = store.GetPrintPresetByName(ctx, tx, session.UserID, name)
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		err = store.ErrPrintPresetNotFound
	}
	if writePrintPresetTxError(w, err, "无法读取打印预置") {
		return false
	}

	var settings map[string]any
	decoder := json.NewDecoder(strings.NewReader(preset.SettingsJSON))
	decoder.UseNumber()
	if err := decoder.Decode(&settings); err != nil || settings == nil || decoder.Decode(new(any)) != io.EOF {
		writeJSONError(w, http.StatusInternalServerError, "无法读取打印预置")
		return false
	}
	// ParseMultipartForm has populated Form with the explicit values. Add defaults
	// there so the existing print, font and photo handlers all see the same values.
	mergePrintPresetOptions(r.Form, settings)
	return true
}

var (
	presetCustomPaper = regexp.MustCompile(`^custom:[0-9]+(\.[0-9]+)?x[0-9]+(\.[0-9]+)?$`)
	presetMediaSource = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// Match the browser's sanitizePrintSettings and DEFAULT_PRINT_SETTINGS for the
// preset fields. Only the fields mapped here become print form values.
func mergePrintPresetOptions(form url.Values, settings map[string]any) {
	fill := func(key, value string) {
		if !form.Has(key) {
			form.Set(key, value)
		}
	}
	savedPrinter, _ := settings["printerUri"].(string)
	savedPrinter = strings.TrimSpace(savedPrinter)
	if savedPrinter != "" {
		fill("printer", savedPrinter)
	}
	samePrinter := savedPrinter != "" && savedPrinter == strings.TrimSpace(form.Get("printer"))

	if !form.Has("sides") && !form.Has("duplex") {
		fill("sides", presetOption(settings, "duplex", ipp.SidesOneSided, ipp.SidesLongEdge, ipp.SidesShortEdge))
	}
	for _, field := range []struct {
		key, param string
		fallback   bool
	}{
		{"isColor", "color", true},
		{"invert", "invert", false},
		{"compressImages", "compress_images", false},
		{"mirror", "mirror", false},
		{"photoDateWatermark", "photo_date_watermark", false},
		{"allowFontFallback", "allow_font_fallback", false},
	} {
		value, ok := settings[field.key].(bool)
		if !ok {
			value = field.fallback
		}
		fill(field.param, strconv.FormatBool(value))
	}
	paperSize := presetOption(settings, "paperSize", "A4", "A5", "A3", "A2", "A1", "5inch", "6inch", "7inch", "8inch", "10inch", "Letter", "Legal")
	if raw, ok := settings["paperSize"].(string); ok && presetCustomPaper.MatchString(raw) {
		paperSize = raw
	}

	// Explicit legacy paper/media overrides replace only their corresponding
	// inherited driver choices. An explicit driver_options replaces the group.
	if samePrinter && !form.Has("driver_options") {
		raw, _ := settings["driverOptions"].(map[string]any)
		options := ipp.DriverOptions{Quality: presetDriverChoice(raw["quality"])}
		if !form.Has("paper_size") {
			options.PageSize = presetDriverChoice(raw["pageSize"])
		}
		if !form.Has("paper_type") {
			options.MediaType = presetDriverChoice(raw["mediaType"])
		}
		if !options.Empty() {
			encoded, _ := json.Marshal(options)
			fill("driver_options", string(encoded))
		}
	}
	fill("paper_size", paperSize)
	fill("paper_type", presetOption(settings, "paperType", "plain", "photo", "glossy", "matte", "envelope", "cardstock", "labels", "auto"))
	tray, _ := settings["mediaSource"].(string)
	if !samePrinter || !presetMediaSource.MatchString(tray) {
		tray = "auto"
	}
	fill("media_source", tray)

	scaling := presetOption(settings, "printScaling", "auto", "auto-fit", "fit", "fill", "none", "custom")
	if scaling == "custom" {
		scaling = strconv.Itoa(presetInteger(settings, "scalePercent", 100, minScalePercent, maxScalePercent))
	}
	fill("print_scaling", scaling)
	fill("orientation", presetOption(settings, "orientation", "auto", "portrait", "landscape"))
	fill("copies", strconv.Itoa(presetInteger(settings, "copies", 1, 1, 99)))
	fill("page_set", presetOption(settings, "pageSet", "all", "odd", "even", "even-reverse"))
	watermark, _ := settings["watermarkText"].(string)
	if len(utf16.Encode([]rune(watermark))) <= 1000 {
		fill("watermark_text", watermark)
	}
	numberUp := presetInteger(settings, "numberUp", 1, 1, 16)
	if !slices.Contains([]int{1, 2, 4, 6, 9, 16}, numberUp) {
		numberUp = 1
	}
	fill("number_up", strconv.Itoa(numberUp))
	fill("number_up_layout", presetOption(settings, "numberUpLayout", "lrtb", "rltb", "tblr", "tbrl"))
	fill("page_border", presetOption(settings, "pageBorder", "none", "single"))
}

func presetOption(settings map[string]any, key, fallback string, options ...string) string {
	if value, ok := settings[key].(string); ok && slices.Contains(options, value) {
		return value
	}
	return fallback
}

func presetInteger(settings map[string]any, key string, fallback, min, max int) int {
	raw, ok := settings[key].(json.Number)
	if !ok {
		return fallback
	}
	if value, err := raw.Float64(); err == nil && value >= float64(min) && value <= float64(max) && math.Trunc(value) == value {
		return int(value)
	}
	return fallback
}

func presetDriverChoice(value any) *ipp.PrinterChoice {
	raw, _ := value.(map[string]any)
	attribute, _ := raw["attribute"].(string)
	choice, ok := raw["value"].(string)
	if attribute == "" || !ok {
		return nil
	}
	// ResolveDriverOptions supplies the trusted metadata from this queue.
	return &ipp.PrinterChoice{Attribute: attribute, Value: choice}
}
