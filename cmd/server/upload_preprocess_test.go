package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cups-web/internal/store"
)

func preprocessTestStore(t *testing.T, cmd string, timeoutSec int) {
	t.Helper()
	s, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "preprocess.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.WithTx(context.Background(), false, func(tx *sql.Tx) error {
		if cmd != "" {
			if e := store.SetSettingString(context.Background(), tx, store.SettingUploadPreprocessCmd, cmd); e != nil {
				return e
			}
		}
		if timeoutSec > 0 {
			return store.SetSettingInt(context.Background(), tx, store.SettingUploadPreprocessTimeoutSec, int64(timeoutSec))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	prev := appStore
	appStore = s
	t.Cleanup(func() { appStore = prev })
}

func preprocessWriteScript(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0755); err != nil {
		t.Fatal(err)
	}
	return path
}

func preprocessInputFile(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "input.pdf")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunUploadPreprocessDisabled(t *testing.T) {
	t.Run("未配置命令", func(t *testing.T) {
		preprocessTestStore(t, "", 0)
		p := preprocessInputFile(t, t.TempDir(), "payload")
		if got := runUploadPreprocess(context.Background(), p, 30); got != preprocessDisabled {
			t.Fatalf("status=%q, want %q", got, preprocessDisabled)
		}
	})
	t.Run("读配置失败", func(t *testing.T) {
		prev := appStore
		appStore = nil
		t.Cleanup(func() { appStore = prev })
		if got := runUploadPreprocess(context.Background(), filepath.Join(t.TempDir(), "missing"), 30); got != preprocessDisabled {
			t.Fatalf("status=%q, want %q", got, preprocessDisabled)
		}
	})
	t.Run("命令行含参数串视为未配置", func(t *testing.T) {
		preprocessTestStore(t, "/bin/echo extra", 0)
		p := preprocessInputFile(t, t.TempDir(), "payload")
		if got := runUploadPreprocess(context.Background(), p, 30); got != preprocessDisabled {
			t.Fatalf("status=%q, want %q", got, preprocessDisabled)
		}
	})
}

func TestRunUploadPreprocessStatuses(t *testing.T) {
	dir := t.TempDir()
	okScript := preprocessWriteScript(t, dir, "ok.sh", "exit 0\n")
	failScript := preprocessWriteScript(t, dir, "fail.sh", "echo hook-error >&2\nexit 3\n")
	missing := filepath.Join(dir, "no-such-hook")

	cases := []struct {
		name string
		cmd  string
		want preprocessStatus
	}{
		{"命令不存在", missing, preprocessFailed},
		{"非零退出", failScript, preprocessFailed},
		{"正常退出", okScript, preprocessOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			preprocessTestStore(t, tc.cmd, 30)
			p := preprocessInputFile(t, t.TempDir(), "payload")
			if got := runUploadPreprocess(context.Background(), p, 10); got != tc.want {
				t.Fatalf("status=%q, want %q", got, tc.want)
			}
		})
	}
}

func TestRunUploadPreprocessTimeout(t *testing.T) {
	dir := t.TempDir()
	slow := preprocessWriteScript(t, dir, "slow.sh", "exec sleep 3\n")
	preprocessTestStore(t, slow, 30)
	p := preprocessInputFile(t, t.TempDir(), "payload")
	start := time.Now()
	got := runUploadPreprocess(context.Background(), p, 1)
	elapsed := time.Since(start)
	if got != preprocessTimeout {
		t.Fatalf("status=%q, want %q", got, preprocessTimeout)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("超时未被及时 kill，耗时=%s", elapsed)
	}
}

