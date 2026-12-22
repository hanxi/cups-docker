package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"cups-web/internal/store"
)

// 预算边界与默认值。设置键 upload_preprocess_timeout_sec 由 admin 校验为 1–60，
// 这里再夹一次，防止绕过 admin 直接改库。
const (
	defaultPreprocessTimeoutSec   = 30
	maxPreprocessTimeoutSec       = 60
	preprocessSettingsReadTimeout = 2 * time.Second
	maxPreprocessStderrBytes      = 4096
	maxPreprocessStderrRunes      = 200
)

// preprocessStatus 是一次上传预处理的结果状态，只用于日志与响应可见性；
// 任何取值都不改变调用方的业务流水线（fail-open，继续处理当前文件）。
// ok=脚本 exit 0；failed=命令不存在/无权限/非 0 退出；timeout=超预算被 kill；
// unchanged=预留给将来钩子显式报告"未命中"（v1 不产生）；
// disabled=未配置/读配置失败/命令行含参数串。
type preprocessStatus string

const (
	preprocessOK        preprocessStatus = "ok"
	preprocessFailed    preprocessStatus = "failed"
	preprocessTimeout   preprocessStatus = "timeout"
	preprocessUnchanged preprocessStatus = "unchanged"
	preprocessDisabled  preprocessStatus = "disabled"
)

// preprocessResult 承载耗时与"是否改动"的可观测信息。字段只进日志/响应，
// 调用方不得据此分支、选文件或改变原流水线。
type preprocessResult struct {
	Status   preprocessStatus
	Duration time.Duration
	Changed  bool // 仅 size_after != size_before，不做内容比对
}

// runUploadPreprocess 是三个 handler 共用的单行入口，只返回状态。
// 若响应还需要耗时/是否改动，改用 runUploadPreprocessDetailed。
func runUploadPreprocess(ctx context.Context, absPath string, timeoutSec int) preprocessStatus {
	return runUploadPreprocessDetailed(ctx, absPath, timeoutSec).Status
}

// runUploadPreprocessDetailed 永不返回 error：所有异常只记状态与日志。
func runUploadPreprocessDetailed(ctx context.Context, absPath string, timeoutSec int) preprocessResult {
	res := preprocessResult{Status: preprocessDisabled}
	started := time.Now()

	cmdPath, settingMax, err := readPreprocessSettings(ctx)
	if err != nil {
		log.Printf("[upload-preprocess] read settings err=%v status=%s duration=%s", err, preprocessDisabled, time.Since(started))
		return res
	}
	if cmdPath == "" {
		return res
	}
	if len(strings.Fields(cmdPath)) != 1 {
		log.Printf("[upload-preprocess] invalid cmd=%q (want one absolute path) status=%s duration=%s", cmdPath, preprocessDisabled, time.Since(started))
		return res
	}

	budgetSec := timeoutSec
	if budgetSec < 1 {
		budgetSec = settingMax
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(budgetSec)*time.Second)
	defer cancel()

	sizeBefore := statPreprocessFile(absPath)
	stderr := &limitedBuffer{max: maxPreprocessStderrBytes}

	// 变参、无 shell，argv 恰好 1 个绝对路径；env 显式白名单，不继承 os.Environ()。
	cmd := exec.CommandContext(runCtx, cmdPath, absPath)
	cmd.Env = []string{
		"CUPWEB_HOOK_STAGE=post_upload",
		"CUPWEB_HOOK_TIMEOUT_SEC=" + strconv.Itoa(budgetSec),
		"PATH=" + os.Getenv("PATH"),
		"LANG=C.UTF-8",
	}
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = stderr

	runErr := cmd.Run()
	sizeAfter := statPreprocessFile(absPath)
	res.Duration = time.Since(started)
	res.Changed = sizeBefore >= 0 && sizeAfter >= 0 && sizeBefore != sizeAfter
	res.Status = preprocessOK
	if runErr != nil {
		switch {
		case errors.Is(runErr, context.DeadlineExceeded),
			errors.Is(runErr, os.ErrDeadlineExceeded),
			errors.Is(runCtx.Err(), context.DeadlineExceeded):
			res.Status = preprocessTimeout
		default:
			res.Status = preprocessFailed
		}
	}

	log.Printf("[upload-preprocess] path=%s cmd=%s status=%s err=%v duration=%s size_before=%d size_after=%d stderr=%q",
		filepath.Base(absPath), cmdPath, res.Status, runErr, res.Duration, sizeBefore, sizeAfter, summarizeStderr(stderr.String()))

	return res
}

