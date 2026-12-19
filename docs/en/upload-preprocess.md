# Upload preprocessing (`preprocess`)

[简体中文](../upload-preprocess.md) · English

`/api/print`, `/api/convert`, and `/api/preview-page` all support one opt-in upload preprocessing step: an admin fills in an executable script, and a request runs it only with `preprocess=true`, after the file is saved and before its type is detected. The script replaces the file in place, then printing or byte streaming carries on as usual. Without a configured command or without the request parameter, behavior is exactly as it is today.

> This version supports only one script: no registry, no selection by number, no running several in order. Parameter values and status fields already leave room for extension, so adding that later won't change how calls work — see [This version and later](#this-version-and-later).

## Configuration (admin)

The two keys are read and written through `GET/PUT /api/admin/settings` (the JSON field names differ from the setting keys):

| Setting key | PUT field | Default | Validation |
| --- | --- | --- | --- |
| `upload_preprocess_cmd` | `uploadPreprocessCmd` | `""` | An empty string disables it; a non-empty value must be an absolute path in a single field (no spaces or argument string), and the script must already exist and be executable before saving, otherwise `PUT` returns `400` |
| `upload_preprocess_timeout_sec` | `uploadPreprocessTimeoutSec` | `30` | Integer 1–60; out-of-range values return `400` |

- The command runs with the privileges of the cups-web service process. An admin who can change this setting effectively has those privileges (usually root), so only enter a trusted script.
- Both fields are parsed as pointers, so submitting either one alone is fine; omitted keys keep their current values. `settings` is a key-value table, so adding these keys changes no table schema and no migration.
- There is no `enabled` switch — clearing the command stops it. `GET /api/admin/settings` echoes both keys; `/api/public-settings` only returns a capability boolean and never the path.

