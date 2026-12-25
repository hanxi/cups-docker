package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cups-web/frontend"
	"cups-web/internal/server"
)

// The release is append-only. A rolling dev release must never change the
// component served to older clients or an installation being rolled back.
//
// This is the authoritative address; downloads may go through a mirror first
// (see componentURLs), but the SHA-256 in the manifest is what decides whether
// the bytes are accepted.
const componentRelease = "https://github.com/hanxi/cups-web/releases/download/wasm-components/"

// githubProxyPrefixes are GitHub reverse proxies reachable from inside China.
// Direct access to github.com is often a few KB/s or times out, which turns a
// component install into a failed conversion.
var githubProxyPrefixes = []string{"https://ghproxy.net/", "https://gh-proxy.com/"}

// githubProxyPrefixesFromEnv applies GITHUB_PROXY:
//
//	unset            → the public mirrors above, then upstream
//	https://host     → that prefix first, public mirrors and upstream still follow
//	off|direct|none  → upstream only
//
// The value is a prefix in the "<prefix><original url>" form used by the
// public mirrors, so a self-hosted proxy drops in without code changes.
func githubProxyPrefixesFromEnv() []string {
	custom := strings.TrimSpace(os.Getenv("GITHUB_PROXY"))
	switch strings.ToLower(custom) {
	case "":
		return githubProxyPrefixes
	case "off", "direct", "none":
		return nil
	}
	return append([]string{strings.TrimRight(custom, "/") + "/"}, githubProxyPrefixes...)
}

// componentURLs lists the addresses to try, mirrors first and upstream last.
// Only GitHub hosts get a prefix; anything else is returned untouched.
func componentURLs(upstream string) []string {
	if !githubHosted(upstream) {
		return []string{upstream}
	}
	prefixes := githubProxyPrefixesFromEnv()
	urls := make([]string, 0, len(prefixes)+1)
	for _, prefix := range prefixes {
		urls = append(urls, prefix+upstream)
	}
	return append(urls, upstream)
}

// githubHosted reports whether a mirror prefix makes sense for this address.
// Vendor CDNs are not reachable through the GitHub reverse proxies.
func githubHosted(rawURL string) bool {
	for _, host := range []string{"https://github.com/", "https://raw.githubusercontent.com/", "https://codeload.github.com/", "https://objects.githubusercontent.com/"} {
		if strings.HasPrefix(rawURL, host) {
			return true
		}
	}
	return false
}

type wasmManifest struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type wasmComponent struct {
	wasmManifest
	path, url  string
	urls       []string
	offline    bool
	client     *http.Client
	mu         sync.Mutex
	pending    *componentDownload
	retryAfter time.Time
}

type componentDownload struct {
	done chan struct{}
	err  error
}

func newWASMComponent(data string) (*wasmComponent, error) {
	raw, err := frontend.FS.ReadFile("dist/docconvert/wasm.json")
	// Unpackaged Vite or Go-only tests.
	if errors.Is(err, fs.ErrNotExist) {
		return &wasmComponent{}, nil
	}
	if err != nil {
		return nil, err
	}
	var m wasmManifest
	if err = json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	digest, err := hex.DecodeString(m.SHA256)
	if err != nil || len(digest) != sha256.Size || m.Size <= 0 || m.Size > 64<<20 {
		return nil, errors.New("invalid component digest or size")
	}
	c := &wasmComponent{
		wasmManifest: m,
		path:         filepath.Join(data, "components", "docconvert", m.SHA256, "docconvert.wasm.br"),
		url:          componentRelease + "docconvert-" + m.SHA256 + ".wasm.br",
		offline:      strings.EqualFold(os.Getenv("WASM_OFFLINE"), "true"),
		client: &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if r.URL.Scheme != "https" || len(via) > 5 {
				return errors.New("invalid redirect")
			}
			return nil
		}},
	}
	c.urls = componentURLs(c.url)
	return c, nil
}

func (c *wasmComponent) verify(dst io.Writer, src io.Reader) error {
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h), io.LimitReader(src, c.Size+1))
	if err != nil {
		return err
	}
	if n != c.Size || hex.EncodeToString(h.Sum(nil)) != c.SHA256 {
		return errWrongComponent
	}
	return nil
}

var errWrongComponent = errors.New("component size or SHA-256 mismatch")

