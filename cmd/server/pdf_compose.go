package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/png"
	"log"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
)

type composePage struct {
	pdfPath string
	pageNo  int
	imgPath string
	imgCfg  image.Config
}

func composeInvoice2Up(ctx context.Context, fileHeaders []*multipart.FileHeader) (string, func(), error) {
	if len(fileHeaders) == 0 {
		return "", nil, errors.New("no files provided")
	}

	tmpDir, err := os.MkdirTemp("", "compose-invoice-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(tmpDir) }

	pages, err := collectPages(ctx, fileHeaders, tmpDir, false)
	if err != nil {
		cleanup()
		return "", nil, err
	}
	pages = filterInvoiceSparsePages(pages, invoiceSparsePageThreshold)
	if len(pages) == 0 {
		cleanup()
		return "", nil, errors.New("no pages to compose")
	}

	outPath := filepath.Join(tmpDir, "invoice_composed.pdf")
	if err := imposeComposePages(ctx, pages, tmpDir, outPath, 210, 297, true); err != nil {
		cleanup()
		return "", nil, err
	}
	return outPath, cleanup, nil
}

func composeIdCard(ctx context.Context, fileHeaders []*multipart.FileHeader, paper string) (string, func(), error) {
	if len(fileHeaders) != 2 {
		return "", nil, errors.New("id card mode requires exactly 2 files (front and back)")
	}

	tmpDir, err := os.MkdirTemp("", "compose-idcard-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(tmpDir) }

	pages, err := collectPages(ctx, fileHeaders, tmpDir, true)
	if err != nil {
		cleanup()
		return "", nil, err
	}
	if len(pages) < 2 {
		cleanup()
		return "", nil, errors.New("failed to process id card files")
	}

	pageW, pageH := 210.0, 297.0
	if paper == "A5" {
		pageW, pageH = 148, 210
	}
	outPath := filepath.Join(tmpDir, "idcard_composed.pdf")
	if err := imposeComposePages(ctx, pages[:2], tmpDir, outPath, pageW, pageH, false); err != nil {
		cleanup()
		return "", nil, err
	}
	return outPath, cleanup, nil
}

func collectPages(ctx context.Context, fileHeaders []*multipart.FileHeader, tmpDir string, firstOnly bool) ([]composePage, error) {
	var pages []composePage

	for idx, fh := range fileHeaders {
		src, err := fh.Open()
		if err != nil {
			return nil, err
		}
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		if ext == "" {
			ext = ".bin"
		}
		localPath := filepath.Join(tmpDir, "input_"+itoa(idx)+ext)
		dst, err := os.Create(localPath)
		if err != nil {
			src.Close()
			return nil, err
		}
		if _, err := dst.ReadFrom(src); err != nil {
			dst.Close()
			src.Close()
			return nil, err
		}
		dst.Close()
		src.Close()

		kind := detectFileKind(localPath, fh.Filename)
		switch kind {
		case fileKindImage:
			finalPath, cfg, err := downscaleImageIfNeeded(localPath, tmpDir)
			if err != nil {
				return nil, err
			}
			pages = append(pages, composePage{imgPath: finalPath, imgCfg: cfg})

		case fileKindPDF:
			pdfPages, err := collectComposePDF(ctx, localPath)
			if err != nil {
				return nil, fmt.Errorf("cannot process PDF %s: %w", fh.Filename, err)
			}
			pages = appendComposePDFPages(pages, pdfPages, firstOnly)

		case fileKindOFD:
			outPath, cleanupConv, err := convertOFDToPDF(ctx, localPath)
			if err != nil {
				return nil, err
			}
			permPath := filepath.Join(tmpDir, "ofd_converted_"+itoa(idx)+".pdf")
			if copyErr := copyFile(outPath, permPath); copyErr != nil {
				cleanupConv()
				return nil, copyErr
			}
			cleanupConv()
			pdfPages, err := collectComposePDF(ctx, permPath)
			if err != nil {
				return nil, fmt.Errorf("cannot process converted PDF %s: %w", fh.Filename, err)
			}
			pages = appendComposePDFPages(pages, pdfPages, firstOnly)

		case fileKindOffice:
			outPath, cleanupConv, err := convertOfficeToPDF(ctx, localPath, fh.Filename)
			if err != nil {
				return nil, err
			}
			permPath := filepath.Join(tmpDir, "office_converted_"+itoa(idx)+".pdf")
			if copyErr := copyFile(outPath, permPath); copyErr != nil {
				cleanupConv()
				return nil, copyErr
			}
			cleanupConv()
			pdfPages, err := collectComposePDF(ctx, permPath)
			if err != nil {
				return nil, fmt.Errorf("cannot process converted PDF %s: %w", fh.Filename, err)
			}
			pages = appendComposePDFPages(pages, pdfPages, firstOnly)

		default:
			return nil, errors.New("unsupported file type: " + fh.Filename)
		}
	}

	return pages, nil
}

func appendComposePDFPages(pages, pdfPages []composePage, firstOnly bool) []composePage {
	if firstOnly {
		return append(pages, pdfPages[0])
	}
	return append(pages, pdfPages...)
}

func collectComposePDF(ctx context.Context, path string) ([]composePage, error) {
	count, err := countComposePDFPages(ctx, path)
	if err != nil {
		return nil, err
	}
	if count < 1 || count > 1000 {
		return nil, errors.New("PDF imposition supports 1 to 1000 pages per input")
	}
	pages := make([]composePage, count)
	for i := range pages {
		pages[i] = composePage{pdfPath: path, pageNo: i + 1}
	}
	return pages, nil
}

// pdfPageTextLenFn 返回 PDF 指定页可提取文本的 rune 数。抽成变量便于测试注入。
// rsc.io/pdf 对某些畸形 PDF 会 panic，包装层用 recover 兜底，失败视为"未知长度"
// 返回 -1，调用方按"保留该页"处理。
var pdfPageTextLenFn = pdfPageTextRuneCount

// filterInvoiceSparsePages 过滤发票 2-up 合并中的"稀疏附加页"。同一 PDF 的首页
// 无条件保留；从第 2 页起，若可提取文本的非空白 rune 数少于 threshold，视为附
// 加页（如滴滴 PDF 尾部只有"didi"字样的品牌页）并跳过。文本提取失败/未知时保
// 留该页，避免误杀（issue #93）。
//
// 图片页（imgPath != ""）不参与过滤——扫描图像发票天然无文本流。
func filterInvoiceSparsePages(pages []composePage, threshold int) []composePage {
	if len(pages) == 0 {
		return pages
	}
	// firstPageSeen 记录每个源 PDF 是否已经至少保留了一页（一般是第 1 页；用 map
	// 而非依赖 pageNo==1，是因为 pageNo 语义是"源 PDF 中的页码"，且我们只想对
	// "同一 PDF 内的后续页"启用启发式，而不是全局第 1 页）。
	firstPageSeen := make(map[string]bool)
	filtered := make([]composePage, 0, len(pages))
	for _, p := range pages {
		if p.imgPath != "" || p.pdfPath == "" {
			filtered = append(filtered, p)
			continue
		}
		if !firstPageSeen[p.pdfPath] {
			firstPageSeen[p.pdfPath] = true
			filtered = append(filtered, p)
			continue
		}
		n, err := pdfPageTextLenFn(p.pdfPath, p.pageNo)
		if err != nil || n < 0 {
			// 无法判定：保留该页
			filtered = append(filtered, p)
			continue
		}
		if n < threshold {
			log.Printf("[compose] skip sparse page %s p%d (text len=%d < %d)",
				filepath.Base(p.pdfPath), p.pageNo, n, threshold)
			continue
		}
		filtered = append(filtered, p)
	}
	return filtered
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = out.ReadFrom(in)
	return err
}
