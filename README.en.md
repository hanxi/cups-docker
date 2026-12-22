# 🖨️ CUPS Web — Web-Based Print Management

[简体中文](README.md) · **English**

[Project website and documentation](https://hanxi.cc/cups-web/en/)

<div align="center">

[![GitHub Release](https://img.shields.io/github/v/release/hanxi/cups-web?style=flat-square&logo=github&color=blue)](https://github.com/hanxi/cups-web/releases)
[![Docker Pulls](https://img.shields.io/docker/pulls/hanxi/cups-web?style=flat-square&logo=docker)](https://hub.docker.com/r/hanxi/cups-web)
[![Docker Image Size](https://img.shields.io/docker/image-size/hanxi/cups-web/latest-web?style=flat-square&logo=docker&color=066da5)](https://hub.docker.com/r/hanxi/cups-web)
[![GitHub Stars](https://img.shields.io/github/stars/hanxi/cups-web?style=flat-square&logo=github)](https://github.com/hanxi/cups-web/stargazers)
[![GitHub Forks](https://img.shields.io/github/forks/hanxi/cups-web?style=flat-square&logo=github)](https://github.com/hanxi/cups-web/network/members)
[![GitHub Issues](https://img.shields.io/github/issues/hanxi/cups-web?style=flat-square&logo=github)](https://github.com/hanxi/cups-web/issues)
[![GitHub Last Commit](https://img.shields.io/github/last-commit/hanxi/cups-web?style=flat-square&logo=github)](https://github.com/hanxi/cups-web/commits)
[![GitHub Downloads](https://img.shields.io/github/downloads/hanxi/cups-web/total?style=flat-square&logo=github)](https://github.com/hanxi/cups-web/releases)
[![License](https://img.shields.io/github/license/hanxi/cups-web?style=flat-square&logo=github&color=blue)](LICENSE)

[![Go Version](https://img.shields.io/github/go-mod/go-version/hanxi/cups-web?style=flat-square&logo=go)](https://golang.org)
[![Vue 3](https://img.shields.io/badge/Vue-3.5-4FC08D?style=flat-square&logo=vue.js)](https://vuejs.org)
[![Vite](https://img.shields.io/badge/Vite-7-646CFF?style=flat-square&logo=vite)](https://vitejs.dev)
[![Nuxt UI](https://img.shields.io/badge/Nuxt%20UI-v4-00DC82?style=flat-square&logo=nuxt.js)](https://ui.nuxt.com)
[![Tailwind CSS](https://img.shields.io/badge/Tailwind-v4-38B2AC?style=flat-square&logo=tailwindcss)](https://tailwindcss.com)
[![CUPS](https://img.shields.io/badge/CUPS-IPP-orange?style=flat-square)](https://www.cups.org)
[![SQLite](https://img.shields.io/badge/SQLite-WAL-003B57?style=flat-square)](https://www.sqlite.org)

🏠 [GitHub](https://github.com/hanxi/cups-web) • 🐳 [Docker Hub](https://hub.docker.com/r/hanxi/cups-web) • 📖 [Development conventions](docs/en/conventions.md) • [Changelog](CHANGELOG.en.md) • 💬 [WeChat Group](https://github.com/hanxi/cups-web/issues/36) • 💰 [Support the Project](https://afdian.com/a/imhanxi)

</div>

CUPS Web brings CUPS printing to your browser. Upload files, submit jobs remotely, manage multiple users, and track print history at home or in a small office.

## 📸 Screenshots

<div align="center">
<table>
  <tr>
    <td align="center"><a href="docs/screenshots/print-desktop.png"><img src="docs/screenshots/print-preview-desktop.png" width="400" alt="Print settings and PDF preview"></a><br/><b>Print settings and PDF preview</b></td>
    <td align="center"><a href="docs/screenshots/scheduled-desktop.png"><img src="docs/screenshots/scheduled-desktop.png" width="400" alt="Scheduled photo queue"></a><br/><b>Scheduled photo queue</b></td>
  </tr>
  <tr>
    <td align="center"><a href="docs/screenshots/scan-desktop.png"><img src="docs/screenshots/scan-desktop.png" width="400" alt="Scan settings and history"></a><br/><b>Scan settings and history</b></td>
    <td align="center"><a href="docs/screenshots/drivers-desktop.png"><img src="docs/screenshots/drivers-desktop.png" width="400" alt="Printer driver management"></a><br/><b>Printer driver management</b></td>
  </tr>
</table>
</div>

[Browse all desktop, tablet, and mobile screenshots](docs/en/screenshots/README.md)

## ✨ Features

### Printing

- **Supported formats** include PDF, images (JPG/PNG/GIF/HEIC), Office documents (doc/docx/xls/xlsx/ppt/pptx), OFD, and plain text.
- **Automatic conversion** uses Go/WASM in the browser first to create preview and print PDFs for Office, OFD, text, and images. API requests and scheduled jobs use Go on the server.
- **Multi-image printing** combines selected images into one PDF.
- **Print options** include copies, duplex or simplex, color or monochrome, paper size including driver-supported borderless sizes, media type, quality, orientation, page range, scaling, and mirroring.
- **Live previews** show the PDF and paper orientation and provide an estimated page count.
- **Last settings and print presets** ([Issue #128](https://github.com/hanxi/cups-web/issues/128)). After a successful standard print job, the browser remembers the settings except the watermark text and page range. Under **Print settings → Presets**, save, apply, rename, replace, or delete personal presets. They work across devices for signed-in users. An administrator can select the star next to a preset under **Manage presets** to make it the site default for everyone, including guests. The standard print page loads the site default first and falls back to the browser's last settings when no default is configured. **Restore default settings** applies the site default, or factory settings if none is configured. [Issue #141](https://github.com/hanxi/cups-web/issues/141)
- **Scheduled photo queues**. Choose **Print photos in order** when creating a scheduled job. Upload JPG, PNG, or GIF files in bulk, reorder them by dragging or with the arrow controls, and share print settings across the queue. Daily, weekly, and monthly schedules submit the next batch of 1–100 photos, with one photo per run by default. Choose whether to stop or loop at the end. The task shows its progress, next photo, and execution history. You can pause, resume, or print the next batch early.
- **Bing daily wallpaper**. Choose **Bing daily wallpaper** when creating a scheduled job to preview today's Bing China image. Print one image once, daily, weekly, or monthly. The server fetches the wallpaper for the day of each run and needs access to `cn.bing.com`. **Run now** prints an extra copy and keeps the scheduled run. If the image is unavailable, the task records why, and recurring jobs wait for their next scheduled run.

Schedules interpret the start date and run time in the server's local time zone. Each successful submission saves progress. A failed batch stops at the failing photo and resumes from it on the next run. Missed windows during downtime leave the photo sequence in place. **Print next batch** advances the next run and preserves a paused task's paused state. The database and upload directory retain photos and progress across container restarts. Deleting a task also removes its original images and thumbnails. Progress tracks CUPS acceptance. Confirm physical output at the printer. If the service stops during submission or the result is uncertain, the queue remains paused and reports that confirmation is required. Check the printer before resuming.

The print screen, reprint dialog, and scheduled jobs load driver options from the target queue. Use **Refresh options** to reload them. Borderless appears when the driver or IPP reports a matching specification. Image-to-PDF conversion removes the application's extra margins, although a different photo aspect ratio can still leave margins. Crop the photo first if needed. If loading fails, the interface reports the reason and keeps the current selection. [Printer options](docs/en/printer-options.md)

### Scanning ([Issue #111](https://github.com/hanxi/cups-web/issues/111))

Scanning requires the full server running locally with `scanimage` and the appropriate SANE backend. The separate Docker Web service and the standalone fnOS Web FPK omit the scanning and local driver management screens.

- **Multi-page PDFs** support up to 50 pages. On a flatbed, review each page, rescan it, continue, cancel, or finish the PDF. Document feeders use automatic capture according to the backend’s capabilities.
- **Output formats** include PNG, JPEG, and PDF. Supported backends can produce PDF directly. For manual capture or when direct PDF output is unavailable, Go combines the PNGs in scan order at the selected resolution.
- **Options** include Color, Gray, or Lineart mode, a resolution of 75–600 dpi, and Flatbed or ADF sources where the device reports support.
- **Background jobs and live logs** show progress every 1.5 seconds. The page confirmation window lasts 15 minutes. Job time limits depend on the page count and are capped at 30 minutes.
- **Persistent history**. Scan files go to `SCAN_DIR`. Metadata goes to `scan_records`. Each regular user sees their own records. Administrators see all records.
- **Availability check**. `scanimage -L` may report multiple backends such as `hpaio:`, `hpljm1005:`, and `escl:` for one device. Some HP multifunction printers, including the M1005, return SANE's input/output error when opened through `hpaio:`. The UI checks each newly selected device once through `/api/scan/devices/probe`. If it cannot open the device, try `hpljm1005:` or `escl:`.
- **Discovery cache**. `scanimage -L` can take around 17 seconds as the SANE backends run in sequence. `SCAN_DEVICES_CACHE_TTL` defaults to `60s`. Use a longer value such as `24h` for fixed hardware. After connecting a different scanner, click **Refresh** to re-enumerate with `?force=1`.

The HP LaserJet Professional M1136 MFP and some other models require the HP HPLIP plug-in to scan over HPAIO. On a deployment that provides local driver management, sign in as an administrator and choose **Driver Management → HP HPLIP plug-in → Install**. Read the HP license, then choose **Accept and install**. The first installation downloads and verifies the plug-in that matches the container's HPLIP version. If an upgrade changes the HPLIP version, install the matching plug-in from Driver Management. [Issue #136](https://github.com/hanxi/cups-web/issues/136)

> The container uses SANE's `scanimage`. HPLIP's `hp-scan` returned SANE I/O error code 9 even after starting D-Bus with `dbus-daemon --system --fork`. The `scanimage` path was verified on the same host and hardware, including an HP LaserJet M1005 MFP.
>

### Native Chinese Printing and Font Management

Missing fonts can change the line breaks and layout of Chinese government documents and business files that use fonts such as FangSong_GB2312 and Founder XiaoBiaoSong, HeiTi, or KaiTi.

- **Mounted fonts and live refresh**. Put fonts in the host directory mapped to `/data/fonts`, normally `./.data/fonts`. Startup synchronizes them and refreshes the fontconfig cache. During operation, **Refresh font cache** reloads fonts without a container restart.
- **Font management in the web UI**. Administrators can open **Fonts** or `/#/fonts`. Upload `.ttf`, `.ttc`, and `.otf` files, search by name, or delete fonts. The SFNT Name table supplies the real family, weight, and TTC faces, so a file called `1.ttf` can still display as Arial.
- **DOCX font selection**. The native converter checks uploaded TrueType faces, then system fonts. Browsers can use locally selected fonts and, with `DOCX_SHARE_UPLOADED_FONTS=true`, fonts shared by the administrator. System fonts stay on the server.
- **Chinese fallback**. Native conversion looks for common Chinese regular faces in uploads, then system directories, then uses a 9,566-character Noto Sans SC subset (SIL OFL 1.1). Rare or traditional characters may require an additional font. Set `PRINT_FONT_PATH` to an absolute server or container path to use a system TrueType fallback for native conversion. Restart after changes. Invalid files fall back to the embedded font.
- **Preflight for missing fonts**. Before converting a `.docx` or a PDF without embedded fonts, the service checks the required families against installed fonts. If a required font is missing and fallback is disabled, the API returns `422`. The warning dialog offers **Cancel**, **Allow fallback this time**, and **Always allow fallback** so you can decide before submission.

### Printer Drivers

The CUPS image includes Debian's `printer-driver-all` and other common packages. You can install model-specific drivers on demand through the web UI or command line.

**Bundled drivers**

- `printer-driver-all` includes Debian drivers such as splix, c2050, m2300w, and ptouch
- `printer-driver-cups-pdf` provides a virtual PDF printer
- `printer-driver-escpr` supports common Epson ESC/P-R inkjet models
- `printer-driver-foo2zjs` supports ZjStream, Hiperc, and OAKT for some legacy HP, Konica, and Minolta laser printers
- `printer-driver-brlaser` supports older Brother laser printers
- `foomatic-db-compressed-ppds` and `openprinting-ppds` supply a broad PPD library
- `hplip`, `hpijs-ppds`, and `hp-ppd` support HP printers
- `ipp-usb` and CUPS driverless support discover IPP Everywhere, AirPrint, and Mopria devices

**Optional vendor drivers**

| Driver | Command name | Architectures | Example models |
| --- | --- | --- | --- |
| Canon UFR II | `canon-ufr2` | amd64 / arm64 | i-SENSYS LBP/MF, imageCLASS, imageRUNNER |
| Canon CAPT | `canon-capt` | All 🔧 | LBP2900 / LBP2900B |
| HP LaserJet 1020 firmware | `hp-laserjet1020` | All | LaserJet 1020 / 1020 Plus |
| HP foo2zjs firmware | `foo2zjs-firmware` | All 🔧 | LaserJet 1000/1005/1018/P1005/P1006/P1505 |
| Epson ESC/P-R 2 | `escpr2` | amd64 / armhf / arm64 | ET-18100, L8050, L8160, WF-7840 |
| Epson China-market driver | `epson-cn` | amd64 only | L380, L455 |
| Konica Minolta bizhub | `konica-bizhub` | amd64 / arm64 | bizhub 3000MF |
| Sharp PostScript | `sharp` | All | MX-C2622R and other PostScript printers |
| Gutenprint | `gutenprint` | amd64 / arm64 | Many older Epson, Canon, and HP models |

> 🔧 marks drivers built inside the container. A build can take several minutes or longer on small ARM systems. Packages that only need downloading and unpacking usually install in tens of seconds.
>
> Epson ESC/P-R 2 uses prebuilt packages on amd64 and armhf. On arm64 it builds from source and can take several minutes.
>
> The UI disables installation when the vendor lacks a binary for the current architecture and explains why.

### Driver Management in the Web UI

Sign in as an administrator and open **Drivers**.

- **Detection** scans USB and network printers and recommends a matching driver.
- **One-click setup** installs the driver, adds the printer to CUPS with `lpadmin`, and sets A4 as the default paper size.
- **Driver list** shows available drivers, installation status and date, and supported architectures. It also lets you install and remove drivers.
- **Custom drivers** accepts PPD files (`.ppd`) and Debian packages (`.deb`).
- **Persistence** snapshots installed driver files to `.drivers` and restores them when the container is rebuilt.

#### Background Installation

The API returns immediately and installs the driver in the background. A progress card polls every two seconds and shows build and installation logs.

- Canon CAPT, HP foo2zjs firmware, and Epson ESC/P-R 2 on arm64 can take several minutes or longer to compile. The rolling log shows that the task is still active.
- Keep the page open and let the job finish. A page refresh leaves the background installation running, but you can lose the live log in the UI. To follow it from a terminal, run `docker compose logs -f cups`.
- The background job times out after 30 minutes. The page waits up to 35 minutes.

#### One Driver Job at a Time

The apt and dpkg global lock permits one install, removal, or one-click setup at a time. The backend rejects a second driver job or a `.deb` upload while a driver job is active. Wait for it to finish before trying again.

#### Restore Uploaded PPD and Debian Packages

| Upload | After a container restart |
| --- | --- |
| `.ppd` | Restored from `.drivers` into `/usr/share/cups/model/custom` |
| `.deb` | Reinstalled with `dpkg -i` from `.drivers/custom-deb/packages/` |

Debian package scripts perform the actual installation. Archiving the full package lets startup run those scripts again when needed. An already-installed package at the same version or newer is skipped.

> Failed uploads retry at each startup and produce a warning. To stop retries for a particular package, remove its archived file under `./.drivers/custom-deb/packages/`.
>
> `dpkg` executes package installation scripts as **root in the container**. Limit administrator accounts to trusted users and upload packages only from trusted sources. Regular `user` accounts have no access to driver administration. Uploads log the uploader's username for auditing.
>
> Preserve `./.drivers` when rebuilding or backing up the deployment. Removing it or omitting the mount loses the snapshots for manually installed drivers.

CLI driver operations run synchronously:

```bash
# List available drivers
docker compose exec cups driver-list

# Install a driver
docker compose exec cups driver-install canon-ufr2

# List installed drivers
docker compose exec cups driver-list --installed

# Uninstall a driver
docker compose exec cups driver-remove canon-ufr2
```

### Users and Permissions

- **Roles** include `admin` and `user`.
- **Default administrator** `admin/admin` is created on first startup. The protected `admin` account cannot be removed or renamed.
- **Print history** can retain the file, page and copy counts, duplex and color settings, and job status.

### Administration

- **Users** can be created, edited, or deleted. Administrators can change roles and contact details.
- **Print history** can be filtered by username and date range.
- **Retention** removes expired print records and their files. The cleanup runs hourly.
- **Fonts** show real system and custom font family names from the SFNT Name table. Administrators can upload or delete fonts, refresh the cache, and decide whether missing fonts block printing.

### Security

- **Session authentication** uses Gorilla `securecookie` with encryption and signing. The generated keys persist in the database.
- **CSRF protection** validates `X-CSRF-Token` on requests that modify state. GET, HEAD, and OPTIONS are exempt.
- **Passwords** are hashed with bcrypt.

### API Keys ([Issue #113](https://github.com/hanxi/cups-web/issues/113))

API keys let integrations such as WeChat, Feishu, or DingTalk bots and home automation scripts call print APIs directly.

- Open **API keys** in the signed-in navigation or go to `/#/api-keys`.
- Give each key a label and an expiration of 7, 30, 90, or 365 days, or choose no expiration. The full key appears once at creation. Save it securely. You can revoke keys later.
- Send `Authorization: Bearer <key>` or `X-API-Key: <key>` for API authentication. The key inherits its owner's role. Standard `user` keys cannot call admin APIs.
- The `guest` account cannot create or use keys. Only browser sessions can create or revoke keys.

```bash
# List printers
curl -H "Authorization: Bearer cw_XXXXXXXX" https://your-host/api/printers
```

Automation scripts can upload a file to `POST /api/print` with `preset_name` to use a print preset saved by the account. See [Using print presets through the API](docs/en/print-preset-api.md) for examples of finding presets, overriding settings, switching printers, and uploading multiple photos.

## 🛠️ Technology Stack

- **Backend** uses Go 1.27.5, Gorilla Mux, and SQLite through the pure Go `modernc.org/sqlite` driver.
- **Print protocol** uses IPP through [OpenPrinting/goipp](https://github.com/OpenPrinting/goipp).
- **Frontend** uses Vue 3, Vite 7, [Nuxt UI v4](https://ui.nuxt.com/), Tailwind CSS v4, and Vue Router in hash mode.
- **Document conversion** uses the pure Go [`docconvert`](https://github.com/hanxi/docconvert) library shared by native Go and browser WASM.
- **Static assets** ship precompressed. Forward the browser’s `Accept-Encoding` through reverse proxies so the server can send precompressed WASM directly. See the [build and proxy notes](docs/en/docker-build.md#web).
- **Print service** uses [CUPS](https://www.cups.org/) 2.4.x built from source over the apt version.

## 🚀 Quick Start

| Installation | When to use it |
| --- | --- |
| [Docker Compose with separate CUPS and Web services](#docker-deployment) | Deploy two separate services on Linux. The default file includes USB and AirPrint settings. Use the Web Lite override for browser document processing. |
| [Web or Web Lite with an existing CUPS server](#web-only-image-external-cups) | Deploy the web app and connect to an existing CUPS server via TCP or a Unix socket. |
| [Standalone binary](#standalone-binary) | Run the full Web app directly on a host with access to CUPS. |
| [Native fnOS FPK](#native-fnos-installation) | Install the Web FPK in App Center. Connect to an existing CUPS server or install the separate CUPS FPK. |

### Native fnOS installation

Install the Web FPK manually in fnOS App Center and connect it to an existing CUPS server. To run CUPS on fnOS, also install the CUPS FPK for bundled drivers, USB printing, and optional AirPrint. Both packages are available for amd64 and arm64. See the [fnOS installation guide](docs/en/fnos.md).

### Install with AI

Copy the prompt below and paste it into your AI assistant.

```text ai-install-prompt
Using the official CUPS Web quick start (https://github.com/hanxi/cups-web/blob/master/README.en.md#-quick-start), help me choose a deployment for my operating system, printer connection, and any existing CUPS setup, then install CUPS Web and verify that its web interface opens.
```

---

## Docker Deployment

### Prerequisites

- Docker and Docker Compose
- A USB printer if you are connecting a printer directly

### 1. Choose a Compose file

For production, use the `docker-compose.yml` asset from a [stable release](https://github.com/hanxi/cups-web/releases/latest) with split images. The file pins CUPS and Web to that release. If the latest release still uses the combined image, keep its own [v0.2.34 Compose file](https://github.com/hanxi/cups-web/blob/v0.2.34/docker-compose.yml) until the split images are published.

The following **development** configuration tracks `master` and uses `dev-cups` and `dev-web`. Wait for the Docker workflow to publish both images before starting it.

```bash
wget https://raw.githubusercontent.com/hanxi/cups-web/master/docker-compose.yml
```

Compose runs two services. CUPS uses host networking for AirPrint and LAN discovery. Web connects over a shared Unix socket and publishes port `1180` by default. Set `WEB_PORT` to use a different host port. Set `CUPS_WEB_TAG` in `.env` to choose a published split version for both services. Explicit `CUPS_IMAGE` and `WEB_IMAGE` settings take precedence. Check the pair with `docker compose config --images`.

To verify a branch before its images are published, build and start the services from that branch's source directory:

```bash
make docker-build-cups docker-build-web
CUPS_IMAGE=cups-web:cups WEB_IMAGE=cups-web:web docker compose up -d
```

#### Migrating from the combined Docker image

If you recently created or changed a print queue, first check that CUPS has written the latest configuration to `./.etc/printers.conf`. Stop the old deployment and back up `./.etc`, `./.drivers`, `./.data`, and `./.uploads` before replacing the Compose file. Run the new file from the same directory to keep the queues, drivers, users, and print history. Back up `./.scans` separately. The split Web container has no local scanning or driver management screen. Keep the existing installation if you need local scanning until you have set up the full binary with SANE. Install drivers in the CUPS service. A deployment that previously customized `LISTEN_ADDR` can set the corresponding host port via `WEB_PORT`.

The full edition supports [optional upload preprocessing](docs/en/upload-preprocess.md). If you need PDF repair, run it first. The page asks before uploading the current PDF to the administrator’s script. Preview and printing then use the same result.

### 2. Set Environment Variables (Optional)

Create `.env` next to the Compose file:

```bash
CUPSADMIN=print
CUPSPASSWORD=your_cups_password
TZ=Asia/Shanghai
```

### 3. Start the Service

```bash
docker compose up -d
```

### 4. Install a Printer Driver (If Needed)

The CUPS image includes common drivers. For a model-specific driver, run its installer in the CUPS service.

```bash
docker compose exec cups driver-install canon-ufr2
```

### 5. Configure the Printer

To add a printer, open <http://localhost:631>, sign in with the CUPS administrator account, and add it manually.

For a printer connected to a Windows computer, add its SMB share in CUPS. The guide covers a dedicated account, driver setup, and publishing only the web port. [Add a Windows shared printer](docs/en/windows-shared-printer.md)

> After adding a printer, set it to **Shared** in CUPS so the web app can discover it.

### 6. Open the Web App

Open <http://localhost:1180>. The initial username is `admin` and the initial password is `admin`. Change the password after signing in.

> [tzishue/cloud-printer](https://hub.docker.com/r/tzishue/cloud-printer) is an alternative CUPS image with additional model-specific drivers.

---

## Standalone CUPS Image

`hanxi/cups-web:latest-cups` runs the CUPS print service on its own or alongside the Web image. `docker-compose.split.yml` connects the two services over a private network and publishes the Web port (1180 by default). CUPS queues, spool, and drivers use separate volumes from Web data.

```bash
docker compose -f docker-compose.split.yml up -d
docker compose -f docker-compose.split.yml exec cups lpstat -p
```

The bridge example is suitable for printers configured by address. The default `docker-compose.yml` supports LAN AirPrint discovery and USB hotplug. To run CUPS on its own, run `docker compose up -d cups` from the directory containing the default configuration.

### Browser conversion component

Web and Web Lite download the matching WASM from GitHub on the server when a browser first needs conversion. Direct printing of prepared PDFs works offline. For offline installation, open **Administration → Browser document conversion**, follow **Download matching WASM file** and upload the original `.wasm.br` file there. The administrator can also install it in advance or turn off automatic download. See [component storage and upgrades](docs/en/pdf-pipeline.md#browser-conversion-component).

## Web Lite Preview

Web Lite accepts prepared PDFs and provides login, print settings, IPP submission, and print records. The browser uses Go/WASM to convert DOC, DOCX, XLS, XLSX, PPT, PPTX, OFD, images, and text, and to assemble invoice and ID card print sheets. The single-file `cups-web-lite-*` binary includes the UI and Chinese fallback font. Build locally with `make lite`.

```bash
docker compose -f docker-compose.yml -f docker-compose.web.lite.yml up -d
```

For an existing CUPS server, use `docker-compose.web.yml` as the base configuration. For TCP, set `CUPS_HOST` and apply the Lite override. For a host Unix socket, apply both the socket and Lite overrides:

```bash
docker compose -f docker-compose.web.yml -f docker-compose.web.socket.yml \
  -f docker-compose.web.lite.yml up -d
```

The Web Lite container image is available on the development channel only. Use the override with the development Compose files. Build locally with `make docker-build-web-lite` and choose the local image with `WEB_LITE_IMAGE=cups-web:web-lite`. The Lite server accepts prepared PDFs only. Photo printing mode and scheduled jobs use the full edition.

## Web-Only Image (External CUPS)

Use the web-only image when you already run CUPS. It provides the web interface, multiple users, print records, and Office, OFD, and PDF conversion. It connects to CUPS over TCP via `CUPS_HOST` or over a Unix socket via `CUPS_SOCKET_PATH`.

Web prepares Office, OFD, and PDF files in the browser by default. Go on the server handles API requests and scheduled jobs; the Web image contains no Office software. If browser conversion cannot handle a file, the app asks before uploading the original to the Go server. Preview and printing use the same generated PDF.

| Tags | Contents |
| --- | --- |
| `hanxi/cups-web:latest-web` / `dev-web` / `vX.Y.Z-web` | Web app for an external CUPS server |

Install drivers and share the printers in external CUPS first. Verify that the web container can reach its IPP service. External CUPS handles printer configuration, driver installation, and AirPrint. The web-only image omits local USB scanning and driver-management tools and runs without a USB mount or privileged mode.

For TCP, add the CUPS address to `.env`:

```dotenv
CUPS_HOST=192.168.1.100:631
```

Start the service using the repository's [docker-compose.web.yml](docker-compose.web.yml):

```bash
docker compose -f docker-compose.web.yml up -d
```

Open <http://localhost:1180>, sign in with `admin/admin`, and change the password. The database and uploads persist in `./.data` and `./.uploads`.

Use a host reachable from the web container or a CUPS service in the same Docker network, in `host:port` format. Inside the web container, `localhost` refers to that container. When using a separate CUPS container, attach both services to the same Docker network and follow the CUPS image's setup instructions.

### Connect Through a Unix Socket

On one host, you can share the CUPS runtime directory and connect over its socket. Enable the listener in the external `cupsd.conf`:

```conf
Listen /var/run/cups/cups.sock
```

When connecting to CUPS on the host, use the repository's [socket Compose override](docker-compose.web.socket.yml):

```bash
docker compose -f docker-compose.web.yml -f docker-compose.web.socket.yml up -d
```

The override mounts the host's `/var/run/cups` read-only in the web container and sets `CUPS_SOCKET_PATH=/var/run/cups/cups.sock`. If CUPS uses a different runtime directory on the host, set `CUPS_SOCKET_DIR` in `.env`. The socket configuration takes precedence over `CUPS_HOST`.

For two containers, mount the same runtime volume in both services. Adapt this example to your service and volume names:

```yaml
services:
  cupsd:
    volumes:
      - cups_runtime:/var/run/cups
  web:
    image: hanxi/cups-web:latest-web
    ports:
      - "1180:8080"
    environment:
      CUPS_SOCKET_PATH: /var/run/cups/cups.sock
    volumes:
      - cups_runtime:/var/run/cups:ro
      - ./.data:/data
      - ./.uploads:/uploads
    restart: unless-stopped
volumes:
  cups_runtime:
```

Mount the whole directory so the web container follows socket recreation when CUPS restarts. The web process still needs permission to traverse the directory and connect to the socket. Unix permissions apply to read-only mounts as usual.

`CUPS_SOCKET_PATH` must be an absolute path visible inside the web process's environment. After it is set, a missing socket, permission error, or connection failure aborts the request and logs the cause. The web app keeps printer URIs in HTTP or IPP format and uses `localhost:631` as the placeholder host. Network communication uses the Unix socket. Historical print records and schedules use the same connection. If you switch CUPS servers, preserve the names of the queues they reference.

Socket mode uses the configured socket as its fixed destination. `PRINTER_HOST_ALLOWLIST` and `PRINTER_BLOCK_PRIVATE` apply to TCP only. External CUPS continues to enforce its access policy and manage drivers, queues, and AirPrint.

Build the web-only image locally if you need it before a new tag is available:

```bash
make docker-build-web
# Set the image in docker-compose.web.yml to cups-web:web, then start it.
```

---

## Standalone Binary

Use the binary when you already operate a CUPS server. Install and configure CUPS and your printer drivers separately.

- **Driver installation**. The CUPS image supplies `driver-install` and the persistence directory `/opt/cups-drivers`. Without those files, the **Drivers** page displays drivers as uninstalled and disables installation. Direct API calls to install them fail with `no such file or directory`. Use the host package manager, such as `apt install printer-driver-*`, or the CUPS administration UI.
- **Printer discovery** needs `lpinfo` from the `cups-client` package. The scan action reports `failed to detect printers` when it is missing.
- **Document processing** uses pure Go libraries. The browser prepares preview and print PDFs; Go on the server handles API and scheduled conversion.

### 1. Download the Binary

Find a build for your platform in [GitHub Releases](https://github.com/hanxi/cups-web/releases).

| Platform | Architecture | Filename |
| --- | --- | --- |
| Linux | amd64 | `cups-web-linux-amd64` |
| Linux | arm64 | `cups-web-linux-arm64` |
| Linux | armv7 | `cups-web-linux-armv7` |
| Linux | loong64 | `cups-web-linux-loong64` |
| macOS | amd64 | `cups-web-darwin-amd64` |
| macOS | arm64 | `cups-web-darwin-arm64` |
| Windows | amd64 | `cups-web-windows-amd64.exe` |

```bash
wget https://github.com/hanxi/cups-web/releases/latest/download/cups-web-linux-amd64
chmod +x cups-web-linux-amd64
```

### 2. Configure and Run

```bash
export CUPS_HOST=localhost:631
export DB_PATH=./data/cups-web.db
export UPLOAD_DIR=./uploads
export LISTEN_ADDR=:8080

./cups-web-linux-amd64
```

The command-line flag overrides the environment:

```bash
./cups-web-linux-amd64 -addr :8080
```

> Document conversion does not require LibreOffice, Java, or Ghostscript. An external CUPS service provides printers and drivers.

### 3. Open the Web App

Open <http://localhost:8080> and sign in with `admin/admin`.

---

## ⚙️ Configuration

### Environment Variables

| Variable | Description | Default |
| --- | --- | --- |
| `LISTEN_ADDR` | Web listen address | `:8080` |
| `WASM_OFFLINE` | Block server downloads of the browser component. Manual upload stays available. | `false` |
| `DB_PATH` | SQLite database path | `data/cups-web.db` |
| `UPLOAD_DIR` | Directory for uploaded files | `uploads` |
| `CUPS_HOST` | CUPS address | `localhost` |
| `CUPS_SOCKET_PATH` | Absolute path to the CUPS Unix socket. Takes precedence over `CUPS_HOST` when set | Empty (TCP) |
| `CUPSADMIN` | CUPS administrator username | `print` |
| `CUPSPASSWORD` | CUPS administrator password | `print` |
| `TZ` | Time zone | `Asia/Shanghai` |
| `COOKIE_SECURE` | Session and CSRF cookie `Secure` flag. `auto` follows the request protocol. `true` always sets the flag. `false` always omits it | `auto` |
| `TRUSTED_ORIGINS` | Comma-separated allowed origins such as `https://print.example.com`. Set when the origin check rejects a known deployment | Empty |
| `OIDC_ENABLED` | Enable OIDC single sign-on. Also needs `OIDC_ISSUER` / `OIDC_CLIENT_ID` / `OIDC_CLIENT_SECRET` / `OIDC_REDIRECT_URL`; `OIDC_LOCAL_LOGIN=admin-only` keeps local sign-in for the administrator only. See [docs/en/oidc.md](docs/en/oidc.md) | `false` |
| `PASSKEY_ENABLED` | Enable passkey sign-in (discoverable credentials, no username needed). Requires HTTPS and a domain. See [docs/en/passkey.md](docs/en/passkey.md) | `false` |
| `PASSKEY_RP_ID` | Passkey RP ID: a domain name, not an IP. Required when enabled | Empty |
| `PASSKEY_RP_ORIGINS` | Allowed full origins, comma-separated. Falls back to `TRUSTED_ORIGINS` | Empty |
| `PASSKEY_RP_NAME` | Passkey display name | `CUPS Web` |
| `PRINTER_HOST_ALLOWLIST` | Comma-separated printer URI host allowlist for SSRF protection | Empty (no allowlist) |
| `PRINTER_BLOCK_PRIVATE` | Reject printer URIs that resolve to private addresses when `true` | `false` |
| `SCAN_DIR` | Output directory for local scanning | `scans` |
| `SCAN_DEVICES_CACHE_TTL` | Scanner discovery cache lifetime as a Go duration, such as `60s` or `24h`. `scanimage -L` can take around 17 seconds. A longer lifetime keeps page transitions fast, and **Refresh** sends `?force=1` to rediscover connected devices. Values of zero or less disable caching | `60s` |
| `FONTS_DIR` | Custom font directory. The container uses `/data/fonts`, backed by `./.data/fonts` | `/data/fonts` in the container or `data/fonts` on the host |

> `.env.example` lists `CUPSADMIN`, `CUPSPASSWORD`, and `TZ` for the standalone CUPS service and examples for `CUPS_HOST` and `CUPS_SOCKET_PATH` for web-only deployments. The CUPS service has defaults for these settings. A web-only deployment needs the external CUPS address or socket.
>
> `DB_PATH` and `UPLOAD_DIR` default to relative paths. The image's working directory is `/`, so they resolve to `/data/cups-web.db` and `/uploads/`, as configured in the volume mappings.
>
>
> `COOKIE_SECURE=auto` sets `Secure` for direct HTTPS (`r.TLS`) and when the reverse proxy sends `X-Forwarded-Proto: https`. Plain HTTP on the LAN continues to work. If the proxy reports HTTPS while the client uses HTTP, the browser can lose the session immediately after login. Set `COOKIE_SECURE=false` for that HTTP deployment.
>
> `TRUSTED_ORIGINS` is usually unnecessary. Behind a reverse proxy, the origin check can use `X-Forwarded-Host`. [Reverse proxy guide](docs/en/reverse-proxy.md)

### Command-Line Flags

| Flag | Description |
| --- | --- |
| `-addr` | Listen address. Overrides `LISTEN_ADDR` |

### Web Listen Address

Set the Web server's listen address with `LISTEN_ADDR` or `-addr`.

| Address | Listens on |
| --- | --- |
| `0.0.0.0:1180` | All IPv4 interfaces |
| `:1180` | All available interfaces, accepting IPv4 and IPv6 on dual-stack systems |
| `[::]:1180` | IPv6 wildcard, also accepting IPv4 on dual-stack systems |
| `127.0.0.1:1180` / `[::1]:1180` | The respective IPv4 / IPv6 loopback address, reachable only from the local machine |

If your deployment used `0.0.0.0:1180` to accept IPv6 connections, switch to `:1180` when upgrading.

### Default Ports

- CUPS uses `631` for IPP and administration. With host networking in Docker, CUPS listens on port `631` of the host. [Issue #107](https://github.com/hanxi/cups-web/issues/107)
- The standalone web binary listens on `8080`. Compose publishes Web on the host port set by `WEB_PORT`, which defaults to `1180`.

### Persistent Data

The default Compose mounts are listed below.

| Host path | Container path | Data |
| --- | --- | --- |
| `./.etc` | `/etc/cups` | CUPS configuration, printer queues, and PPDs |
| `./.data` | `/data` | SQLite database and custom fonts in `./.data/fonts` |
| `./.uploads` | `/uploads` | Original files and converted PDFs |
| `./.drivers` | `/opt/cups-drivers/data` | Manually installed driver snapshots. Removing this volume loses those drivers on rebuild |

The following mounts support USB printer discovery and hot-plugging.

| Host path | Container path | Purpose |
| --- | --- | --- |
| `/dev/bus/usb` | `/dev/bus/usb` | Mount the directory so new device nodes become visible when the printer is switched on |
| `/run/udev` | `/run/udev` (read-only) | Exposes device attributes to libusb. Omit when the host has no such directory |

> When upgrading, remove the old `/run/dbus/system_bus_socket` bind mount. It came from the original AirPrint setup and can prevent container D-Bus and Avahi from starting on a host without Avahi. With host networking, the Avahi instance in the container handles discovery and announcements on the LAN. [Issue #94](https://github.com/hanxi/cups-web/issues/94) · [Issue #107](https://github.com/hanxi/cups-web/issues/107)

### Other Compose Options

| Option | Purpose |
| --- | --- |
| `network_mode: host` | Carries mDNS/DNS-SD multicast on UDP `5353` for LAN discovery and AirPrint. CUPS binds directly to host port `631`. Host Avahi can compete for `5353` and cannot publish for CUPS in the container because the instances use separate D-Bus buses. Stop host Avahi if it conflicts. [Issue #107](https://github.com/hanxi/cups-web/issues/107) |
| `hostname: CUPS` | Avahi announces AirPrint and IPP Everywhere as `CUPS.local` |
| `WEB_PORT=1180` | Host port for the Web app |
| `user: root` | Lets the container run cupsd, `lpadmin`, and `dpkg` and modify driver directories such as `/usr/lib/cups` and `/usr/share/ppd` |
| `security_opt: [apparmor:unconfined]` | Avoids AppArmor denials affecting the CUPS service in environments such as Proxmox VE LXC. [Issue #91](https://github.com/hanxi/cups-web/issues/91) |
| `device_cgroup_rules: ['c 189:* rmw']` | Gives the container access to USB character devices (major 189). [Issue #81](https://github.com/hanxi/cups-web/issues/81) |
| `privileged: true` | Enables full sysfs access for libusb on ARM or embedded platforms, such as Raspberry Pi or Amlogic devices with Armbian. On x86, the device cgroup rule usually suffices. [Issue #110](https://github.com/hanxi/cups-web/issues/110) |

---

## 📖 Usage Guide

### Supported Formats

| Type | Extensions | Processing |
| --- | --- | --- |
| PDF | `.pdf` | Prints directly |
| Images | `.jpg` `.jpeg` `.png` `.gif` `.heic` | Converts to PDF and can combine multiple images |
| Office | `.doc` `.docx` `.xls` `.xlsx` `.ppt` `.pptx` | Converted in Go. When warned of font substitution or layout changes, check page breaks, table column widths and image placement in the preview. |
| OFD | `.ofd` | Converts with ofdrw |
| Text | `.txt` `.md` `.html` | Renders to PDF on the server |

### Print a Document

1. Select a printer.
2. Upload a file or a group of images.
3. Preview the PDF and adjust the print settings.
4. Submit the job. CUPS Web saves the record and sends the job to CUPS.

> Use PDF Workbench to merge, split, crop, or compress PDFs before printing. Your browser processes the files on your device, and you can upload the resulting PDF to CUPS Web. [PDF Workbench on GitHub](https://github.com/hanxi/pdf-workbench)

### Administrator Features

- **User management** creates, edits, and deletes users. The default `admin` account keeps its name and role.
- **Print records** can be filtered by user and date. Administrators can download original files.
- **System settings** control the number of days to keep records. `0` keeps them indefinitely.
- **Driver management** discovers printers, installs and removes drivers, and uploads custom PPDs and Debian packages. One background task at a time runs with live logs.

---

## 🔧 Advanced Configuration

### Reverse Proxy and HTTPS

Use a reverse proxy such as Nginx for external access.

```nginx
server {
    listen 443 ssl;
    server_name example.com;

    ssl_certificate     /path/to/cert.pem;
    ssl_certificate_key /path/to/key.pem;

    # Allow print uploads up to 200 MB.
    client_max_body_size 200m;

    location / {
        proxy_pass http://localhost:1180;

        proxy_set_header Host              $host;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-Host  $host;

        # Allow long conversions and driver installations.
        proxy_read_timeout    300s;
        proxy_send_timeout    300s;
        proxy_request_buffering off;
    }
}
```

> Keep all five `proxy_set_header` directives. Dropping `Host` or `X-Forwarded-Host` can cause the origin check to reject login and produce an incorrect-password message. Dropping `X-Forwarded-Proto` can prevent HTTPS cookies from receiving the `Secure` flag. [Issue #99](https://github.com/hanxi/cups-web/issues/99)
>
> The guide covers troubleshooting, Caddy and Traefik, and serving under a URL subpath. [Reverse proxy guide](docs/en/reverse-proxy.md)

### Change the Ports

The default Compose configuration uses host networking. [Issue #107](https://github.com/hanxi/cups-web/issues/107)

- **Web**. Change `LISTEN_ADDR` in Compose or `.env`. The default is `:1180`.

  ```dotenv
  LISTEN_ADDR=:YOUR_WEB_PORT
  ```

  To listen only on IPv4, set `LISTEN_ADDR=0.0.0.0:1180`. See [Web Listen Address](#web-listen-address).

- **CUPS**. Edit the listener in `./.etc/cupsd.conf` and restart the container if you must change port `631`. IPP and AirPrint clients commonly expect `631`.
- **Bridge networking**. For deployments without printer discovery or AirPrint multicast, remove `network_mode: host` and `LISTEN_ADDR` and publish ports with `ports: ["YOUR_CUPS_PORT:631", "YOUR_WEB_PORT:8080"]`. For SMB printing with only the web port published, see [Add a Windows shared printer](docs/en/windows-shared-printer.md).

### Back Up Data

```bash
cp ./.data/cups-web.db /backup/location/
tar -czf uploads-backup.tar.gz ./.uploads/
tar -czf cups-config-backup.tar.gz ./.etc/
tar -czf drivers-backup.tar.gz ./.drivers/
```

> Include `.drivers` because it contains the snapshots of manually installed third-party drivers. Snapshots are architecture-specific. Restoring an amd64 snapshot on arm64 prompts you to remove and reinstall the driver for arm64.

---

## ❓ FAQ

### I Forgot the Administrator Password

Deleting the database and restarting resets the administrator to `admin/admin` and **erases all application data in the database**.

```bash
docker compose down
rm ./.data/cups-web.db
docker compose up -d
```

### A Printer Does Not Appear in the Web App

1. Check that CUPS lists the printer at <http://localhost:631>.
2. Confirm that the printer is set to **Shared**.
3. Restart the container with `docker compose restart cups`.

### A USB Printer Does Not Appear After It Is Powered On

The current `docker-compose.yml` supports hot-plugging by mounting `/dev/bus/usb` and using `device_cgroup_rules` with `privileged: true`. On x86 the cgroup rule is usually sufficient, so you can omit privileged mode if the hardware works with it disabled.

### AirPrint or LAN Printer Discovery Fails

AirPrint advertisements and CUPS discovery of `dnssd://xxx._ipp._tcp.local` use mDNS multicast on UDP `5353`. Docker bridge networking does not pass this LAN multicast between the host and container by default. The default Compose configuration uses `network_mode: host` so Avahi in the container can advertise and discover printers on the LAN. [Issue #107](https://github.com/hanxi/cups-web/issues/107)

1. Use the current Compose setup with `network_mode: host`, without `ports:` or a `/run/dbus/system_bus_socket` mount. The old D-Bus bind mount could prevent the container's D-Bus or Avahi from starting on hosts without Avahi. [Issue #94](https://github.com/hanxi/cups-web/issues/94)
2. Inspect startup warnings with `docker compose logs cups | grep -i 'dbus\|avahi'`.
3. If the host runs Avahi, check for a conflict on UDP `5353`. Its separate D-Bus bus prevents it from advertising for the instance in the container. In case of a conflict, stop host Avahi with `sudo systemctl disable --now avahi-daemon` and restart the container.
4. Check your router or access point for multicast filtering. Retest using the same access point.

Check Avahi inside the container:

```bash
# List LAN services such as _ipp._tcp or _pdl-datastream._tcp.
docker compose exec cups avahi-browse -art
# Resolve the .local name through libnss-mdns.
docker compose exec cups getent hosts CUPS.local
```

### Installed Drivers Disappear

Confirm the driver persistence mount in `docker-compose.yml`:

```yaml
volumes:
  - ./.drivers:/opt/cups-drivers/data
```

CUPS Web restores drivers from `.drivers` on container recreation. Deleting that directory removes the snapshots for all manually installed drivers. Reinstall those drivers from **Drivers**.

Uploaded `.ppd` files are restored individually. An uploaded `.deb` is archived and reinstalled through `dpkg -i` unless the same or a newer version is already present. The UI lists installed packages.

### Driver Installation Is Still Running

The installation runs in the background. The progress card updates every two seconds and shows live logs.

- Canon CAPT, HP foo2zjs firmware, and arm64 Epson ESC/P-R 2 compile from source. A build can take more than ten minutes on small ARM hosts.
- Let the current job finish while the log is advancing. Refreshing the page can clear the live log, and additional attempts will be rejected.
- Follow the log separately with `docker compose logs -f cups`.
- Background jobs time out after 30 minutes. The page waits up to 35 minutes and shows an error if the operation times out.

### A Driver Job Is Already Running

The apt and dpkg global lock allows only one installation, removal, or one-click setup job at a time. Debian package uploads are blocked during the job. Retry when the current job finishes.

### The Install Button Is Disabled

Hover over the button to see the reason.

- **Unsupported architecture**. Some vendors only publish binaries for specific platforms. The Epson China-market driver is amd64 only, Canon UFR II supports amd64 and arm64, and Gutenprint has no armhf package in the project. Try a bundled or driverless/IPP Everywhere driver that supports your printer.
- **Missing installation script**. A standalone binary or a trimmed image may omit the driver scripts from the standard image.

### Printing Fails in Proxmox VE LXC With an AppArmor Denial

Use `security_opt: [apparmor:unconfined]` in the service. The current Compose file includes it. Enable **Nesting** and **Keyctl** for the Proxmox LXC container.

### Office or OFD Conversion Fails

- The conversion timeout is **60 seconds**. Large or complex documents can exceed it.
- Verify the original file opens correctly. If needed, export it to PDF on your computer and upload that copy.
- Check `docker compose logs -f cups`.

### Chinese Documents Have Layout Problems or Report Missing Fonts

CUPS Web bundles open-source Source Han Serif and Source Han Sans. Documents that use commercial fonts such as FangSong_GB2312, KaiTi_GB2312, or Founder XiaoBiaoSong can show wrong line breaks, overlapping characters, or layout shifts when those fonts are missing. With preflight blocking enabled, the service stops submission and lists missing families.

1. **Upload in the web UI**. As an administrator, open **Fonts** (`/#/fonts`) and upload the appropriate `.ttf`, `.otf`, or `.ttc` files. CUPS Web reads the real family names and reloads the fonts immediately.
2. **Use the Docker volume for bulk setup**. Place fonts in `./.data/fonts` on the host, mapped to `/data/fonts` in the container. Refresh the font cache or restart the container to synchronize files and refresh the fontconfig cache.
3. **Allow substitution for a temporary print**. Enable font fallback in **Fonts** to use the bundled Source Han fonts when originals are unavailable.

### View Logs

```bash
docker compose logs -f cups
```

---

## 🤝 Contributing

Issues and pull requests are welcome. [Development conventions](docs/en/conventions.md)

## 📈 Star History

<div align="center">

[![Star History Chart](https://star-history.dera.page/svg?repos=hanxi/cups-web&type=Date)](https://star-history.dera.page/#hanxi/cups-web&Date)

Star the repository to help people discover it.

</div>

## 💖 Support the Project

### ⭐ Star the Project

Star the project on GitHub to help others find it.

### 💰 Sponsor the Project

- [Afdian](https://afdian.com/a/imhanxi)
- Scan the QR code to leave a tip.

<p align="center">
  <img src="https://i.v2ex.co/7Q03axO5l.png" alt="Sponsorship QR code" width="300">
</p>

Thank you for supporting the project.

## 📄 License

CUPS Web is distributed under the MIT License. [LICENSE](LICENSE)
