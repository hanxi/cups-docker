package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"cups-web/internal/auth"
)

// catalogFont is an open-source face the server can fetch and install on
// demand. Only fonts whose outlines the PDF writer can draw are listed —
// OpenType/CFF faces are skipped because gopdf renders TrueType outlines only.
//
// Substitutes names the commercial families this face can stand in for; the
// print dialog offers a one-click install when a document asks for one of them.
type catalogFont struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Family      string   `json:"family"`
	FileName    string   `json:"fileName"`
	License     string   `json:"license"`
	Homepage    string   `json:"homepage"`
	SizeBytes   int64    `json:"sizeBytes"`
	DownloadURL string   `json:"downloadUrl"`
	Substitutes []string `json:"substitutes"`

	// urls are tried in order: a mirror that reaches the file from inside
	// China first, then the upstream host. Mirrors differ in reachability, so
	// a single host going dark must not make the font uninstallable.
	urls []string
}

var fontCatalog = []catalogFont{
	{
		ID:          "lxgw-neo-zhisong",
		Name:        "霞鹜新致宋 (LXGW Neo ZhiSong)",
		Family:      "LXGW Neo ZhiSong",
		FileName:    "LXGWNeoZhiSong.ttf",
		License:     "SIL OFL 1.1",
		Homepage:    "https://github.com/lxgw/LxgwNeoZhiSong",
		SizeBytes:   10_483_620,
		DownloadURL: "https://github.com/lxgw/LxgwNeoZhiSong/releases/latest/download/LXGWNeoZhiSong.ttf",
		Substitutes: []string{"华文宋体", "stsong", "songti"},
		urls: []string{
			"https://ghproxy.net/https://github.com/lxgw/LxgwNeoZhiSong/releases/latest/download/LXGWNeoZhiSong.ttf",
			"https://gh-proxy.com/https://github.com/lxgw/LxgwNeoZhiSong/releases/latest/download/LXGWNeoZhiSong.ttf",
			"https://github.com/lxgw/LxgwNeoZhiSong/releases/latest/download/LXGWNeoZhiSong.ttf",
		},
	},
	{
		ID:          "lxgw-wenkai",
		Name:        "霞鹜文楷 (LXGW WenKai)",
		Family:      "LXGW WenKai",
		FileName:    "LXGWWenKai-Regular.ttf",
		License:     "SIL OFL 1.1",
		Homepage:    "https://github.com/lxgw/LxgwWenKai",
		SizeBytes:   25_928_940,
		DownloadURL: "https://github.com/lxgw/LxgwWenKai/releases/latest/download/LXGWWenKai-Regular.ttf",
		Substitutes: []string{"宋体", "新宋体", "simsun", "nsimsun", "楷体", "楷体_gb2312", "kaiti", "simkai", "kaiti_gb2312", "华文楷体", "stkaiti"},
		urls: []string{
			"https://gh-proxy.com/https://github.com/lxgw/LxgwWenKai/releases/latest/download/LXGWWenKai-Regular.ttf",
			"https://ghproxy.net/https://github.com/lxgw/LxgwWenKai/releases/latest/download/LXGWWenKai-Regular.ttf",
			"https://github.com/lxgw/LxgwWenKai/releases/latest/download/LXGWWenKai-Regular.ttf",
			"https://raw.githubusercontent.com/lxgw/LxgwWenKai/master/fonts/TTF/LXGWWenKai-Regular.ttf",
		},
	},
	{
		ID:          "wqy-microhei",
		Name:        "文泉驿微米黑 (WenQuanYi Micro Hei)",
		Family:      "WenQuanYi Micro Hei",
		FileName:    "wqy-microhei.ttc",
		License:     "Apache-2.0 / GPLv3 with font embedding exception",
		Homepage:    "https://github.com/anthonyfok/fonts-wqy-microhei",
		SizeBytes:   5_177_387,
		DownloadURL: "https://cdn.jsdelivr.net/gh/anthonyfok/fonts-wqy-microhei@master/wqy-microhei.ttc",
		Substitutes: []string{"黑体", "simhei", "微软雅黑", "microsoftyahei", "msyahei", "等线", "dengxian", "华文黑体", "stheiti", "苹方", "pingfangsc"},
		urls: []string{
			"https://cdn.jsdmirror.com/gh/anthonyfok/fonts-wqy-microhei@master/wqy-microhei.ttc",
			"https://cdn.jsdelivr.net/gh/anthonyfok/fonts-wqy-microhei@master/wqy-microhei.ttc",
			"https://fastly.jsdelivr.net/gh/anthonyfok/fonts-wqy-microhei@master/wqy-microhei.ttc",
			"https://gcore.jsdelivr.net/gh/anthonyfok/fonts-wqy-microhei@master/wqy-microhei.ttc",
			"https://raw.githubusercontent.com/anthonyfok/fonts-wqy-microhei/master/wqy-microhei.ttc",
		},
	},
}

// maxCatalogFontBytes bounds a download; catalog faces top out around 26 MB.
const maxCatalogFontBytes = maxDocumentFontSize

