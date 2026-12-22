# 快速开始

在 Linux 上使用 USB 打印机或 AirPrint，选默认 Compose。已有打印服务器时只需运行 Web。飞牛 NAS 可直接[安装 FPK](fnos.md)。

## Docker 部署

从同一个 [Release](https://github.com/hanxi/cups-web/releases/latest) 下载所需的 Compose 文件。正式版附件固定镜像版本，源码中的文件跟随开发版。如果发行版仍为一体化镜像，请按该版本的 README 部署。

默认 `docker-compose.yml` 中，CUPS 使用宿主网络和特权模式访问 USB 设备，Web 通过共享 Unix Socket 连接 CUPS。在同目录创建 `.env`，修改密码后再启动。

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

打开 `http://服务器地址:631/admin`，用 CUPS 账号添加并共享打印机。需要专用驱动时先在 [CUPS 容器安装](driver-management.md)。

只需通过已知地址连接网络打印机时，可改用 `docker compose -f docker-compose.split.yml up -d`。它仅发布 Web 端口，适合 [Windows 共享打印机](windows-shared-printer.md)。

## 连接已有 CUPS

先在外部 CUPS 上安装驱动并共享队列，再任选一种连接方式。

**TCP** 使用容器可达的地址。容器内的 `localhost` 指向 Web 自身。

```sh
CUPS_HOST=192.168.1.100:631 docker compose -f docker-compose.web.yml up -d
```

**Unix Socket** 默认挂载宿主机的 `/var/run/cups`。路径不同时设置 `CUPS_SOCKET_DIR`。Socket 优先于 TCP，连接失败不会回退。

```sh
docker compose -f docker-compose.web.yml -f docker-compose.web.socket.yml up -d
```

## 二进制部署

下载对应平台的 `cups-web-*` 程序。以下示例在 Linux amd64 上连接本机 CUPS。

```sh
chmod +x cups-web-linux-amd64
CUPS_HOST=localhost:631 ./cups-web-linux-amd64 -addr :8080
```

## 首次打印

打开 `http://服务器地址:1180`（二进制默认为 `8080`）。首次用 `admin` / `admin` 登录并立即修改密码。选择打印机，上传一页 PDF 并打印。若列表为空，见[常见问题](faq.md)。

## Web Lite

Lite 在浏览器中转换文档，服务端只接收成品 PDF。定时任务和服务端转换需要完整版。可下载 `cups-web-lite-*` 二进制。Lite 镜像仅在开发版提供，使用源码中的覆盖文件启动。

```sh
docker compose -f docker-compose.yml -f docker-compose.web.lite.yml up -d
```

## 从一体化镜像迁移

确认 `.etc/printers.conf` 已保存最新队列，停止旧服务并[备份数据](configuration.md)。单独保存 `.scans`。在原目录替换 Compose 文件，把原 `LISTEN_ADDR` 对应的端口写入 `WEB_PORT`，再启动并验证队列和历史记录。依赖扫描时请先配置完整版二进制和 SANE。

## 用 AI 安装

```text ai-install-prompt
请参照 https://github.com/hanxi/cups-web/blob/master/docs/quick-start.md ，根据我的系统、打印机连接方式和现有 CUPS 配置安装 CUPS Web，验证网页和打印队列可用。
```
