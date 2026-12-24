package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"cups-web/internal/auth"
	"cups-web/internal/store"
	goipp "github.com/OpenPrinting/goipp"
	"github.com/gorilla/mux"
)

func TestPrintSubmissionFailureMarksRecordFailed(t *testing.T) {
	requireNativeDocumentPreparation(t)
	t.Setenv("CUPS_SOCKET_PATH", "")
	for _, tc := range []struct {
		name       string
		damaged    bool
		wantStatus string
	}{
		{name: "definite-failure", wantStatus: "failed"},
		{name: "uncertain-failure", damaged: true, wantStatus: "queued"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, user := scheduledTestStore(t)
			previousStore, previousDir := appStore, uploadDir
			appStore, uploadDir = s, t.TempDir()
			t.Cleanup(func() { appStore, uploadDir = previousStore, previousDir })
			session := auth.Session{UserID: user.ID, Username: user.Username, Role: user.Role}

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req goipp.Message
				if err := req.Decode(r.Body); err != nil {
					t.Error(err)
					return
				}
				io.Copy(io.Discard, r.Body)
				if tc.damaged {
					io.WriteString(w, "response damaged after accepting job")
					return
				}
				w.WriteHeader(http.StatusBadRequest)
			}))
			defer server.Close()
			printer := server.URL + "/printers/test"

			var photo bytes.Buffer
			if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 10, 10))); err != nil {
				t.Fatal(err)
			}
			req := photoUploadRequest(t, "/api/print", "file", photo.Bytes(), 1, map[string]string{"printer": printer})
			req = req.WithContext(auth.WithSession(req.Context(), session))
			w := httptest.NewRecorder()
			printHandler(w, req)
			if w.Code != http.StatusInternalServerError {
				t.Fatalf("print status=%d, want 500: %s", w.Code, w.Body.String())
			}
			latest := latestPrintRecord(t, s, user.Username)
			if latest.Status != tc.wantStatus || latest.JobID.String != "" {
				t.Fatalf("print record=%+v, want status %s and empty job id", latest, tc.wantStatus)
			}

			if err := os.WriteFile(filepath.Join(uploadDir, "source.png"), photo.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			var sourceID int64
			if err := s.WithTx(context.Background(), false, func(tx *sql.Tx) error {
				var err error
				sourceID, err = store.InsertPrintRecord(context.Background(), tx, &store.PrintRecord{
					UserID: user.ID, Filename: "source.png", StoredPath: "source.png", Status: "printed", CreatedAt: "now",
				})
				return err
			}); err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(reprintRequest{Printer: printer})
			if err != nil {
				t.Fatal(err)
			}
			reprint := httptest.NewRequest(http.MethodPost, "/api/print-records/reprint", bytes.NewReader(data))
			reprint = mux.SetURLVars(reprint, map[string]string{"id": strconv.FormatInt(sourceID, 10)})
			reprint = reprint.WithContext(auth.WithSession(reprint.Context(), session))
			rw := httptest.NewRecorder()
			reprintHandler(rw, reprint)
			if rw.Code != http.StatusInternalServerError {
				t.Fatalf("reprint status=%d, want 500: %s", rw.Code, rw.Body.String())
			}
			latest = latestPrintRecord(t, s, user.Username)
			if latest.ID == sourceID {
				t.Fatal("reprint did not insert a history record")
			}
			if latest.Status != tc.wantStatus || latest.JobID.String != "" {
				t.Fatalf("reprint record=%+v, want status %s and empty job id", latest, tc.wantStatus)
			}
		})
	}
}

func latestPrintRecord(t *testing.T, s *store.Store, username string) store.PrintRecord {
	t.Helper()
	var records []store.PrintRecord
	if err := s.WithTx(context.Background(), true, func(tx *sql.Tx) error {
		var err error
		records, err = store.ListPrintRecords(context.Background(), tx, store.PrintFilter{Username: username})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(records) == 0 {
		t.Fatal("no print records")
	}
	return records[len(records)-1]
}
