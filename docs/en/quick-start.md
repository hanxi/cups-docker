# Quick Start

Use the default Compose setup on Linux for USB printers or AirPrint. With an existing print server, run Web alone. On fnOS, [install native packages](fnos.md).

## Docker Deployment

Download Compose files from the same [release](https://github.com/hanxi/cups-web/releases/latest). Release files pin image versions. Source files track development builds. For an all-in-one release, follow its own README.

In `docker-compose.yml`, CUPS uses host networking and privileged mode for USB access. Web connects over a shared Unix socket. Create `.env` in the same directory and replace the example password before starting.

```dotenv
CUPSADMIN=print
CUPSPASSWORD=replace-this-password
WEB_PORT=1180
```

```sh
docker compose config --images
docker compose up -d
docker compose ps
```

At `http://server:631/admin`, sign in with the CUPS account, then add and share a printer. [Install any required drivers](driver-management.md) in the CUPS container first.

For printers with known addresses, use `docker compose -f docker-compose.split.yml up -d` to expose only the Web port. See [Windows shared printers](windows-shared-printer.md).

## Connect to an existing CUPS server

Install drivers and share the queue on the CUPS server, then choose one connection method.

**TCP** requires an address reachable from the container. Inside the container, `localhost` refers to Web itself.

```sh
CUPS_HOST=192.168.1.100:631 docker compose -f docker-compose.web.yml up -d
```

**Unix socket** mounts `/var/run/cups` by default. Set `CUPS_SOCKET_DIR` for a different host directory. The socket takes precedence over TCP with no fallback.

```sh
docker compose -f docker-compose.web.yml -f docker-compose.web.socket.yml up -d
```

## Standalone Binary

Download the `cups-web-*` executable for your platform. This Linux amd64 example connects to local CUPS.

```sh
chmod +x cups-web-linux-amd64
CUPS_HOST=localhost:631 ./cups-web-linux-amd64 -addr :8080
```

## First print

Open `http://server:1180` (port `8080` for the binary). Sign in with `admin` / `admin` and change the password immediately. Select a printer and print a one-page PDF. If the list is empty, see the [FAQ](faq.md).

## Web Lite

Lite converts documents in the browser and accepts finished PDFs on the server. Scheduling and server-side conversion require the full version. Download a `cups-web-lite-*` binary or use the development-only image with the repository’s Compose override.

```sh
docker compose -f docker-compose.yml -f docker-compose.web.lite.yml up -d
```

## Migrate from the all-in-one image

Check that `.etc/printers.conf` contains the latest queues. Stop the old service, [back up the data](configuration.md) and save `.scans` separately. Replace the Compose file in place, move the port from `LISTEN_ADDR` to `WEB_PORT`, start both services and check queues and history. Set up the full binary with SANE before migrating if you need scanning.

## Install with an AI assistant

```text ai-install-prompt
Follow https://github.com/hanxi/cups-web/blob/master/docs/en/quick-start.md to install CUPS Web for my operating system, printer connection and existing CUPS setup. Verify that the web interface and print queue are available.
```
