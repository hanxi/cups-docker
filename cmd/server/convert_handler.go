package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func convertHandler(w http.ResponseWriter, r *http.Request) {
	applyUploadLimit(w, r)
	// Expect multipart form
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		if isMaxBytesError(err) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "文件超出管理员设置的大小上限")
			return
		}
		http.Error(w, "invalid multipart form", http.StatusBadRequest)
		return
	}

	defer r.MultipartForm.RemoveAll()

	// 读取方向和纸张大小参数
	orientation := r.FormValue("orientation")
	paperSize := r.FormValue("paper_size")
	reverseEven := r.FormValue("reverse_even") == "true"
	watermark := strings.TrimSpace(r.FormValue("watermark_text"))
	imageLayout := imagePDFOptions{
		PhotoDateWatermark: r.FormValue("photo_date_watermark") == "true",
		Borderless:         r.FormValue("borderless") == "true",
		PrintScaling:       r.FormValue("print_scaling"),
	}
	// 黑白反转（issue #87）：仅对图片转 PDF 生效
	invert := r.FormValue("invert") == "true"
	compress := r.FormValue("compress_images") == "true"

	var outPath string
	var outCleanup func()
	var outFilename string
	var err error

	// 优先处理多文件字段（图片合并场景）
	if r.MultipartForm != nil {
		if headers, ok := r.MultipartForm.File["files"]; ok && len(headers) > 0 {
			if r.FormValue("scale_percent") != "" {
				writeJSONError(w, http.StatusBadRequest, "scale_percent accepts one prepared PDF")
				return
			}
			if reverseEven {
				writeJSONError(w, http.StatusBadRequest, "reverse_even requires one prepared PDF")
				return
			}
			if watermark != "" {
				writeJSONError(w, http.StatusBadRequest, "watermark_text requires one prepared PDF")
				return
			}
			imageLayout.PhotoDates, err = parsePhotoDates(r.FormValue("photo_dates"), len(headers))
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			rotations := parseRotations(r.FormValue("rotations"))
			// per_page(issue #37):把多张图片排到同一页的网格布局。默认 1(每张一页)。
			perPage := 1
			if n, e := strconv.Atoi(r.FormValue("per_page")); e == nil {
				switch n {
				case 1, 2, 4, 6, 9:
					perPage = n
				}
			}
			outPath, outCleanup, err = convertImagesMultiToPDF(headers, orientation, paperSize, rotations, invert, perPage, compress, imageLayout)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "文件转换失败："+err.Error())
				return
			}
			defer outCleanup()

			// 输出文件名：优先用前端传入的 name，否则用默认的
			outFilename = r.FormValue("name")
			if outFilename == "" {
				outFilename = "合并图片.pdf"
			}

			streamPDF(w, outPath, outFilename)
			return
		}
	}

	imageLayout.PhotoDates, err = parsePhotoDates(r.FormValue("photo_dates"), 1)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	// 单文件分支
	file, fh, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing file field", http.StatusBadRequest)
		return
	}
	defer file.Close()

	inPath, cleanup, err := saveTempUpload(file, fh.Filename)
	if err != nil {
		http.Error(w, "failed to save file", http.StatusInternalServerError)
		return
	}
	defer cleanup()

	ctx, cancel := convertTimeoutContext(r.Context())
	defer cancel()

	if parsePreprocessValue(r.FormValue("preprocess")) {
		if _, settingMax, err := readPreprocessSettings(r.Context()); err == nil {
			timeoutSec := parsePreprocessTimeout(r.FormValue("preprocess_timeout"), settingMax, 60)
			// Set the header before watermark, reverse and scale stream their own PDFs.
			status := runUploadPreprocess(ctx, inPath, timeoutSec)
			w.Header().Set("X-Preprocess-Status", string(status))
		}
	}

	kind := detectFileKind(inPath, fh.Filename)
	if watermark != "" {
		if kind != fileKindPDF || !fileHasPDFHeader(inPath) || reverseEven || r.FormValue("normalize") == "true" || r.FormValue("scale_percent") != "" {
			writeJSONError(w, http.StatusBadRequest, "watermark_text requires one prepared PDF")
			return
		}
		path, cleanup, err := applyWatermarkToPDF(ctx, inPath, watermark)
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, convertErrMsg(err))
			return
		}
		defer cleanup()
		base := filepath.Base(fh.Filename)
		streamPDF(w, path, strings.TrimSuffix(base, filepath.Ext(base))+".pdf")
		return
	}
	if reverseEven {
		if kind != fileKindPDF || !fileHasPDFHeader(inPath) || r.FormValue("normalize") == "true" || r.FormValue("scale_percent") != "" {
			writeJSONError(w, http.StatusBadRequest, "reverse_even requires one prepared PDF")
			return
		}
		path, cleanup, err := reorderPDFForManualDuplex(ctx, inPath, paperSize, orientation)
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, convertErrMsg(err))
			return
		}
		defer cleanup()
		base := filepath.Base(fh.Filename)
		streamPDF(w, path, strings.TrimSuffix(base, filepath.Ext(base))+".pdf")
		return
	}
	if scale := r.FormValue("scale_percent"); scale != "" {
		percent, valid := parseScalePercent(scale)
		if kind != fileKindPDF || !fileHasPDFHeader(inPath) || !valid || percent < minScalePercent || percent > maxScalePercent || r.FormValue("normalize") == "true" {
			writeJSONError(w, http.StatusBadRequest, "scale_percent requires a PDF and an integer from 10 to 400")
			return
		}
		path := inPath
		if percent != 100 {
			path = inPath + ".scaled.pdf"
			defer os.Remove(path)
			if err := scalePDFByPercent(ctx, inPath, path, percent); err != nil {
				writeJSONError(w, http.StatusUnprocessableEntity, convertErrMsg(err))
				return
			}
		}
		base := filepath.Base(fh.Filename)
		streamPDF(w, path, strings.TrimSuffix(base, filepath.Ext(base))+".pdf")
		return
	}

	// Fonts the document declares that the server cannot supply. Conversion
	// continues with substitute faces — refusing to convert only costs the
	// user a print job — and the names ride along in a response header so the
	// client can offer a one-click install and a re-run.
	var declaredMissing, rendererMissing []string
	if kind == fileKindOffice || (kind == fileKindPDF && r.FormValue("normalize") == "true") {
		declaredMissing, _ = checkDocumentMissingFonts(ctx, inPath, fh.Filename)
	}

	switch kind {
	case fileKindImage:
		outPath, outCleanup, err = convertImageToPDF(inPath, orientation, paperSize, invert, compress, imageLayout)
	case fileKindText:
		outPath, outCleanup, err = convertTextToPDF(inPath, orientation, paperSize)
	case fileKindOFD:
		outPath, outCleanup, err = convertOFDToPDF(ctx, inPath)
	case fileKindPDF:
		// normalize=true 显式触发 Go PDF 修复。普通预览直接返回原始 PDF 字节，
		// 预览与打印使用同一份文件。
		if r.FormValue("normalize") == "true" {
			diagnosePDF(inPath)
			res, normErr := normalizePDFWithPreference(ctx, inPath, isFontFallbackAllowed(r.Context(), r.FormValue("allow_font_fallback")))
			if normErr != nil {
				writeJSONError(w, http.StatusUnprocessableEntity, convertErrMsg(normErr))
				return
			} else {
				outPath = res.OutputPath
				if res.Cleanup != nil {
					outCleanup = res.Cleanup
				} else {
					outCleanup = func() {}
				}
			}
		} else {
			outPath = inPath
			outCleanup = func() {}
		}
	default:
		outPath, outCleanup, rendererMissing, err = convertOfficeToPDFWithFonts(ctx, inPath, fh.Filename)
	}
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, convertErrMsg(err))
		return
	}
	defer outCleanup()

	base := filepath.Base(fh.Filename)
	ext := filepath.Ext(base)
	name := base[0 : len(base)-len(ext)]
	outFilename = name + ".pdf"

	// The header must be set before the first byte of the PDF is written.
	if missing := reportableMissingFonts(ctx, mergeFontNames(declaredMissing, rendererMissing)); len(missing) > 0 {
		w.Header().Set(missingFontsHeader, encodeMissingFonts(missing))
	}

	streamPDF(w, outPath, outFilename)
}

