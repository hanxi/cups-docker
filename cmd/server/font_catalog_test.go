package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cups-web/internal/auth"
	"golang.org/x/image/font/gofont/goregular"
)

func TestCatalogSubstituteMatchesChineseAndLatinNames(t *testing.T) {
	cases := map[string]string{
		"宋体":              "lxgw-wenkai",
		"SimSun":          "lxgw-wenkai",
		"新宋体":             "lxgw-wenkai",
		"华文宋体":            "lxgw-neo-zhisong",
		"楷体":              "lxgw-wenkai",
		"KaiTi_GB2312":    "lxgw-wenkai",
		"微软雅黑":            "wqy-microhei",
		"Microsoft YaHei": "wqy-microhei",
	}
	for family, want := range cases {
		entry, ok := catalogSubstitute(family)
		if !ok || entry.ID != want {
			t.Errorf("catalogSubstitute(%q) = %q, %v; want %q", family, entry.ID, ok, want)
		}
	}
	if _, ok := catalogSubstitute("Times New Roman"); ok {
		t.Error("Latin faces have bundled substitutes and must not map to a download")
	}
}

func TestFontSuggestionsCoverInstallAndSearch(t *testing.T) {
	suggestions := fontSuggestions([]string{"宋体", " 宋体 ", "", "Some Commercial Face"})
	if len(suggestions) != 2 {
		t.Fatalf("suggestions = %d, want 2: %+v", len(suggestions), suggestions)
	}
	if suggestions[0].InstallID == "" || suggestions[0].DownloadURL == "" {
		t.Errorf("open-source stand-in must be installable: %+v", suggestions[0])
	}
	if suggestions[1].InstallID != "" || !strings.HasPrefix(suggestions[1].SearchURL, "https://") {
		t.Errorf("unknown family must fall back to a search link: %+v", suggestions[1])
	}
}

