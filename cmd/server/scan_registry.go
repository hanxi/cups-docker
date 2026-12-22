package main

import (
	"bytes"
	"context"
	"database/sql"
	"log"
	"os"
	"sync"
	"time"

	"cups-web/internal/store"
)

// ── 扫描任务(issue #111) ─────────────────────────────────────────────────
//
// 与 driverJob 类似但独立管理:
//   - 允许并发(scanimage 不共享 apt/dpkg 全局锁,同一台扫描仪 SANE 后端会自行串行)
//   - 产物落 scanDir 磁盘,记录写 scan_records 表,前端可查历史
//   - 任务态(running/succeeded/failed/cancelled)保留在内存,过期后清理
//     内存态过期不删磁盘和数据库记录——那属于用户可见资产,由维护清理策略统一处理

const (
	scanJobRetention = time.Hour
	scanJobTimeout   = 5 * time.Minute

	// 逐页扫描每多一页给一份预算,避免 N 次子进程共用单页的 5min 总超时。
	scanPageTimeoutAllowance = time.Minute
	maxScanJobTimeout        = 30 * time.Minute

	scanStatusRunning    = "running"
	scanStatusAwaiting   = "awaiting_page" // 平板逐页:一页已落盘,等用户确认换纸
	scanStatusFinalizing = "finalizing"    // 平板逐页:用户点完成,异步合成中
	scanStatusSucceeded  = "succeeded"
	scanStatusFailed     = "failed"
	scanStatusCancelled  = "cancelled"

	// 平板逐页等待确认的租约:超时自动取消并清理临时页。
	scanAwaitLease      = 15 * time.Minute
	scanAwaitSweepEvery = time.Minute
)

// scanBuffer 加锁封装,后台 goroutine 写入 stderr、handler 并发读取实时日志。
type scanBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *scanBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *scanBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// scanJob 的字段全部小写,访问统一由 scanJobsMu 保护;
// 对外序列化时先在锁内快照成 scanJobView,避免 JSON 编码读到撕裂状态。
type scanJob struct {
	id         string
	recordID   int64
	userID     int64
	device     string
	mode       string
	resolution int
	source     string
	format     string
	outputPath string
	filename   string
	status     string
	errMsg     string
	sizeBytes  int64
	pagesDone  int
	pagesTotal int
	reqPages   int // 请求页数(DB 落库用;逐页成功时以 pageCount 覆盖)
	startedAt  time.Time
	finishedAt time.Time
	logBuf     *scanBuffer
	cancel     context.CancelFunc

	// 平板逐页确认(B 方案)专属字段。
	manualPages bool        // 是否走逐页确认路径
	token       string      // 幂等 token:每次状态转换换新,重复提交被拒
	leaseUntil  time.Time   // awaiting_page 的租约到期时间
	pageDir     string      // 临时页目录 scanDir/.tmp-<jobId>
	pageCount   int         // 已成功落盘的页数
	confirmCh   chan string // 接收 next/rescan/finish 指令
}

// 在 scanJobsMu 内一次性接收指令、消耗 token 并切换状态。
// confirmCh 只有一个缓冲位，流水线进入下一次等待前必须先读走本次指令。
func (j *scanJob) continueLocked(action string) bool {
	if j.status != scanStatusAwaiting || (action == "next" && j.pageCount >= maxScanPages) {
		return false
	}
	select {
	case j.confirmCh <- action:
		j.status = scanStatusRunning
		if action == "finish" {
			j.status = scanStatusFinalizing
		}
		j.token = ""
		j.leaseUntil = time.Time{}
		return true
	default:
		return false
	}
}

type scanJobView struct {
	ID          string `json:"id"`
	RecordID    int64  `json:"recordId,omitempty"`
	UserID      int64  `json:"-"` // 仅用于 handler 权限检查,不出前端
	Device      string `json:"device"`
	Mode        string `json:"mode"`
	Resolution  int    `json:"resolution"`
	Source      string `json:"source,omitempty"`
	Format      string `json:"format"`
	Filename    string `json:"filename"`
	Status      string `json:"status"`
	Log         string `json:"log,omitempty"`
	Error       string `json:"error,omitempty"`
	SizeBytes   int64  `json:"sizeBytes,omitempty"`
	PagesDone   int    `json:"pagesDone,omitempty"`
	PagesTotal  int    `json:"pagesTotal,omitempty"`
	ManualPages bool   `json:"manualPages,omitempty"`
	Token       string `json:"token,omitempty"`
	LeaseUntil  string `json:"leaseUntil,omitempty"`
	PageCount   int    `json:"pageCount,omitempty"`
	StartedAt   string `json:"startedAt"`
	FinishedAt  string `json:"finishedAt,omitempty"`
}

var (
	scanJobsMu sync.Mutex
	scanJobs   = map[string]*scanJob{}
	scanDir    string

	// 设备互斥:同一设备同时只允许一个活动任务。key=device,value=jobID。
	scanDeviceLocks = map[string]string{}
)

