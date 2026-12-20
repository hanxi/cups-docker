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

// 用假 scanimage / img2pdf 验证 PDF 分支按 -A 报告的能力分流，不连真机。
func TestRunScanPipelineNativePDF(t *testing.T) {
	dir := t.TempDir()
	optFile := filepath.Join(dir, "options.txt")
	callLog := filepath.Join(dir, "calls.txt")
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
printf '%%PDF-1.4 native' > "$out"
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
printf '%%PDF-1.4 fallback' > "$out"
`)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("OPT_FILE", optFile)
	t.Setenv("CALL_LOG", callLog)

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

	// 后端自报支持 pdf：一次调用直出，不碰 img2pdf。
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
	if strings.Contains(string(calls), "img2pdf") {
		t.Fatal("native 路径不该调 img2pdf: " + string(calls))
	}

	// 后端不报 format：回退 PNG → img2pdf，行为保持既有。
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
	if err != nil || size2 != int64(len(data2)) || !strings.Contains(string(data2), "fallback") {
		t.Fatalf("回退产物不对: size=%d data=%q err=%v", size2, data2, err)
	}
	calls2, _ := os.ReadFile(callLog)
	if !strings.Contains(string(calls2), "img2pdf") || !strings.Contains(logBuf2.String(), "$ img2pdf") {
		t.Fatal("没走 img2pdf 回退: " + string(calls2) + logBuf2.String())
	}
	if _, err := os.Stat(out2 + ".tmp.png"); !os.IsNotExist(err) {
		t.Fatal("临时 PNG 没清掉")
	}
}
