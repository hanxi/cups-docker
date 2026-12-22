package main

import (
	"encoding/binary"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"cups-web/internal/auth"
	"github.com/gorilla/mux"
)

const maxDocumentFontSize = 24 << 20

func documentFontSharingEnabled() bool {
	enabled, _ := strconv.ParseBool(os.Getenv("DOCX_SHARE_UPLOADED_FONTS"))
	return enabled
}

type documentFontEntry struct {
	Name     string   `json:"name"`
	Families []string `json:"families"`
	Style    string   `json:"style"`
	Size     int64    `json:"size"`
}

func openDocumentFont(root *os.Root, name string) (*os.File, fs.FileInfo, error) {
	ext := strings.ToLower(filepath.Ext(name))
	if name != filepath.Base(name) || (ext != ".ttf" && ext != ".otf") {
		return nil, nil, fs.ErrNotExist
	}
	entry, err := root.Lstat(name)
	if err != nil || !entry.Mode().IsRegular() {
		return nil, nil, fs.ErrNotExist
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 4 || info.Size() > maxDocumentFontSize {
		file.Close()
		return nil, nil, fs.ErrNotExist
	}
	var header [4]byte
	if _, err := file.ReadAt(header[:], 0); err != nil || binary.BigEndian.Uint32(header[:]) != 0x00010000 {
		file.Close()
		return nil, nil, fs.ErrNotExist
	}
	return file, info, nil
}

func documentFontCatalog(root *os.Root) ([]documentFontEntry, error) {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	fonts := make([]documentFontEntry, 0)
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		name := entry.Name()
		file, info, err := openDocumentFont(root, name)
		if err != nil {
			continue
		}
		meta, err := parseFontMetadataFromReader(file, info.Size(), name)
		file.Close()
		if err != nil {
			continue
		}
		var names []string
		for _, family := range append(meta.AllFamilies, meta.Family, meta.FullName, meta.PostScript) {
			normalized := strings.ToLower(strings.TrimSpace(family))
			if normalized != "" && !slices.Contains(names, normalized) {
				names = append(names, normalized)
			}
		}
		if len(names) > 0 {
			fonts = append(fonts, documentFontEntry{name, names, meta.Subfamily, info.Size()})
		}
	}
	return fonts, nil
}

func documentFontsHandler(w http.ResponseWriter, r *http.Request) {
	session, err := auth.GetSession(r)
	if err != nil || session.Username == "guest" {
		writeJSONError(w, http.StatusForbidden, "sign in to use shared document fonts")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	name := mux.Vars(r)["name"]
	if !documentFontSharingEnabled() {
		if name == "" {
			writeJSON(w, []documentFontEntry{})
		} else {
			http.NotFound(w, r)
		}
		return
	}
	root, err := os.OpenRoot(fontDir)
	if err != nil {
		if os.IsNotExist(err) && name == "" {
			writeJSON(w, []documentFontEntry{})
			return
		}
		if os.IsNotExist(err) {
			http.NotFound(w, r)
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "could not read shared document fonts")
		return
	}
	defer root.Close()
	if name == "" {
		fonts, err := documentFontCatalog(root)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "could not read shared document fonts")
			return
		}
		writeJSON(w, fonts)
		return
	}
	file, info, err := openDocumentFont(root, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", "font/ttf")
	http.ServeContent(w, r, name, info.ModTime(), file)
}

func readDocumentFont(root *os.Root, name string) []byte {
	file, _, err := openDocumentFont(root, name)
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxDocumentFontSize+1))
	if err != nil || len(data) > maxDocumentFontSize {
		return nil
	}
	return data
}
