# Configuration and backups

## Docker Compose

Create `.env` next to the Compose file and run `docker compose up -d` after changes. Compose reads only the settings referenced in the file. Add other Web variables to `services.cups.environment` for AIO or `services.web.environment` for split deployments.

| Variable | Default | Purpose |
| --- | --- | --- |
| `WEB_PORT` | `1180` | AIO listening port, mapped to Web port 8080 in split mode |
| `CUPSADMIN` / `CUPSPASSWORD` | `print` / `print` | CUPS credentials. Change the password before starting |
| `TZ` | `Asia/Shanghai` | Service time zone |
| `CUPS_WEB_TAG` | File default | Image tag prefix. Override with `AIO_IMAGE` for AIO or `CUPS_IMAGE` and `WEB_IMAGE` for split mode |

## Web environment variables

Defaults below apply to the standalone binary. Scanner settings apply only to deployments with local scanning.

| Variable | Description | Default |
| --- | --- | --- |
| `LISTEN_ADDR` | Web listen address | `:8080` |
| `WASM_OFFLINE` | Block server downloads of the browser component. Manual upload stays available. | `false` |
| `GITHUB_PROXY` | Reverse-proxy prefix for GitHub assets (browser component, driver install scripts, one-click font install, the CUPS source fetched during the image build), such as `https://mirror.example.com`, placed in front of the original address. `off` / `direct` / `none` uses GitHub upstream only. For the image build pass it with `docker build --build-arg GITHUB_PROXY=…` | Empty (built-in public mirrors in order, then GitHub upstream) |
| `DB_PATH` | SQLite database path | `data/cups-web.db` |
| `UPLOAD_DIR` | Directory for uploaded files | `uploads` |
| `CUPS_HOST` | CUPS address | `localhost` |
| `CUPS_SOCKET_PATH` | Absolute path to the CUPS Unix socket. Takes precedence over `CUPS_HOST` when set | Empty (TCP) |
| `CUPS_AGENT_SOCKET` | Absolute path to the CUPS Agent Unix socket. Web and agent must agree on it. Its directory must not be writable or traversable by others (`0700` / `0750`), otherwise the agent refuses to start | `/run/cups-agent/agent.sock` |
| `CUPS_AGENT_SOCKET_MODE` | Octal permissions for the socket the agent creates. Relaxing it hands root-level driver management to every process that can reach the socket; use only in controlled environments | `0600` |
| `CUPS_DRIVER_HOST_INSTALL` | `1` allows `.deb` uploads in single-file deployments (package scripts run as root on the host and are not covered by the driver snapshot) | Empty (disabled) |
| `COOKIE_SECURE` | Session and CSRF cookie `Secure` flag. `auto` follows the request protocol. `true` always sets the flag. `false` always omits it | `auto` |
| `TRUSTED_ORIGINS` | Comma-separated allowed origins such as `https://print.example.com`. Set when the origin check rejects a known deployment | Empty |
| `PRINTER_HOST_ALLOWLIST` | Comma-separated printer URI host allowlist for SSRF protection | Empty (no allowlist) |
| `PRINTER_BLOCK_PRIVATE` | Reject printer URIs that resolve to private addresses when `true` | `false` |
| `SCAN_DIR` | Output directory for local scanning | `scans` |
| `SCAN_DEVICES_CACHE_TTL` | Discovery cache lifetime. Nonpositive values disable caching | `60s` |
| `FONTS_DIR` | Custom font directory. The container uses `/data/fonts`, backed by `./.data/fonts` | `/data/fonts` in the container or `data/fonts` on the host |

`-addr` overrides `LISTEN_ADDR`. Set `PRINT_FONT_PATH` to a readable TrueType font. `DOCX_SHARE_UPLOADED_FONTS=true` lets browsers use uploaded fonts. Sharing is off by default.

For sign-in settings, see [OIDC](oidc.md), [Passkey](passkey.md) and [reverse proxies](reverse-proxy.md).

## Backups

Before upgrading the default deployment, let jobs finish and stop the services. Back up `.etc` (queues and PPDs), `.drivers` (drivers), `.data` (database, fonts and conversion components), `.uploads` (print files), `.scans` (scan files) and `.env`. Restore them in place before starting. For bridge deployments, back up the named volumes listed in the Compose file.
