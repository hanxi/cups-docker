# Docker 镜像构建

| 构建命令 | Dockerfile 目标 | 本地镜像 |
| --- | --- | --- |
| `make docker-build` | `aio-runtime` | `cups-web:aio` |
| `make docker-build-web` | `web-runtime` | `cups-web:web` |
| `make docker-build-cups` | `cups-runtime` | `cups-web:cups` |
| `make docker-build-web-lite` | `web-lite-runtime` | `cups-web:web-lite` |

默认目标 `runtime` 构建 AIO。独立的 `agent-builder` 使用 `cups_agent` 构建标签，无需嵌入前端。Web 和 Lite 共用前端，Lite 使用 `scratch`，不包含原生文档转换。CUPS 从源码编译，保留打印过滤器需要的 Ghostscript。详见[架构](architecture.md)。

AIO 和 CUPS 镜像内置 `smbclient`、`smbspool` 和 CUPS 的 SMB 后端，支持[连接 Windows 共享打印机](windows-shared-printer.md)。

## 本地验证

```sh
make docker-build
AIO_IMAGE=cups-web:aio docker compose up -d
docker compose ps
docker compose exec cups lpstat -r
```

按[快速开始](quick-start.md)添加打印机并试打。修改文档转换时，运行 `make test-docconvert-parity` 检查原生和浏览器输出。

## 发布

正式版的 `latest`、`latest-aio`、`vX.Y.Z`、`vX.Y.Z-aio` 指向相同的多架构镜像。分体镜像使用 `-cups` 和 `-web` 后缀。开发版提供 `dev`、`dev-aio`、`dev-cups`、`dev-web` 和 `dev-web-lite`。正式版 Compose 附件固定版本且不含 Lite。

拉取前用 `docker compose config --images` 核对版本。镜像与二进制分别构建，需确认对应镜像已发布。
