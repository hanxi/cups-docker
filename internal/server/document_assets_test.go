package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/andybalholm/brotli"
)

func TestPackagedDocumentAssets(t *testing.T) {
	plain := []byte("browser document asset content")
	var packed bytes.Buffer
	zipper := gzip.NewWriter(&packed)
	if _, err := zipper.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := zipper.Close(); err != nil {
		t.Fatal(err)
	}
	site := NewFrontendServer(fstest.MapFS{
		"index.html":                    {Data: []byte("<title>Print</title>")},
		"docconvert/docconvert.wasm.gz": {Data: packed.Bytes()},
		"docconvert/NotoSansSC.ttf.gz":  {Data: packed.Bytes()},
		"docconvert/DejaVuSans.ttf.gz":  {Data: packed.Bytes()},
	})
	for _, tc := range []struct {
		name      string
		accept    []string
		method    string
		path      string
		mime      string
		status    int
		encoding  string
		rangeSpec string
	}{
		{name: "compressed wasm", accept: []string{"br, gzip"}, method: "GET", mime: "application/wasm", status: 200, encoding: "gzip"},
		{name: "compressed font", accept: []string{"deflate", "GZIP;q=1.0"}, method: "GET", path: "NotoSansSC.ttf", mime: "font/ttf", status: 200, encoding: "gzip"},
		{name: "compressed DOCX symbol font", accept: []string{"gzip"}, method: "GET", path: "DejaVuSans.ttf", mime: "font/ttf", status: 200, encoding: "gzip"},
		{name: "identity DOCX symbol font", method: "GET", path: "DejaVuSans.ttf", mime: "font/ttf", status: 200},
		{name: "identity default", method: "GET", mime: "application/wasm", status: 200},
		{name: "gzip declined", accept: []string{"*;q=1, gzip;q=0"}, method: "GET", mime: "application/wasm", status: 200},
		{name: "identity preferred", accept: []string{"gzip;q=0.5, identity;q=1"}, method: "GET", mime: "application/wasm", status: 200},
		{name: "only gzip", accept: []string{"gzip;q=0.5, identity;q=0"}, method: "GET", mime: "application/wasm", status: 200, encoding: "gzip"},
		{name: "nothing acceptable", accept: []string{"*;q=0"}, method: "GET", status: 406},
		{name: "compressed head", accept: []string{"gzip"}, method: "HEAD", mime: "application/wasm", status: 200, encoding: "gzip"},
		{name: "identity head", method: "HEAD", mime: "application/wasm", status: 200},
		{name: "compressed range", accept: []string{"gzip"}, method: "GET", mime: "application/wasm", status: 206, encoding: "gzip", rangeSpec: "bytes=0-7"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := tc.path
			if path == "" {
				path = "docconvert.wasm"
			}
			req := httptest.NewRequest(tc.method, "/docconvert/"+path, nil)
			for _, value := range tc.accept {
				req.Header.Add("Accept-Encoding", value)
			}
			if tc.rangeSpec != "" {
				req.Header.Set("Range", tc.rangeSpec)
			}
			res := httptest.NewRecorder()
			site.ServeHTTP(res, req)
			if res.Code != tc.status || res.Header().Get("Vary") != "Accept-Encoding" {
				t.Fatalf("unexpected status or vary header: %d %v", res.Code, res.Header())
			}
			if res.Code == 406 {
				return
			}
			if got := res.Header().Get("Content-Type"); got != tc.mime {
				t.Fatalf("Content-Type = %q, want %q", got, tc.mime)
			}
			if got := res.Header().Get("Content-Encoding"); got != tc.encoding {
				t.Fatalf("Content-Encoding = %q, want %q", got, tc.encoding)
			}
			if tc.method == "HEAD" {
				if res.Body.Len() != 0 {
					t.Fatal("HEAD response contains a body")
				}
				if tc.encoding != "" && res.Header().Get("Content-Length") != strconv.Itoa(packed.Len()) {
					t.Fatal("compressed HEAD did not report the packed size")
				}
				return
			}
			if tc.rangeSpec != "" {
				if !bytes.Equal(res.Body.Bytes(), packed.Bytes()[:8]) || !strings.HasPrefix(res.Header().Get("Content-Range"), "bytes 0-7/") || res.Header().Get("Content-Length") != "8" {
					t.Fatalf("unexpected gzip range response: %v", res.Header())
				}
				return
			}
			data := res.Body.Bytes()
			if tc.encoding == "gzip" {
				zr, err := gzip.NewReader(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				defer zr.Close()
				data, err = io.ReadAll(zr)
				if err != nil {
					t.Fatal(err)
				}
			}
			if !bytes.Equal(data, plain) {
				t.Fatalf("document asset data changed: %q", data)
			}
		})
	}
}

