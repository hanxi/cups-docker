# Architecture and Technology Stack

> This guide explains the technology choices and known issues with external dependencies. For code locations and build commands, see the [development conventions](conventions.md).

## Backend Stack

| Component | Version or purpose |
| --- | --- |
| Go | 1.27.5 (build toolchain, minimum 1.26.1) |
| HTTP routing | `github.com/gorilla/mux` |
| Sessions | `github.com/gorilla/securecookie` |
| Database | `modernc.org/sqlite` (pure Go, no CGO) |
| Print protocol | `github.com/OpenPrinting/goipp` (IPP) |
| PDF handling | `rsc.io/pdf` reads page counts. `github.com/phpdave11/gofpdf` creates PDFs. |
| Image resizing | `golang.org/x/image/draw` downscales large images with CatmullRom. |
| Password hashing | `golang.org/x/crypto/bcrypt` |

## Frontend Stack

| Component | Version or purpose |
| --- | --- |
| Framework | Vue 3.5 and Vue Router in hash mode |
| Build tooling | Vite 7 |
| UI library | `@nuxt/ui` v4 with its Tailwind theme |
| Styling | Tailwind CSS v4 |
| Icons | `@iconify-json/lucide` |
| PDF handling | `pdfjs-dist` displays previews. The WASM build of `docconvert` creates print PDFs in the browser. |
| HEIC support | `heic2any` |
| Package management | Bun is recommended for local development (`bun install`, `bun run dev`). CI and Docker use `npm ci` and `npm run build` to support `linux/arm/v7`, since Bun has no 32-bit ARM build. [Docker build](docker-build.md) |

## External Dependencies and Known Issues

### CUPS

Web submits print jobs to CUPS over IPP. AIO runs three processes in one container. Split mode runs Web separately and keeps CUPS and Agent together on the device side.

### CUPS Agent

Web queries `/v1/capabilities` over a private Unix socket. Web checks administrator permissions and CSRF before forwarding driver requests. Agent exposes only hardware operations and capability discovery. SANE discovers scanners, queries options and captures individual pages. Web manages cancellation, flatbed confirmation, PDF assembly, record ownership and file storage. Agent needs no Web database connection.

### Go document processing

Web and Web Lite embed the same UI and Chinese fallback font. The UI reads server capabilities from `/api/auth/config` at startup. Both editions install the [browser conversion engine](pdf-pipeline.md) on demand. Web retains native Go conversion. Lite accepts prepared PDFs only.

`docconvert` handles DOC, DOCX, XLS, XLSX, PPT, PPTX, and OFD in native Go and browser WASM. Web images include no Office suite, Java converter, or Ghostscript. The browser prepares the PDF used for both preview and print; server APIs and scheduled jobs use the native Go library. PDF repair and scaling preserve vectors and searchable text when possible. An image-only result requires explicit user confirmation.

### Ghostscript in the CUPS image

Ghostscript is retained only in the separate CUPS image because some CUPS print filters require it. Web document conversion, PDF preview, repair, rendering, and scaling do not invoke it. Custom fonts are synchronized through fontconfig; Web font management does not patch Ghostscript `cidfmap`.

### `dpkg` and `apt-get`

The runtime uses these commands to install third-party printer drivers. Since the runtime image omits `dpkg-dev`, use `dpkg --print-architecture` to detect the architecture. [Driver management](driver-management.md)
