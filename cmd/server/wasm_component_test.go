package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/andybalholm/brotli"
)

func componentFixture(t *testing.T) (*wasmComponent, []byte) {
	t.Helper()
	var packed bytes.Buffer
	w := brotli.NewWriter(&packed)
	if _, err := w.Write([]byte("test WASM")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &wasmComponent{
		wasmManifest: wasmManifest{Size: int64(packed.Len()), SHA256: fmt.Sprintf("%x", sha256.Sum256(packed.Bytes()))},
		path:         filepath.Join(t.TempDir(), "component", "docconvert.wasm.br"),
	}, packed.Bytes()
}

func TestComponentUploadAndCache(t *testing.T) {
	c, data := componentFixture(t)
	c.offline = true
	serve := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/docconvert/docconvert.wasm", nil)
		w := httptest.NewRecorder()
		c.serve(w, r)
		return w
	}
	if w := serve(); w.Code != 404 || strings.Contains(w.Header().Get("Content-Type"), "text/html") {
		t.Fatal(w)
	}
	upload := func(data []byte, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		c.upload(w, httptest.NewRequest("POST", "/", bytes.NewReader(data)))
		if w.Code != status {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	upload(data, 200)
	upload(data[:1], 422)
	upload(append(bytes.Clone(data), 0, 1), 422)
	upload(make([]byte, len(data)), 422)
	if w := serve(); w.Code != 200 || w.Body.String() != "test WASM" || w.Header().Get("Content-Type") != "application/wasm" {
		t.Fatal(w)
	}
	entries, err := os.ReadDir(filepath.Dir(c.path))
	if err != nil || len(entries) != 1 {
		t.Fatal("leaked temporary upload", entries, err)
	}
	if err := os.Remove(c.path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.path, make([]byte, len(data)), 0600); err != nil {
		t.Fatal(err)
	}
	if w := serve(); w.Code != 404 {
		t.Fatal("served corrupt cached component")
	}
}

func TestComponentSingleFlight(t *testing.T) {
	c, data := componentFixture(t)
	var count atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if count.Add(1) == 1 {
			close(started)
		}
		<-release
		w.Write(data)
	}))
	defer srv.Close()
	c.client, c.url = srv.Client(), srv.URL
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- c.acquire(ctx, false) }()
	<-started
	cancel()
	if err := <-result; err != context.Canceled {
		t.Error(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := c.acquire(t.Context(), false); err != nil {
				t.Error(err)
			}
		})
	}
	close(release)
	wg.Wait()
	if count.Load() != 1 || !c.installed() {
		t.Fatal("download count", count.Load())
	}
}

func TestComponentSettingsAndDownloadFailure(t *testing.T) {
	previous := appStore
	appStore, _ = scheduledTestStore(t)
	defer func() { appStore = previous }()
	c, data := componentFixture(t)
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if count.Add(1) == 1 {
			w.Write([]byte("wrong"))
			return
		}
		w.Write(data)
	}))
	defer srv.Close()
	c.client, c.url = srv.Client(), srv.URL
	check := func(fn http.HandlerFunc, body string, code int) {
		t.Helper()
		w := httptest.NewRecorder()
		fn(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
		if w.Code != code {
			t.Fatalf("%d, want %d: %s", w.Code, code, w.Body.String())
		}
	}
	check(c.configure, `{"automatic":false}`, 200)
	check(c.ensure, "", 409)
	if count.Load() != 0 {
		t.Fatal("download with auto-install disabled")
	}
	check(c.configure, `{"automatic":true}`, 200)
	check(c.ensure, "", 502)
	check(c.ensure, "", 502)
	if count.Load() != 1 || c.installed() {
		t.Fatal("bad component cached or immediate automatic retry")
	}
	check(c.download, "", 200)
	check(c.ensure, "", 204)
	if count.Load() != 2 {
		t.Fatal("cache miss")
	}
}

// A mirror that answers with an error page, a truncated body or the wrong bytes
// must hand over to the next address instead of failing the install.
func TestComponentMirrorFallback(t *testing.T) {
	c, data := componentFixture(t)
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Path)
		switch r.URL.Path {
		case "/mirror-a":
			w.WriteHeader(http.StatusBadGateway)
		case "/mirror-b":
			w.Write([]byte("wrong bytes"))
		default:
			w.Write(data)
		}
	}))
	defer srv.Close()
	c.client = srv.Client()
	c.url = srv.URL + "/upstream"
	c.urls = []string{srv.URL + "/mirror-a", srv.URL + "/mirror-b", c.url}
	if err := c.acquire(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	if !c.installed() {
		t.Fatal("component was not installed from the last candidate")
	}
	if want := []string{"/mirror-a", "/mirror-b", "/upstream"}; !slices.Equal(seen, want) {
		t.Fatalf("tried %v, want %v", seen, want)
	}
}

func TestComponentURLs(t *testing.T) {
	upstream := componentRelease + "docconvert-x.wasm.br"
	t.Setenv("GITHUB_PROXY", "")
	urls := componentURLs(upstream)
	want := []string{"https://ghproxy.net/" + upstream, "https://gh-proxy.com/" + upstream, upstream}
	if !slices.Equal(urls, want) {
		t.Fatalf("default candidates = %v, want %v", urls, want)
	}
	t.Setenv("GITHUB_PROXY", "https://mirror.example.com/")
	urls = componentURLs(upstream)
	if len(urls) != 4 || urls[0] != "https://mirror.example.com/"+upstream || urls[3] != upstream {
		t.Fatalf("custom proxy candidates = %v", urls)
	}
	for _, disabled := range []string{"off", "direct", "none", "OFF"} {
		t.Setenv("GITHUB_PROXY", disabled)
		if urls = componentURLs(upstream); len(urls) != 1 || urls[0] != upstream {
			t.Fatalf("GITHUB_PROXY=%s candidates = %v", disabled, urls)
		}
	}
	if urls = componentURLs("https://gdlp01.c-wss.com/driver.deb"); len(urls) != 1 {
		t.Fatalf("vendor CDN must not get a mirror prefix: %v", urls)
	}
}

func TestComponentStatusListsCandidates(t *testing.T) {
	previous := appStore
	appStore, _ = scheduledTestStore(t)
	defer func() { appStore = previous }()
	t.Setenv("GITHUB_PROXY", "")
	c, _ := componentFixture(t)
	c.url = componentRelease + "docconvert-x.wasm.br"
	c.urls = componentURLs(c.url)
	w := httptest.NewRecorder()
	c.status(w, httptest.NewRequest("GET", "/api/admin/document-component", nil))
	var body struct {
		DownloadURL  string   `json:"downloadURL"`
		DownloadURLs []string `json:"downloadURLs"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.DownloadURL != c.url || len(body.DownloadURLs) != 3 || body.DownloadURLs[2] != c.url {
		t.Fatalf("status = %+v", body)
	}
}
