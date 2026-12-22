# 架构与技术栈

> 本文介绍技术栈选型和外部依赖。本地构建见[开发约定](conventions.md)。

## 后端技术栈

| 组件 | 版本 / 说明 |
| --- | --- |
| Go | 1.27.5（构建工具链，最低支持 1.26.1） |
| HTTP 路由 | `github.com/gorilla/mux` |
| 会话管理 | `github.com/gorilla/securecookie` |
| 数据库 | `modernc.org/sqlite`（纯 Go，无 CGO） |
| 打印协议 | `github.com/OpenPrinting/goipp`（IPP） |
| PDF 解析 | `rsc.io/pdf`（页数读取）、`github.com/phpdave11/gofpdf`（PDF 生成） |
| 图像缩放 | `golang.org/x/image/draw`（CatmullRom，用于大图下采样） |
| 加密 | `golang.org/x/crypto/bcrypt` |

## 前端技术栈

| 组件 | 版本 / 说明 |
| --- | --- |
| 框架 | Vue 3.5 + Vue Router（hash 模式） |
| 构建 | Vite 7 |
| UI 库 | `@nuxt/ui` v4（含自带的 Tailwind 主题） |
| 样式 | Tailwind CSS v4 |
| 图标 | `@iconify-json/lucide` |
| PDF 处理 | `pdfjs-dist` 显示预览，`docconvert` 的 WASM 版本在浏览器生成打印 PDF |
| HEIC 兼容 | `heic2any` |
| 包管理 | 本地开发推荐 Bun（`bun install` / `bun run dev`）；CI 与 Docker 镜像统一用 npm（`npm ci` + `npm run build`），以同时覆盖 `linux/arm/v7` 架构——Bun 官方不支持 32-bit ARM（见 [docker-build.md](docker-build.md)） |

## 外部依赖

### CUPS

Web 通过 IPP 向 CUPS 提交打印任务。AIO 在同一容器运行三个进程。分体模式将 Web 独立部署，CUPS 和 Agent 在设备端运行。

### CUPS Agent

Web 通过私有 Unix Socket 查询 `/v1/capabilities`。管理员驱动请求经 Web 鉴权、CSRF 校验后转发。Agent 只注册驱动和扫描相关接口。扫描由 SANE 发现设备、查询选项和采集单页。Web 负责任务取消、平板逐页确认、PDF 合成、记录归属和文件保存。Agent 无需打开 Web 数据库。

### Go 文档处理

Web 和 Web Lite 内嵌相同的网页和中文兜底字体。网页启动时从 `/api/auth/config` 读取服务端支持的功能。两种版本都把浏览器转换引擎作为[按需安装的组件](pdf-pipeline.md#浏览器文档转换组件)。完整版保留原生 Go 转换，Lite 只接收成品 PDF。

`docconvert` 以原生 Go 和浏览器 WASM 两种形式处理 DOC、DOCX、XLS、XLSX、PPT、PPTX 和 OFD。Web 镜像不包含 Office 软件、Java 转换器或 Ghostscript。浏览器生成预览和打印共用的 PDF；服务端 API 与定时任务使用原生 Go 库。PDF 修复和缩放会尽可能保留矢量与可搜索文字。生成图像版必须由用户明确确认。

### CUPS 镜像中的 Ghostscript

独立 CUPS 镜像保留部分打印过滤器需要的 Ghostscript。Web 文档转换、PDF 预览、修复、渲染和缩放均不调用它。Web 自定义字体通过 fontconfig 同步；字体管理不修改 Ghostscript `cidfmap`。

### `dpkg` / `apt-get`

运行时安装第三方打印驱动（见 [driver-management.md](driver-management.md)）。

**⚠️ runtime 镜像不含 `dpkg-dev`**，所以脚本里只能用 `dpkg --print-architecture`，不能用 `dpkg-architecture`。
