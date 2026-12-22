package server

import (
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/andybalholm/brotli"
)

// Keep uncompressed Vite builds and older gzip-only distributions usable.
func serveDocumentAsset(w http.ResponseWriter, r *http.Request, root fs.FS, name string) bool {
	var contentType string
	encoding := "gzip"
	var packed fs.File
	var err error
	switch name {
	case "docconvert/docconvert.wasm":
		contentType = "application/wasm"
		packed, err = root.Open(name + ".br")
		if err == nil {
			encoding = "br"
		}
	case "docconvert/NotoSansSC.ttf", "docconvert/DejaVuSans.ttf":
		contentType = "font/ttf"
	default:
		switch path.Ext(name) {
		case ".js", ".mjs":
			contentType = "text/javascript; charset=utf-8"
		case ".css":
			contentType = "text/css; charset=utf-8"
		default:
			return false
		}
	}
	if encoding == "gzip" && (err == nil || errors.Is(err, fs.ErrNotExist)) {
		packed, err = root.Open(name + ".gz")
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		http.Error(w, "failed to open document asset", http.StatusInternalServerError)
		return true
	}
	servePackedAsset(w, r, name, contentType, encoding, packed)
	return true
}

// ServeWASM serves a verified Brotli component and takes ownership of the file.
func ServeWASM(w http.ResponseWriter, r *http.Request, packed fs.File) {
	servePackedAsset(w, r, "docconvert.wasm", "application/wasm", "br", packed)
}

func servePackedAsset(w http.ResponseWriter, r *http.Request, name, contentType, encoding string, packed fs.File) {
	defer packed.Close()

	w.Header().Add("Vary", "Accept-Encoding")
	brWeight, gzipWeight, identityWeight := documentEncodingWeights(r.Header.Values("Accept-Encoding"))
	if encoding != "br" {
		brWeight = 0
	}
	preferred := max(brWeight, gzipWeight, identityWeight)
	if preferred == 0 {
		http.Error(w, "no acceptable document asset encoding", http.StatusNotAcceptable)
		return
	}
	w.Header().Set("Content-Type", contentType)
	if brWeight == preferred || encoding == "gzip" && gzipWeight == preferred {
		info, err := packed.Stat()
		src, ok := packed.(io.ReadSeeker)
		if err != nil || !ok {
			http.Error(w, "failed to read document asset", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Encoding", encoding)
		w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
		http.ServeContent(w, r, name, info.ModTime(), src)
		return
	}

	// Browsers on plain HTTP may only advertise gzip. Transcode as a stream
	// so neither the binary nor the heap needs another complete WASM copy.
	var plain io.Reader
	if encoding == "br" {
		plain = brotli.NewReader(packed)
	} else {
		reader, err := gzip.NewReader(packed)
		if err != nil {
			http.Error(w, "failed to decode document asset", http.StatusInternalServerError)
			return
		}
		defer reader.Close()
		plain = reader
	}
	if gzipWeight == preferred {
		w.Header().Set("Content-Encoding", "gzip")
		if r.Method != http.MethodHead {
			zipper, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
			if _, err := io.Copy(zipper, plain); err == nil {
				_ = zipper.Close()
			}
		}
	} else if r.Method != http.MethodHead {
		_, _ = io.Copy(w, plain)
	}
}

func documentEncodingWeights(values []string) (brWeight, gzipWeight, identityWeight float64) {
	brWeight, gzipWeight, identityWeight, wildcard := -1.0, -1.0, -1.0, -1.0
	for _, value := range values {
		for item := range strings.SplitSeq(value, ",") {
			name, params, _ := strings.Cut(item, ";")
			weight := 1.0
			for param := range strings.SplitSeq(params, ";") {
				key, q, ok := strings.Cut(param, "=")
				if ok && strings.EqualFold(strings.TrimSpace(key), "q") {
					parsed, err := strconv.ParseFloat(strings.TrimSpace(q), 64)
					weight = 0
					if err == nil && parsed >= 0 && parsed <= 1 {
						weight = parsed
					}
					break
				}
			}
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "br":
				brWeight = weight
			case "gzip":
				gzipWeight = weight
			case "identity":
				identityWeight = weight
			case "*":
				wildcard = weight
			}
		}
	}
	if brWeight < 0 {
		brWeight = max(0, wildcard)
	}
	if gzipWeight < 0 {
		gzipWeight = max(0, wildcard)
	}
	if identityWeight < 0 {
		identityWeight = 1
		if wildcard == 0 {
			identityWeight = 0
		}
	}
	return brWeight, gzipWeight, identityWeight
}
