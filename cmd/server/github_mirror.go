package main

import (
	"os"
	"strings"
)

// GitHub reverse-proxy mirrors: the single Go-side definition.
//
// Mirrors forward "<prefix><original url>". Direct access to github.com from
// inside China is often a few KB/s or times out, which turns a driver package,
// the browser component or a 26 MB font into a failed install, so every
// download tries mirrors first and falls back to upstream.
//
// The shell side keeps the same two lists in scripts/driver/github-download.sh
// (GITHUB_MIRROR_PREFIXES / GITHUB_MIRROR_HOSTS / GITHUB_PROXY_DISABLED) because
// install scripts must run without the server binary. github_mirror_test.go
// parses that script and fails when the two sides drift, so adding a mirror
// means editing exactly these two files and nothing else.

// githubMirrorPrefixes are the public mirrors reachable from inside China, in
// the order they are tried.
var githubMirrorPrefixes = []string{"https://ghproxy.net/", "https://gh-proxy.com/"}

// githubMirrorHosts are the hosts a mirror prefix makes sense for. Vendor CDNs
// (Canon gdlp01.c-wss.com, Sharp, jsDelivr) are not served by GitHub proxies.
var githubMirrorHosts = []string{
	"https://github.com/",
	"https://raw.githubusercontent.com/",
	"https://codeload.github.com/",
	"https://gist.githubusercontent.com/",
	"https://objects.githubusercontent.com/",
}

// githubProxyDisabled are the GITHUB_PROXY values that mean "upstream only".
var githubProxyDisabled = []string{"off", "direct", "none"}

// githubMirrorPrefixesFromEnv applies GITHUB_PROXY:
//
//	unset            → the public mirrors above, then upstream
//	https://host     → that prefix first, public mirrors still follow
//	off|direct|none  → upstream only
//
// The value is a prefix in the "<prefix><original url>" form used by the public
// mirrors, so a self-hosted proxy drops in without code changes. A value that
// is only slashes carries no host and is treated as unset.
func githubMirrorPrefixesFromEnv() []string {
	custom := strings.TrimRight(strings.TrimSpace(os.Getenv("GITHUB_PROXY")), "/")
	switch {
	case custom == "":
		return githubMirrorPrefixes
	case proxyDisabled(custom):
		return nil
	}
	return append([]string{custom + "/"}, githubMirrorPrefixes...)
}

// proxyDisabled reports whether a GITHUB_PROXY value disables mirroring.
func proxyDisabled(custom string) bool {
	lowered := strings.ToLower(custom)
	for _, value := range githubProxyDisabled {
		if lowered == value {
			return true
		}
	}
	return false
}

// githubHosted reports whether a mirror prefix makes sense for this address.
func githubHosted(rawURL string) bool {
	for _, host := range githubMirrorHosts {
		if strings.HasPrefix(rawURL, host) {
			return true
		}
	}
	return false
}

// githubDownloadURLs lists the addresses to try, mirrors first and upstream
// last. Only GitHub hosts get a prefix; anything else is returned untouched.
func githubDownloadURLs(upstream string) []string {
	if !githubHosted(upstream) {
		return []string{upstream}
	}
	prefixes := githubMirrorPrefixesFromEnv()
	urls := make([]string, 0, len(prefixes)+1)
	for _, prefix := range prefixes {
		urls = append(urls, prefix+upstream)
	}
	return append(urls, upstream)
}

// githubDownloadURLsFor expands several sources of the same asset in order,
// mirrors first for each of them, and drops duplicates. An asset may live both
// as a release asset and as a raw path in the repository; the first source that
// resolves wins, and a custom prefix must not be tried twice.
func githubDownloadURLsFor(sources []string) []string {
	urls := make([]string, 0, len(sources)*(len(githubMirrorPrefixes)+2))
	seen := make(map[string]bool, cap(urls))
	for _, source := range sources {
		for _, candidate := range githubDownloadURLs(source) {
			if seen[candidate] {
				continue
			}
			seen[candidate] = true
			urls = append(urls, candidate)
		}
	}
	return urls
}
