package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"cups-web/internal/auth"
	"cups-web/internal/middleware"
	"cups-web/internal/store"
	goipp "github.com/OpenPrinting/goipp"
	"github.com/gorilla/mux"
)

func TestPrintByPresetName(t *testing.T) {
	requireNativeDocumentPreparation(t)
	t.Setenv("CUPS_SOCKET_PATH", "")
	s, owner := scheduledTestStore(t)
	previousStore, previousDir := appStore, uploadDir
	appStore, uploadDir = s, t.TempDir()
	t.Cleanup(func() { appStore, uploadDir = previousStore, previousDir })

	const ppd = `*PPD-Adobe: "4.3"
*OpenUI *PageSize/Media Size: PickOne
*PageSize A4/A4: "code"
*PaperDimension A4: "595.28 841.89"
*OpenUI *MediaType/Media Type: PickOne
*MediaType Glossy/Glossy: "code"
*OpenUI *Ink/Print Quality: PickOne
*Ink Photo/High: "code"
`
	type submission struct {
		path   string
		params map[string]string
	}
	submitted := make(chan submission, 1)
	cups := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			if r.URL.Path != "/printers/office.ppd" {
				t.Errorf("unexpected PPD path %q", r.URL.Path)
			}
			io.WriteString(w, ppd)
			return
		}
		var request goipp.Message
		if err := request.Decode(r.Body); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		io.Copy(io.Discard, r.Body)
		if request.Code != goipp.Code(goipp.OpPrintJob) {
			t.Errorf("unexpected IPP operation %v", request.Code)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		params := make(map[string]string)
		for _, attr := range request.Job {
			params[attr.Name] = attr.Values[0].V.String()
		}
		select {
		case submitted <- submission{r.URL.Path, params}:
		default:
			t.Error("unexpected extra submission")
		}
		response := goipp.NewResponse(goipp.DefaultVersion, goipp.StatusOk, request.RequestID)
		response.Job.Add(goipp.MakeAttribute("job-id", goipp.TagInteger, goipp.Integer(42)))
		w.Header().Set("Content-Type", goipp.ContentType)
		if err := response.Encode(w); err != nil {
			t.Error(err)
		}
	}))
	defer cups.Close()
	office := cups.URL + "/printers/office"
	backup := cups.URL + "/printers/backup"
	const apiKey = "cw_test_preset_owner"
	sum := sha256.Sum256([]byte(apiKey))
	ctx := context.Background()
	var other store.User
	if err := s.WithTx(ctx, false, func(tx *sql.Tx) error {
		var err error
		other, err = store.CreateUser(ctx, tx, store.CreateUserInput{Username: "other", PasswordHash: "unused", Role: store.RoleAdmin})
		if err != nil {
			return err
		}
		_, err = store.CreateAPIKey(ctx, tx, store.CreateAPIKeyInput{
			UserID: owner.ID, Name: "preset-test", Prefix: "cw_test", TokenHash: hex.EncodeToString(sum[:]),
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	ownerSession := auth.Session{UserID: owner.ID, Username: owner.Username, Role: owner.Role}
	otherSession := auth.Session{UserID: other.ID, Username: other.Username, Role: other.Role}
	for _, tc := range []struct {
		body string
		user auth.Session
	}{
		{`{"name":"A4 双面","settings":{"printerUri":"` + office + `","duplex":"two-sided-short-edge","copies":3.0,"isColor":true,"mediaSource":"tray-1","driverOptions":{"pageSize":{"attribute":"PageSize","value":"A4","widthMM":999,"heightMM":999},"mediaType":{"attribute":"MediaType","value":"Glossy"},"quality":{"attribute":"Ink","value":"Photo"}}}}`, ownerSession},
		{`{"name":"A4 双面","settings":{"printerUri":"` + backup + `","copies":7}}`, otherSession},
		{`{"name":"旧预置","settings":{"copies":1e999,"duplex":"bad","isColor":"false","pageRange":"5","printer":"ignored","mediaSource":"tray-1"}}`, ownerSession},
		{`{"name":"旧驱动","settings":{"printerUri":"` + office + `","driverOptions":{"quality":{"attribute":"Ink","value":"removed"}}}}`, ownerSession},
	} {
		rec := printPresetRequest(t, http.MethodPost, "/print-presets", tc.body, tc.user)
		if rec.Code != http.StatusOK {
			t.Fatalf("create preset: %d %s", rec.Code, rec.Body)
		}
	}

	router := mux.NewRouter()
	router.Use(middleware.APIKeyAuth(s), middleware.RequireSession, middleware.ValidateCSRF)
	router.HandleFunc("/api/print", printHandler).Methods(http.MethodPost)
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 10, 10))); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		fields      map[string]string
		from        auth.Session
		wantStatus  int
		wantPath    string
		wantOptions map[string]string
	}{
		{"API key and saved queue", map[string]string{"preset_name": " A4 双面 "}, auth.Session{}, 200, "/printers/office", map[string]string{
			"copies": "3", "sides": "two-sided-short-edge", "print-color-mode": "color", "media-source": "tray-1",
			"PageSize": "A4", "MediaType": "Glossy", "Ink": "Photo",
		}},
		{"explicit options", map[string]string{"preset_name": "A4 双面", "copies": "2", "color": "false", "duplex": "false", "paper_size": "A5", "paper_type": "auto"}, ownerSession, 200, "/printers/office", map[string]string{
			"copies": "2", "sides": "one-sided", "print-color-mode": "monochrome", "media": "iso_a5_148x210mm",
			"PageSize": "", "MediaType": "", "Ink": "Photo",
		}},
		{"switch queue", map[string]string{"preset_name": "A4 双面", "printer": backup}, ownerSession, 200, "/printers/backup", map[string]string{
			"copies": "3", "sides": "two-sided-short-edge", "media-source": "", "PageSize": "", "MediaType": "", "Ink": "",
		}},
		{"replace driver choices", map[string]string{"preset_name": "旧驱动", "driver_options": "{}"}, ownerSession, 200, "/printers/office", map[string]string{"Ink": ""}},
		{"stale driver choice", map[string]string{"preset_name": "旧驱动"}, ownerSession, 400, "", nil},
		{"same name in another account", map[string]string{"preset_name": "A4 双面"}, otherSession, 200, "/printers/backup", map[string]string{"copies": "7"}},
		{"another account's preset", map[string]string{"preset_name": "旧预置", "printer": backup}, otherSession, 404, "", nil},
		{"guest", map[string]string{"preset_name": "A4 双面", "printer": backup}, auth.Session{UserID: owner.ID, Username: guestUsername}, 403, "", nil},
		{"blank name", map[string]string{"preset_name": "  ", "printer": backup}, ownerSession, 400, "", nil},
		{"older preset with no printer", map[string]string{"preset_name": "旧预置"}, ownerSession, 400, "", nil},
		{"older preset with explicit printer", map[string]string{"preset_name": "旧预置", "printer": backup}, ownerSession, 200, "/printers/backup", map[string]string{
			"copies": "1", "sides": "one-sided", "print-color-mode": "color", "media-source": "", "page-ranges": "",
		}},
		{"without preset", map[string]string{"printer": backup}, ownerSession, 200, "/printers/backup", map[string]string{"print-color-mode": "monochrome", "sides": "one-sided"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := photoUploadRequest(t, "/api/print", "file", photo.Bytes(), 1, tc.fields)
			if tc.from.UserID == 0 {
				req.Header.Set("Authorization", "Bearer "+apiKey)
			} else {
				req = req.WithContext(auth.WithSession(req.Context(), tc.from))
				req.AddCookie(&http.Cookie{Name: "csrf_token", Value: "test"})
				req.Header.Set("X-CSRF-Token", "test")
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status=%d, want %d: %s", rec.Code, tc.wantStatus, rec.Body)
			}
			select {
			case got := <-submitted:
				if got.path != tc.wantPath {
					t.Errorf("submitted to %q, want %q", got.path, tc.wantPath)
				}
				for key, want := range tc.wantOptions {
					if got.params[key] != want {
						t.Errorf("IPP %s=%q, want %q", key, got.params[key], want)
					}
				}
			default:
				if tc.wantPath != "" {
					t.Error("no IPP job submitted")
				}
			}
		})
	}
	if err := s.WithTx(ctx, true, func(tx *sql.Tx) error {
		records, err := store.ListPrintRecords(ctx, tx, store.PrintFilter{Username: owner.Username})
		if err != nil {
			return err
		}
		for _, rec := range records {
			if rec.PrinterURI == office && rec.Copies == 3 && rec.Sides == "two-sided-short-edge" {
				if rec.DriverOptions.PageSize == nil || rec.DriverOptions.PageSize.WidthMM < 209 || rec.DriverOptions.PageSize.WidthMM > 211 {
					t.Errorf("history did not preserve resolved driver dimensions: %+v", rec.DriverOptions.PageSize)
				}
				return nil
			}
		}
		t.Error("history did not preserve effective preset settings")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPrintPresetPhotoAndPageOptions(t *testing.T) {
	var settings map[string]any
	decoder := json.NewDecoder(strings.NewReader(`{
		"printScaling":"custom","scalePercent":125,"orientation":"auto","watermarkText":"Proof","mirror":true,
		"invert":true,"compressImages":true,"photoDateWatermark":true,"allowFontFallback":true,
		"numberUp":4,"numberUpLayout":"rltb","pageBorder":"single","pageSet":"even-reverse"
	}`))
	decoder.UseNumber()
	if err := decoder.Decode(&settings); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"watermark_text": {""}, "mirror": {"false"}, "page_set": {"all"}}
	mergePrintPresetOptions(form, settings)
	for key, want := range map[string]string{
		"print_scaling": "125", "orientation": "auto", "watermark_text": "", "mirror": "false", "page_set": "all",
		"invert": "true", "compress_images": "true", "photo_date_watermark": "true", "allow_font_fallback": "true",
		"number_up": "4", "number_up_layout": "rltb", "page_border": "single",
	} {
		if got := form.Get(key); got != want {
			t.Errorf("%s=%q, want %q", key, got, want)
		}
	}
}