// viewLocked 必须在持有 scanJobsMu 时调用。
func (j *scanJob) viewLocked() *scanJobView {
	v := &scanJobView{
		ID:          j.id,
		RecordID:    j.recordID,
		UserID:      j.userID,
		Device:      j.device,
		Mode:        j.mode,
		Resolution:  j.resolution,
		Source:      j.source,
		Format:      j.format,
		Filename:    j.filename,
		Status:      j.status,
		Log:         j.logBuf.String(),
		Error:       j.errMsg,
		SizeBytes:   j.sizeBytes,
		PagesDone:   j.pagesDone,
		PagesTotal:  j.pagesTotal,
		ManualPages: j.manualPages,
		Token:       j.token,
		PageCount:   j.pageCount,
		StartedAt:   j.startedAt.Format(time.RFC3339),
	}
	if !j.leaseUntil.IsZero() {
		v.LeaseUntil = j.leaseUntil.UTC().Format(time.RFC3339)
	}
	if !j.finishedAt.IsZero() {
		v.FinishedAt = j.finishedAt.Format(time.RFC3339)
	}
	return v
}

// pruneScanJobsLocked 清理完成时间超过 scanJobRetention 的内存态任务(不动磁盘/DB)。
func pruneScanJobsLocked() {
	cutoff := time.Now().Add(-scanJobRetention)
	for id, j := range scanJobs {
		if j.status != scanStatusRunning && !j.finishedAt.IsZero() && j.finishedAt.Before(cutoff) {
			releaseDeviceLocked(j.device, id)
			delete(scanJobs, id)
		}
	}
}

// releaseDeviceLocked 释放设备锁,只有持锁者本人才能释放(防误删别人的锁)。
// 调用前必须持有 scanJobsMu。
func releaseDeviceLocked(device, jobID string) {
	if owner, ok := scanDeviceLocks[device]; ok && owner == jobID {
		delete(scanDeviceLocks, device)
	}
}

// acquireDeviceLocked 尝试占有设备;被占用时返回 false。调用前必须持有 scanJobsMu。
func acquireDeviceLocked(device, jobID string) bool {
	if _, busy := scanDeviceLocks[device]; busy {
		return false
	}
	scanDeviceLocks[device] = jobID
	return true
}

// tryAcquireScanDevice 在落库前占位,避免落库后发现设备忙留下脏记录。
// 返回 jobID 与是否成功;成功后必须由 registerScanJob 接手(或在失败路径 releaseScanDeviceByID)。
func tryAcquireScanDevice(device string) (string, bool) {
	scanJobsMu.Lock()
	defer scanJobsMu.Unlock()
	pruneScanJobsLocked()
	id := randomToken()
	if !acquireDeviceLocked(device, id) {
		return "", false
	}
	return id, true
}

// releaseScanDeviceByID 按 jobID 反查并释放设备锁(仅用于占位后未接手的失败路径)。
func releaseScanDeviceByID(device, jobID string) {
	scanJobsMu.Lock()
	defer scanJobsMu.Unlock()
	releaseDeviceLocked(device, jobID)
}

// registerScanJob 登记新任务并启动后台 goroutine。jobID 由 tryAcquireScanDevice 预分配。
// runFn 内实际调用 scanimage + 后处理,返回产物大小(字节)和错误。
func registerScanJob(jobID string, recordID, userID int64, device, mode string, resolution int, source, format string, pages int, outputPath, filename string,
	manualPages bool, runFn func(ctx context.Context, job *scanJob) (int64, error)) *scanJob {
	scanJobsMu.Lock()
	pruneScanJobsLocked()

	// 页数进度只对 PDF 分支有意义;png/jpeg 一次出图不报进度。
	totalPages := 0
	if format == "pdf" && !manualPages {
		// 逐页确认没有预设总页数(用户随时点完成),前端用 pageCount 显示。
		totalPages = pages
	}
	job := &scanJob{
		id:          jobID,
		recordID:    recordID,
		userID:      userID,
		device:      device,
		mode:        mode,
		resolution:  resolution,
		source:      source,
		format:      format,
		outputPath:  outputPath,
		filename:    filename,
		status:      scanStatusRunning,
		pagesTotal:  totalPages,
		reqPages:    pages,
		startedAt:   time.Now(),
		logBuf:      &scanBuffer{},
		manualPages: manualPages,
		token:       randomToken(),
		confirmCh:   make(chan string, 1),
	}
	// context.Background() 派生,避免 http.Server WriteTimeout 掐断子进程,
	// 与 driver_handlers.go 的做法保持一致。
	jobTimeout := scanJobTimeoutForPages(pages)
	if manualPages {
		jobTimeout = scanJobTimeoutForManual(pages)
	}
	ctx, cancel := context.WithTimeout(context.Background(), jobTimeout)
	job.cancel = cancel
	scanJobs[job.id] = job
	scanJobsMu.Unlock()

	go func() {
		defer cancel()
		size, runErr := runFn(ctx, job)
		finishedAt := time.Now()

		scanJobsMu.Lock()
		finalStatus, finalErr := scanStatusSucceeded, ""
		if job.status == scanStatusCancelled {
			finalStatus, finalErr = scanStatusCancelled, job.errMsg
			if finalErr == "" {
				finalErr = "任务已取消"
			}
			runErr = context.Canceled
		} else {
			// 历史记录与下载接口就绪后才向轮询方发布终态。
			job.status = scanStatusFinalizing
			if runErr != nil {
				finalStatus, finalErr = scanStatusFailed, runErr.Error()
			}
		}
		job.leaseUntil = time.Time{}
		job.token = ""
		// 逐页确认成功时,把实际扫描页数写回记录(前端历史据此显示"N 页")。
		finalPages := job.reqPages
		if job.manualPages && runErr == nil && job.pageCount > 0 {
			finalPages = job.pageCount
		}
		scanJobsMu.Unlock()

		if runErr != nil {
			log.Printf("[scan-job] %s 失败 (device=%s): %v", job.id, job.device, runErr)
			// 失败时清理磁盘产物(可能是半成品),数据库记录保留但 status=failed
			_ = os.Remove(job.outputPath)
			size = 0
		}

		// 写回数据库最终状态
		if recordID > 0 {
			finished := finishedAt.UTC().Format(time.RFC3339)
			if err := appStore.WithTx(context.Background(), false, func(tx *sql.Tx) error {
				return store.UpdateScanStatus(context.Background(), tx, recordID, finalPages, finalStatus, finalErr, size, finished)
			}); err != nil {
				log.Printf("[scan-job] %s 更新记录失败: %v", job.id, err)
			}
		}
		scanJobsMu.Lock()
		job.status, job.errMsg = finalStatus, finalErr
		job.finishedAt, job.sizeBytes = finishedAt, size
		releaseDeviceLocked(job.device, job.id)
		scanJobsMu.Unlock()
	}()

	return job
}