func TestRunUploadPreprocessInPlaceAndIdempotent(t *testing.T) {
	dir := t.TempDir()
	hook := preprocessWriteScript(t, dir, "replace.sh", `
set -e
tmp="$1.hook.$$"
printf 'PROCESSED' > "$tmp"
mv "$tmp" "$1"
exit 0
`)
	preprocessTestStore(t, hook, 10)
	p := preprocessInputFile(t, dir, "ORIGINAL")
	ctx := context.Background()

	res1 := runUploadPreprocessDetailed(ctx, p, 10)
	if res1.Status != preprocessOK {
		t.Fatalf("first status=%q, want %q", res1.Status, preprocessOK)
	}
	data1, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(data1) != "PROCESSED" {
		t.Fatalf("原地替换后内容=%q", data1)
	}
	if !res1.Changed {
		t.Fatal("size 变化但 Changed=false")
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() {
		t.Fatal("替换后路径不是普通文件")
	}

	res2 := runUploadPreprocessDetailed(ctx, p, 10)
	if res2.Status != preprocessOK {
		t.Fatalf("second status=%q, want %q", res2.Status, preprocessOK)
	}
	data2, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data1, data2) {
		t.Fatalf("第二次调用改变了字节: %q -> %q", data1, data2)
	}
	if res2.Changed {
		t.Fatal("第二次调用字节未变但 Changed=true")
	}

	leftovers, err := filepath.Glob(filepath.Join(dir, "*.hook.*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(leftovers) != 0 {
		t.Fatalf("临时文件残留: %v", leftovers)
	}
}

func TestRunUploadPreprocessEnvAndArgv(t *testing.T) {
	probe := filepath.Join(t.TempDir(), "probe.txt")
	hook := preprocessWriteScript(t, t.TempDir(), "inspect.sh", fmt.Sprintf(`set -e
printf 'argc=%%s\n' "$#" > %[1]q
printf 'argv1=%%s\n' "$1" >> %[1]q
printf 'stage=%%s\n' "${CUPWEB_HOOK_STAGE-<unset>}" >> %[1]q
printf 'timeout=%%s\n' "${CUPWEB_HOOK_TIMEOUT_SEC-<unset>}" >> %[1]q
printf 'secret=%%s\n' "${CUPWEB_TEST_SECRET-<unset>}" >> %[1]q
exit 0
`, probe))
	t.Setenv("CUPWEB_TEST_SECRET", "leak-me")
	preprocessTestStore(t, hook, 30)
	p := preprocessInputFile(t, t.TempDir(), "payload")
	if got := runUploadPreprocess(context.Background(), p, 5); got != preprocessOK {
		t.Fatalf("status=%q, want %q", got, preprocessOK)
	}
	data, err := os.ReadFile(probe)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	for _, want := range []string{
		"argc=1",
		"argv1=" + p,
		"stage=post_upload",
		"timeout=5",
		"secret=<unset>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("钩子环境/argv 缺少 %q，实际:\n%s", want, out)
		}
	}
}

func TestParsePreprocessValue(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"精确 true", "true", true},
		{"false 不处理", "false", false},
		{"空值不处理", "", false},
		{"大写不处理", "TRUE", false},
		{"编号不处理", "1", false},
		{"逗号列表不处理", "1,2,3", false},
		{"前导空格不处理", " true", false},
		{"尾随空格不处理", "true ", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parsePreprocessValue(tc.in); got != tc.want {
				t.Errorf("parsePreprocessValue(%q)=%v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestParsePreprocessTimeout(t *testing.T) {
	cases := []struct {
		name       string
		raw        string
		settingMax int
		remaining  int
		want       int
	}{
		{"缺省用默认30", "", 30, 60, 30},
		{"正常解析", "45", 60, 60, 45},
		{"零夹到1", "0", 60, 60, 1},
		{"负数夹到1", "-5", 60, 60, 1},
		{"超上限夹到60", "120", 60, 60, 60},
		{"不超设置键上限", "45", 20, 60, 20},
		{"不超剩余预算", "45", 60, 10, 10},
		{"非法字符串回落默认", "abc", 60, 60, 30},
		{"缺省且设置上限更低", "", 15, 60, 15},
		{"剩余预算非法时忽略", "45", 60, 0, 45},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parsePreprocessTimeout(tc.raw, tc.settingMax, tc.remaining); got != tc.want {
				t.Errorf("parsePreprocessTimeout(%q,%d,%d)=%d, want %d", tc.raw, tc.settingMax, tc.remaining, got, tc.want)
			}
		})
	}
}

