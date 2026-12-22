package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"cups-web/internal/auth"
	"cups-web/internal/store"
	"github.com/gorilla/mux"
)

// 端到端(handler 层):走真实路由 + 假 scanimage,验证平板逐页确认的完整 HTTP 链路:
// 提交 → 轮询 awaiting → next → finish → 下载,以及 token 幂等、设备互斥。
func TestManualScanHTTPEndToEnd(t *testing.T) {
	requireNativeDocumentPreparation(t)
	fake := newFakeScanTools(t)

	// 建 store + 注入 session。
	s, user := scheduledTestStore(t)
	prevStore := appStore
	appStore = s
	t.Cleanup(func() { appStore = prevStore })

	// scanDir 指向临时目录。
	prevScanDir := scanDir
	testScanDir := filepath.Join(fake.dir, "scans")
	os.MkdirAll(testScanDir, 0755)
	scanDir = testScanDir
	t.Cleanup(func() { scanDir = prevScanDir })
	// 禁用设备发现缓存(包级变量,直接替换为 TTL=0),确保假 -L 生效。
	prevCache := defaultScanDeviceCache
	defaultScanDeviceCache = &scanDeviceCache{ttl: 0}
	t.Cleanup(func() { defaultScanDeviceCache = prevCache })

	// 构造只挂扫描路由的 router(不走 session 中间件,用 auth.WithSession 注入)。
	r := mux.NewRouter()
	r.HandleFunc("/api/scan/jobs", scanCreateJobHandler).Methods("POST")
	r.HandleFunc("/api/scan/jobs/{id:[A-Za-z0-9]+}", scanGetJobHandler).Methods("GET")
	r.HandleFunc("/api/scan/jobs/{id:[A-Za-z0-9]+}/continue", scanContinueJobHandler).Methods("POST")
	r.HandleFunc("/api/scan/jobs/{id:[A-Za-z0-9]+}/pages/{n:[0-9]+}/preview", scanPagePreviewHandler).Methods("GET")
	r.HandleFunc("/api/scan/records/{id:[0-9]+}/file", scanDownloadHandler).Methods("GET")

	sess := auth.Session{UserID: user.ID, Username: user.Username, Role: user.Role}
	do := func(method, path, body string) (int, []byte) {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(auth.WithSession(req.Context(), sess))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}

	// 1. 提交平板逐页确认(manual=true, source=Flatbed)。
	code, data := do("POST", "/api/scan/jobs", `{"device":"fake:flatbed","mode":"Color","resolution":"200","source":"Flatbed","format":"pdf","manual":true}`)
	if code != http.StatusAccepted {
		t.Fatalf("提交应 202, 得 %d: %s", code, data)
	}
	var created struct {
		JobID    string `json:"jobId"`
		RecordID int64  `json:"recordId"`
		Token    string `json:"token"`
		Manual   bool   `json:"manual"`
	}
	json.Unmarshal(data, &created)
	if !created.Manual || created.JobID == "" || created.Token == "" {
		t.Fatalf("应走逐页确认且返回 token: %s", data)
	}

	// 2. 轮询到 awaiting_page。
	jobPath := "/api/scan/jobs/" + created.JobID
	var view struct {
		Status    string `json:"status"`
		Token     string `json:"token"`
		PageCount int    `json:"pageCount"`
	}
	waitHTTP(t, do, jobPath, "awaiting_page", &view)
	if view.Token == "" || view.PageCount != 1 {
		t.Fatalf("awaiting 视图不对: %+v", view)
	}

	// 平板等待换页期间，同一设备互斥，另一台设备可完成同名任务。
	code, _ = do("POST", "/api/scan/jobs", `{"device":"fake:flatbed","mode":"Color","resolution":"200","format":"pdf"}`)
	if code != http.StatusConflict {
		t.Fatalf("busy scanner returned %d", code)
	}
	code, data = do("POST", "/api/scan/jobs", `{"device":"fake:feeder","mode":"Color","resolution":"200","source":"Automatic Document Feeder","format":"pdf","pages":3}`)
	if code != http.StatusAccepted {
		t.Fatalf("另一台设备应可扫描, 得 %d: %s", code, data)
	}
	var second struct {
		JobID    string `json:"jobId"`
		RecordID int64  `json:"recordId"`
	}
	if err := json.Unmarshal(data, &second); err != nil {
		t.Fatal(err)
	}
	secondView := view
	waitHTTP(t, do, "/api/scan/jobs/"+second.JobID, "succeeded", &secondView)

	// 3. 旧 token 发 next 应被拒(409),token 不变。
	code, _ = do("POST", jobPath+"/continue", `{"action":"next","token":"bogus"}`)
	if code != http.StatusConflict {
		t.Fatalf("错误 token 应 409, 得 %d", code)
	}

	code, data = do("GET", jobPath+"/pages/1/preview", "")
	if code != http.StatusOK || !bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Fatalf("第一页预览无效，状态 %d", code)
	}

	// 4. 用真 token 发 next → 第 2 页。
	firstToken := view.Token
	code, data = do("POST", jobPath+"/continue", `{"action":"next","token":"`+view.Token+`"}`)
	if code != http.StatusOK {
		t.Fatalf("next 应 200, 得 %d: %s", code, data)
	}
	var accepted scanJobView
	if err := json.Unmarshal(data, &accepted); err != nil || accepted.Status != scanStatusRunning || accepted.Token != "" || accepted.LeaseUntil != "" {
		t.Fatalf("接收 next 后应立即退出等待状态: %s", data)
	}
	code, _ = do("POST", jobPath+"/continue", `{"action":"next","token":"`+firstToken+`"}`)
	if code != http.StatusConflict {
		t.Fatalf("已使用的 token 应返回 409, 得 %d", code)
	}
	waitHTTP(t, do, jobPath, "awaiting_page", &view)
	if view.PageCount != 2 || view.Token == "" || view.Token == firstToken {
		t.Fatalf("next 后应 2 页, 实得 %d", view.PageCount)
	}

	// 5. finish → 合成。
	code, data = do("POST", jobPath+"/continue", `{"action":"finish","token":"`+view.Token+`"}`)
	if code != http.StatusOK {
		t.Fatalf("finish 应 200, 得 %d: %s", code, data)
	}
	if err := json.Unmarshal(data, &accepted); err != nil || accepted.Status != scanStatusFinalizing {
		t.Fatalf("接收 finish 后应立即合成: %s", data)
	}
	waitHTTP(t, do, jobPath, "succeeded", &view)

	// 完成后同一设备应能再次获取锁。
	id, acquired := tryAcquireScanDevice("fake:flatbed")
	if !acquired {
		t.Fatal("平板扫描完成后仍被占用")
	}
	releaseScanDeviceByID("fake:flatbed", id)

	// 6. 下载文件应为 PDF,且是 2 页合成产物。
	code, data = do("GET", "/api/scan/records/"+strconv.FormatInt(created.RecordID, 10)+"/file", "")
	if code != http.StatusOK || !bytes.Contains(data, []byte("%PDF")) {
		t.Fatalf("下载应返回 PDF, 得 %d: %q", code, data)
	}
	checkScannedPDF(t, data, 36, 72)

	// 6b. 实际页数应写回 scan_records,前端历史才能显示"N 页"。
	err := s.WithTx(context.Background(), true, func(tx *sql.Tx) error {
		rec, err := store.GetScanRecordByID(context.Background(), tx, created.RecordID)
		if err != nil {
			return err
		}
		if rec.StoredPath != created.JobID+".pdf" || rec.Filename == rec.StoredPath {
			t.Errorf("unexpected stored path %q for %q", rec.StoredPath, rec.Filename)
		}
		if rec.Pages != 2 {
			t.Errorf("历史页数应为 2, 实得 %d", rec.Pages)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		id     int64
		widths []float64
	}{{created.RecordID, []float64{36, 72}}, {second.RecordID, []float64{36, 72, 108}}} {
		code, data := do("GET", "/api/scan/records/"+strconv.FormatInt(tc.id, 10)+"/file", "")
		if code != http.StatusOK {
			t.Fatalf("download %d: %d", tc.id, code)
		}
		checkScannedPDF(t, data, tc.widths...)
	}
}

func waitHTTP(t *testing.T, do func(string, string, string) (int, []byte), path, want string, out *struct {
	Status    string `json:"status"`
	Token     string `json:"token"`
	PageCount int    `json:"pageCount"`
}) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		code, data := do("GET", path, "")
		if code == http.StatusOK {
			json.Unmarshal(data, out)
			if out.Status == want {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("等待状态 %q 超时, 最后 %+v", want, out)
}
