//go:build web_lite

package main

import (
	"context"
	"errors"
	"net/http"
	"os"

	"cups-web/internal/server"
	"github.com/phpdave11/gofpdf"
)

const webLite = true

var errLiteNativeConversion = errors.New("local document preparation required")

func documentFrontend() http.Handler {
	dir := os.Getenv("FRONTEND_DIR")
	if dir == "" {
		dir = "/usr/share/cups-web"
	}
	return server.NewFrontendServer(os.DirFS(dir))
}

func convertOFDWithGo(context.Context, string, string) error {
	return errLiteNativeConversion
}

func convertTextToPDF(string, string, string) (string, func(), error) {
	return "", nil, errLiteNativeConversion
}

func writeScanPDF(context.Context, string, string, int) error {
	return errLiteNativeConversion
}

func setPdfTextFont(*gofpdf.Fpdf, float64) error {
	return errLiteNativeConversion
}

func printFontBytes() []byte { return nil }

func applyWatermarkToPDF(string, string) (string, func(), error) {
	return "", nil, errLiteNativeConversion
}

func reorderPDFForManualDuplex(context.Context, string, string, string) (string, func(), error) {
	return "", nil, errLiteNativeConversion
}

func renderPDFPageWithGo(context.Context, string, int) ([]byte, int, error) {
	return nil, 0, errLiteNativeConversion
}

func convertOfficeWithGo(context.Context, string, string, string, string) error {
	return errLiteNativeConversion
}

func scalePDFWithGo(context.Context, string, string, int) error {
	return errLiteNativeConversion
}

func repairPDFWithGo(context.Context, string, string, bool) error {
	return errLiteNativeConversion
}

func countComposePDFPages(context.Context, string) (int, error) {
	return 0, errLiteNativeConversion
}

func imposeComposePages(context.Context, []composePage, string, string, float64, float64, bool) error {
	return errLiteNativeConversion
}

func isUnsupportedComposeAppearance(error) bool {
	return false
}

const invoiceSparsePageThreshold = 30

func pdfPageTextRuneCount(string, int) (int, error) {
	return -1, errLiteNativeConversion
}
