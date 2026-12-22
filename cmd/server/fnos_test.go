package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFnOSDeploymentFeatures(t *testing.T) {
	for _, tc := range []struct {
		mode, feature string
		want          int
	}{
		{"", "install", http.StatusNoContent},
		{"fnos-aio", "scan", http.StatusNoContent},
		{"fnos-aio", "drivers", http.StatusNoContent},
		{"fnos-aio", "install", http.StatusNotImplemented},
		{"fnos-web", "drivers", http.StatusNotImplemented},
		{"fnos-web", "scan", http.StatusNotImplemented},
		{"docker-web", "drivers", http.StatusNotImplemented},
		{"docker-web", "scan", http.StatusNotImplemented},
	} {
		t.Run(tc.mode+"/"+tc.feature, func(t *testing.T) {
			t.Setenv("CUPS_WEB_DEPLOYMENT", tc.mode)
			recorder := httptest.NewRecorder()
			handler := deploymentFeature(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}, tc.feature)
			handler(recorder, httptest.NewRequest("GET", "/", nil))
			want := tc.want
			if webLite {
				want = http.StatusNotImplemented
			}
			if recorder.Code != want {
				t.Fatalf("status = %d, want %d", recorder.Code, want)
			}
		})
	}
}

func TestFnOSCustomPPDFilters(t *testing.T) {
	for _, tc := range []struct {
		name, directive string
		allowed         bool
	}{
		{"no filter", "", true},
		{"passthrough", `*cupsFilter: "application/pdf 0 -"`, true},
		{"missing filter", `*cupsFilter2: "application/pdf application/pdf 0 nonexistent-cups-web-filter"`, false},
		{"external file", `*cupsFilter: "application/pdf 0 /usr/bin/program"`, false},
		{"foomatic command", `*FoomaticRIPCommandLine: "program"`, false},
		{"invalid directive", `*cupsPreFilter: application/pdf 0 missing`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateBundledPPD([]byte("*PPD-Adobe: \"4.3\"\n" + tc.directive))
			if (err == nil) != tc.allowed {
				t.Fatalf("validateBundledPPD() error = %v, allowed = %v", err, tc.allowed)
			}
		})
	}
}
