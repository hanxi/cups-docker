# PDF Processing Pipeline

> This guide covers the print and PDF pipeline. Web converts documents using Go and browser WASM.

## Browser conversion component

The server downloads only the matching `docconvert-<sha256>.wasm.br` from the [component release](https://github.com/hanxi/cups-web/releases/tag/wasm-components). The document stays in the browser during installation. Concurrent requests share a download. Allow up to 90 seconds for installation before the conversion timeout starts. Automatic retries pause for 30 seconds after failure.

Download addresses are tried in the order `GITHUB_PROXY` → the built-in public mirrors → GitHub upstream, one attempt each. A size or SHA-256 mismatch moves on to the next address. The mirror list lives in `cmd/server/github_mirror.go` and `scripts/driver/github-download.sh`.

Under **Administration → Browser document conversion**, install in advance, disable automatic downloads, or pick a working address in the list beside the upload button. For an isolated network, open the address on a connected machine and transfer the original compressed file. Set `WASM_OFFLINE=true` to block all server downloads of this component. Manual upload remains available. Configure the reverse proxy to allow the displayed upload size and installation time.

Both installation paths check the exact size and SHA-256 against the embedded manifest before an atomic rename. Keep `components/docconvert/<sha256>/` beside the SQLite database on persistent storage. Old versions remain available for rollbacks. Remove obsolete directories only after retiring the corresponding builds. If conversion is unavailable, Web asks before uploading a source document for server processing. Lite accepts prepared PDFs only.

## Document conversion

`docconvert` is shared by native Go and browser WASM builds. It handles DOC/DOCX, XLS/XLSX, PPT/PPTX, and OFD. The browser prepares one PDF for preview and printing; APIs and scheduled jobs use native Go. Web Lite accepts only browser-prepared PDFs.

When a DOCX table defines all column widths and omits the overall table width and layout mode, conversion preserves those column widths. Oversized tables can still shrink to fit. Check line wrapping and repeated headers in the preview before printing a multi-page table.

Native DOCX conversion checks uploaded fonts in `FONTS_DIR` before scanning system directories. It matches family and style, then tries the regular face of the same family. Only TTF or OTF files with TrueType outlines are eligible. The combined limit is 24 MiB per conversion. On Linux the system directories are `/usr/local/share/fonts` and `/usr/share/fonts`, on macOS they are `/Library/Fonts` and `/System/Library/Fonts`, and on Windows the converter checks `%WINDIR%\Fonts`.

Browser DOCX conversion can use local files and administrator uploads shared with signed-in users via `DOCX_SHARE_UPLOADED_FONTS=true`. It cannot read the server's system directories. Other document formats do not use this catalog. The `minimal_fonts` build shares a single Noto Sans SC Regular fallback between native Go and the browser. If fonts are missing, bold or italic text can appear regular and line breaks can change. Review the preview. For identical output across machines, supply a PDF with embedded fonts. Missing-font checks still apply.

Native conversion looks for common Chinese regular faces in uploads, then system directories, then uses a 9,566-character Noto Sans SC subset (SIL OFL 1.1). Rare or traditional characters may require an additional font. Set `PRINT_FONT_PATH` to an absolute server or container path to use a system TrueType fallback for native conversion. Restart after changes. Invalid files fall back to the embedded font.

## PDF repair and scaling

The Go PDF pipeline preserves vectors, searchable text, page size, and crop boxes when possible. Missing-font handling follows the font substitution authorization. If safe repair fails, the full edition asks before uploading the original PDF to the Go server. Creating an image-only PDF requires separate confirmation. It loses vector content and searchable text, so it is only an explicit fallback.

Preview and print use the same generated PDF. Server APIs remain handled by Go. If Go scaling fails, the API returns an error instead of silently changing to printer-default scaling.

## Fonts

Web custom fonts are synchronized and refreshed through fontconfig; Web does not modify Ghostscript configuration. Ghostscript remains only in the separate CUPS image for print filters that require it.

## HTTP Timeouts

Server read, write and idle timeouts are 120 seconds. For interrupted uploads or conversions, also check the [reverse proxy](reverse-proxy.md) request size and timeout limits.