// Serve the descriptor we verified. Timestamps and inode numbers can be
// reused after a replacement and do not prove that the bytes still match.
func (c *wasmComponent) open() (*os.File, error) {
	f, err := os.Open(c.path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && (!info.Mode().IsRegular() || info.Size() != c.Size) {
		err = errWrongComponent
	}
	if err == nil {
		err = c.verify(io.Discard, f)
		if err == nil {
			_, err = f.Seek(0, io.SeekStart)
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (c *wasmComponent) installed() bool {
	f, err := c.open()
	if err != nil {
		return false
	}
	f.Close()
	return true
}

func (c *wasmComponent) install(src io.Reader) error {
	dir := filepath.Dir(c.path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".install-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = c.verify(file, src)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), c.path)
}

// candidates returns the addresses to try. A component built by hand (tests,
// tools) may only carry url.
func (c *wasmComponent) candidates() []string {
	if len(c.urls) > 0 {
		return c.urls
	}
	return []string{c.url}
}

func (c *wasmComponent) fetchOne(rawURL string) error {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("component response %d from %s", resp.StatusCode, rawURL)
	}
	return c.install(resp.Body)
}

// Mirrors are tried in order, one attempt each: a mirror that answers with an
// error page, a truncated body or the wrong bytes is rejected by the manifest
// digest and the next address takes over. Retrying a dead host would only
// multiply the wait.
func (c *wasmComponent) fetch() error {
	var lastErr error
	for _, rawURL := range c.candidates() {
		if err := c.fetchOne(rawURL); err != nil {
			lastErr = err
			log.Printf("[wasm-component] %v", err)
			continue
		}
		return nil
	}
	if lastErr == nil {
		lastErr = errors.New("no download URL configured")
	}
	return lastErr
}

// A client closing the page must not cancel the shared, time-limited transfer.
func (c *wasmComponent) acquire(ctx context.Context, manual bool) error {
	if c.installed() {
		return nil
	}
	if c.offline || c.SHA256 == "" {
		return errors.New("download unavailable")
	}
	c.mu.Lock()
	job := c.pending
	if job == nil {
		if !manual && time.Now().Before(c.retryAfter) {
			c.mu.Unlock()
			return errors.New("retry later")
		}
		job = &componentDownload{done: make(chan struct{})}
		c.pending = job
		go func() {
			if !c.installed() {
				job.err = c.fetch()
			}
			c.mu.Lock()
			if job.err != nil {
				c.retryAfter = time.Now().Add(30 * time.Second)
			}
			c.pending = nil
			close(job.done)
			c.mu.Unlock()
		}()
	}
	c.mu.Unlock()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-job.done:
		return job.err
	}
}

func (c *wasmComponent) automatic(ctx context.Context) bool {
	if c.offline || c.SHA256 == "" {
		return false
	}
	var value string
	err := appStore.DB.QueryRowContext(ctx, "SELECT value FROM settings WHERE key='wasm_auto_download'").Scan(&value)
	return errors.Is(err, sql.ErrNoRows) || (err == nil && value == "1")
}

func (c *wasmComponent) status(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]any{
		"sha256": c.SHA256, "size": c.Size, "downloadURL": c.url, "downloadURLs": c.candidates(),
		"installed": c.installed(), "automatic": c.automatic(r.Context()), "offline": c.offline,
	})
}

func (c *wasmComponent) configure(w http.ResponseWriter, r *http.Request) {
	var cfg struct {
		Automatic *bool `json:"automatic"`
	}
	if c.offline || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&cfg) != nil || cfg.Automatic == nil {
		writeJSONError(w, 400, "invalid component settings")
		return
	}
	if _, err := appStore.DB.ExecContext(r.Context(), "INSERT OR REPLACE INTO settings(key,value) VALUES('wasm_auto_download',?)", *cfg.Automatic); err != nil {
		writeJSONError(w, 500, "cannot save component settings")
		return
	}
	c.status(w, r)
}

func (c *wasmComponent) ensure(w http.ResponseWriter, r *http.Request) {
	if !c.installed() {
		if !c.automatic(r.Context()) {
			writeJSONError(w, 409, "document component not installed")
			return
		}
		if err := c.acquire(r.Context(), false); err != nil {
			writeJSONError(w, 502, "component download failed")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *wasmComponent) download(w http.ResponseWriter, r *http.Request) {
	if err := c.acquire(r.Context(), true); err != nil {
		writeJSONError(w, 502, "component download failed")
		return
	}
	c.status(w, r)
}

func (c *wasmComponent) upload(w http.ResponseWriter, r *http.Request) {
	if c.SHA256 == "" {
		writeJSONError(w, 409, "missing component manifest")
		return
	}
	err := c.install(http.MaxBytesReader(w, r.Body, c.Size+1))
	if errors.Is(err, errWrongComponent) {
		writeJSONError(w, 422, err.Error())
		return
	}
	if err != nil {
		writeJSONError(w, 500, "cannot store component")
		return
	}
	c.status(w, r)
}

func (c *wasmComponent) serve(w http.ResponseWriter, r *http.Request) {
	f, err := c.open()
	if err != nil {
		writeJSONError(w, 404, "document component not installed")
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	server.ServeWASM(w, r, f)
}
