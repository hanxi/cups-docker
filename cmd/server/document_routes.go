package main

import (
	"net/http"
	"os"
)

func goOnlyDocumentEngine() bool {
	return os.Getenv("DOCUMENT_ENGINE") == "go-only"
}

func serverDocumentFeature(handler http.HandlerFunc) http.HandlerFunc {
	if !webLite {
		return handler
	}
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSONError(w, http.StatusNotImplemented, "server document preparation is unavailable in Web Lite")
	}
}

func acceptPreparedPDF(w http.ResponseWriter, path string, kind fileKind, multiInput bool, watermark, scaling, pageSet string) bool {
	if kind != fileKindPDF || multiInput || !fileHasPDFHeader(path) {
		writeJSONError(w, http.StatusUnsupportedMediaType, "Web Lite requires a prepared PDF")
		return false
	}
	percent, customScaling := parseScalePercent(scaling)
	if watermark != "" || (customScaling && percent != 100) || pageSet == "even-reverse" {
		writeJSONError(w, http.StatusUnprocessableEntity, "prepare watermarks, custom scaling and reverse page order before submission")
		return false
	}
	return true
}