// findScanJob 按 id 取任务视图(锁内快照)。
func findScanJob(id string) *scanJobView {
	scanJobsMu.Lock()
	defer scanJobsMu.Unlock()
	if job, ok := scanJobs[id]; ok {
		return job.viewLocked()
	}
	return nil
}

// updateScanJobProgress 由后台 pipeline 在每页完成后调用,供轮询展示页数进度。
func updateScanJobProgress(job *scanJob, done, total int) {
	scanJobsMu.Lock()
	defer scanJobsMu.Unlock()
	job.pagesDone = done
	job.pagesTotal = total
}

// scanJobTimeoutForPages 单页维持既有 5min,逐页任务按页数放宽并封顶。
func scanJobTimeoutForPages(pages int) time.Duration {
	if pages <= 1 {
		return scanJobTimeout
	}
	d := scanJobTimeout + time.Duration(pages-1)*scanPageTimeoutAllowance
	if d > maxScanJobTimeout {
		return maxScanJobTimeout
	}
	return d
}

// scanJobTimeoutForManual 逐页确认路径的超时:覆盖换纸等待租约 + 每页扫描预算。
func scanJobTimeoutForManual(pages int) time.Duration {
	d := scanAwaitLease + time.Duration(pages)*scanPageTimeoutAllowance
	if d > maxScanJobTimeout {
		return maxScanJobTimeout
	}
	return d
}

// cancelScanJob 请求取消正在跑的任务;非 running 状态返回 false。
func cancelScanJob(id string) bool {
	scanJobsMu.Lock()
	defer scanJobsMu.Unlock()
	job, ok := scanJobs[id]
	if !ok || (job.status != scanStatusRunning && job.status != scanStatusAwaiting) {
		return false
	}
	job.status = scanStatusCancelled
	job.token = ""
	job.leaseUntil = time.Time{}
	if job.cancel != nil {
		job.cancel()
	}
	return true
}

// expireAwaitingJobs 扫描过租约的 awaiting_page 任务,自动取消并清理临时页。
// 由 startScanAwaitSweeper 每分钟调用一次。
func expireAwaitingJobs(now time.Time) {
	scanJobsMu.Lock()
	for _, j := range scanJobs {
		if j.status == scanStatusAwaiting && !j.leaseUntil.IsZero() && now.After(j.leaseUntil) {
			j.status = scanStatusCancelled
			j.token = ""
			j.errMsg = "等待换纸超时,任务已取消"
			j.leaseUntil = time.Time{}
			if j.cancel != nil {
				j.cancel()
			}
			// 直接释放设备锁,不依赖 runFn defer(它可能被 cancel 卡在别处)。
			// releaseDeviceLocked 校验 owner,与 defer 里的释放幂等。
			releaseDeviceLocked(j.device, j.id)
			log.Printf("[scan-job] %s 等待换纸超时,触发取消", j.id)
		}
	}
	scanJobsMu.Unlock()
}

// startScanAwaitSweeper 启动逐页确认租约的定时清理,与 startMaintenance 同范式。
func startScanAwaitSweeper() {
	go func() {
		for {
			expireAwaitingJobs(time.Now())
			time.Sleep(scanAwaitSweepEvery)
		}
	}()
}
