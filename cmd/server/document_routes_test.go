package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cups-web/internal/store"
)

func requireNativeDocumentPreparation(t *testing.T) {
	t.Helper()
	if webLite {
		t.Skip("requires server document preparation")
	}
}

func TestGoOnlyDocumentEngineDoesNotUseCompatibilityTools(t *testing.T) {
	requireNativeDocumentPreparation(t)
	marker := filepath.Join(t.TempDir(), "external-call")
	bin := t.TempDir()
	for _, name := range []string{"libreoffice", "java", "gs"} {
		program := "#!/bin/sh\nprintf '%s\\n' \"$0\" >> \"$EXTERNAL_CALL_MARKER\"\nexit 42\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(program), 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("EXTERNAL_CALL_MARKER", marker)
	t.Setenv("DOCUMENT_ENGINE", "go-only")
	t.Setenv("OFFICE_CONVERTER", "libreoffice")
	t.Setenv("LEGACY_OFFICE_CONVERTER", "go")
	t.Setenv("OFD_CONVERTER", "java")
	t.Setenv("PDF_NORMALIZER", "ghostscript")
	t.Setenv("PDF_PREVIEW_RENDERER", "ghostscript")
	ctx := t.Context()

	for _, ext := range []string{"doc", "docx", "xls", "xlsx", "ppt", "pptx", "ofd"} {
		name := "invalid." + ext
		in := writeTempFile(t, []byte("invalid document"), name)
		convert := func() (string, func(), error) { return convertOfficeToPDF(ctx, in, name) }
		if ext == "ofd" {
			convert = func() (string, func(), error) { return convertOFDToPDF(ctx, in) }
		}
		if path, cleanup, err := convert(); err == nil || path != "" || cleanup != nil {
			t.Fatalf("%s: invalid document returned output or no error", ext)
		}
	}
	invalidPDF := []byte("%PDF-1.4\nbroken structure\n")
	input := writeTempFile(t, invalidPDF, "broken.pdf")
	if result, err := normalizePDF(ctx, input); result != nil || err == nil || !strings.Contains(err.Error(), "Go PDF repair") {
		t.Fatalf("failed explicit PDF repair returned %#v, %v", result, err)
	}
	if result, err := normalizePDF(ctx, writeTempFile(t, twoPagePDF(t), "valid.pdf")); err != nil {
		t.Fatal(err)
	} else {
		defer result.Cleanup()
		if result.Method != "go" {
			t.Fatalf("repair method = %q", result.Method)
		}
	}
	if output, cleanup, keyword, err := resolveCustomScaling(ctx, input, "50", "application/pdf", "test"); err == nil || output != "" || cleanup != nil || keyword != "" {
		t.Fatal("invalid input returned an unscaled file for printing")
	}
	if response := servePreview(t, invalidPDF, "1"); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid preview: status %d, body %s", response.Code, response.Body)
	}
	if response := servePreview(t, twoPagePDF(t), "1"); response.Code != http.StatusOK || response.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("Go preview did not return PNG: status %d", response.Code)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("a compatibility tool was invoked or its marker could not be checked: %v", err)
	}
}

func TestGoOnlyScheduledPrintStopsOnInvalidScalingInput(t *testing.T) {
	requireNativeDocumentPreparation(t)
	t.Setenv("DOCUMENT_ENGINE", "go-only")
	uploads := t.TempDir()
	filename := "invalid.pdf"
	if err := os.WriteFile(filepath.Join(uploads, filename), []byte("%PDF-1.4\ninvalid structure\n"), 0600); err != nil {
		t.Fatal(err)
	}
	// A failure on the intended scaling step must occur before recording or
	// submitting a print job. No store or CUPS service is needed.
	task := store.ScheduledPrint{Filename: filename, StoredPath: filename, Orientation: "portrait", PrintScaling: "65"}
	status, err := executeScheduled(nil, uploads, task)
	if status != "failed" || err == nil || !strings.Contains(err.Error(), "custom scaling 65%") {
		t.Fatalf("status = %q, err = %v", status, err)
	}
}

func TestCustomScalingKeepsIndependentPrintArtifacts(t *testing.T) {
	requireNativeDocumentPreparation(t)
	t.Setenv("DOCUMENT_ENGINE", "go-only")
	source := writeTempFile(t, twoPagePDF(t), "source.pdf")
	first, removeFirst, keyword, err := resolveCustomScaling(t.Context(), source, "50", "application/pdf", "test")
	if err != nil || keyword != "none" || removeFirst == nil {
		t.Fatalf("first print: keyword = %q, err = %v", keyword, err)
	}
	defer removeFirst()
	second, removeSecond, keyword, err := resolveCustomScaling(t.Context(), source, "75", "application/pdf", "test")
	if err != nil || keyword != "none" || removeSecond == nil || first == second {
		t.Fatalf("second print: keyword = %q, paths = %q / %q, err = %v", keyword, first, second, err)
	}
	defer removeSecond()
	removeFirst()
	if pages, err := countPDFPages(second); err != nil || pages != 2 {
		t.Fatalf("second print after first cleanup: %d pages, %v", pages, err)
	}
}

func TestDocumentFeatureRoute(t *testing.T) {
	handler := serverDocumentFeature(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	response := httptest.NewRecorder()
	handler(response, httptest.NewRequest(http.MethodPost, "/api/convert", nil))
	want := http.StatusNoContent
	if webLite {
		want = http.StatusNotImplemented
	}
	if response.Code != want {
		t.Fatalf("status = %d, want %d", response.Code, want)
	}
}

func TestPreparedPDFValidation(t *testing.T) {
	dir := t.TempDir()
	pdf := filepath.Join(dir, "prepared.pdf")
	mislabeled := filepath.Join(dir, "mislabeled.pdf")
	if err := os.WriteFile(pdf, twoPagePDF(t), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mislabeled, []byte("original document"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path, watermark, scaling, pageSet string
		multi                                   bool
		status                                  int
	}{
		{name: "prepared PDF", path: pdf, scaling: "none", status: http.StatusOK},
		{name: "wrong file header", path: mislabeled, status: http.StatusUnsupportedMediaType},
		{name: "multiple inputs", path: pdf, multi: true, status: http.StatusUnsupportedMediaType},
		{name: "custom scaling", path: pdf, scaling: "65", status: http.StatusUnprocessableEntity},
		{name: "reverse pages", path: pdf, pageSet: "even-reverse", status: http.StatusUnprocessableEntity},
		{name: "watermark", path: pdf, watermark: "draft", status: http.StatusUnprocessableEntity},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			accepted := acceptPreparedPDF(response, tc.path, fileKindPDF, tc.multi, tc.watermark, tc.scaling, tc.pageSet)
			if accepted != (tc.status == http.StatusOK) || response.Code != tc.status {
				t.Fatalf("accepted = %t, status = %d, want %d", accepted, response.Code, tc.status)
			}
		})
	}
}
