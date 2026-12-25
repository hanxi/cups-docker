package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// docxWithDeclaredFont returns data with family added to word/fontTable.xml,
// so the preflight sees a font the server almost certainly cannot supply.
func docxWithDeclaredFont(t *testing.T, data []byte, family string) []byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open docx: %v", err)
	}
	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	declared := false
	for _, file := range reader.File {
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("open %s: %v", file.Name, err)
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", file.Name, err)
		}
		if file.Name == "word/fontTable.xml" {
			closing := bytes.LastIndex(content, []byte("</w:fonts>"))
			if closing < 0 {
				t.Fatal("fontTable.xml has no closing tag")
			}
			entry := []byte(`<w:font w:name="` + family + `"/>`)
			merged := make([]byte, 0, len(content)+len(entry))
			merged = append(merged, content[:closing]...)
			merged = append(merged, entry...)
			merged = append(merged, content[closing:]...)
			content = merged
			declared = true
		}
		entry, err := writer.Create(file.Name)
		if err != nil {
			t.Fatalf("create %s: %v", file.Name, err)
		}
		if _, err := entry.Write(content); err != nil {
			t.Fatalf("write %s: %v", file.Name, err)
		}
	}
	if !declared {
		entry, err := writer.Create("word/fontTable.xml")
		if err != nil {
			t.Fatal(err)
		}
		table := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:fonts xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:font w:name="` + family + `"/></w:fonts>`
		if _, err := entry.Write([]byte(table)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func decodeMissingFontsHeader(t *testing.T, raw string) []string {
	t.Helper()
	if raw == "" {
		return nil
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		t.Fatalf("missing fonts header is not base64: %v", err)
	}
	var names []string
	if err := json.Unmarshal(decoded, &names); err != nil {
		t.Fatalf("missing fonts header is not JSON: %v", err)
	}
	return names
}

// TestConvertReportsMissingFontsWithoutBlocking is the end-to-end contract the
// print dialog depends on: a document declaring a font the server lacks still
// converts, and the family names ride along in a header.
func TestConvertReportsMissingFontsWithoutBlocking(t *testing.T) {
	requireNativeDocumentPreparation(t)
	const family = "测试缺失字体甲乙丙"
	if isFontAvailable(family, getSystemFontFamilies(t.Context())) {
		t.Skip("test family is installed on this machine")
	}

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
	source, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(output)), "testdata", "office", "SampleDoc.docx"))
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("CUPS_SOCKET_PATH", "")
	t.Setenv("PATH", t.TempDir())
	s, _ := scheduledTestStore(t)
	previousStore := appStore
	appStore = s
	t.Cleanup(func() { appStore = previousStore })

	req := photoUploadRequest(t, "/api/convert", "file", docxWithDeclaredFont(t, source, family), 1, map[string]string{"allow_font_fallback": "true"})
	if err := req.ParseMultipartForm(1 << 20); err != nil {
		t.Fatal(err)
	}
	req.MultipartForm.File["file"][0].Filename = "missing-fonts.docx"
	res := httptest.NewRecorder()
	convertHandler(res, req)

	if res.Code != http.StatusOK || res.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("convert status = %d, type = %q: %s", res.Code, res.Header().Get("Content-Type"), res.Body)
	}
	if res.Body.Len() == 0 {
		t.Fatal("converted PDF is empty")
	}
	names := decodeMissingFontsHeader(t, res.Header().Get(missingFontsHeader))
	if !slices.Contains(names, family) {
		t.Fatalf("missing fonts = %v, want it to contain %q", names, family)
	}
}

// TestReportableMissingFontsSkipsLatinFallbacks keeps the dialog for documents
// whose layout actually suffers: Latin faces have system base fonts, so
// reporting them would nag on nearly every Office document.
func TestReportableMissingFontsSkipsLatinFallbacks(t *testing.T) {
	const family = "测试缺失字体甲乙丙"
	if isFontAvailable(family, getSystemFontFamilies(t.Context())) {
		t.Skip("test family is installed on this machine")
	}
	names := reportableMissingFonts(t.Context(), []string{"Calibri", "Arial Black", family, family})
	if !slices.Equal(names, []string{family}) {
		t.Fatalf("reportable = %v, want [%s]", names, family)
	}
	if reportableMissingFonts(t.Context(), nil) != nil {
		t.Fatal("no missing fonts must stay empty")
	}
}
