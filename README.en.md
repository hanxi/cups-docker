# CUPS Web

[简体中文](README.md) · English · [Website](https://hanxi.cc/cups-web/en/) · [Docs](docs/en/README.md) · [Changelog](CHANGELOG.en.md)

Preview and print PDFs, Office files, OFD documents, images and text in your browser. Save presets, schedule jobs and reprint from each user’s history.

[![Print settings and PDF preview](docs/screenshots/print-preview-desktop.png)](docs/en/screenshots/README.md)

## 🚀 Quick Start

On Linux with Docker Compose, download `docker-compose.yml` from the [release assets](https://github.com/hanxi/cups-web/releases/latest) into an empty directory. These steps apply to releases with separate `cups` and `web` services. The repository’s [Compose file](docker-compose.yml) uses development images by default.

Set `CUPSPASSWORD` in a local `.env` file to replace the default password `print`, then start the services.

```sh
docker compose up -d
```

1. Open [CUPS administration](http://localhost:631/admin). Sign in as `print` with your chosen password, then add and share a printer.
2. Open [CUPS Web](http://localhost:1180), sign in with `admin` / `admin` and change the password immediately. Upload a PDF, preview it and print.

From another device, replace `localhost` with the server’s LAN address.

## Guides

- [Installation and migration](docs/en/quick-start.md) · [fnOS](docs/en/fnos.md) · [Windows shared printers](docs/en/windows-shared-printer.md)
- [Printing and scanning](docs/en/usage.md) · [Drivers](docs/en/driver-management.md) · [Configuration](docs/en/configuration.md) · [FAQ](docs/en/faq.md)
- [Print API](docs/en/print-preset-api.md) · [Contributing](docs/en/conventions.md) · [WeChat](https://github.com/hanxi/cups-web/issues/36) · [Support](https://afdian.com/a/imhanxi) · [MIT license](LICENSE)
