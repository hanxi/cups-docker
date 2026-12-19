# PDF Processing Pipeline

> This document supplements the print and PDF flow in [AGENTS.en.md](../../AGENTS.en.md). Web does not invoke Ghostscript or Office software.

## Document conversion

`docconvert` is shared by native Go and browser WASM builds. It handles DOC/DOCX, XLS/XLSX, PPT/PPTX, and OFD. The browser prepares one PDF for preview and printing; APIs and scheduled jobs use native Go. Web Lite accepts only browser-prepared PDFs.

## PDF repair and scaling

The Go PDF pipeline preserves vectors, searchable text, page size, and crop boxes when possible. Missing-font handling follows the font substitution authorization. If safe repair fails, the full edition asks before uploading the original PDF to the Go server. Creating an image-only PDF requires separate confirmation. It loses vector content and searchable text, so it is only an explicit fallback.

Preview and print use the same generated PDF. Server APIs remain handled by Go. If Go scaling fails, the API returns an error instead of silently changing to printer-default scaling.

## Fonts

Web custom fonts are synchronized and refreshed through fontconfig; Web does not modify Ghostscript configuration. Ghostscript remains only in the separate CUPS image for print filters that require it.

## HTTP Timeouts

`http.Server` in `cmd/server/main.go` uses `ReadTimeout = WriteTimeout = IdleTimeout = 120s`. Mobile `/api/convert` and `/api/print` requests can involve uploading a 10 MB or larger photo, server-side downsampling or normalization, and downloading a PDF. A 15-second timeout was too short over 4G. Use `http.TimeoutHandler` on the relevant routes if individual endpoints need shorter limits, so long uploads can keep the global timeout. [Issue #22](https://github.com/hanxi/cups-web/issues/22)
