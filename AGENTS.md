# CUPS Web 开发指南

部署与使用见 [README](README.md)。专题说明见[文档索引](docs/README.md)及[英文文档索引](docs/en/README.md)。

## 代码与验证

- 后端使用 Go 1.26。入口与路由在 `cmd/server/main.go`，SQLite 数据层在 `internal/store/`，IPP 连接与选项在 `internal/ipp/`。
- 前端在 `frontend/`，使用 Vue 3、Vite、Nuxt UI 和 hash 路由。开发服务运行 `bun run dev`，后端设 `LISTEN_ADDR=:8090` 以匹配 Vite 代理。
- 根 `go.mod` 固定 `github.com/hanxi/docconvert` 的版本，后端和 WASM 用同一个模块依赖图。`docconvert` 固定 `github.com/hanxi/docx2pdf-go` 的版本。跨仓联调用本地 `go.work`，按依赖顺序推送后再更新调用方版本。见[开发约定](docs/conventions.md)。
- 后端嵌入 `frontend/dist`。完整构建用 `make all`，单独构建后端前先生成前端。提交前运行相关测试并用 `gofmt` 格式化改动的 Go 文件。文档转换变化用 `make test-docconvert-parity` 验证原生与浏览器输出。
- 同步更新中英文 README、`docs/` 与 `docs/en/`，以及网站界面文案。网站用 `npm ci --prefix website` 和 `npm run build --prefix website` 验证。
- 提交信息用中文，禁止添加 `Co-Authored-By` 或 AI 署名。更多命令见[开发约定](docs/conventions.md)。

## API 与数据

- 受保护路由在 `RequireSession` 前运行 `APIKeyAuth`。管理员路由增加 `RequireAdmin`。浏览器写请求校验 `X-CSRF-Token`，API Key 请求豁免。创建和删除密钥仅允许浏览器会话，访客禁用密钥和个人预置。
- 会话和 CSRF Cookie 统一经 `internal/auth` 签发和清除。跨源拒绝返回 JSON。仅在缺少 `Sec-Fetch-Site` 时用 `X-Forwarded-Host` 补充匹配。反代设置见[反向代理](docs/reverse-proxy.md)。
- SQLite 保持 WAL 和外键校验。迁移在 `internal/store/store.go` 的 `migrate()` 中使用幂等 SQL，新增列用 `addColumnIfMissing` 并兼容旧记录。
- 上传体积用 `http.MaxBytesReader` 限制。打印和扫描文件的下载与删除校验归属并限制在存储根目录内。清理打印历史时处理关联文件，保留定时任务使用的源文件。

## 打印、定时任务与扫描

- 浏览器优先生成预览和打印共用的 PDF，服务端与定时任务复用 `docconvert`。缺失字体时默认返回 `422 MISSING_FONTS`，经允许才使用替代字体。见 [PDF 处理](docs/pdf-pipeline.md)。
- `sides` 优先于旧 `duplex`，旧记录用 `is_duplex` 回退。奇偶页手动双面强制单面，以重排前的 `page_set` 判断。数值缩放在 Go 中预处理 PDF，IPP 发送 `print-scaling=none`。见[打印表单字段](docs/print-preset-api.md#apiprint-表单字段)。
- 驱动选项只接受当前队列上报的属性值，换打印机时清除旧选项。重打与定时任务保留参数快照，照片重打从原图重新生成。新增预置字段时同步 `sanitizePrintSettings` 与 `DEFAULT_PRINT_SETTINGS`。网页的全站默认预置仅用于表单。见[打印机选项](docs/printer-options.md)和[预置 API](docs/print-preset-api.md)。
- 定时任务的执行、编辑、删除共用互斥。照片队列提交前持久化为暂停，每张成功后保存进度。提交结果不确定时保持暂停，防止重打。Bing 每日背景图按北京时间取当天图。
- 上传预处理默认关闭，只在显式请求时执行。预处理已修复的 PDF 时使用当前预览内容。见[上传预处理](docs/upload-preprocess.md)。
- 扫描使用异步 `scanimage`，同一设备的任务互斥。保留后端 PDF 能力探测与平板逐页确认，扫描图像按页序和 DPI 用 Go 合成 PDF。设备名从发现列表校验，参数按白名单传入。eSCL 后端显式设置扫描区域，设备发现复用 TTL 缓存。

## CUPS 与驱动

- 列打印机时遍历 IPP 的所有 `TagPrinterGroup`，用配置的连接地址和队列名构造 URI。`CUPS_SOCKET_PATH` 优先于 `CUPS_HOST`，连接失败直接报错。复用 `internal/ipp` 的连接和路径校验。
- 默认 Compose 使用 AIO。分体部署使用 `docker-compose.socket.yml` 或 `docker-compose.split.yml`。Web 通过专用 Unix Socket 访问 CUPS Agent 的驱动和扫描接口。Web 镜像使用纯 Go 文档处理，Ghostscript 过滤器留在 CUPS 镜像。见 [Docker 构建](docs/docker-build.md)和[容器启动](docs/container-startup.md)。
- 驱动安装、卸载和一键设置采用异步单飞任务。一键设置显式指定 PPD 或 `everywhere`，找不到匹配时返回错误。
- 包级驱动归档 `.deb`，文件级驱动按 `manifest.txt` 恢复。安装、卸载、恢复都保留路径白名单和镜像包归属检查，禁止驱动依赖覆盖镜像自带 CUPS 文件。
- 安装脚本退出码 `0` 为成功，`3` 为架构不支持。用 `dpkg --print-architecture` 探测架构。编译脚本只注册一次 `EXIT` 清理。归档钩子和启动时的驱动恢复始终以 `0` 退出。见[驱动管理](docs/driver-management.md)。
