# PDF 处理流水

> 本文介绍打印与 PDF 处理流程。Web 使用 Go 和浏览器 WASM 转换文档。

## 文档转换

`docconvert` 是原生 Go 与浏览器 WASM 共用的库，负责 DOC/DOCX、XLS/XLSX、PPT/PPTX 和 OFD。浏览器优先生成预览与打印共用的 PDF；API 和定时任务使用原生 Go。Web Lite 只接收浏览器准备好的 PDF。

DOCX 表格完整指定了各列宽度，且未另设表格总宽度或布局方式时，转换器按原稿列宽排版。超出可用宽度的表格仍可缩小。打印跨页表格时，请在预览中核对单元格换行和重复表头的位置。

浏览器按文档需要加载 Carlito 和 Caladea，分别替代 Calibri 系列和 Cambria。DOC、XLS、PPT、XLSX 和 PPTX 使用内置替代字体。用户选择的字体和服务器字体目录只供 DOCX 使用。混合拼版时，同名字体分开管理。浏览器与服务端共用的转换代码会尽量保留编号、图表、母版内容和可搜索文字。遇到版式变化提示时，请核对分页、字体、图片及图表，尤其是跨页的宽表和缺少原字体的旧文件。

原字体缺少中文粗体字形时，浏览器按需加载 Noto Sans SC 粗体。字体资源暂时不可用时，浏览器保留常规字重并提示检查版式。

## PDF 修复与缩放

Go PDF 管线尽量保留矢量、可搜索文字、页面尺寸和裁切框。缺少字体时遵循字体替换授权。无法安全修复时，完整版先征求用户同意，再将原始 PDF 上传给 Go 服务端处理；生成图像版 PDF 需要用户另行确认。图像版会失去矢量内容和可搜索文本，因此只作为明确选择的回退方式。

预览和打印使用同一份生成的 PDF，避免两条链路出现不同结果。服务端 API 仍由 Go 处理，Go 缩放失败会返回错误，不会静默切换打印机默认缩放。

## 字体

Web 自定义字体通过 fontconfig 同步与刷新，不修改 Ghostscript 配置。Ghostscript 只保留在独立 CUPS 镜像中，供部分打印过滤器使用。

## HTTP 超时

`cmd/server/main.go` 的 `http.Server` 配置为 `ReadTimeout = WriteTimeout = IdleTimeout = 120s`。之所以放宽到 2 分钟，是因为 `/api/convert` 与 `/api/print` 在移动端场景需要：上传 10MB+ 原图 → 服务端下采样/标准化 → 回传 PDF，整条链路在 4G 网络下 15s 远远不够（[Issue #22](https://github.com/hanxi/cups-web/issues/22)）。如果未来要对个别接口设置更激进的独立超时，建议用 `http.TimeoutHandler` 包住具体子路由，而不是再调低全局值。
