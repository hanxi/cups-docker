# Building Docker images

| Build command | Dockerfile target | Local image |
| --- | --- | --- |
| `make docker-build` | `aio-runtime` | `cups-web:aio` |
| `make docker-build-web` | `web-runtime` | `cups-web:web` |
| `make docker-build-cups` | `cups-runtime` | `cups-web:cups` |
| `make docker-build-web-lite` | `web-lite-runtime` | `cups-web:web-lite` |

The default `runtime` builds AIO. The separate `agent-builder` uses the `cups_agent` build tag to omit frontend assets. Web and Lite share the frontend. Lite uses `scratch` and omits native conversion. CUPS builds from source and includes Ghostscript for print filters. See [architecture](architecture.md).

AIO and CUPS include `smbclient`, `smbspool` and the CUPS SMB backend for [Windows shared printers](windows-shared-printer.md).

## Local verification

```sh
make docker-build
AIO_IMAGE=cups-web:aio docker compose up -d
docker compose ps
docker compose exec cups lpstat -r
```

Follow [Quick Start](quick-start.md) to add a printer and print a test page. For conversion changes, run `make test-docconvert-parity` to compare native and browser output.

## Releases

Stable tags `latest`, `latest-aio`, `vX.Y.Z` and `vX.Y.Z-aio` reference the same multi-architecture image. Split images use `-cups` and `-web`. Development tags include `dev`, `dev-aio`, `dev-cups`, `dev-web` and `dev-web-lite`. Release Compose assets pin versions and exclude Lite.

Check `docker compose config --images` before pulling. Images and binaries build separately, so verify that the matching images are available.
