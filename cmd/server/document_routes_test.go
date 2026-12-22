package main

import (
	"bytes"
	"crypto/sha256"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cups-web/internal/auth"
	"cups-web/internal/store"
	goipp "github.com/OpenPrinting/goipp"
	"github.com/hanxi/docconvert"
	rscpdf "rsc.io/pdf"
)

func requireNativeDocumentPreparation(t *testing.T) {
	t.Helper()
	if webLite {
		t.Skip("requires server document preparation")
	}
}

func TestWebLiteSubmitsOnlyPreparedPDF(t *testing.T) {
	if !webLite {
		t.Skip("requires Web Lite")
	}
	t.Setenv("CUPS_SOCKET_PATH", "")
	s, user := scheduledTestStore(t)
	previousStore, previousDir := appStore, uploadDir
	appStore, uploadDir = s, t.TempDir()
	t.Cleanup(func() { appStore, uploadDir = previousStore, previousDir })
	session := auth.Session{UserID: user.ID, Username: user.Username, Role: user.Role}
	pdfData := twoPagePDF(t)
	submissions := make(chan string, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request goipp.Message
		if err := request.Decode(r.Body); err != nil {
			t.Error(err)
			return
		}
		if request.Code == goipp.Code(goipp.OpPrintJob) {
			var scaling string
			for _, attr := range request.Job {
				if attr.Name == "print-scaling" {
					scaling = attr.Values[0].V.String()
				}
			}
			if data, err := io.ReadAll(r.Body); err != nil || !bytes.Equal(data, pdfData) {
				t.Errorf("print submission should contain the exact uploaded PDF, read error %v", err)
			}
			submissions <- scaling
		}
		response := goipp.NewResponse(goipp.DefaultVersion, goipp.StatusOk, request.RequestID)
		response.Job.Add(goipp.MakeAttribute("job-id", goipp.TagInteger, goipp.Integer(17)))
		data, err := response.EncodeBytes()
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = w.Write(data)
	}))
	defer server.Close()

	for _, tc := range []struct {
		name, filename, scaling string
		data                    []byte
		status                  int
	}{
		{name: "prepared PDF", filename: "prepared.pdf", scaling: "100", data: pdfData, status: http.StatusOK},
		{name: "custom scaling", filename: "prepared.pdf", scaling: "65", data: pdfData, status: http.StatusUnprocessableEntity},
		{name: "original DOC", filename: "source.doc", data: []byte("original DOC"), status: http.StatusUnsupportedMediaType},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := photoUploadRequest(t, "/api/print", "file", tc.data, 1, map[string]string{
				"printer": server.URL + "/printers/test", "print_scaling": tc.scaling, "allow_font_fallback": "true",
			})
			if err := req.ParseMultipartForm(1 << 20); err != nil {
				t.Fatal(err)
			}
			req.MultipartForm.File["file"][0].Filename = tc.filename
			req = req.WithContext(auth.WithSession(req.Context(), session))
			res := httptest.NewRecorder()
			printHandler(res, req)
			if res.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", res.Code, tc.status, res.Body)
			}
		})
	}
	if len(submissions) != 1 {
		t.Fatalf("submitted %d jobs, expected only the prepared PDF", len(submissions))
	}
	if scaling := <-submissions; scaling != "none" {
		t.Fatalf("the IPP print-scaling keyword = %q, want none", scaling)
	}
}