func TestSummarizeStderrTruncatesRunes(t *testing.T) {
	long := strings.Repeat("中", maxPreprocessStderrRunes+10)
	got := summarizeStderr(long)
	if n := len([]rune(got)); n != maxPreprocessStderrRunes+1 {
		t.Errorf("截断后 rune 数=%d, want %d", n, maxPreprocessStderrRunes+1)
	}
}

func TestPreprocessPDFStatus(t *testing.T) {
	requireNativeDocumentPreparation(t)
	dir := t.TempDir()
	marker := filepath.Join(dir, "invoked")
	cmd := preprocessWriteScript(t, dir, "observe", "echo invoked >> \""+marker+"\"\n")
	preprocessTestStore(t, cmd, 10)
	data := twoPagePDF(t)
	for _, tc := range []struct{ name, key, value string }{
		{"plain", "", ""}, {"scale", "scale_percent", "80"},
		{"reverse", "reverse_even", "true"}, {"watermark", "watermark_text", "review"},
		{"repair", "normalize", "true"}, {"preview", "page", "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, handler := "/api/convert", convertHandler
			if tc.name == "preview" {
				path, handler = "/api/preview-page", previewPageHandler
			}
			fields := map[string]string{"preprocess": "true", "allow_font_fallback": "true"}
			if tc.key != "" {
				fields[tc.key] = tc.value
			}
			request := photoUploadRequest(t, path, "file", data, 1, fields)
			response := httptest.NewRecorder()
			handler(response, request)
			if response.Code != http.StatusOK || response.Result().Header.Get("X-Preprocess-Status") != "ok" {
				t.Fatalf("status=%d, headers=%v", response.Code, response.Header())
			}
			if content, err := os.ReadFile(marker); err != nil || string(content) != "invoked\n" {
				t.Fatalf("expected one call, got %q (%v)", content, err)
			}
			if err := os.Remove(marker); err != nil {
				t.Fatal(err)
			}
		})
	}
	plain := photoUploadRequest(t, "/api/convert", "file", data, 1, nil)
	rec := httptest.NewRecorder()
	convertHandler(rec, plain)
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), data) || rec.Header().Get("X-Preprocess-Status") != "" {
		t.Fatal("ordinary PDF upload must pass through without a preprocessing status")
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("preprocessing requires an explicit request")
	}
}

func TestPreprocessDeploymentAvailability(t *testing.T) {
	dir := t.TempDir()
	cmd := preprocessWriteScript(t, dir, "configured", "exit 0\n")
	preprocessTestStore(t, cmd, 10)
	rec := httptest.NewRecorder()
	publicSettingsHandler(rec, httptest.NewRequest("GET", "/api/public-settings", nil))
	var settings struct {
		Available bool `json:"preprocessAvailable"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &settings); err != nil || settings.Available == webLite || strings.Contains(rec.Body.String(), cmd) {
		t.Fatalf("public settings=%s, err=%v", rec.Body.String(), err)
	}
	if !webLite {
		return
	}
	req := photoUploadRequest(t, "/api/print", "file", twoPagePDF(t), 1, map[string]string{"preprocess": "true"})
	print := httptest.NewRecorder()
	printHandler(print, req)
	if print.Code != http.StatusUnprocessableEntity {
		t.Fatalf("Lite should reject server preprocessing, got %d", print.Code)
	}
	update := httptest.NewRecorder()
	adminUpdateSettingsHandler(update, httptest.NewRequest("PUT", "/api/admin/settings", strings.NewReader(`{"uploadPreprocessCmd":""}`)))
	if update.Code != http.StatusNotImplemented {
		t.Fatalf("Lite must preserve the full deployment's script settings, got %d", update.Code)
	}
}
