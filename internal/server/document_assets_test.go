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
