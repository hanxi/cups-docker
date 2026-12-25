package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// shellLibrary is the shell-side twin of github_mirror.go. Install scripts run
// without the server binary, so the mirror lists exist twice; this test is what
// keeps the two copies from drifting.
const shellLibrary = "../../scripts/driver/github-download.sh"

func TestGitHubDownloadURLs(t *testing.T) {
	upstream := componentRelease + "docconvert-x.wasm.br"
	t.Setenv("GITHUB_PROXY", "")
	want := make([]string, 0, len(githubMirrorPrefixes)+1)
	for _, prefix := range githubMirrorPrefixes {
		want = append(want, prefix+upstream)
	}
	want = append(want, upstream)
	if urls := githubDownloadURLs(upstream); !slices.Equal(urls, want) {
		t.Fatalf("default candidates = %v, want %v", urls, want)
	}

	t.Setenv("GITHUB_PROXY", "https://mirror.example.com/")
	urls := githubDownloadURLs(upstream)
	if len(urls) != len(githubMirrorPrefixes)+2 || urls[0] != "https://mirror.example.com/"+upstream || urls[len(urls)-1] != upstream {
		t.Fatalf("custom proxy candidates = %v", urls)
	}

	// Trailing slashes and surrounding blanks are noise, the disabling words
	// are case-insensitive.
	for _, disabled := range []string{"off", "direct", "none", "OFF", "Direct", " none "} {
		t.Setenv("GITHUB_PROXY", disabled)
		if urls = githubDownloadURLs(upstream); len(urls) != 1 || urls[0] != upstream {
			t.Fatalf("GITHUB_PROXY=%q candidates = %v", disabled, urls)
		}
	}

	// A value without a host carries no proxy, so it means "unset".
	t.Setenv("GITHUB_PROXY", " // ")
	if urls = githubDownloadURLs(upstream); !slices.Equal(urls, want) {
		t.Fatalf("slash-only GITHUB_PROXY candidates = %v, want %v", urls, want)
	}

	t.Setenv("GITHUB_PROXY", "")
	for _, host := range githubMirrorHosts {
		raw := host + "owner/repo/raw/file"
		urls = githubDownloadURLs(raw)
		if len(urls) != len(githubMirrorPrefixes)+1 || urls[len(urls)-1] != raw {
			t.Fatalf("%s must get mirror candidates: %v", host, urls)
		}
	}
	if urls = githubDownloadURLs("https://gdlp01.c-wss.com/driver.deb"); len(urls) != 1 {
		t.Fatalf("vendor CDN must not get a mirror prefix: %v", urls)
	}
}

func TestGitHubDownloadURLsFor(t *testing.T) {
	t.Setenv("GITHUB_PROXY", "")
	sources := []string{
		"https://github.com/o/r/releases/download/v1/x.ttf",
		"https://raw.githubusercontent.com/o/r/master/x.ttf",
		"https://cdn.jsdelivr.net/gh/o/r@master/x.ttf",
	}
	var want []string
	for _, source := range sources[:2] {
		for _, prefix := range githubMirrorPrefixes {
			want = append(want, prefix+source)
		}
		want = append(want, source)
	}
	want = append(want, sources[2])
	if urls := githubDownloadURLsFor(sources); !slices.Equal(urls, want) {
		t.Fatalf("candidates = %v, want %v", urls, want)
	}

	// A source listed twice must not be tried twice.
	once := githubDownloadURLsFor(sources[:1])
	if twice := githubDownloadURLsFor([]string{sources[0], sources[0]}); !slices.Equal(twice, once) {
		t.Fatalf("duplicate source candidates = %v, want %v", twice, once)
	}
}

func TestShellMirrorListsMatchGo(t *testing.T) {
	source, err := os.ReadFile(filepath.FromSlash(shellLibrary))
	if err != nil {
		t.Fatalf("read %s: %v", shellLibrary, err)
	}
	text := string(source)
	if got := shellArray(t, text, "GITHUB_MIRROR_PREFIXES"); !slices.Equal(got, githubMirrorPrefixes) {
		t.Fatalf("shell mirrors = %v, go mirrors = %v; update both sides", got, githubMirrorPrefixes)
	}
	if got := shellArray(t, text, "GITHUB_MIRROR_HOSTS"); !slices.Equal(got, githubMirrorHosts) {
		t.Fatalf("shell hosts = %v, go hosts = %v; update both sides", got, githubMirrorHosts)
	}
	got := strings.Fields(shellString(t, text, "GITHUB_PROXY_DISABLED"))
	slices.Sort(got)
	want := slices.Clone(githubProxyDisabled)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("shell disabled = %v, go disabled = %v; update both sides", got, want)
	}
}

// TestCatalogFontsFollowGitHubProxy keeps the one-click font install on the
// same mirror rules as drivers and the browser component: the catalog only
// lists the file's own addresses, and GITHUB_PROXY decides the rest.
func TestCatalogFontsFollowGitHubProxy(t *testing.T) {
	entry, ok := catalogEntry("lxgw-wenkai")
	if !ok {
		t.Fatal("lxgw-wenkai is missing from the catalog")
	}
	t.Setenv("GITHUB_PROXY", "off")
	if urls := githubDownloadURLsFor(entry.sources); !slices.Equal(urls, entry.sources) {
		t.Fatalf("GITHUB_PROXY=off must leave only the sources: %v", urls)
	}
	t.Setenv("GITHUB_PROXY", "")
	urls := githubDownloadURLsFor(entry.sources)
	if len(urls) == 0 || urls[0] != githubMirrorPrefixes[0]+entry.sources[0] {
		t.Fatalf("mirrors must come first: %v", urls)
	}

	jsdelivr, ok := catalogEntry("wqy-microhei")
	if !ok {
		t.Fatal("wqy-microhei is missing from the catalog")
	}
	if urls := githubDownloadURLsFor(jsdelivr.sources); len(urls) == 0 || urls[0] != jsdelivr.sources[0] {
		t.Fatalf("a CDN source must not get a mirror prefix: %v", urls)
	}
}

func shellArray(t *testing.T, source, name string) []string {
	t.Helper()
	block := regexp.MustCompile(`(?ms)^` + regexp.QuoteMeta(name) + `=\((.*?)^\)`).FindStringSubmatch(source)
	if block == nil {
		t.Fatalf("%s array not found in %s", name, shellLibrary)
	}
	var values []string
	for _, item := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(block[1], -1) {
		values = append(values, item[1])
	}
	if len(values) == 0 {
		t.Fatalf("%s array is empty in %s", name, shellLibrary)
	}
	return values
}

func shellString(t *testing.T, source, name string) string {
	t.Helper()
	match := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + `="([^"]*)"`).FindStringSubmatch(source)
	if match == nil {
		t.Fatalf("%s string not found in %s", name, shellLibrary)
	}
	return match[1]
}
