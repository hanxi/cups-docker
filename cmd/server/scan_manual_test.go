package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIsAdfSource(t *testing.T) {
	cases := map[string]bool{
		"ADF":        true,
		"adf":        true,
		" ADF ":      true,
		"ADF Duplex": true,
		"Feeder":     true,
		"Flatbed":    false,
		"":           false,
		"Plate":      false,
	}
	for in, want := range cases {
		if got := isAdfSource(in); got != want {
			t.Errorf("isAdfSource(%q)=%v want %v", in, got, want)
		}
	}
}

// 起一个 goroutine 跑逐页流水线,主线程按步骤发 next/rescan/finish 指令。
// 验证:页序、rescan 覆盖、finish 合成、确认态、临时目录清理。
func TestManualScanPipelineNextRescanFinish(t *testing.T) {
	requireNativeDocumentPreparation(t)
	f := newFakeScanTools(t)
	f.setOptions(t, "  --mode Color|Gray [Color]\n") // 不报 pdf,但逐页路径不依赖能力探测
	out := filepath.Join(f.dir, "manual.pdf")

	job := &scanJob{
		id:          "job123",
		logBuf:      &scanBuffer{},
		status:      scanStatusRunning,
		manualPages: true,
		token:       "init",
		confirmCh:   make(chan string, 1),
	}

	type result struct {
		size int64
		err  error
	}
	doneCh := make(chan result, 1)
	go func() {
		size, err := runManualScanPipeline(context.Background(), job, "dev", "Color", 200, "Flatbed", 3, out)
		doneCh <- result{size, err}
	}()

	// 等第一页进入 awaiting。
	waitStatus(t, job, scanStatusAwaiting)

	// 第 1 页 token 应非空,且租约已设。
	if job.token == "" || job.token == "init" {
		t.Fatalf("进入 awaiting 应刷新 token: %q", job.token)
	}
	if job.leaseUntil.IsZero() {
		t.Fatal("进入 awaiting 应设置租约")
	}

	// next → 第 2 页。
	sendCmd(t, job, "next")
	waitStatus(t, job, scanStatusAwaiting)

	// rescan → 覆盖第 2 页(仍应继续)。
	sendCmd(t, job, "rescan")
	waitStatus(t, job, scanStatusAwaiting)

	// finish → 合成。
	sendCmd(t, job, "finish")

	select {
	case res := <-doneCh:
		if res.err != nil {
			t.Fatal(res.err)
		}
		data, _ := os.ReadFile(out)
		if res.size != int64(len(data)) {
			t.Fatalf("size=%d data=%q", res.size, data)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("流水线未在 10s 内完成")
	}

	// 校验:第1页 + next 到第2页 + rescan 覆盖第2页 = 共 3 次 scanimage(--format=png)。
	// pages=3 是软上限,finish 时已扫 2 页就合成 2 页。
	calls := f.calls(t)
	if n := strings.Count(calls, "--format=png"); n != 3 {
		t.Fatalf("应扫 3 次(第1页+next第2页+rescan第2页), 实得 %d: %s", n, calls)
	}
	// 第 2 页被第三次采集的图像替换。
	checkScannedPDF(t, mustRead(t, out), 36, 108)
	// 临时目录已清理。
	if _, err := os.Stat(job.pageDir); !os.IsNotExist(err) {
		t.Fatalf("临时目录没清掉: %s", job.pageDir)
	}
}

// 旧 token 发指令应被拒(handler 层逻辑由 token 换新保证;这里验证流水线不接受过期指令的入口约束)。
func TestManualScanAwaitingFields(t *testing.T) {
	requireNativeDocumentPreparation(t)
	f := newFakeScanTools(t)
	f.setOptions(t, "  --mode Color|Gray [Color]\n")
	out := filepath.Join(f.dir, "one.pdf")
	job := &scanJob{
		id: "job456", logBuf: &scanBuffer{}, status: scanStatusRunning,
		manualPages: true, token: "init", confirmCh: make(chan string, 1),
	}
	done := make(chan error, 1)
	go func() {
		_, err := runManualScanPipeline(t.Context(), job, "dev", "Color", 200, "Flatbed", 1, out)
		done <- err
	}()
	waitStatus(t, job, scanStatusAwaiting)

	scanJobsMu.Lock()
	view := job.viewLocked()
	scanJobsMu.Unlock()
	if !view.ManualPages || view.Token == "" || view.PageCount != 1 || view.LeaseUntil == "" {
		t.Fatalf("任务视图缺逐页字段: %+v", view)
	}
	// 清理:发 finish 让流水线退出。
	sendCmd(t, job, "finish")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// 设备互斥:同一设备只允许一个活动任务,第二个占位失败。
func TestDeviceMutexAcquireRelease(t *testing.T) {
	dev := "dev-mutex-" + t.Name()
	id1, ok := tryAcquireScanDevice(dev)
	if !ok {
		t.Fatal("首次占位应成功")
	}
	if _, ok := tryAcquireScanDevice(dev); ok {
		t.Fatal("同一设备第二次占位应失败")
	}
	releaseScanDeviceByID(dev, id1)
	id2, ok := tryAcquireScanDevice(dev)
	if !ok {
		t.Fatal("释放后应可再次占位")
	}
	releaseScanDeviceByID(dev, id2)
}

// 租约过期:awaiting 且 lease 已过期的任务被自动取消。
func TestExpireAwaitingJobs(t *testing.T) {
	scanJobsMu.Lock()
	job := &scanJob{
		id: "expire-" + t.Name(), device: "dev-expire", status: scanStatusAwaiting,
		leaseUntil: time.Now().Add(-time.Minute), pageDir: t.TempDir(),
	}
	scanJobs[job.id] = job
	scanDeviceLocks[job.device] = job.id
	scanJobsMu.Unlock()

	expireAwaitingJobs(time.Now())

	scanJobsMu.Lock()
	got := job.status
	lockGone := scanDeviceLocks[job.device] != job.id
	scanJobsMu.Unlock()
	if got != scanStatusCancelled {
		t.Fatalf("过期任务应被取消, 实得 %q", got)
	}
	if !lockGone {
		t.Fatal("过期任务应释放设备锁")
	}
	// 清理测试残留
	scanJobsMu.Lock()
	delete(scanJobs, job.id)
	scanJobsMu.Unlock()
}

func waitStatus(t *testing.T, job *scanJob, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		scanJobsMu.Lock()
		got := job.status
		scanJobsMu.Unlock()
		if got == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	scanJobsMu.Lock()
	defer scanJobsMu.Unlock()
	t.Fatalf("等待状态 %q 超时,当前 %q", want, job.status)
}

func sendCmd(t *testing.T, job *scanJob, action string) {
	t.Helper()
	scanJobsMu.Lock()
	defer scanJobsMu.Unlock()
	if !job.continueLocked(action) {
		t.Fatalf("指令 %q 被拒，当前状态 %q", action, job.status)
	}
}

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestManualScanLimitKeepsPagesAvailableForFinish(t *testing.T) {
	job := &scanJob{
		status: scanStatusAwaiting, pageCount: maxScanPages, token: "current",
		confirmCh: make(chan string, 1),
	}
	scanJobsMu.Lock()
	defer scanJobsMu.Unlock()
	if job.continueLocked("next") || job.status != scanStatusAwaiting || job.token != "current" {
		t.Fatal("达到页数上限后应保留当前任务和令牌")
	}
	if !job.continueLocked("finish") || job.status != scanStatusFinalizing || job.token != "" {
		t.Fatal("达到页数上限后仍应允许合成")
	}
	if job.continueLocked("finish") {
		t.Fatal("不能重复合成")
	}
}

func TestCancelManualScanWhileWaiting(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	job := &scanJob{
		id: t.Name(), status: scanStatusAwaiting, token: "current",
		leaseUntil: time.Now().Add(scanAwaitLease), cancel: cancel,
	}
	scanJobsMu.Lock()
	scanJobs[job.id] = job
	scanJobsMu.Unlock()
	if !cancelScanJob(job.id) {
		t.Error("等待换纸时应允许取消")
	}
	scanJobsMu.Lock()
	defer scanJobsMu.Unlock()
	delete(scanJobs, job.id)
	if ctx.Err() == nil || job.status != scanStatusCancelled || job.token != "" || !job.leaseUntil.IsZero() {
		t.Fatal("取消后应停止流水线、清除令牌和租约")
	}
}
