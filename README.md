# 🖨️ CUPS Web — 网页打印管理

简体中文 · [English](README.en.md) · [项目网站](https://hanxi.cc/cups-web/) · [文档](docs/README.md)

<div align="center">

[![HelloGitHub Featured](https://img.shields.io/badge/HelloGitHub-Featured-2ea44f?style=flat-square&logo=github)](https://hellogithub.com/repository/hanxi/cups-web)
[![GitHub Release](https://img.shields.io/github/v/release/hanxi/cups-web?style=flat-square&logo=github&color=blue)](https://github.com/hanxi/cups-web/releases)
[![Docker Pulls](https://img.shields.io/docker/pulls/hanxi/cups-web?style=flat-square&logo=docker)](https://hub.docker.com/r/hanxi/cups-web)
[![Docker Image Size](https://img.shields.io/docker/image-size/hanxi/cups-web/latest-aio?style=flat-square&logo=docker&color=066da5)](https://hub.docker.com/r/hanxi/cups-web)
[![GitHub Stars](https://img.shields.io/github/stars/hanxi/cups-web?style=flat-square&logo=github)](https://github.com/hanxi/cups-web/stargazers)
[![GitHub Forks](https://img.shields.io/github/forks/hanxi/cups-web?style=flat-square&logo=github)](https://github.com/hanxi/cups-web/network/members)
[![GitHub Issues](https://img.shields.io/github/issues/hanxi/cups-web?style=flat-square&logo=github)](https://github.com/hanxi/cups-web/issues)
[![GitHub Last Commit](https://img.shields.io/github/last-commit/hanxi/cups-web?style=flat-square&logo=github)](https://github.com/hanxi/cups-web/commits)
[![GitHub Downloads](https://img.shields.io/github/downloads/hanxi/cups-web/total?style=flat-square&logo=github&color=success)](https://github.com/hanxi/cups-web/releases)
[![License](https://img.shields.io/github/license/hanxi/cups-web?style=flat-square&color=blue)](LICENSE)

[![Go Version](https://img.shields.io/github/go-mod/go-version/hanxi/cups-web?style=flat-square&logo=go)](https://golang.org)
[![Vue 3](https://img.shields.io/badge/Vue-3.5-4FC08D?style=flat-square&logo=vue.js)](https://vuejs.org)
[![Vite](https://img.shields.io/badge/Vite-7-646CFF?style=flat-square&logo=vite)](https://vitejs.dev)
[![Nuxt UI](https://img.shields.io/badge/Nuxt%20UI-v4-00DC82?style=flat-square&logo=nuxt.js)](https://ui.nuxt.com)
[![Tailwind CSS](https://img.shields.io/badge/Tailwind-v4-38B2AC?style=flat-square&logo=tailwind-css)](https://tailwindcss.com)
[![CUPS](https://img.shields.io/badge/CUPS-IPP-orange?style=flat-square)](https://www.cups.org)
[![SQLite](https://img.shields.io/badge/SQLite-WAL-003B57?style=flat-square&logo=sqlite)](https://www.sqlite.org)

🏠 [GitHub](https://github.com/hanxi/cups-web) • 🐳 [Docker Hub](https://hub.docker.com/r/hanxi/cups-web) • 📖 [开发文档](docs/conventions.md) • [版本日志](CHANGELOG.md) • 💬 [微信群](https://github.com/hanxi/cups-web/issues/36) • 💰 [赞赏支持](https://afdian.com/a/imhanxi)

</div>

在浏览器中预览和打印 PDF、Office、OFD、图片和文本。支持多用户、打印预置、定时打印和历史记录重打。

[![打印设置与 PDF 预览](docs/screenshots/print-preview-desktop.png)](docs/screenshots/README.md)

## 🚀 快速开始

在装有 Docker Compose 的 Linux 主机上，从[正式版附件](https://github.com/hanxi/cups-web/releases/latest)下载 `docker-compose.yml` 到空目录。仓库中的 [Compose 文件](docker-compose.yml)默认使用开发镜像。

在同目录的 `.env` 中设置 `CUPSPASSWORD`，替换默认密码 `print`，然后启动服务。

```sh
docker compose up -d
```

默认 AIO 在一个容器中运行 Web、CUPS 和 CUPS Agent，支持[驱动管理](docs/driver-management.md)、扫描和[添加 Windows 共享打印机](docs/windows-shared-printer.md)。正式版的 `latest` 与 `latest-aio` 指向同一镜像。需要分体部署或从旧版本迁移时，见[快速开始](docs/quick-start.md)。

非访客用户可在「管理 → 密钥」创建个人 API 密钥。管理员还可在「管理」中调整系统设置、管理字体，并在部署支持时管理驱动。

1. 打开 [CUPS 管理页](http://localhost:631/admin)，用 `print` 和设置的密码添加并共享打印机。
2. 打开 [CUPS Web](http://localhost:1180)，首次用 `admin` / `admin` 登录并立即修改密码。选择打印机，上传一页 PDF，预览后[打印](docs/usage.md)。

从其他设备访问时，将 `localhost` 换成服务器的局域网地址。

## 更多指南

- [部署与迁移](docs/quick-start.md) · [飞牛 fnOS](docs/fnos.md) · [Windows 共享打印机](docs/windows-shared-printer.md)
- [打印与扫描](docs/usage.md) · [驱动](docs/driver-management.md) · [配置](docs/configuration.md) · [常见问题](docs/faq.md)
- [打印 API](docs/print-preset-api.md) · [MIT 许可证](LICENSE)

## 商业定制

如需定制 CUPS Web 功能或对接现有业务系统，请发邮件至 [im.hanxi@gmail.com](mailto:im.hanxi@gmail.com)，或加入[微信群](https://github.com/hanxi/cups-web/issues/36)联系群主。

## 支持项目

如果 CUPS Web 对你有帮助，欢迎在 GitHub 上点个 Star，也可以通过[爱发电](https://afdian.com/a/imhanxi)或扫描下方二维码赞助项目。

<p align="center">
  <img src="frontend/public/sponsor.png" alt="赞助二维码" width="300">
</p>

## GitHub Star 趋势

[![CUPS Web 的 GitHub Star 数量变化曲线](https://star-history.dera.page/svg?repos=hanxi/cups-web&type=Date)](https://star-history.dera.page/#hanxi/cups-web&Date)