// missingFontsHeader carries a base64-encoded JSON array of the font families
// a conversion had to substitute. Base64 keeps the value ASCII, so CJK family
// names survive the trip through HTTP headers.
const missingFontsHeader = "X-Missing-Fonts"

func encodeMissingFonts(names []string) string {
	encoded, err := json.Marshal(names)
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(encoded)
}

// mergeFontNames unions font name groups, keeping first-seen order.
func mergeFontNames(groups ...[]string) []string {
	var merged []string
	seen := make(map[string]bool)
	for _, group := range groups {
		for _, name := range group {
			trimmed := strings.TrimSpace(name)
			if trimmed == "" || seen[trimmed] {
				continue
			}
			seen[trimmed] = true
			merged = append(merged, trimmed)
		}
	}
	return merged
}

// reportableMissingFonts keeps only the families whose absence changes the
// layout. Latin faces such as Calibri fall back to the system base fonts, so
// listing every substituted family would make the dialog pop up for nearly
// every Office document. The preflight's availability rule decides.
func reportableMissingFonts(ctx context.Context, names []string) []string {
	merged := mergeFontNames(names)
	if len(merged) == 0 {
		return nil
	}
	systemFonts := getSystemFontFamilies(ctx)
	var reportable []string
	for _, name := range merged {
		if !isFontAvailable(name, systemFonts) {
			reportable = append(reportable, name)
		}
	}
	return reportable
}

func convertErrMsg(err error) string {
	return "文件转换失败：" + err.Error()
}

// parseRotations 解析多图合一的逐图旋转参数（issue #87）。
// 输入形如 "90,0,270"，按顺序对应每个 files 字段；缺项或非法按 0（不旋转）。
func parseRotations(s string) []int {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			out = append(out, 0)
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			out = append(out, 0)
			continue
		}
		// 归一化到 0/90/180/270
		switch ((n % 360) + 360) % 360 {
		case 90, 180, 270:
			out = append(out, n)
		default:
			out = append(out, 0)
		}
	}
	return out
}

// streamPDF 以 application/pdf 的 Content-Type 把 PDF 文件流式写回响应
func streamPDF(w http.ResponseWriter, path string, filename string) {
	w.Header().Set("Content-Type", "application/pdf")
	// mime.FormatMediaType 对非 ASCII 文件名自动输出 RFC 5987 形式(issue #114)。
	// filename 来自用户输入(FormValue / 上传名),含控制字符等非法值时返回空串,
	// 兜底为不带文件名的 attachment,保证仍是下载而非内联展示。
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": filename})
	if disposition == "" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Disposition", disposition)
	pdfFile, err := os.Open(path)
	if err != nil {
		http.Error(w, "failed to open converted file", http.StatusInternalServerError)
		return
	}
	defer pdfFile.Close()
	if _, err := io.Copy(w, pdfFile); err != nil {
		// nothing more we can do
		return
	}
}
