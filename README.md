# CUPS Web

简体中文 · [English](README.en.md) · [项目网站](https://hanxi.cc/cups-web/) · [文档](docs/README.md) · [版本日志](CHANGELOG.md)

在浏览器中预览和打印 PDF、Office、OFD、图片和文本。支持多用户、打印预置、定时打印和历史记录重打。

[![打印设置与 PDF 预览](docs/screenshots/print-preview-desktop.png)](docs/screenshots/README.md)

## 🚀 快速开始

在装有 Docker Compose 的 Linux 主机上，从[正式版附件](https://github.com/hanxi/cups-web/releases/latest)下载 `docker-compose.yml` 到空目录。以下步骤适用于包含 `cups` 和 `web` 两个服务的版本。仓库中的 [Compose 文件](docker-compose.yml)默认使用开发镜像。

在同目录的 `.env` 中设置 `CUPSPASSWORD`，替换默认密码 `print`，然后启动服务。

```sh
docker compose up -d
```

1. 打开 [CUPS 管理页](http://localhost:631/admin)，用 `print` 和设置的密码添加并共享打印机。
2. 打开 [CUPS Web](http://localhost:1180)，首次用 `admin` / `admin` 登录并立即修改密码。上传 PDF，预览后打印。

从其他设备访问时，将 `localhost` 换成服务器的局域网地址。

## 更多指南

- [部署与迁移](docs/quick-start.md) · [飞牛 fnOS](docs/fnos.md) · [Windows 共享打印机](docs/windows-shared-printer.md)
- [打印与扫描](docs/usage.md) · [驱动](docs/driver-management.md) · [配置](docs/configuration.md) · [常见问题](docs/faq.md)
- [打印 API](docs/print-preset-api.md) · [参与开发](docs/conventions.md) · [微信群](https://github.com/hanxi/cups-web/issues/36) · [支持项目](https://afdian.com/a/imhanxi) · [MIT 许可证](LICENSE)
