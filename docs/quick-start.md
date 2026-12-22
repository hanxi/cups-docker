# 快速开始

在 Linux 上使用 USB 打印机或 AirPrint，选默认 Compose。已有打印服务器时只需运行 Web。飞牛 NAS 可直接[安装 FPK](fnos.md)。

## Docker 部署

从同一个 [Release](https://github.com/hanxi/cups-web/releases/latest) 下载所需的 Compose 文件。正式版附件固定镜像版本，源码中的文件跟随开发版。

默认 `docker-compose.yml`（AIO）在一个特权容器中运行 Web、CUPS 和 Agent，使用宿主网络访问 USB 和局域网设备。请在可信主机上部署，限制 631 和 1180 端口的访问。在同目录创建 `.env` 并修改密码。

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

打开 `http://服务器地址:631/admin`，用 CUPS 账号添加并共享打印机。需要专用驱动时先通过[网页或容器安装](driver-management.md)。

## 分体部署

- USB 或 AirPrint 使用 `docker compose -f docker-compose.socket.yml up -d`。只有 CUPS 容器使用特权模式，Web 通过 Unix Socket 访问 CUPS 和 Agent。
- 已知地址的网络设备使用 `docker compose -f docker-compose.split.yml up -d`。桥接网络只发布 Web 端口，使用命名卷，默认不映射 USB，局域网组播发现可能受限。见 [Windows 共享打印机](windows-shared-printer.md)。

两种分体模式均需使用配套的 Web 和 CUPS 镜像。后续 Compose 命令请继续指定同一个 `-f` 文件。

在 AIO 或分体部署中，管理员可以在「管理 → 驱动 → 添加 Windows 共享打印机」测试 SMB 连接、选择驱动并添加队列。见 [Windows 共享打印机教程](windows-shared-printer.md)。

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

打开 `http://服务器地址:1180`（二进制默认为 `8080`）。首次用 `admin` / `admin` 登录并立即修改密码。选择打印机，上传一页 PDF，预览后[打印](usage.md)。若列表为空，见[常见问题](faq.md)。

## Web Lite

Lite 在浏览器中转换文档，服务端只接收成品 PDF。定时任务和服务端转换需要完整版。可下载 `cups-web-lite-*` 二进制。Lite 镜像仅在开发版提供，使用源码中的覆盖文件启动。

```sh
docker compose -f docker-compose.socket.yml -f docker-compose.web.lite.yml up -d
```

## 升级和切换部署

先等待任务结束，用旧配置执行 `docker compose down`（保留卷），再[备份数据](configuration.md)。原默认双容器用户可改用 `docker-compose.socket.yml` 保持分体，或在同目录换用默认 AIO。两者共用原来的绑定目录和 `WEB_PORT`。桥接模式需先把命名卷的数据迁移到对应目录。切换后检查队列、历史文件和扫描记录。

## 用 AI 安装

```text ai-install-prompt
请参照 https://github.com/hanxi/cups-web/blob/master/docs/quick-start.md ，根据我的系统、打印机连接方式和现有 CUPS 配置安装 CUPS Web，验证网页和打印队列可用。
```
