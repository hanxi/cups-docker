package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// normalizePDFResult describes a repaired PDF and its cleanup function.
type normalizePDFResult struct {
	OutputPath string
	Cleanup    func()
	Method     string
}

func normalizePDF(ctx context.Context, inputPath string) (*normalizePDFResult, error) {
	return normalizePDFWithPreference(ctx, inputPath, false)
}

func normalizePDFWithPreference(ctx context.Context, inputPath string, allowFontFallback bool) (*normalizePDFResult, error) {
	if _, err := os.Stat(inputPath); err != nil {
		return nil, fmt.Errorf("normalizePDF: stat input: %w", err)
	}
	nctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "repair-pdf-")
	if err != nil {
		return nil, err
	}
	out := filepath.Join(dir, "output.pdf")
	if err := repairPDFWithGo(nctx, inputPath, out, allowFontFallback); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("Go PDF repair: %w", err)
	}
	return &normalizePDFResult{
		Method: "go", OutputPath: out, Cleanup: func() { _ = os.RemoveAll(dir) },
	}, nil
}

// fileHasPDFHeader checks whether the file begins with a PDF header.
func fileHasPDFHeader(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 8)
	n, _ := f.Read(buf)
	if n < 5 {
		return false
	}
	return strings.HasPrefix(string(buf[:n]), "%PDF-")
}

// diagnosePDF 对 PDF 做一次轻量诊断（仅日志），发现可能导致打印乱码的特征时输出警告。
// 不 panic、不返回 error；任何异常都被吞掉，保证主流程可用。
func diagnosePDF(path string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[pdf-diag] panic recovered: %v", r)
		}
	}()

	f, err := os.Open(path)
	if err != nil {
		log.Printf("[pdf-diag] open failed: %v", err)
		return
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		log.Printf("[pdf-diag] stat failed: %v", err)
		return
	}

	// 读 header（前 1KB）与 tail（后 8KB）即可覆盖版本号 / linearization / 外部 CMap 标志
	headBuf := make([]byte, 1024)
	hn, _ := f.ReadAt(headBuf, 0)
	head := string(headBuf[:hn])

	tailSize := int64(8192)
	if st.Size() < tailSize {
		tailSize = st.Size()
	}
	tailBuf := make([]byte, tailSize)
	_, _ = f.ReadAt(tailBuf, st.Size()-tailSize)
	tail := string(tailBuf)

	// 版本号
	version := "unknown"
	if m := regexp.MustCompile(`%PDF-(\d+\.\d+)`).FindStringSubmatch(head); len(m) == 2 {
		version = m[1]
	}

	linearized := strings.Contains(head, "/Linearized")

	// 粗略嗅探全文里的可疑 CMap / 未嵌入字体。scanner 只读前 512KB，避免在超大 PDF 上过度开销。
	suspiciousEncodings := map[string]bool{}
	if _, err := f.Seek(0, 0); err == nil {
		lr := &boundedReader{r: f, remaining: 512 * 1024}
		scanner := bufio.NewScanner(lr)
		scanner.Buffer(make([]byte, 0, 64*1024), 256*1024)
		patterns := []string{"UniGB-UCS2-H", "UniCNS-UCS2-H", "UniJIS-UCS2-H", "UniKS-UCS2-H", "GBK-EUC-H", "GB-EUC-H"}
		for scanner.Scan() {
			line := scanner.Text()
			for _, p := range patterns {
				if strings.Contains(line, p) {
					suspiciousEncodings[p] = true
				}
			}
		}
	}

	enc := make([]string, 0, len(suspiciousEncodings))
	for k := range suspiciousEncodings {
		enc = append(enc, k)
	}

	log.Printf("[pdf-diag] path=%s size=%d version=%s linearized=%v suspiciousCMaps=%v tailOK=%v",
		filepath.Base(path), st.Size(), version, linearized, enc, strings.Contains(tail, "%%EOF"))
}

// boundedReader 限制从底层 Reader 读取的最大字节数，避免 diagnosePDF 在超大文件上耗时过长。
type boundedReader struct {
	r         interface{ Read(p []byte) (int, error) }
	remaining int64
}

func (b *boundedReader) Read(p []byte) (int, error) {
	if b.remaining <= 0 {
		return 0, fmt.Errorf("EOF-bounded")
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.r.Read(p)
	b.remaining -= int64(n)
	return n, err
}
