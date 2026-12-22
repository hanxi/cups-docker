# PDF 处理流水

> 本文介绍打印与 PDF 处理流程。Web 使用 Go 和浏览器 WASM 转换文档。

## 浏览器文档转换组件

服务端只从 [GitHub 组件发布页](https://github.com/hanxi/cups-web/releases/tag/wasm-components) 下载当前程序指定的 `docconvert-<sha256>.wasm.br`，下载过程不发送用户文档。并发请求共用一次下载，安装最多等待 90 秒，完成后才开始计算转换超时。自动下载失败后等待 30 秒再重试。

在**管理 → 浏览器文档转换组件**中可以提前安装、关闭自动下载，或点击上传按钮旁的下载链接。在隔离网络中，可将链接复制到联网电脑下载，再转移原始压缩文件并手动上传。设置 `WASM_OFFLINE=true` 可禁止服务端联网下载该组件，手动上传仍可用。反代需要允许界面显示的文件大小和足够的安装等待时间。

自动下载和手动上传都按内置清单核对字节数与 SHA-256，校验通过后原子替换文件。组件保存在 SQLite 数据库所在目录的 `components/docconvert/<sha256>/` 下，请持久化该目录。旧版本保留以便回滚，确认旧程序不再使用后可清理对应目录。组件不可用时，完整版会先征求同意再上传原文档进行服务端转换，Lite 仍可直接打印成品 PDF。

## 文档转换

`docconvert` 是原生 Go 与浏览器 WASM 共用的库，负责 DOC/DOCX、XLS/XLSX、PPT/PPTX 和 OFD。浏览器优先生成预览与打印共用的 PDF；API 和定时任务使用原生 Go。Web Lite 只接收浏览器准备好的 PDF。

DOCX 表格完整指定了各列宽度，且未另设表格总宽度或布局方式时，转换器按原稿列宽排版。超出可用宽度的表格仍可缩小。打印跨页表格时，请在预览中核对单元格换行和重复表头的位置。

原生 DOCX 转换先查 `FONTS_DIR` 中上传的字体，再查系统目录。按字族和样式匹配，缺少指定样式时尝试同族常规字重。只读取 TrueType 轮廓的 TTF 或 OTF，每次转换累计最多 24 MiB。Linux 查找 `/usr/local/share/fonts` 和 `/usr/share/fonts`，macOS 查找 `/Library/Fonts` 和 `/System/Library/Fonts`，Windows 查找 `%WINDIR%\Fonts`。

浏览器转换 DOCX 时可选择本机字体文件。管理员开启 `DOCX_SHARE_UPLOADED_FONTS=true` 后，非访客登录用户还可使用上传的字体。服务端系统字体目录不对浏览器开放，其他格式不使用这份 DOCX 字体目录。`minimal_fonts` 构建由原生 Go 和浏览器共用一份 Noto Sans SC 常规字体兜底。缺少原字体时，粗体、斜体可能按常规字重显示，换行和分页也可能变化，请核对预览。需要跨设备保持版式时，可提交已嵌入字体的 PDF。缺失字体预检仍然生效。

原生转换依次查找上传目录和系统目录中的常用中文常规字体，最后使用覆盖 9,566 个字符的 Noto Sans SC 子集（SIL OFL 1.1）。繁体字和生僻字可能需要另装字体。设置 `PRINT_FONT_PATH` 为服务器或容器内的 TrueType 字体绝对路径，可指定原生转换的系统兜底字体。修改后重启生效，文件无效时回退到内置字体。

## PDF 修复与缩放

Go PDF 管线尽量保留矢量、可搜索文字、页面尺寸和裁切框。缺少字体时遵循字体替换授权。无法安全修复时，完整版先征求用户同意，再将原始 PDF 上传给 Go 服务端处理；生成图像版 PDF 需要用户另行确认。图像版会失去矢量内容和可搜索文本，因此只作为明确选择的回退方式。

预览和打印使用同一份生成的 PDF，避免两条链路出现不同结果。服务端 API 仍由 Go 处理，Go 缩放失败会返回错误，不会静默切换打印机默认缩放。

## 字体

Web 自定义字体通过 fontconfig 同步与刷新，不修改 Ghostscript 配置。Ghostscript 只保留在独立 CUPS 镜像中，供部分打印过滤器使用。

## HTTP 超时

`cmd/server/main.go` 的 `http.Server` 配置为 `ReadTimeout = WriteTimeout = IdleTimeout = 120s`。之所以放宽到 2 分钟，是因为 `/api/convert` 与 `/api/print` 在移动端场景需要：上传 10MB+ 原图 → 服务端下采样/标准化 → 回传 PDF，整条链路在 4G 网络下 15s 远远不够（[Issue #22](https://github.com/hanxi/cups-web/issues/22)）。如果未来要对个别接口设置更激进的独立超时，建议用 `http.TimeoutHandler` 包住具体子路由，而不是再调低全局值。
