package main

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"cups-web/internal/store"
)

// 假 scanimage / img2pdf，验证逐页调用、页序、清理和取消，不连真机。
type fakeScanTools struct {
	dir     string
	optFile string
	callLog string
}

func newFakeScanTools(t *testing.T) *fakeScanTools {
	t.Helper()
	dir := t.TempDir()
	f := &fakeScanTools{
		dir:     dir,
		optFile: filepath.Join(dir, "options.txt"),
		callLog: filepath.Join(dir, "calls.txt"),
	}
	writeFakeTool(t, filepath.Join(dir, "scanimage"), `
echo "scanimage $@" >> "$CALL_LOG"
if [ "$1" = "-A" ]; then
  cat "$OPT_FILE"
  exit 0
fi
out=""
prev=""
for a in "$@"; do
  if [ "$prev" = "-o" ]; then out="$a"; fi
  prev="$a"
done
[ -n "$out" ] || exit 1
n=$(cat "$SCAN_COUNT" 2>/dev/null || echo 0)
n=$((n+1))
echo "$n" > "$SCAN_COUNT"
if [ "$n" = "$FAIL_AT" ]; then exit 1; fi
printf 'PNG-%s' "$n" > "$out"
`)
	writeFakeTool(t, filepath.Join(dir, "img2pdf"), `
echo "img2pdf $@" >> "$CALL_LOG"
out=""
prev=""
for a in "$@"; do
  if [ "$prev" = "-o" ]; then out="$a"; fi
  prev="$a"
done
[ -n "$out" ] || exit 1
printf '%%PDF-1.4 %s' "$*" > "$out"
`)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("OPT_FILE", f.optFile)
	t.Setenv("CALL_LOG", f.callLog)
	t.Setenv("SCAN_COUNT", filepath.Join(dir, "count.txt"))
	t.Setenv("FAIL_AT", "0")
	if err := os.WriteFile(f.optFile, []byte("  --mode Color|Gray [Color]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fakeScanTools) setOptions(t *testing.T, raw string) {
	t.Helper()
	if err := os.WriteFile(f.optFile, []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
}

func (f *fakeScanTools) calls(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(f.callLog)
	if err != nil {
		return ""
	}
	return string(data)
}

func (f *fakeScanTools) failAt(t *testing.T, n int) {
	t.Helper()
	t.Setenv("FAIL_AT", strconv.Itoa(n))
}

type progressCall struct{ done, total int }

// 后端不报 format 能力时，pages=N 走多次独立调用，img2pdf 一次合成，页序按参数顺序。
func TestRunScanPipelineManualMultipage(t *testing.T) {
	f := newFakeScanTools(t)
	out := filepath.Join(f.dir, "manual.pdf")
	var got []progressCall
	logBuf := &scanBuffer{}
	size, err := runScanPipelineWithPages(context.Background(), logBuf, "dev", "Color", 200, "Flatbed", "pdf", out, 3,
		func(done, total int) { got = append(got, progressCall{done, total}) })
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil || size != int64(len(data)) {
		t.Fatalf("产物不对: size=%d data=%q err=%v", size, data, err)
	}
	// img2pdf 参数顺序就是页序。
	s := string(data)
	prev := -1
	for i := 1; i <= 3; i++ {
		at := strings.Index(s, "manual.pdf.tmp-"+strconv.Itoa(i)+".png")
		if at <= prev {
			t.Fatalf("页序不对: %s", data)
		}
		prev = at
	}
	calls := f.calls(t)
	if n := strings.Count(calls, "--format=png"); n != 3 {
		t.Fatalf("应逐页调用 3 次 scanimage, 实得 %d: %s", n, calls)
	}
	if n := strings.Count(calls, "img2pdf"); n != 1 {
		t.Fatalf("应只合成一次, 实得 %d: %s", n, calls)
	}
	for i := 1; i <= 3; i++ {
		p := filepath.Join(f.dir, "manual.pdf.tmp-"+strconv.Itoa(i)+".png")
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("临时 PNG 没清掉: %s", p)
		}
	}
	log := logBuf.String()
	for _, s := range []string{"逐页扫描第 1/3 页", "逐页扫描第 2/3 页", "逐页扫描第 3/3 页", "换好纸后继续"} {
		if !strings.Contains(log, s) {
			t.Fatalf("缺换页日志 %q: %s", s, log)
		}
	}
	want := []progressCall{{1, 3}, {2, 3}, {3, 3}}
	if len(got) != len(want) {
		t.Fatalf("进度不对: %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("进度不对: %+v", got)
		}
	}
}

// 能力探测直出分支不走循环，避免把一次连接收多页的路径拆断。
func TestRunScanPipelineNativePDFSkipsLoop(t *testing.T) {
	f := newFakeScanTools(t)
	f.setOptions(t, "  --format png|jpeg|pdf [png]\n")
	out := filepath.Join(f.dir, "native.pdf")
	var got []progressCall
	logBuf := &scanBuffer{}
	if _, err := runScanPipelineWithPages(context.Background(), logBuf, "dev", "Color", 200, "ADF", "pdf", out, 3,
		func(done, total int) { got = append(got, progressCall{done, total}) }); err != nil {
		t.Fatal(err)
	}
	calls := f.calls(t)
	if n := strings.Count(calls, "--format=pdf"); n != 1 {
		t.Fatalf("直出应只调一次, 实得 %d: %s", n, calls)
	}
	if strings.Contains(calls, "--format=png") || strings.Contains(calls, "img2pdf") {
		t.Fatal("直出分支不该走循环或 img2pdf: " + calls)
	}
	if !strings.Contains(logBuf.String(), "后端支持") {
		t.Fatal("缺直出日志: " + logBuf.String())
	}
	if len(got) != 1 || got[0] != (progressCall{1, 1}) {
		t.Fatalf("直出进度不对: %+v", got)
	}
}

// 中途失败：临时 PNG 与半成品产物都要清掉，进度停在已完成页。
func TestRunScanPipelineMultipageFailureCleanup(t *testing.T) {
	f := newFakeScanTools(t)
	f.failAt(t, 2)
	out := filepath.Join(f.dir, "failed.pdf")
	var got []progressCall
	_, err := runScanPipelineWithPages(context.Background(), &scanBuffer{}, "dev", "Color", 200, "", "pdf", out, 3,
		func(done, total int) { got = append(got, progressCall{done, total}) })
	if err == nil {
		t.Fatal("第 2 页失败应报错")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("半成品 PDF 没删")
	}
	for i := 1; i <= 3; i++ {
		p := filepath.Join(f.dir, "failed.pdf.tmp-"+strconv.Itoa(i)+".png")
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("临时 PNG 没清掉: %s", p)
		}
	}
	if len(got) != 1 || got[0] != (progressCall{1, 3}) {
		t.Fatalf("进度应停在 1/3: %+v", got)
	}
	if strings.Contains(f.calls(t), "img2pdf") {
		t.Fatal("中途失败不该调 img2pdf")
	}
}

func TestNormalizeScanPages(t *testing.T) {
	cases := []struct {
		pages, want int
		format      string
		wantErr     bool
	}{
		{0, 1, "png", false},
		{1, 1, "png", false},
		{0, 1, "pdf", false},
		{3, 3, "pdf", false},
		{maxScanPages, maxScanPages, "pdf", false},
		{-1, 0, "pdf", true},
		{maxScanPages + 1, 0, "pdf", true},
		{3, 0, "png", true},
		{3, 0, "jpeg", true},
	}
	for _, c := range cases {
		got, err := normalizeScanPages(c.pages, c.format)
		if (err != nil) != c.wantErr || (!c.wantErr && got != c.want) {
			t.Fatalf("normalizeScanPages(%d, %q) = %d, %v", c.pages, c.format, got, err)
		}
	}
}

func TestScanJobTimeoutForPages(t *testing.T) {
	if got := scanJobTimeoutForPages(1); got != 5*time.Minute {
		t.Fatalf("单页应维持 5min, 实得 %v", got)
	}
	if got := scanJobTimeoutForPages(2); got != 6*time.Minute {
		t.Fatalf("每多一页加 1min, 实得 %v", got)
	}
	if got := scanJobTimeoutForPages(maxScanPages); got != maxScanJobTimeout {
		t.Fatalf("应封顶 30min, 实得 %v", got)
	}
}

// scan_records.pages 幂等加列后，历史记录能带回请求页数。
func TestScanRecordPagesColumn(t *testing.T) {
	ctx := context.Background()
	s, err := store.Open(ctx, filepath.Join(t.TempDir(), "pages.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.DB.Exec(`INSERT INTO users
		(id, username, password_hash, role, created_at, updated_at)
		VALUES (1, 'u', 'x', 'user', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	rec := &store.ScanRecord{
		UserID: 1, Device: "dev", Mode: "Color", Resolution: 300, Format: "pdf",
		Filename: "x.pdf", StoredPath: "x.pdf", Pages: 3,
		Status: scanStatusSucceeded, CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := s.WithTx(ctx, false, func(tx *sql.Tx) error {
		_, err := store.InsertScanRecord(ctx, tx, rec)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var pages int
	if err := s.DB.QueryRow("SELECT pages FROM scan_records").Scan(&pages); err != nil {
		t.Fatal(err)
	}
	if pages != 3 {
		t.Fatalf("pages 没落库, 实得 %d", pages)
	}
	var listed []store.ScanRecord
	if err := s.WithTx(ctx, true, func(tx *sql.Tx) error {
		var err error
		listed, err = store.ListScanRecords(ctx, tx, store.ScanFilter{})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].Pages != 3 {
		t.Fatalf("查询没带回 pages: %+v", listed)
	}
}
