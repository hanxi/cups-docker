package main

import (
	"net/http"
	"path/filepath"
	"strconv"
)

// previewRenderDPI 让 A4 页渲染为约 1240×1754 像素，手机高分屏上足够清晰。
const previewRenderDPI = 150

// previewPageHandler 把 PDF 的单页渲染为 PNG，供浏览器端 pdf.js 无法加载时兜底显示（issue #41）。
func previewPageHandler(w http.ResponseWriter, r *http.Request) {
	applyUploadLimit(w, r)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		if isMaxBytesError(err) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "文件超出管理员设置的大小上限")
			return
		}
		writeJSONError(w, http.StatusBadRequest, "invalid multipart form")
		return
	}
	defer r.MultipartForm.RemoveAll()

	page := 1
	if v := r.FormValue("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			writeJSONError(w, http.StatusBadRequest, "页码超出范围")
			return
		}
		page = n
	}

	file, fh, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "missing file field")
		return
	}
	defer file.Close()

	inPath, cleanup, err := saveTempUpload(file, filepath.Base(fh.Filename))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to save file")
		return
	}
	defer cleanup()

	ctx, cancel := convertTimeoutContext(r.Context())
	defer cancel()

	var preprocessState preprocessStatus
	if parsePreprocessValue(r.FormValue("preprocess")) {
		if _, settingMax, err := readPreprocessSettings(r.Context()); err == nil {
			timeoutSec := parsePreprocessTimeout(r.FormValue("preprocess_timeout"), settingMax, 60)
			preprocessState = runUploadPreprocess(ctx, inPath, timeoutSec)
		}
	}

	if !fileHasPDFHeader(inPath) {
		writeJSONError(w, http.StatusBadRequest, "不是有效的 PDF 文件")
		return
	}

	png, pages, err := renderPDFPageWithGo(ctx, inPath, page)
	if err != nil && pages > 0 && page > pages {
		writeJSONError(w, http.StatusBadRequest, "页码超出范围")
		return
	}
	if err != nil {
		writeJSONError(w, http.StatusUnprocessableEntity, "预览渲染失败")
		return
	}

	if preprocessState != "" {
		w.Header().Set("X-Preprocess-Status", string(preprocessState))
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	if pages > 0 {
		w.Header().Set("X-Page-Count", strconv.Itoa(pages))
	}
	_, _ = w.Write(png)
}
