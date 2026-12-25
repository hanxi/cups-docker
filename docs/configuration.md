# 配置与备份

## Docker Compose

在 Compose 文件旁创建 `.env`，修改后运行 `docker compose up -d`。只有 Compose 文件引用的变量会生效。其他 Web 变量需写入 `services.cups.environment`，分体部署写入 `services.web.environment`。

| 变量 | 默认值 | 用途 |
| --- | --- | --- |
| `WEB_PORT` | `1180` | AIO 监听端口，分体时映射到 Web 的 8080 |
| `CUPSADMIN` / `CUPSPASSWORD` | `print` / `print` | CUPS 管理账号，首次启动前修改密码 |
| `TZ` | `Asia/Shanghai` | 服务时区 |
| `CUPS_WEB_TAG` | 随文件 | 镜像版本前缀。AIO 可用 `AIO_IMAGE` 覆盖，分体用 `CUPS_IMAGE` 和 `WEB_IMAGE` |

## Web 环境变量

下表列出二进制程序的默认值。扫描设置仅适用于支持本地扫描的部署。

| 变量名 | 说明 | 默认值 |
| --- | --- | --- |
| `LISTEN_ADDR` | Web 服务监听地址 | `:8080` |
| `WASM_OFFLINE` | 禁止服务端联网下载浏览器转换组件，保留手动上传。 | `false` |
| `GITHUB_PROXY` | 下载 GitHub 资产（浏览器转换组件、驱动安装脚本、镜像构建期的 CUPS 源码）时的反代前缀，形如 `https://mirror.example.com`，拼在原始地址之前；`off` / `direct` / `none` 表示只走 GitHub 上游。镜像构建期用 `docker build --build-arg GITHUB_PROXY=…` 传入 | 空（内置 ghproxy.net → gh-proxy.com → 上游） |
| `DB_PATH` | SQLite 数据库路径 | `data/cups-web.db` |
| `UPLOAD_DIR` | 上传文件目录 | `uploads` |
| `CUPS_HOST` | CUPS 服务地址 | `localhost` |
| `CUPS_SOCKET_PATH` | CUPS Unix Socket 的绝对路径；非空时优先于 `CUPS_HOST` | 空（使用 TCP） |
| `CUPS_AGENT_SOCKET` | CUPS Agent 的 Unix Socket 路径 ，Web 与 agent 两侧必须一致。所在目录对 other 不得有写或执行权限（`0700` / `0750`），否则 agent 拒绝启动 | `/run/cups-agent/agent.sock` |
| `CUPS_AGENT_SOCKET_MODE` | agent 创建 socket 时的八进制权限。放宽即等于把 root 级驱动管理能力交给能访问该 socket 的进程，只在受控环境使用 | `0600` |
| `CUPS_DRIVER_HOST_INSTALL` | `1` 时允许单文件部署上传 `.deb`（以 root 在宿主机执行包内脚本，不受驱动快照管理） | 空（关闭） |
| `COOKIE_SECURE` | 会话 / CSRF cookie 的 `Secure` 属性：`auto`（缺省，按每个请求的实际协议判定）/ `true` 恒开 / `false` 恒关 | `auto` |
| `TRUSTED_ORIGINS` | 额外放行的来源，逗号分隔（形如 `https://print.example.com`）。仅在跨源防护误拦时需要 | 空 |
| `PRINTER_HOST_ALLOWLIST` | 打印机 URI 的主机白名单，逗号分隔。收紧 SSRF 面 | 空（不限制） |
| `PRINTER_BLOCK_PRIVATE` | `true` 时拒绝指向私网地址的打印机 URI | `false` |
| `SCAN_DIR` | 本机部署的扫描件输出目录 | `scans` |
| `SCAN_DEVICES_CACHE_TTL` | 设备发现缓存时长，非正值禁用 | `60s` |
| `FONTS_DIR` | 自定义字体存储目录，Docker 镜像内通常落在 `/data/fonts`，对应挂载卷 `./.data/fonts` | `/data/fonts`（容器）/ `data/fonts`（宿主） |

`-addr` 优先于 `LISTEN_ADDR`。`PRINT_FONT_PATH` 指定程序可读取的 TrueType 字体。`DOCX_SHARE_UPLOADED_FONTS=true` 允许浏览器使用上传的字体，默认关闭。

登录配置见 [OIDC](oidc.md)、[Passkey](passkey.md) 和[反向代理](reverse-proxy.md)。

## 数据备份

默认 Compose 升级前，等待打印完成并停止服务。备份 `.etc`（队列和 PPD）、`.drivers`（驱动）、`.data`（数据库、字体和转换组件）、`.uploads`（打印文件）、`.scans`（扫描文件）及 `.env`。恢复时放回原目录再启动。桥接配置使用命名卷，请按对应 Compose 文件备份。