const (
	// downloadAttemptTimeout bounds one download, response body included. It
	// has to cover a 26 MB face on a slow mirror, so it is generous; a host
	// that never answers is cut off by downloadHeaderTimeout instead.
	downloadAttemptTimeout = 30 * time.Minute
	// downloadHeaderTimeout makes a host that never answers fail fast, so the
	// next mirror is tried in seconds rather than minutes.
	downloadHeaderTimeout = 20 * time.Second
)

// fontHTTPClient is deliberately impatient with hosts that never respond.
// Mirrors, not retries, provide the redundancy: retrying a blocked host only
// doubles the wait before the next mirror gets its turn.
var fontHTTPClient = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	TLSHandshakeTimeout:   15 * time.Second,
	ResponseHeaderTimeout: downloadHeaderTimeout,
	ExpectContinueTimeout: time.Second,
}}

func catalogEntry(id string) (catalogFont, bool) {
	for _, entry := range fontCatalog {
		if entry.ID == id {
			return entry, true
		}
	}
	return catalogFont{}, false
}

func catalogFontInstalled(entry catalogFont) bool {
	return catalogFontIn(fontDir, entry)
}

// catalogFontIn reports whether a catalog face is already present in dir.
func catalogFontIn(dir string, entry catalogFont) bool {
	info, err := os.Stat(filepath.Join(dir, entry.FileName))
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

// catalogSubstitute finds the catalog face that can stand in for a document's
// font family. Matching is on the normalized name so "SimSun", "simsun" and
// "宋体" all resolve.
func catalogSubstitute(family string) (catalogFont, bool) {
	normalized := normalizeFontName(family)
	if normalized == "" {
		return catalogFont{}, false
	}
	for _, entry := range fontCatalog {
		for _, substitute := range entry.Substitutes {
			if normalizeFontName(substitute) == normalized {
				return entry, true
			}
		}
	}
	return catalogFont{}, false
}

// fontSuggestion tells the dialog what the user can do about one missing
// family: install an open-source stand-in, or fetch the original themselves.
type fontSuggestion struct {
	Font        string `json:"font"`
	InstallID   string `json:"installId,omitempty"`
	InstallName string `json:"installName,omitempty"`
	DownloadURL string `json:"downloadUrl,omitempty"`
	Homepage    string `json:"homepage,omitempty"`
	SearchURL   string `json:"searchUrl,omitempty"`
	Installed   bool   `json:"installed"`
}

func fontSuggestions(families []string) []fontSuggestion {
	suggestions := make([]fontSuggestion, 0, len(families))
	seen := make(map[string]bool)
	for _, family := range families {
		trimmed := strings.TrimSpace(family)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		suggestion := fontSuggestion{Font: trimmed}
		if entry, ok := catalogSubstitute(trimmed); ok {
			suggestion.InstallID = entry.ID
			suggestion.InstallName = entry.Name
			suggestion.DownloadURL = entry.DownloadURL
			suggestion.Homepage = entry.Homepage
			suggestion.Installed = catalogFontInstalled(entry)
		} else {
			// Commercial or uncommon families cannot be redistributed, so
			// point at a search instead of pretending to install them.
			suggestion.SearchURL = "https://www.bing.com/search?q=" + url.QueryEscape(trimmed+" 字体 下载")
		}
		suggestions = append(suggestions, suggestion)
	}
	return suggestions
}

func requireFontSession(w http.ResponseWriter, r *http.Request) bool {
	session, err := auth.GetSession(r)
	if err != nil || session.Username == "guest" {
		writeJSONError(w, http.StatusForbidden, "sign in to manage document fonts")
		return false
	}
	return true
}

// fontCatalogHandler lists the installable open-source faces.
func fontCatalogHandler(w http.ResponseWriter, r *http.Request) {
	if !requireFontSession(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	type catalogItem struct {
		catalogFont
		Installed bool `json:"installed"`
	}
	items := make([]catalogItem, 0, len(fontCatalog))
	for _, entry := range fontCatalog {
		items = append(items, catalogItem{entry, catalogFontInstalled(entry)})
	}
	writeJSON(w, items)
}

// fontSuggestHandler maps missing document families to install options. Guests
// may ask too: the answer is public catalog metadata plus download links, and a
// guest still needs a way to fetch the font themselves.
func fontSuggestHandler(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Fonts []string `json:"fonts"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&payload); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(payload.Fonts) > 256 {
		writeJSONError(w, http.StatusBadRequest, "too many font names")
		return
	}
	writeJSON(w, fontSuggestions(payload.Fonts))
}

// fontInstallHandler downloads one catalog face into the shared font
// directory and refreshes the caches, so the next conversion uses it.
func fontInstallHandler(w http.ResponseWriter, r *http.Request) {
	if !requireFontSession(w, r) {
		return
	}
	var payload struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&payload); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	entry, ok := catalogEntry(strings.TrimSpace(payload.ID))
	if !ok {
		writeJSONError(w, http.StatusNotFound, "unknown font id")
		return
	}
	if catalogFontInstalled(entry) {
		writeJSON(w, map[string]any{
			"ok": true, "id": entry.ID, "fileName": entry.FileName, "alreadyInstalled": true,
		})
		return
	}
	families, err := installCatalogFont(r.Context(), entry)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "字体下载失败："+err.Error())
		return
	}
	writeJSON(w, map[string]any{
		"ok": true, "id": entry.ID, "fileName": entry.FileName, "families": families,
	})
}

func installCatalogFont(ctx context.Context, entry catalogFont) ([]string, error) {
	data, err := downloadCatalogFont(ctx, entry)
	if err != nil {
		return nil, err
	}
	families, err := verifyCatalogFont(data)
	if err != nil {
		return nil, err
	}
	if err := writeFontFile(entry.FileName, data); err != nil {
		return nil, err
	}
	syncAndRefreshFonts(ctx)
	return families, nil
}

// writeFontFile stores a verified font atomically, so an interrupted write
// never leaves a truncated face in the shared directory.
func writeFontFile(name string, data []byte) error {
	if err := os.MkdirAll(fontDir, 0o755); err != nil {
		return fmt.Errorf("font directory unavailable: %w", err)
	}
	temp, err := os.CreateTemp(fontDir, ".install-*.part")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tempName, 0o644); err != nil {
		return err
	}
	return os.Rename(tempName, filepath.Join(fontDir, name))
}

// fontUploadHandler lets any signed-in user add a font they downloaded
// themselves, which closes the loop for families no open-source stand-in
// covers. Every file is verified before it lands, so a renamed archive or a
// CFF face cannot silently break later conversions.
func fontUploadHandler(w http.ResponseWriter, r *http.Request) {
	if !requireFontSession(w, r) {
		return
	}
	if err := r.ParseMultipartForm(maxDocumentFontSize + (4 << 20)); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid form or file exceeds the size limit")
		return
	}
	var headers []*multipart.FileHeader
	if r.MultipartForm != nil {
		headers = append(headers, r.MultipartForm.File["files"]...)
		headers = append(headers, r.MultipartForm.File["file"]...)
	}
	if len(headers) == 0 {
		writeJSONError(w, http.StatusBadRequest, "no font files provided")
		return
	}

	uploaded := make([]string, 0, len(headers))
	families := make([]string, 0)
	for _, header := range headers {
		name := filepath.Base(header.Filename)
		if name == "." || name == "/" || name == "" {
			continue
		}
		if !isAllowedFontExt(filepath.Ext(name)) {
			writeJSONError(w, http.StatusBadRequest, "only .ttf, .ttc, and .otf fonts are supported: "+name)
			return
		}
		source, err := header.Open()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to read uploaded file")
			return
		}
		data, readErr := io.ReadAll(io.LimitReader(source, maxDocumentFontSize+1))
		source.Close()
		if readErr != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to read uploaded file")
			return
		}
		if len(data) == 0 || len(data) > maxDocumentFontSize {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "字体文件为空或超过 48MB："+name)
			return
		}
		names, err := verifyCatalogFont(data)
		if err != nil {
			writeJSONError(w, http.StatusUnsupportedMediaType, "不是可用的 TrueType 字体："+name)
			return
		}
		if err := writeFontFile(name, data); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to save font: "+err.Error())
			return
		}
		uploaded = append(uploaded, name)
		families = mergeFontNames(families, names)
	}
	if len(uploaded) == 0 {
		writeJSONError(w, http.StatusBadRequest, "no font files provided")
		return
	}

	syncAndRefreshFonts(r.Context())
	writeJSON(w, map[string]any{"ok": true, "uploaded": uploaded, "families": families})
}

func downloadCatalogFont(ctx context.Context, entry catalogFont) ([]byte, error) {
	var lastErr error
	for _, rawURL := range entry.urls {
		data, err := fetchFont(ctx, rawURL)
		if err == nil {
			return data, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no download URL configured")
	}
	return nil, lastErr
}

func fetchFont(ctx context.Context, rawURL string) ([]byte, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, downloadAttemptTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	response, err := fontHTTPClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s returned %s", rawURL, response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxCatalogFontBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > maxCatalogFontBytes {
		return nil, fmt.Errorf("%s returned %d bytes", rawURL, len(data))
	}
	return data, nil
}

// verifyCatalogFont rejects anything that is not a drawable font before it
// reaches the shared directory: a truncated or CFF download would otherwise
// sit there and silently fail every conversion that asks for it.
func verifyCatalogFont(data []byte) ([]string, error) {
	if _, err := extractFontFace(data, 0); err != nil {
		return nil, fmt.Errorf("downloaded file is not a usable TrueType font: %w", err)
	}
	faces, err := documentFontFaces(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("downloaded font has no readable name table: %w", err)
	}
	var families []string
	for _, face := range faces {
		for _, family := range face.families {
			if !slices.Contains(families, family) {
				families = append(families, family)
			}
		}
	}
	return families, nil
}
