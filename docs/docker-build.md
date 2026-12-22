# Docker 镜像构建

| 构建命令 | Dockerfile 目标 | 本地镜像 |
| --- | --- | --- |
| `make docker-build-web` | `web-runtime` | `cups-web:web` |
| `make docker-build-cups` | `cups-runtime` | `cups-web:cups` |
| `make docker-build-web-lite` | `web-lite-runtime` | `cups-web:web-lite` |

默认目标 `runtime` 构建完整版 Web。Web 和 Lite 共用前端，Lite 使用 `scratch`，不包含原生文档转换。CUPS 从源码编译，保留打印过滤器需要的 Ghostscript。详见[架构](architecture.md)。

## 本地验证

```sh
make docker-build-web docker-build-cups
WEB_IMAGE=cups-web:web CUPS_IMAGE=cups-web:cups docker compose up -d
docker compose ps
docker compose exec cups lpstat -r
```

按[快速开始](quick-start.md)添加打印机并试打。修改文档转换时，运行 `make test-docconvert-parity` 检查原生和浏览器输出。

## 发布

[镜像工作流](../.github/workflows/docker-publish.yml)发布 `dev-cups`、`dev-web` 和 `dev-web-lite`。正式版发布同版本的 `vX.Y.Z-cups` 和 `vX.Y.Z-web`。[打包脚本](../scripts/release/package-compose.sh)固定附件中的镜像版本，正式版跳过 Lite 覆盖文件。

拉取前用 `docker compose config --images` 核对版本。镜像与二进制分别构建，需确认对应镜像已发布。
