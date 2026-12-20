//go:build !web_lite

package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hanxi/cups-web/docconvert"
)

func TestConvertPDFGoRepairRejectsBrokenInput(t *testing.T) {
	s, _ := scheduledTestStore(t)
	previous := appStore
	appStore = s
	t.Cleanup(func() { appStore = previous })
	t.Setenv("PATH", t.TempDir())
	invalid := []byte("%PDF-1.4\nbroken structure\n")
	for _, tc := range []struct {
		name   string
		source []byte
		want   int
	}{
		{"valid PDF repaired with Go", twoPagePDF(t), http.StatusOK},
		{"broken PDF rejected", invalid, http.StatusUnprocessableEntity},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := photoUploadRequest(t, "/api/convert", "file", tc.source, 1, map[string]string{"normalize": "true"})
			response := httptest.NewRecorder()
			convertHandler(response, request)
			if response.Code != tc.want {
				t.Fatalf("status %d, want %d: %s", response.Code, tc.want, response.Body)
			}
			if tc.want == http.StatusOK && bytes.Equal(response.Body.Bytes(), tc.source) {
				t.Fatal("PDF repair returned the original document")
			}
		})
	}
}

func TestConvertPDFScaleProvidesPreparedPreview(t *testing.T) {
	s, _ := scheduledTestStore(t)
	previous := appStore
	appStore = s
	t.Cleanup(func() { appStore = previous })
	t.Setenv("PATH", t.TempDir())
	source := twoPagePDF(t)
	for _, tc := range []struct {
		name, field, scale string
		want               int
	}{
		{"prepared PDF", "file", "50", http.StatusOK},
		{"multiple files", "files", "50", http.StatusBadRequest},
		{"invalid percentage", "file", "0", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := photoUploadRequest(t, "/api/convert", tc.field, source, 1, map[string]string{"scale_percent": tc.scale})
			response := httptest.NewRecorder()
			convertHandler(response, request)
			if response.Code != tc.want {
				t.Fatalf("status %d, want %d: %s", response.Code, tc.want, response.Body)
			}
			if tc.want == http.StatusOK {
				out := response.Body.Bytes()
				count, err := docconvert.PDFPageCount(t.Context(), bytes.NewReader(out))
				if err != nil || count != 2 || bytes.Equal(out, source) {
					t.Fatalf("unexpected preview document: pages=%d err=%v", count, err)
				}
			}
		})
	}
}

func TestConvertPDFReverseEvenProvidesPreparedPreview(t *testing.T) {
	s, _ := scheduledTestStore(t)
	previous := appStore
	appStore = s
	t.Cleanup(func() { appStore = previous })
	source := twoPagePDF(t)
	for _, tc := range []struct {
		field string
		data  []byte
		want  int
	}{
		{"file", source, http.StatusOK},
		{"files", source, http.StatusBadRequest},
		{"file", []byte("%PDF-1.4\ninvalid\n"), http.StatusUnprocessableEntity},
	} {
		request := photoUploadRequest(t, "/api/convert", tc.field, tc.data, 1, map[string]string{"reverse_even": "true"})
		response := httptest.NewRecorder()
		convertHandler(response, request)
		if response.Code != tc.want {
			t.Fatalf("status %d, want %d: %s", response.Code, tc.want, response.Body)
		}
		if tc.want == http.StatusOK {
			count, err := docconvert.PDFPageCount(t.Context(), bytes.NewReader(response.Body.Bytes()))
			if count != 1 || err != nil {
				t.Fatalf("reverse even PDF has %d pages: %v", count, err)
			}
		}
	}
}
