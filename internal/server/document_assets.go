package server

import (
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
)

// serveDocumentAsset serves the precompressed form of a browser conversion
// asset. An unpackaged frontend still uses the regular static file handler.
func serveDocumentAsset(w http.ResponseWriter, r *http.Request, root fs.FS, name string) bool {
	var contentType string
	switch name {
	case "docconvert/docconvert.wasm":
		contentType = "application/wasm"
	case "docconvert/NotoSansSC.ttf", "docconvert/DejaVuSans.ttf":
		contentType = "font/ttf"
	default:
		return false
	}
	packed, err := root.Open(name + ".gz")
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		http.Error(w, "failed to open document asset", http.StatusInternalServerError)
		return true
	}
	defer packed.Close()

	w.Header().Add("Vary", "Accept-Encoding")
	gzipWeight, identityWeight := documentEncodingWeights(r.Header.Values("Accept-Encoding"))
	if gzipWeight > 0 && gzipWeight >= identityWeight {
		info, err := packed.Stat()
		src, ok := packed.(io.ReadSeeker)
		if err != nil || !ok {
			http.Error(w, "failed to read document asset", http.StatusInternalServerError)
			return true
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
		http.ServeContent(w, r, name, info.ModTime(), src)
		return true
	}
	if identityWeight == 0 {
		http.Error(w, "no acceptable document asset encoding", http.StatusNotAcceptable)
		return true
	}

	// Decode into the response so a client requesting identity does not
	// make the server retain the full uncompressed WASM in memory.
	plain, err := gzip.NewReader(packed)
	if err != nil {
		http.Error(w, "failed to decode document asset", http.StatusInternalServerError)
		return true
	}
	defer plain.Close()
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, plain)
	}
	return true
}

func documentEncodingWeights(values []string) (gzipWeight, identityWeight float64) {
	gzipWeight, identityWeight, wildcard := -1.0, -1.0, -1.0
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
			case "gzip":
				gzipWeight = weight
			case "identity":
				identityWeight = weight
			case "*":
				wildcard = weight
			}
		}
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
	return gzipWeight, identityWeight
}