func TestFrontendStillServesUnpackagedDocumentAssetAndSPA(t *testing.T) {
	site := NewFrontendServer(fstest.MapFS{
		"index.html":                 {Data: []byte("<title>Print</title>")},
		"docconvert/docconvert.wasm": {Data: []byte("unpackaged WASM")},
	})
	for path, body := range map[string]string{
		"/docconvert/docconvert.wasm?v=revision": "unpackaged WASM",
		"/":                                      "<title>Print</title>",
		"/print":                                 "<title>Print</title>",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		res := httptest.NewRecorder()
		site.ServeHTTP(res, req)
		if res.Code != 200 || res.Header().Get("Content-Encoding") != "" || res.Body.String() != body {
			t.Fatalf("%s: unexpected fallback response %d %v %q", path, res.Code, res.Header(), res.Body.String())
		}
		if (path == "/" || path == "/print") && res.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: app entry point must revalidate to pick up a new asset revision", path)
		}
	}
}

func TestBrotliWASM(t *testing.T) {
	plain := bytes.Repeat([]byte("wasm payload"), 10000)
	var packed bytes.Buffer
	writer := brotli.NewWriter(&packed)
	if _, err := writer.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	site := NewFrontendServer(fstest.MapFS{
		"docconvert/docconvert.wasm.br": {Data: packed.Bytes()},
	})
	for _, tc := range []struct {
		accept, encoding string
		code             int
	}{
		{"gzip, br", "br", 200},
		{"BR", "br", 200},
		{"gzip", "gzip", 200},
		{"br;q=0, gzip, identity;q=0", "gzip", 200},
		{"gzip, br;q=0.4", "gzip", 200},
		{"br;q=0.5, identity", "", 200},
		{"br;q=0, gzip;q=0", "", 200},
		{"", "", 200},
		{"*;q=0", "", 406},
	} {
		t.Run(tc.accept, func(t *testing.T) {
			for _, method := range []string{"GET", "HEAD"} {
				req := httptest.NewRequest(method, "/docconvert/docconvert.wasm?v=release", nil)
				req.Header.Set("Accept-Encoding", tc.accept)
				res := httptest.NewRecorder()
				site.ServeHTTP(res, req)
				if res.Code != tc.code || res.Header().Get("Content-Encoding") != tc.encoding || res.Header().Get("Vary") != "Accept-Encoding" {
					t.Fatalf("%s: %d %v", method, res.Code, res.Header())
				}
				if tc.code == 406 {
					continue
				}
				if res.Header().Get("Content-Type") != "application/wasm" {
					t.Fatal(res.Header())
				}
				if method == "HEAD" {
					if res.Body.Len() != 0 {
						t.Fatal("HEAD contains a body")
					}
					continue
				}
				var reader io.Reader = res.Body
				switch tc.encoding {
				case "br":
					if !bytes.Equal(res.Body.Bytes(), packed.Bytes()) {
						t.Fatal("Brotli bytes changed")
					}
					reader = brotli.NewReader(res.Body)
				case "gzip":
					z, err := gzip.NewReader(res.Body)
					if err != nil {
						t.Fatal(err)
					}
					defer z.Close()
					reader = z
				}
				got, err := io.ReadAll(reader)
				if err != nil || !bytes.Equal(got, plain) {
					t.Fatalf("decoded WASM mismatch: %v", err)
				}
			}
		})
	}
}

func TestCompressedFrontendFiles(t *testing.T) {
	var packed bytes.Buffer
	z := gzip.NewWriter(&packed)
	_, _ = z.Write([]byte("content"))
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	for name, mime := range map[string]string{
		"docconvert-worker.js":      "text/javascript",
		"docconvert/wasm_exec.js":   "text/javascript",
		"assets/pdf.worker.min.mjs": "text/javascript",
		"assets/index.css":          "text/css",
	} {
		site := NewFrontendServer(fstest.MapFS{name + ".gz": {Data: packed.Bytes()}})
		for _, accept := range []string{"identity", "br, gzip"} {
			req := httptest.NewRequest("GET", "/"+name+"?v=1", nil)
			req.Header.Set("Accept-Encoding", accept)
			res := httptest.NewRecorder()
			site.ServeHTTP(res, req)
			if res.Code != 200 || !strings.HasPrefix(res.Header().Get("Content-Type"), mime) {
				t.Fatalf("%s: %d %v", name, res.Code, res.Header())
			}
			if accept == "identity" {
				if res.Body.String() != "content" || res.Header().Get("Content-Encoding") != "" {
					t.Fatal(name, "identity mismatch")
				}
			} else if !bytes.Equal(res.Body.Bytes(), packed.Bytes()) || res.Header().Get("Content-Encoding") != "gzip" {
				t.Fatal(name, "gzip mismatch")
			}
		}
	}
}

func TestMissingWASMDoesNotReturnSPA(t *testing.T) {
	site := NewFrontendServer(fstest.MapFS{"index.html": {Data: []byte("<title>Print</title>")}})
	res := httptest.NewRecorder()
	site.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/docconvert/docconvert.wasm?v=missing", nil))
	if res.Code != http.StatusNotFound {
		t.Fatalf("missing WASM returned %d", res.Code)
	}
}
