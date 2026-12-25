package main

import (
	"encoding/binary"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"cups-web/internal/auth"
	"github.com/gorilla/mux"
)

// maxDocumentFontSize bounds a single font file. Large CJK faces (霞鹜文楷 is
// ~26 MB) are normal, so this is well above the historical 24 MB cap.
const maxDocumentFontSize = 48 << 20

func documentFontSharingEnabled() bool {
	enabled, _ := strconv.ParseBool(os.Getenv("DOCX_SHARE_UPLOADED_FONTS"))
	return enabled
}

type documentFontEntry struct {
	Name     string   `json:"name"`
	Families []string `json:"families"`
	Style    string   `json:"style"`
	Size     int64    `json:"size"`
	// Face is the face index inside a TrueType collection; 0 for .ttf/.otf.
	Face int `json:"face"`
}

func openDocumentFont(root *os.Root, name string) (*os.File, fs.FileInfo, error) {
	ext := strings.ToLower(filepath.Ext(name))
	if name != filepath.Base(name) || (ext != ".ttf" && ext != ".otf" && ext != ".ttc") {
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
	if err != nil || !info.Mode().IsRegular() || info.Size() < 12 || info.Size() > maxDocumentFontSize {
		file.Close()
		return nil, nil, fs.ErrNotExist
	}
	var header [4]byte
	if _, err := file.ReadAt(header[:], 0); err != nil {
		file.Close()
		return nil, nil, fs.ErrNotExist
	}
	switch binary.BigEndian.Uint32(header[:]) {
	case sfntTrueType, sfntAppleTrue, sfntOpenType, sfntTTCF:
	default:
		file.Close()
		return nil, nil, fs.ErrNotExist
	}
	return file, info, nil
}

// documentFontCatalog lists every face the renderer can reach, one entry per
// face so a .ttc contributes each of its faces with its own family and style.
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
		faces, err := documentFontFaces(file, info.Size())
		file.Close()
		if err != nil {
			continue
		}
		for _, face := range faces {
			fonts = append(fonts, documentFontEntry{
				Name:     name,
				Families: face.families,
				Style:    face.style,
				Size:     info.Size(),
				Face:     face.index,
			})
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
	return readDocumentFontFace(root, name, 0)
}

// readDocumentFontFace returns one face of a font file as standalone sfnt
// bytes, ready for the DOCX renderer. Faces the renderer cannot draw (CFF
// outlines) return nil rather than a file the PDF writer would choke on.
func readDocumentFontFace(root *os.Root, name string, face int) []byte {
	file, _, err := openDocumentFont(root, name)
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxDocumentFontSize+1))
	if err != nil || len(data) > maxDocumentFontSize {
		return nil
	}
	extracted, err := extractFontFace(data, face)
	if err != nil {
		return nil
	}
	return extracted
}