func TestIsFontAvailableAcceptsInstalledSubstitute(t *testing.T) {
	previous := fontDir
	fontDir = t.TempDir()
	t.Cleanup(func() { fontDir = previous })

	if isFontAvailable("宋体", map[string]struct{}{}) {
		t.Fatal("宋体 must be reported missing before the substitute is installed")
	}
	entry, ok := catalogEntry("lxgw-wenkai")
	if !ok {
		t.Fatal("catalog entry missing")
	}
	if err := os.WriteFile(filepath.Join(fontDir, entry.FileName), goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	if !isFontAvailable("宋体", map[string]struct{}{}) {
		t.Fatal("an installed substitute must make 宋体 available")
	}
}

func TestFontHandlersRequireASignedInUser(t *testing.T) {
	previous := fontDir
	fontDir = t.TempDir()
	t.Cleanup(func() { fontDir = previous })

	call := func(handler http.HandlerFunc, username, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/api/fonts/install", strings.NewReader(body))
		if username != "" {
			request = request.WithContext(auth.WithSession(request.Context(), auth.Session{Username: username}))
		}
		response := httptest.NewRecorder()
		handler(response, request)
		return response
	}
	if response := call(fontInstallHandler, "guest", `{"id":"wqy-microhei"}`); response.Code != http.StatusForbidden {
		t.Errorf("guest install = %d, want 403", response.Code)
	}
	if response := call(fontInstallHandler, "alice", `{"id":"not-a-font"}`); response.Code != http.StatusNotFound {
		t.Errorf("unknown id = %d, want 404", response.Code)
	}
	if response := call(fontSuggestHandler, "guest", `{"fonts":["宋体"]}`); response.Code != http.StatusOK {
		t.Errorf("guest suggest = %d, want 200: a guest still needs the download links", response.Code)
	}
}

func TestMissingFontsHeaderCarriesCJKNamesAsBase64JSON(t *testing.T) {
	names := mergeFontNames([]string{"宋体", " 宋体 ", ""}, []string{"楷体", "宋体"})
	if !slices.Equal(names, []string{"宋体", "楷体"}) {
		t.Fatalf("merged names = %v, want [宋体 楷体]", names)
	}
	encoded := encodeMissingFonts(names)
	for _, r := range encoded {
		if r > 127 {
			t.Fatalf("header value must stay ASCII, got %q", encoded)
		}
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	var roundTripped []string
	if err := json.Unmarshal(decoded, &roundTripped); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(roundTripped, names) {
		t.Fatalf("round trip = %v, want %v", roundTripped, names)
	}
}

func TestFontUploadRejectsGuestsAndUnusableFiles(t *testing.T) {
	previous := fontDir
	fontDir = t.TempDir()
	t.Cleanup(func() { fontDir = previous })

	upload := func(username, name string, data []byte) *httptest.ResponseRecorder {
		body := &bytes.Buffer{}
		writer := multipart.NewWriter(body)
		part, err := writer.CreateFormFile("files", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatal(err)
		}
		writer.Close()
		request := httptest.NewRequest(http.MethodPost, "/api/fonts/upload", body)
		request.Header.Set("Content-Type", writer.FormDataContentType())
		if username != "" {
			request = request.WithContext(auth.WithSession(request.Context(), auth.Session{Username: username}))
		}
		response := httptest.NewRecorder()
		fontUploadHandler(response, request)
		return response
	}

	if response := upload("guest", "font.ttf", goregular.TTF); response.Code != http.StatusForbidden {
		t.Errorf("guest upload = %d, want 403", response.Code)
	}
	if response := upload("alice", "font.zip", goregular.TTF); response.Code != http.StatusBadRequest {
		t.Errorf("wrong extension = %d, want 400", response.Code)
	}
	if response := upload("alice", "font.ttf", []byte("not a font at all")); response.Code != http.StatusUnsupportedMediaType {
		t.Errorf("junk upload = %d, want 415", response.Code)
	}
	entries, err := os.ReadDir(fontDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("rejected uploads left %d files behind", len(entries))
	}
}

func TestWriteFontFileLeavesNoPartialFiles(t *testing.T) {
	previous := fontDir
	fontDir = t.TempDir()
	t.Cleanup(func() { fontDir = previous })

	if err := writeFontFile("downloaded.ttf", goregular.TTF); err != nil {
		t.Fatal(err)
	}
	stored, err := os.ReadFile(filepath.Join(fontDir, "downloaded.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, goregular.TTF) {
		t.Error("stored font differs from the downloaded bytes")
	}
	entries, err := os.ReadDir(fontDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("font directory holds %d files, want only the installed font", len(entries))
	}
}

func TestFontCatalogHandlerReportsInstalledState(t *testing.T) {
	previous := fontDir
	fontDir = t.TempDir()
	t.Cleanup(func() { fontDir = previous })
	entry, ok := catalogEntry("wqy-microhei")
	if !ok {
		t.Fatal("catalog entry missing")
	}
	if err := os.WriteFile(filepath.Join(fontDir, entry.FileName), []byte("placeholder"), 0o600); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/fonts/catalog", nil)
	request = request.WithContext(auth.WithSession(request.Context(), auth.Session{Username: "alice"}))
	response := httptest.NewRecorder()
	fontCatalogHandler(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("catalog = %d", response.Code)
	}
	var items []struct {
		ID        string `json:"id"`
		Installed bool   `json:"installed"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		want := item.ID == entry.ID
		if item.Installed != want {
			t.Errorf("%s installed = %v, want %v", item.ID, item.Installed, want)
		}
	}
}

// TestCatalogDownloadFallsBackAndVerifies covers the one-click install path
// without touching the network: a dead mirror must not make a font
// uninstallable, and nothing reaches the shared directory unverified.
func TestCatalogDownloadFallsBackAndVerifies(t *testing.T) {
	previous := fontDir
	fontDir = t.TempDir()
	t.Cleanup(func() { fontDir = previous })

	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/dead" {
			http.Error(w, "gone", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "font/ttf")
		w.Write(body)
	}))
	t.Cleanup(server.Close)
	entry := catalogFont{ID: "test", FileName: "Test.ttf", sources: []string{server.URL + "/dead", server.URL + "/font.ttf"}}

	body = []byte("not a font at all")
	data, err := downloadCatalogFont(t.Context(), entry)
	if err != nil {
		t.Fatalf("a dead mirror must fall back to the next URL: %v", err)
	}
	if _, err := verifyCatalogFont(data); err == nil {
		t.Fatal("junk must be rejected before it reaches the font directory")
	}

	body = goregular.TTF
	data, err = downloadCatalogFont(t.Context(), entry)
	if err != nil {
		t.Fatal(err)
	}
	families, err := verifyCatalogFont(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(families) == 0 {
		t.Fatal("a verified font must report its families")
	}
	if err := writeFontFile(entry.FileName, data); err != nil {
		t.Fatal(err)
	}
	stored, err := os.ReadFile(filepath.Join(fontDir, entry.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, goregular.TTF) {
		t.Error("stored font differs from the downloaded bytes")
	}
}

// TestSystemFontLinkTargetIsAbsolute guards the symlink cups-web drops into the
// system font directory: with a relative fontDir the link used to resolve
// against that directory, so fontconfig never saw an installed font.
func TestSystemFontLinkTargetIsAbsolute(t *testing.T) {
	previous := fontDir
	t.Cleanup(func() { fontDir = previous })
	fontDir = filepath.Join("data", "fonts")

	target := systemFontLinkTarget("face.ttf")
	if !filepath.IsAbs(target) {
		t.Fatalf("link target = %q, want an absolute path", target)
	}
	want, err := filepath.Abs(filepath.Join("data", "fonts", "face.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	if target != want {
		t.Fatalf("link target = %q, want %q", target, want)
	}
}
