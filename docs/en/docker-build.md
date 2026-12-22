# Building Docker images

| Build command | Dockerfile target | Local image |
| --- | --- | --- |
| `make docker-build-web` | `web-runtime` | `cups-web:web` |
| `make docker-build-cups` | `cups-runtime` | `cups-web:cups` |
| `make docker-build-web-lite` | `web-lite-runtime` | `cups-web:web-lite` |

The default `runtime` target builds full Web. Web and Lite share the frontend. Lite uses `scratch` and omits native conversion. CUPS builds from source and includes Ghostscript for print filters. See [architecture](architecture.md).

## Local verification

```sh
make docker-build-web docker-build-cups
WEB_IMAGE=cups-web:web CUPS_IMAGE=cups-web:cups docker compose up -d
docker compose ps
docker compose exec cups lpstat -r
```

Follow [Quick Start](quick-start.md) to add a printer and print a test page. For conversion changes, run `make test-docconvert-parity` to compare native and browser output.

## Releases

The [image workflow](../../.github/workflows/docker-publish.yml) publishes `dev-cups`, `dev-web` and `dev-web-lite`. Releases pair `vX.Y.Z-cups` with `vX.Y.Z-web`. The [packaging script](../../scripts/release/package-compose.sh) pins images in the Compose assets and omits the Lite override for stable releases.

Check `docker compose config --images` before pulling. Images and binaries build separately, so verify that the matching images are available.
