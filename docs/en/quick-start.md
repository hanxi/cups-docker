# Quick Start

Use the default Compose setup on Linux for USB printers or AirPrint. With an existing print server, run Web alone. On fnOS, [install native packages](fnos.md).

## Docker Deployment

Download Compose files from the same [release](https://github.com/hanxi/cups-web/releases/latest). Release files pin image versions. Source files track development builds.

The default `docker-compose.yml` (AIO) runs Web, CUPS and Agent in one privileged container with host networking for USB and LAN discovery. Use a trusted host and restrict access to ports 631 and 1180. Create `.env` beside the file and change the password.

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

At `http://server:631/admin`, sign in with the CUPS account, then add and share a printer. [Install any required drivers](driver-management.md) through Web or the CUPS container first.

## Split deployments

- For USB or AirPrint, run `docker compose -f docker-compose.socket.yml up -d`. Only CUPS runs privileged. Web connects to CUPS and Agent through Unix sockets.
- For network devices with known addresses, run `docker compose -f docker-compose.split.yml up -d`. Bridge networking exposes only Web, uses named volumes and has no USB mapping. Multicast discovery may be limited. See [Windows shared printers](windows-shared-printer.md).

Use matching Web and CUPS images. Keep the same `-f` argument for subsequent Compose commands.

In AIO and split deployments, administrators can use **Administration → Drivers → Add Windows shared printer** to test SMB access, select a driver and add a queue. See the [Windows printer tutorial](windows-shared-printer.md).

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

Open `http://server:1180` (port `8080` for the binary). Sign in with `admin` / `admin` and change the password immediately. Choose a printer, preview a one-page PDF and [print it](usage.md). If the list is empty, see the [FAQ](faq.md).

## Web Lite

Lite converts documents in the browser and accepts finished PDFs on the server. Scheduling and server-side conversion require the full version. Download a `cups-web-lite-*` binary or use the development-only image with the repository’s Compose override.

```sh
docker compose -f docker-compose.socket.yml -f docker-compose.web.lite.yml up -d
```

## Upgrades and migration

Let jobs finish, run `docker compose down` with the old configuration, keep the volumes and [back up the data](configuration.md). To keep the previous two-container default, use `docker-compose.socket.yml`. To switch to AIO, replace the default file in place. Both use the same bind mounts and `WEB_PORT`. Migrate bridge volumes to the corresponding directories first. Verify queues, history files and scans.

## Install with an AI assistant

```text ai-install-prompt
Follow https://github.com/hanxi/cups-web/blob/master/docs/en/quick-start.md to install CUPS Web for my operating system, printer connection and existing CUPS setup. Verify that the web interface and print queue are available.
```
