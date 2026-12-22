package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFakeTool(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0755); err != nil {
		t.Fatal(err)
	}
}

// 用模拟设备验证能力探测与 Go PDF 回退。
func TestRunScanPipelineNativePDF(t *testing.T) {
	f := newFakeScanTools(t)
	dir, optFile, callLog := f.dir, f.optFile, f.callLog
	opts := parseScanOptions("  --format png|jpeg|pdf [png]\n  --source ADF|Flatbed [Flatbed]\n")
	if !scanSupportsNativeFormat(opts, "pdf") || scanSupportsNativeFormat(opts, "tiff") {
		t.Fatalf("format 能力解析不对: %+v", opts["format"])
	}
	if scanSupportsNativeFormat(parseScanOptions("  --mode Color|Gray\n"), "pdf") {
		t.Fatal("没报告 format 时不应假定支持 pdf")
	}
	if scanSupportsNativeFormat(map[string]ScanOption{"format": {Type: "range"}}, "pdf") {
		t.Fatal("非枚举 format 不应假定支持 pdf")
	}

	// 后端自报支持 pdf：一次调用直出。
	if err := os.WriteFile(optFile, []byte("  --format png|jpeg|pdf [png]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "native.pdf")
	logBuf := &scanBuffer{}
	size, err := runScanPipeline(context.Background(), logBuf, "dev", "Color", 200, "ADF", "pdf", out)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil || size != int64(len(data)) || !strings.Contains(string(data), "native") {
		t.Fatalf("native 产物不对: size=%d data=%q err=%v", size, data, err)
	}
	if !strings.Contains(logBuf.String(), "--format=pdf") || !strings.Contains(logBuf.String(), "后端支持") {
		t.Fatal("没走能力探测直出: " + logBuf.String())
	}
	calls, _ := os.ReadFile(callLog)
	if strings.Contains(string(calls), "--format=png") {
		t.Fatal("直出路径不应请求 PNG: " + string(calls))
	}

	// 后端不报 format 时，通过 Go 合成 PDF。
	if webLite {
		return
	}
	if err := os.WriteFile(optFile, []byte("  --mode Color|Gray [Color]\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(callLog); err != nil {
		t.Fatal(err)
	}
	out2 := filepath.Join(dir, "fallback.pdf")
	logBuf2 := &scanBuffer{}
	size2, err := runScanPipeline(context.Background(), logBuf2, "dev", "Color", 200, "", "pdf", out2)
	if err != nil {
		t.Fatal(err)
	}
	data2, err := os.ReadFile(out2)
	if err != nil || size2 != int64(len(data2)) {
		t.Fatalf("回退产物不对: size=%d data=%q err=%v", size2, data2, err)
	}
	checkScannedPDF(t, data2, 72)
	if !strings.Contains(f.calls(t), "--format=png") {
		t.Fatal("expected PNG fallback")
	}
	if _, err := os.Stat(out2 + ".tmp-1.png"); !os.IsNotExist(err) {
		t.Fatal("临时 PNG 没清掉")
	}
}