> For what script to use and how it receives and replaces the file, see [How the script is called](#how-the-script-is-called) below. If you use py, first check the environment has Python and the libraries it needs; if they are missing, it fails open (printing continues, preprocessing has no effect).

## Request parameters

Both are multipart form fields. The script runs only when `preprocess` is exactly `"true"`; passing `preprocess_timeout` alone does not trigger preprocessing.

| Parameter | Values | Meaning |
| --- | --- | --- |
| `preprocess` | `"true"` / `"false"` | Only `"true"` runs the script. Omitted, empty, `"false"`, and any other value (including future numbered forms such as `1` or `1,2,3`) mean "not processed this time" and do not return 4xx. The value syntax has room for extension. |
| `preprocess_timeout` | integer seconds, 1–60 | Overrides the budget for this request; see below. Without it, the default budget applies. |

**How the budget is calculated**: the setting key `upload_preprocess_timeout_sec` (default 30, range 1–60) sets both the default budget and the ceiling for a call — with the default configuration, both are 30 seconds. The request value is clamped to `[1,60]`, then capped by the setting key and by the caller's remaining budget (60 seconds for `/api/convert` and `/api/preview-page`). A request can only shorten the budget, not raise it above the setting key. For example, with the setting key left at its default of 30, even `preprocess_timeout=45` yields a 30-second budget; only after raising the setting key to 45 or more can a request use 45 seconds.

`preprocess` and `preprocess_timeout` follow the same string-boolean / numeric pattern as `duplex` / `mirror` / `allow_font_fallback`. All three endpoints share one parser, so third-party clients don't need to learn two parameter sets.

## How the script is called

All three endpoints do it the same way:

- `exec.CommandContext(ctx, cmdPath, absPath)`: variadic, no shell, with exactly one argv entry — the absolute path of the file to process. No request parameter, header, or query string enters argv.
- The environment is an explicit whitelist and does not inherit the full service-process environment (`os.Environ()` is not used). Exactly four variables are injected:
  - `CUPWEB_HOOK_STAGE=post_upload`
  - `CUPWEB_HOOK_TIMEOUT_SEC=<budget in seconds>`
  - `PATH=<the service process PATH>`
  - `LANG=C.UTF-8`
- `stdin` is closed, `stdout` is discarded, and `stderr` goes into a bounded buffer (at most 4096 bytes; the log excerpt is truncated to 200 runes so a broken script cannot flood logs).
- Exit code 0 only means the script finished normally, not that it changed the file. A non-zero code, a missing command, or a command without execute permission only records status and continues the original pipeline (fail-open). The backend never branches on the exit code or "picks a file".
- On a match, the script does an atomic in-place replacement of the original path (temporary file in the same directory plus `os.Rename`); on a miss it must not touch a single byte. It must not change the file name or path and must not leave any persistent side files. Temporary file names must be unique (`uploads/YYYYMMDD/` is a shared directory), and the script cleans up its own temporary files if killed on timeout. The script must be idempotent: preview and print may each call it once, and reprints or scheduled jobs call it again.
- Logs look like `[upload-preprocess] path=... cmd=... status=... err=... duration=... size_before=... size_after=... stderr=...`. "Changed" is decided only by whether the byte size differs before and after replacement; there is no content comparison and no separate response field.

## Writing your own script

Anything directly executable works — sh, py, or a compiled binary: give scripts a shebang and the execute bit (`chmod +x`). Enter the file's absolute path in the setting, not a folder and no argument string (`PUT` returns 400); to pass fixed arguments or chain several steps, write a wrapper and enter only the wrapper's path.

Here is a ready-to-use single-file example: [upload-preprocess-example.py](upload-preprocess-example.py). It uses pikepdf to look for "a small watermark image + whitespace + /Link next to the main image". On a match it copies the main image's original JPEG back without re-encoding, using a temporary file in the same directory and `os.replace` for an atomic swap; on a miss it doesn't touch a byte and exits 0 — 0 only means the script finished normally, and the backend decides whether anything changed from the byte sizes before and after. `chmod +x` it and put its absolute path in `upload_preprocess_cmd`; no wrapper needed. The only argument the backend passes is the absolute path of the saved file.

You install pikepdf yourself; this project ships and installs none of it, and `go.mod` and `Dockerfile` don't change for it. The official Docker image lacks pikepdf by default (the AIO image has python3; the web-only image doesn't even have python3), so build on the official image, install `python3-pikepdf`, and put the example file into your own image. Missing dependencies fail open: printing continues, preprocessing has no effect, status `failed`. When you adapt it, keep these points: absolute path, a uniquely named temporary file in the same directory with cleanup, `os.replace` for atomic replacement, idempotency, and the `MAX_PAGES` guard. For the env whitelist, stderr, exit codes, and the 30-second budget, see [How the script is called](#how-the-script-is-called) above.

## The three call sites

| Endpoint | Location | What follows |
| --- | --- | --- |
| `/api/print` | After `saveUploadedFile`, before `detectFileKind` | Normal type detection, font preflight, conversion, and print submission |
| `/api/convert` | After `saveTempUpload`, before `detectFileKind` | A PDF is returned unchanged unless `normalize=true` |
| `/api/preview-page` | After `saveTempUpload`, before `fileHasPDFHeader` | gs renders a single page to PNG |

Failures, timeouts, and missing commands all continue down the original pipeline; preprocessing adds no new 5xx branch.

## How to read the result

| Channel | Carrier | Notes |
| --- | --- | --- |
| `/api/print` | `preprocessStatus` field in the JSON response | Present only when `preprocess=true` was sent and settings were read successfully (`omitempty`) |
| `/api/convert`, `/api/preview-page` | `X-Preprocess-Status` response header | Present only when triggered; not set otherwise |

Status values:

| Value | Meaning |
| --- | --- |
| `ok` | Script exited 0 (does not guarantee the file changed) |
| `failed` | Command missing / no permission / non-zero exit |
| `timeout` | Killed after exceeding the budget |
| `disabled` | No command configured, settings read failed, or the command line contains an argument string |
| `unchanged` | Reserved for this version; never produced by the current implementation |

Timeouts do not return 5xx: printing has already succeeded, so the response is still `200` with a status explanation, preventing clients from mistaking it for a failed print. Duration and "changed" are logged only, never returned in the response.

Clients should treat only an explicit `ok` as "processed". A missing header (not triggered) or an unknown value means the result is unconfirmed and may be retried — don't assume success. The official "Apply preprocessing" button follows this pattern.

## Is it available

`GET /api/public-settings` (no login required) returns a boolean `preprocessAvailable`: it is `true` when `upload_preprocess_cmd` is non-empty after trimming whitespace. The response never exposes the script path. Clients can use it to decide whether to show a "preprocess" option. A future multi-script version can upgrade this to a list without changing the interface shape.

## Will preview match printing

- Using `/api/convert` (or `/api/preview-page`) with the parameter and rendering the processed bytes you get back is genuinely what-you-see-is-what-you-get: the script edits the temporary file in place, convert's PDF branch sets `outPath=inPath` and returns it unchanged, and preview renders from that same file.
- Sending `preprocess=true` to `/api/print` alone does not change any preview. The official web UI's local `URL.createObjectURL` preview is untouched by the server: the preview shows the original while the printed output is processed — that's how any server-side preprocessing works. For consistency, call convert / preview explicitly to fetch the bytes (the official "Apply preprocessing" button is the reference implementation).
- `/api/print-records/{id}/file` downloads the processed file (in-place replacement keeps the path unchanged).
- "Apply GS normalization" and "Apply preprocessing" are two independent conversions, and whichever you click last overwrites the earlier result. You don't need both buttons; if you want both, normalize first and then remove the watermark — normalization re-encodes images and may break the structure the watermark-removal script relies on, so never apply normalization after preprocessing.

## Large files and timeouts

The synchronous slot has a hard timeout boundary: a single budget of at most 60 seconds, while `http.Server`'s `WriteTimeout=120s` is the global ceiling, and printing also needs time for conversion and IPP submission. A document with a very large number of pages cannot be fully handled just by raising the timeout — the hook must not run heavy work such as OCR, large-image re-encoding, or network downloads; those belong in a separate asynchronous task model.

Clients handle it like this: first call `GET /api/public-settings` and check `preprocessAvailable`, then submit with `preprocess=true` (and `preprocess_timeout=45` if needed), and read the status to choose one of three paths:

1. Retry with a larger `preprocess_timeout` (after confirming the setting key allows it), or use a faster script.
2. Switch to `/api/convert`: preprocess once, cache the returned bytes, then print that cached PDF — there is no "finish within one print request" pressure, so retries are cheap.
3. Accept the original file and continue for any status other than `ok`.

curl examples (`$CUPS_WEB_URL` and `$CUPS_WEB_API_KEY` are already set):

```bash
# Capability discovery (public endpoint, no login required)
curl -sS "$CUPS_WEB_URL/api/public-settings" | jq '.preprocessAvailable'

# Submit a print and read the structured status with jq; a timeout is still 200, never 5xx
curl -sS --fail-with-body \
  -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  -F 'file=@report.pdf' -F 'preprocess=true' -F 'preprocess_timeout=45' \
  "$CUPS_WEB_URL/api/print" | jq '{ok, jobId, preprocessStatus}'

# /api/convert: add -i to see the status line, headers (including X-Preprocess-Status), and body
curl -i -sS --fail-with-body \
  -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  -F 'file=@report.pdf' -F 'preprocess=true' \
  "$CUPS_WEB_URL/api/convert"

# To keep only the processed bytes: dump headers to stdout and write the body to a file
curl -sS --fail-with-body -D - \
  -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  -F 'file=@report.pdf' -F 'preprocess=true' \
  -o processed.pdf \
  "$CUPS_WEB_URL/api/convert"
```

Asynchronous preprocessing is out of scope for this version (returning "processing", running the script in the background, client polling, then printing after a `202` + `jobId` would be a much larger change); it can be proposed separately later.

## This version and later

> This is the first version and supports only one script: enter an absolute path to an executable in the admin settings and send `preprocess=true` to enable it. Leaving the command empty or omitting the parameter leaves existing behavior completely unchanged. Both the parameter value and the response status leave room for extension. If registering multiple scripts, selecting one by number, or running several in order is needed later, it can be added without changing how existing calls work. Asynchronous preprocessing (processing large files in the background before printing) is also outside this version.