func TestDocumentConversionsDoNotUseCompatibilityTools(t *testing.T) {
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
	if output, cleanup, keyword, err := resolveCustomScaling(ctx, input, "50", "application/pdf"); err == nil || output != "" || cleanup != nil || keyword != "" {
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

type documentPrintFixture struct {
	path  string
	pages int // Fixed smoke-test expectation, or zero to compare API and IPP.
}

// The fixture module is versioned independently. Discover the installed
// files so new print samples participate without copying them into the app.
func officePrintFixtures(t *testing.T, dir string) []documentPrintFixture {
	t.Helper()
	var fixtures []documentPrintFixture
	for _, ext := range []string{"doc", "xls", "ppt", "docx", "xlsx", "pptx"} {
		folder := "legacy"
		if strings.HasSuffix(ext, "x") {
			folder = "office"
		}
		matches, err := filepath.Glob(filepath.Join(dir, folder, "*."+ext))
		if err != nil || len(matches) == 0 {
			t.Fatalf("locating %s fixtures: %v (found %d)", ext, err, len(matches))
		}
		for _, path := range matches {
			fixtures = append(fixtures, documentPrintFixture{path: filepath.Join(folder, filepath.Base(path))})
		}
	}
	return fixtures
}

// API and IPP PDFs can differ in metadata. Compare each printed image,
// including image-only pages, and retain only a digest per page.
func (fixture documentPrintFixture) checkPDF(t *testing.T, data []byte) [][sha256.Size]byte {
	t.Helper()
	pdf, err := rscpdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Errorf("invalid PDF: %v", err)
		return nil
	}
	pages := pdf.NumPage()
	if pages < 1 {
		t.Error("converted PDF has no pages")
		return nil
	}
	if fixture.pages > 0 {
		if pages != fixture.pages {
			t.Errorf("pages = %d, want %d", pages, fixture.pages)
		}
		if len(pdf.Page(1).Content().Text) == 0 {
			t.Error("first page is missing searchable text")
		}
		return nil
	}
	var hashes [][sha256.Size]byte
	err = docconvert.RenderPDFPNGPages(t.Context(), bytes.NewReader(data), int64(len(data)), pages, 72, func(_ int, png []byte) error {
		hashes = append(hashes, sha256.Sum256(png))
		return nil
	})
	if err != nil {
		t.Errorf("rendering print pages: %v", err)
	} else if len(hashes) != pages {
		t.Errorf("rendered %d of %d print pages", len(hashes), pages)
	}
	return hashes
}

func TestNativeDocumentsThroughConvertAPIAndScheduledPrinting(t *testing.T) {
	requireNativeDocumentPreparation(t)
	goTool := "go"
	if runtime.GOOS == "windows" {
		goTool += ".exe"
	}
	cmd := exec.CommandContext(t.Context(), filepath.Join(runtime.GOROOT(), "bin", goTool), "list", "-f", "{{.Dir}}", "github.com/hanxi/docconvert")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("locate docconvert fixtures: %v: %s", err, stderr.String())
	}
	fixtureDir := filepath.Join(strings.TrimSpace(string(output)), "testdata")

	t.Setenv("CUPS_SOCKET_PATH", "")
	t.Setenv("PATH", t.TempDir())
	s, user := scheduledTestStore(t)
	previousStore := appStore
	appStore = s
	t.Cleanup(func() { appStore = previousStore })

	fixtures := []documentPrintFixture{
		{"legacy/SampleDoc.doc", 2},
		{"legacy/SampleSS.xls", 2},
		{"legacy/SampleShow.ppt", 2},
		{"office/SampleDoc.docx", 2},
		{"office/SampleSS.xlsx", 2},
		{"office/SampleShow.pptx", 2},
		{"office/hello.ofd", 1},
	}
	if os.Getenv("CUPS_WEB_TEST_OFFICE_CORPUS") == "1" {
		fixtures = officePrintFixtures(t, fixtureDir)
	}
	for _, fixture := range fixtures {
		name := filepath.Base(fixture.path)
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(fixtureDir, fixture.path))
			if err != nil {
				t.Fatal(err)
			}
			req := photoUploadRequest(t, "/api/convert", "file", data, 1, map[string]string{"allow_font_fallback": "true"})
			if err := req.ParseMultipartForm(1 << 20); err != nil {
				t.Fatal(err)
			}
			defer req.MultipartForm.RemoveAll()
			req.MultipartForm.File["file"][0].Filename = name
			res := httptest.NewRecorder()
			convertHandler(res, req)
			if res.Code != http.StatusOK || res.Header().Get("Content-Type") != "application/pdf" {
				t.Fatalf("convert status = %d, type = %q: %s", res.Code, res.Header().Get("Content-Type"), res.Body)
			}
			preview := fixture.checkPDF(t, res.Body.Bytes())
			if len(preview) > 0 {
				t.Logf("%d print pages", len(preview))
			}

			uploads := t.TempDir()
			if err := os.WriteFile(filepath.Join(uploads, name), data, 0600); err != nil {
				t.Fatal(err)
			}
			submissions := make(chan []byte, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request goipp.Message
				if err := request.Decode(r.Body); err != nil {
					t.Error(err)
					return
				}
				if request.Code != goipp.Code(goipp.OpPrintJob) {
					t.Errorf("IPP operation = %v, want Print-Job", request.Code)
				}
				var format string
				for _, attr := range request.Operation {
					if attr.Name == "document-format" && len(attr.Values) > 0 {
						format = attr.Values[0].V.String()
					}
				}
				if format != "application/pdf" {
					t.Errorf("IPP document format = %q, want application/pdf", format)
				}
				pdf, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
					return
				}
				// Acknowledge the complete job before rasterizing it. Verifying
				// a large slide deck can exceed the IPP response timeout in CI.
				select {
				case submissions <- pdf:
				default:
					t.Error("received more than one IPP submission")
				}
				response := goipp.NewResponse(goipp.DefaultVersion, goipp.StatusOk, request.RequestID)
				response.Job.Add(goipp.MakeAttribute("job-id", goipp.TagInteger, goipp.Integer(17)))
				w.Header().Set("Content-Type", goipp.ContentType)
				if err := response.Encode(w); err != nil {
					t.Error(err)
				}
			}))
			t.Cleanup(server.Close)
			task := store.ScheduledPrint{
				UserID: user.ID, Username: user.Username, Filename: name, StoredPath: name,
				PrinterURI: server.URL + "/printers/test", Copies: 1, Orientation: "portrait",
			}
			if status, err := executeScheduled(s, uploads, task); err != nil || status != "printed" {
				t.Fatalf("scheduled print status = %q, err = %v", status, err)
			}
			if len(submissions) != 1 {
				t.Fatal("expected one IPP submission")
			}
			submitted := fixture.checkPDF(t, <-submissions)
			if len(submitted) != len(preview) {
				t.Fatalf("IPP PDF has %d pages, API PDF has %d", len(submitted), len(preview))
			}
			for i, hash := range submitted {
				if hash != preview[i] {
					t.Errorf("IPP page %d differs from the API PDF", i+1)
				}
			}
		})
	}
}

func TestScheduledPrintStopsOnInvalidScalingInput(t *testing.T) {
	requireNativeDocumentPreparation(t)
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
	source := writeTempFile(t, twoPagePDF(t), "source.pdf")
	first, removeFirst, keyword, err := resolveCustomScaling(t.Context(), source, "50", "application/pdf")
	if err != nil || keyword != "none" || removeFirst == nil {
		t.Fatalf("first print: keyword = %q, err = %v", keyword, err)
	}
	defer removeFirst()
	second, removeSecond, keyword, err := resolveCustomScaling(t.Context(), source, "75", "application/pdf")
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
