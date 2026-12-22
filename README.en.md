# 🖨️ CUPS Web — Web-Based Print Management

[简体中文](README.md) · English · [Website](https://hanxi.cc/cups-web/en/) · [Docs](docs/en/README.md)

<div align="center">

[![HelloGitHub Featured](https://img.shields.io/badge/HelloGitHub-Featured-2ea44f?style=flat-square&logo=github)](https://hellogithub.com/repository/hanxi/cups-web)
[![GitHub Release](https://img.shields.io/github/v/release/hanxi/cups-web?style=flat-square&logo=github&color=blue)](https://github.com/hanxi/cups-web/releases)
[![Docker Pulls](https://img.shields.io/docker/pulls/hanxi/cups-web?style=flat-square&logo=docker)](https://hub.docker.com/r/hanxi/cups-web)
[![Docker Image Size](https://img.shields.io/docker/image-size/hanxi/cups-web/latest-aio?style=flat-square&logo=docker&color=066da5)](https://hub.docker.com/r/hanxi/cups-web)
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

Preview and print PDFs, Office files, OFD documents, images and text in your browser. Save presets, schedule jobs and reprint from each user’s history.

[![Print settings and PDF preview](docs/screenshots/print-preview-desktop.png)](docs/en/screenshots/README.md)

## 🚀 Quick Start

On Linux with Docker Compose, download `docker-compose.yml` from the [release assets](https://github.com/hanxi/cups-web/releases/latest) into an empty directory. The repository’s [Compose file](docker-compose.yml) uses development images by default.

Set `CUPSPASSWORD` in a local `.env` file to replace the default password `print`, then start the services.

```sh
docker compose up -d
```

The default AIO container runs Web, CUPS and CUPS Agent with [driver management](docs/en/driver-management.md), scanning and [Windows shared printers](docs/en/windows-shared-printer.md). Stable tags `latest` and `latest-aio` refer to the same image. See [Quick Start](docs/en/quick-start.md) for split deployments and upgrades.

Users with non-guest accounts can create personal API keys under **Administration → API keys**. Administrators can also manage system settings, fonts and drivers where supported.

1. Open [CUPS administration](http://localhost:631/admin). Sign in as `print` with your chosen password, then add and share a printer.
2. Open [CUPS Web](http://localhost:1180), sign in with `admin` / `admin` and change the password immediately. Choose a printer, preview a one-page PDF and [print it](docs/en/usage.md).

From another device, replace `localhost` with the server’s LAN address.

## Guides

- [Installation and migration](docs/en/quick-start.md) · [fnOS](docs/en/fnos.md) · [Windows shared printers](docs/en/windows-shared-printer.md)
- [Printing and scanning](docs/en/usage.md) · [Drivers](docs/en/driver-management.md) · [Configuration](docs/en/configuration.md) · [FAQ](docs/en/faq.md)
- [Print API](docs/en/print-preset-api.md) · [MIT license](LICENSE)

## Commercial customization

For custom CUPS Web features or integration with your existing systems, email [im.hanxi@gmail.com](mailto:im.hanxi@gmail.com) or join the [WeChat group](https://github.com/hanxi/cups-web/issues/36) and contact the group owner.

## Support the project

If you find CUPS Web useful, star it on GitHub or sponsor the project through [Afdian](https://afdian.com/a/imhanxi) or the QR code below.

<p align="center">
  <img src="frontend/public/sponsor.png" alt="Sponsorship QR code" width="300">
</p>

## GitHub Star History

[![CUPS Web GitHub stars over time](https://star-history.dera.page/svg?repos=hanxi/cups-web&type=Date)](https://star-history.dera.page/#hanxi/cups-web&Date)
