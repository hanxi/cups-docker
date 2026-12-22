package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