// readPreprocessSettings 用一个短只读事务读两个设置键；读失败由调用方 fail-open。
func readPreprocessSettings(ctx context.Context) (string, int, error) {
	if appStore == nil {
		return "", 0, errors.New("appStore is nil")
	}
	readCtx, cancel := context.WithTimeout(ctx, preprocessSettingsReadTimeout)
	defer cancel()

	var cmdPath string
	var settingMax int
	err := appStore.WithTx(readCtx, true, func(tx *sql.Tx) error {
		var e error
		cmdPath, e = store.GetSettingString(readCtx, tx, store.SettingUploadPreprocessCmd, "")
		if e != nil {
			return e
		}
		raw, e := store.GetSettingInt(readCtx, tx, store.SettingUploadPreprocessTimeoutSec, defaultPreprocessTimeoutSec)
		if e != nil {
			return e
		}
		settingMax = clampInt64Timeout(raw)
		return nil
	})
	return strings.TrimSpace(cmdPath), settingMax, err
}

func clampInt64Timeout(raw int64) int {
	if raw < 1 {
		return 1
	}
	if raw > int64(maxPreprocessTimeoutSec) {
		return maxPreprocessTimeoutSec
	}
	return int(raw)
}

// clampPreprocessTimeout 把秒数夹到 [1,60]。
func clampPreprocessTimeout(sec int) int {
	if sec < 1 {
		return 1
	}
	if sec > maxPreprocessTimeoutSec {
		return maxPreprocessTimeoutSec
	}
	return sec
}

// parsePreprocessValue 只认精确字符串 "true"；其余值（含将来可能出现的编号/
// 逗号列表）一律视为本次不处理，且不报错。
func parsePreprocessValue(v string) bool {
	return v == "true"
}

// parsePreprocessTimeout 解析请求级 preprocess_timeout=<秒>。raw 为空或非法时
// 回落默认 30；结果夹到 [1,60]，且不超过 settingMax（设置键上限）与
// remainingSec（调用方剩余预算；<=0 表示调用方无额外限制）。
func parsePreprocessTimeout(raw string, settingMax int, remainingSec int) int {
	if settingMax < 1 || settingMax > maxPreprocessTimeoutSec {
		settingMax = defaultPreprocessTimeoutSec
	}
	sec := defaultPreprocessTimeoutSec
	if raw != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
			sec = n
		}
	}
	sec = clampPreprocessTimeout(sec)
	if sec > settingMax {
		sec = settingMax
	}
	if remainingSec > 0 && sec > remainingSec {
		sec = clampPreprocessTimeout(remainingSec)
	}
	return sec
}

// statPreprocessFile 返回文件字节数，仅供日志观测；路径消失/软链/非普通文件
// 只告警，不阻断流水线。
func statPreprocessFile(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		log.Printf("[upload-preprocess] warning: stat path=%s err=%v", path, err)
		return -1
	}
	if linfo, lerr := os.Lstat(path); lerr == nil {
		switch {
		case linfo.Mode()&os.ModeSymlink != 0:
			log.Printf("[upload-preprocess] warning: path is symlink path=%s", path)
		case !linfo.Mode().IsRegular():
			log.Printf("[upload-preprocess] warning: path is not a regular file path=%s mode=%s", path, linfo.Mode())
		}
	}
	return info.Size()
}

// limitedBuffer 收集子进程 stderr，但最多保留 max 字节，防止异常脚本刷屏。
type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	room := l.max - l.buf.Len()
	if room <= 0 {
		return n, nil
	}
	if n > room {
		p = p[:room]
	}
	_, _ = l.buf.Write(p)
	return n, nil
}

func (l *limitedBuffer) String() string { return l.buf.String() }

// summarizeStderr 按 rune 截断到 200 字符，避免切断中文。
func summarizeStderr(s string) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > maxPreprocessStderrRunes {
		return string(r[:maxPreprocessStderrRunes]) + "…"
	}
	return s
}
