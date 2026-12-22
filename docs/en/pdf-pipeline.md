# PDF Processing Pipeline

> This guide covers the print and PDF pipeline. Web converts documents using Go and browser WASM.

## Document conversion

`docconvert` is shared by native Go and browser WASM builds. It handles DOC/DOCX, XLS/XLSX, PPT/PPTX, and OFD. The browser prepares one PDF for preview and printing; APIs and scheduled jobs use native Go. Web Lite accepts only browser-prepared PDFs.

When a DOCX table defines all column widths and omits the overall table width and layout mode, conversion preserves those column widths. Oversized tables can still shrink to fit. Check line wrapping and repeated headers in the preview before printing a multi-page table.

The browser loads Carlito for the Calibri family and Caladea for Cambria as needed. DOC, XLS, PPT, XLSX and PPTX use the packaged substitutes. Only DOCX uses user-selected fonts and the server font catalog. Separate font lists prevent name collisions in mixed print jobs. The shared converter preserves supported numbering, charts, master content and searchable text. A layout warning calls for checking page breaks, fonts, pictures and charts, especially in wide worksheets and older documents with missing fonts.

When the selected font lacks bold CJK glyphs, the browser loads Noto Sans SC Bold on demand. If the asset is unavailable, the browser retains regular text and displays a layout warning.

## PDF repair and scaling

The Go PDF pipeline preserves vectors, searchable text, page size, and crop boxes when possible. Missing-font handling follows the font substitution authorization. If safe repair fails, the full edition asks before uploading the original PDF to the Go server. Creating an image-only PDF requires separate confirmation. It loses vector content and searchable text, so it is only an explicit fallback.

Preview and print use the same generated PDF. Server APIs remain handled by Go. If Go scaling fails, the API returns an error instead of silently changing to printer-default scaling.

## Fonts

Web custom fonts are synchronized and refreshed through fontconfig; Web does not modify Ghostscript configuration. Ghostscript remains only in the separate CUPS image for print filters that require it.

## HTTP Timeouts

`http.Server` in `cmd/server/main.go` uses `ReadTimeout = WriteTimeout = IdleTimeout = 120s`. Mobile `/api/convert` and `/api/print` requests can involve uploading a 10 MB or larger photo, server-side downsampling or normalization, and downloading a PDF. A 15-second timeout was too short over 4G. Use `http.TimeoutHandler` on the relevant routes if individual endpoints need shorter limits, so long uploads can keep the global timeout. [Issue #22](https://github.com/hanxi/cups-web/issues/22)
