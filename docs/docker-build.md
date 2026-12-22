# Docker 构建与部署深度说明

> 本文介绍镜像构建目标、三种架构的基础镜像、Compose 配置与 CI/CD。

## Docker 多阶段构建

公开镜像目标为 `web-runtime`、`cups-runtime` 和 `web-lite-runtime`，默认目标 `runtime` 构建 Web。飞牛的 Web FPK 和 CUPS FPK 分别从 `web-runtime` 和 `cups-runtime` 导出运行目录。

CUPS 使用 root 访问 USB 打印机及安装驱动。Compose 将 Web 放在独立容器中运行。

### Web

源码中的 Compose 默认使用 `dev-cups` 和 `dev-web`。主分支通过验证后，Docker 工作流发布这对开发镜像。推送版本标签后，Docker 工作流发布同版本的 `vX.Y.Z-cups`、`vX.Y.Z-web` 并更新对应的 `latest` 标签。Release 工作流通过 `scripts/release/package-compose.sh` 将附件中的镜像固定到该版本。请等 Docker 工作流完成后再拉取镜像。

设置 `CUPS_WEB_TAG` 可一次选择两个服务的已发布版本，单独设置的 `CUPS_IMAGE`、`WEB_IMAGE` 优先。用 `docker compose config --images` 核对结果。Lite 覆盖文件使用 `dev-web-lite` 或单独指定的 `WEB_LITE_IMAGE`，仅随开发版提供。

使用 `docker compose up -d` 启动发布镜像。要验证本地构建，使用以下命令让 Compose 指向刚生成的两个本地标签。

```sh
make docker-build-web docker-build-cups
WEB_IMAGE=cups-web:web CUPS_IMAGE=cups-web:cups docker compose up -d
```

浏览器 WASM 优先处理文档预览和打印 PDF，API 与定时任务由 Go 服务端处理。Web 镜像不包含 LibreOffice、Java、OFD JAR 或 Ghostscript。独立 CUPS 服务保留部分打印过滤器需要的 Ghostscript。

Web 和 Web Lite 构建时用 gzip 压缩 JavaScript 和 CSS，用 Brotli 压缩 WASM。反向代理应转发请求头 `Accept-Encoding`，保留响应头 `Content-Encoding` 和 `Vary`。浏览器支持 Brotli 时，服务端直接发送压缩文件。仅接受 gzip 或未压缩内容时，服务端流式转码或解压，会额外消耗 CPU。

### Web Lite

`web-lite-runtime` 用 `web_lite` 标签编译服务端，省去原生转换模块和嵌入字体。Vite 的 Lite 构建将浏览器 WASM 单独放在静态目录，镜像通过 `FRONTEND_DIR` 读取，构建时限制 Go 可执行文件不超过 20 MiB。开发工作流使用 `dev-web-lite` 标签，浏览器格式覆盖通过验收后再纳入正式发行。

即时打印的 Office、OFD、图片和文本转换分支以及服务端自定义缩放不会链接到 Lite 可执行文件。Lite 接收浏览器生成的 PDF，并保留成品照片 PDF 的防重复裁切检查。

Web 和 Web Lite 都在浏览器内处理纯文本文件和文字速印。预览与打印共用一份可搜索的 PDF。完整版在本地文本转换失败时会先征求上传许可。API 和定时任务使用同一个 Go 排版函数。

Web Lite 在浏览器内把单张或多张照片排成打印 PDF。支持每页 1、2、4、6 或 9 张，沿用旋转、反色、压缩、铺满裁切、无边距和 EXIF 拍摄日期。预览和打印使用同一份 PDF，打印记录也保存这份成品。完整版的照片打印记录仍保存原图，供重新调整版式后打印。两个版本使用同一个 Go 照片排版库。

Web 和 Web Lite 可以在浏览器中重排 PDF 的偶数页，供手动双面使用。原文档页数为奇数时会在结果开头补一页空白，随后按倒序输出偶数页。预览、下载和打印使用重排后的同一份 PDF，保留可搜索文字与矢量。完整版本地处理失败时可在确认后调用服务端。API 可在 `POST /api/convert` 的单文件表单中传入 `reverse_even=true`。

Web 和 Web Lite 可以在浏览器中给 PDF 加文字水印，再应用自定义缩放和倒序。预览与打印共用处理后的 PDF。完整版本地添加水印失败时会询问是否上传 PDF。API 可通过 `POST /api/convert` 的单文件表单字段 `watermark_text` 添加水印。Web Lite 从历史记录重打时，浏览器读取保存的 PDF，按需添加水印、缩放或倒序，再通过正常打印接口提交。只修改份数、双面等打印选项时，PDF 字节保持一致。

### 仅 Web 镜像

`make docker-build-web` 构建 `web-runtime`。BuildKit 只构建目标所需的阶段，Web 不依赖 `cups-builder`，因此不会编译或运行 CUPS 服务。

`docker-compose.web.yml` 使用普通 bridge 网络，将宿主 1180 映射到容器 8080，持久化 `/data` 和 `/uploads`。TCP 模式需配置外部 `CUPS_HOST`；Unix Socket 模式设置 `CUPS_SOCKET_PATH` 并共享 CUPS 运行目录，非空 socket 配置优先于 TCP 地址且连接失败不回退。与 `docker-compose.web.socket.yml` 合用时，默认将宿主 `/var/run/cups` 只读挂载到 Web 容器，宿主目录可用 `CUPS_SOCKET_DIR` 覆盖。跨容器共享卷示例见 [README](../README.md#通过-unix-socket-连接)。外部 CUPS 负责队列、驱动、USB 接入和 AirPrint 广播，Web 容器没有相关管理命令与本地扫描工具。

仅 Web 目标通过 `SCAN_DEVICES_CACHE_TTL=0` 跳过不适用的扫描启动预热。

### 为什么 `cups-builder` 要「apt 装一遍 cups 再用源码编译版覆盖」

`cups-filters` 会把 apt 版 `cups` 当依赖拉进来，由 Debian 包负责创建 `lp`/`lpadmin` 用户组、`/etc/cups` 目录骨架、systemd unit 等**集成脚手架**；随后 `make install`（同样 `--prefix=/usr`）用上游编译产物覆盖 `cupsd` / `libcups.so.2` / `cups-client` 等文件。这样既保留 Debian 侧的脚手架，又拿到 OpenPrinting 上游的最新版本，而 `libcups2` ABI 兼容让 `cups-filters` 和所有 `printer-driver-*` 继续可用。runtime 阶段的 overlay 就是 `tar xf /tmp/cups-compiled.tar -C / && ldconfig`；tar 的文件清单里 `libcups*` 路径用 `dpkg-architecture -qDEB_HOST_MULTIARCH`（**构建阶段装了 `dpkg-dev`，这里可以用**；运行时脚本里不行，见 [driver-management.md](driver-management.md) 架构探测约定）。

### 🚨 `cups-builder` 阶段的 `ca-certificates` 请勿删除

`scripts/build/install-cups.sh` 用 `wget` 从 GitHub Releases 下载 CUPS tarball，没有 CA 根证书时 wget 无法校验 TLS，**以退出码 5（SSL verification failure）失败**，而脚本是 `set -euo pipefail`，整个构建当场崩掉（CI 报 `install-cups.sh ... exit code: 5`）。`debian:trixie-slim` 默认不带 `ca-certificates`；旧的单阶段 `cups/Dockerfile` 因为运行时依赖里已经包含它才没暴露这个坑，拆成独立 builder 阶段后**必须显式声明**。这是真实修过的 CI 打包失败根因。

## 多架构构建

前端在构建机架构上使用 `node:22-slim` 与 `npm ci` 生成静态资源，WASM 也在构建机上编译。Web 和 Web Lite 以 `CGO_ENABLED=0` 交叉编译 amd64、arm64 和 arm/v7 可执行文件，arm/v7 使用 `GOARM=7`。目标架构的 Debian 运行层按需安装软件包。Web 字体层只安装 fontconfig 与基础西文字体，CJK 打印字体和 Ghostscript 安装在 `cups-runtime`。

Web Lite 使用 `web_lite` 标签排除服务端文档转换模块和嵌入字体，目标是可执行文件不超过 20 MiB；浏览器生成 PDF 后，Lite 服务端只负责接收、记录和提交打印。

## docker-compose 配置理由

默认的 `docker-compose.yml` 让 `cups` 使用宿主网络，支持 USB 和 AirPrint。CUPS 从 `./.etc` 和 `./.drivers` 挂载配置及驱动快照。Web 只读挂载共享的 `cups-run` 卷，通过 `/run/cups/cups.sock` 连接。CUPS 健康检查同时等待 Socket 和调度器。Web 的宿主端口由 `WEB_PORT` 设置，默认为 `1180`。

桥接部署使用 `docker-compose.split.yml`，已有 CUPS 时使用 `docker-compose.web.yml`。给所选 Compose 命令增加 `docker-compose.web.lite.yml` 可切换到 Web Lite。

## CI/CD

两条 workflow：

- **`build-release.yml`**：push 到任何分支和 tag 时交叉编译 7 平台二进制（`linux/amd64`、`linux/arm64`、`linux/armv7`、`linux/loong64`、`darwin/amd64`、`darwin/arm64`、`windows/amd64`）。v* tag 推送时创建正式 Release；master 分支推送时创建滚动更新 `dev` prerelease（git 标签 `dev`，避免用分支名现 git 标签引来重名冲突）。CI 使用的 Go 版本（`setup-go` 的 `go-version`）与 `go.mod` 保持一致（当前 `1.26`），升级 `go.mod` 时请同步 CI。
- **`docker-publish.yml`** 发布 amd64、arm64 和 arm/v7 的 Web 和 CUPS 镜像。开发版同时发布 Web Lite 预览。

补充说明：

- `linux/armv7` 使用 `GOARCH=arm` + `GOARM=7`，覆盖树莓派 2/3、主流 ARM SBC 等 32 位硬浮点设备；matrix 里通过 `goarm` 字段声明，Build 步骤已把 `GOARM` 透传到 `env`（其他非 arm 目标此字段为空不生效）。
- `linux/loong64` 依赖 `modernc.org/sqlite` ≥ `v1.34`（`v1.29.0` 尚未支持 loong64 架构）。
- 由于全仓严格 `CGO_ENABLED=0`，新增其他 modernc 已支持的架构（`riscv64` / `s390x` / `ppc64le` 等）只需往 `build-release.yml` 的 matrix 里加一行 `goos/goarch/suffix`，无需额外工具链。

## 发布验收与交接

| 交付物 | 发布前验证 | 发布方式 |
| --- | --- | --- |
| Web 与独立 CUPS | 构建 `web-runtime` 和 `cups-runtime`，启动 Compose 分离部署，检查 Web 能发现 CUPS 队列并提交 PDF | `docker-publish.yml` 生成 `-web` 与 `-cups` 镜像 |
| Web Lite | 构建 `web-lite-runtime`，验证三个架构的服务端二进制不超过 20 MiB，并验证上传成品 PDF 成功、上传源文档被拒绝 | 开发镜像 `dev-web-lite` |
| 飞牛 Web 与 CUPS FPK | 从两个运行镜像分别打包，运行 `integrations/fnos/smoke.py` 校验两种架构的四个包，在飞牛设备上复验安装、升级、USB 打印及 AirPrint | `build-release.yml` 上传四个 FPK 及 SHA-256 校验文件 |

1. 固定候选提交，运行 Go 文档库、原生/WASM 对照、完整版与 Lite 服务端和前端测试。
2. 推送候选提交到 `feature/pure-go-document-conversion` 后，`Build and Push Docker images` 自动验证 Compose 配置、Web/CUPS/Web Lite 三种镜像在 amd64、arm64、arm/v7 的构建，以及 amd64 的浏览器和 CUPS 打印联调。自动验收关闭镜像发布。也可以手动运行同一提交并保持 `publish` 关闭。
3. 推送候选提交到 `feature/pure-go-document-conversion` 后，`Build and Release Binaries` 自动构建飞牛候选包。也可以在目标分支手动运行该工作流。下载 `fnos-candidate-<尝试次数>` 并解包，运行 `sha256sum -c cups-web-fnos-checksums.txt` 校验 amd64 和 arm64 的 Web、CUPS 四个 FPK 及其提交记录，再将 `cups-web-fnos-commit.txt` 中的提交与镜像验收记录比对。使用同一批包做真机安装、升级、USB 打印、局域网 IPP 和 AirPrint 验收。 [飞牛安装与构建](fnos.md)
4. 交接时保留候选提交、两条工作流的运行记录和 FPK 校验结果。将版式差异按样本文件、页码、参考 PDF 和参考环境记录，候选构建与打印联调可先完成。Web Lite 在浏览器版式验收通过后进入正式发行，Web 与 CUPS 走现有的版本标签流程。

本地已完成三种镜像的跨架构构建、amd64 浏览器到 CUPS 联调，以及 amd64 和 arm64 FPK 的结构校验。各项验证对应的提交在下方列出。交接候选仍需在同一提交上汇总 GitHub Actions 结果，并补齐两种架构的飞牛真机验收。

### 交接摘要

- Compose 分开部署 Web 和 CUPS，另有 Web Lite。飞牛分别提供 Web FPK 和 CUPS FPK。完整版的 API 和定时任务使用原生 Go，网页优先在浏览器生成打印与预览共用的 PDF。Lite 仅接收已生成的 PDF，三个架构的已测可执行文件均低于 20 MiB。
- amd64 已通过浏览器到 CUPS 的 TCP 和 Unix Socket 打印联调，并完成旧版一体化 Docker 部署升级演练。飞牛本地已验证 amd64 的两个实际 FPK 遇到损坏归档时能报错、可以重试并保留数据。正式验收仍需将同一候选提交的镜像与 FPK 工作流结果汇总，并在 amd64、arm64 飞牛真机确认签名与安装、升级、USB 打印、局域网 IPP 和 AirPrint。 [飞牛安装与构建](fnos.md)
- Web Lite 保持预览，等待独立版式验收。新旧 Office 共 82 份样本、422 页，六种格式均含中文。详见[逐份核对记录与参考差异](https://github.com/hanxi/docconvert/blob/main/docs/office-audit.md)。国标 OFD 样本的文字验收按源文件中有 Unicode 对应关系的字符计数。原生 Go 和 WASM 保留全部 4,045 个可映射字符，另有 5,144 个字形以轮廓输出。

候选提交 `c761cec` 重建了 Web、Web Lite 和 CUPS 的 amd64 镜像，使用 Chromium 145 通过桥接 TCP 和共享 Unix Socket 的完整打印联调。两种连接都验证了八份样本的 14 页可搜索 PDF 与预览一致、完整版回退前的上传确认、Lite 历史重打和本地翻页兜底，以及矢量修复和图像版确认。Web 和 Lite 均未包含 LibreOffice、Java、OFD JAR 或 Ghostscript。Lite 的可执行文件为 15,667,362 字节。该批镜像生成的 amd64 Web 和 CUPS FPK 均通过结构及 SHA-256 校验。

推送镜像前，`docker-publish.yml` 用 amd64 镜像运行 `scripts/release/smoke-split.sh`。分别验证桥接网络的 TCP 连接，以及默认部署通过共享卷连接 CUPS Unix Socket 的方式。两次均检查 Web 和 Web Lite 的 Brotli 和 gzip 两种 WASM 响应、Web 转换文本并提交 PDF、Lite 拒绝原文档并提交成品 PDF。Socket 联调使用隔离网络和临时卷。USB 和 AirPrint 由真机验收覆盖。

联调也检查运行镜像的依赖分工。三种镜像均排除 LibreOffice、Java 和 OFD JAR。Web 与 Web Lite 运行 Go 服务，CUPS 镜像运行 cupsd，并保留打印过滤器需要的 Ghostscript。

Unix Socket 联调还会先用 TCP 留下一条打印记录，再用原来的数据库和上传卷将 Web 切回 Unix Socket。测试检查原登录会话仍有效、原队列仍可发现、旧记录能下载，并使用记录中的 TCP 队列地址重打，核对 CUPS 收到的 PDF 与保存的文件一致。

在 amd64 本地演练中，使用已发布的 `v0.2.34` 一体化镜像建立 CUPS 队列并打印 PDF，等队列写入 `./.etc/printers.conf` 后停止旧容器。候选提交 `38fc9ff` 的 Web 与 CUPS 用原目录启动后，旧会话、队列和打印记录均可使用。历史重打通过共享 Unix Socket 提交，同一份 PDF 在 CUPS 作业目录中的内容与保存的文件一致。

同一工作流用无头 Chromium 在 Lite 打印页逐个打开 DOC、DOCX、XLS、XLSX、PPT、PPTX、OFD 和 TXT 样本。测试检查预览画布、打印页数、向 CUPS 提交的 PDF 和预览 PDF 的字节一致性，以及是否尝试向其他 API 上传文件。PDF.js 还会独立读取提交的 PDF，检查可搜索文字。PDF 修复测试验证文字和矢量描边得到保留，并验证取消图像版时预览保留原件，确认后才生成图像版。版式仍按独立参考 PDF 验收。

Lite 联调也验证浏览器将 PDF 缩放至 65% 后按偶数页倒序打印，以及将两张发票拼在同一页。缩放和倒序测试延迟预览 Worker 并立即开始打印，确认提交前已绘制当前 PDF。两项均检查实际提交的 PDF 与预览逐字节一致，并用 PDF.js 验证缩放后的文字尺寸、倒序后的页序和拼版后的可搜索文字。联调会在临时 CUPS 实例保留作业文件，按作业 ID 核对 CUPS 收到的 PDF 与提交内容一致。

完整版回退测试会阻断浏览器加载 WASM。用同一份 DOC 验证两次操作，先拒绝上传并检查原文档留在浏览器，再确认上传。测试核对后端收到的文件与原文档一致，打印使用 Go 后端返回的同一份 PDF。

PDF.js 加载或渲染某一页失败时，浏览器用 Go WASM 渲染该 PDF 的预览。完整版在本地预览也失败时会先征得同意，再将预览用 PDF 上传。Lite 的 Chromium 测试通过阻断 PDF.js Worker 验证本地兜底和翻页，也验证两个渲染器都明确失败时仍可打印已准备好的 PDF。等待预览期间更换文件或打印机会取消本次提交。

旧格式细节集中记录在下方。已知差异包括 Excel 的三维图表与多轴组合图、早期 PowerPoint 的部分母版效果和嵌入对象，以及旧 Word 混合字体、分栏和脚注的分页。OFD 文件未嵌入专用字体时可能采用替代字形。原生 Go 与 WASM 比对验证两端一致，版式与独立参考 PDF 另行对照。Web Lite 保持预览，直到浏览器版式验收通过。

候选提交 `b8600ae` 的本地演练通过 amd64 三个镜像的构建和桥接 Compose 联调。Web 将测试文本转换为 PDF 并提交到独立 CUPS 的虚拟 PDF 队列。切换到 Lite 后，源文本被拒绝，成品 PDF 提交成功。amd64 的 Web 和 CUPS FPK 均通过包结构检查及 SHA-256 校验。

候选提交 `5552cb6` 的 Web、Web Lite 和独立 CUPS 镜像均在 BuildKit 的 ARM 模拟环境中完成 arm64 构建。Web 和 Web Lite 在 ARM 模拟环境中启动，成功返回版本和 WASM 资源。Lite 的 arm64 可执行文件为 14,745,762 字节，低于 20 MiB 上限。arm64 Web 和 CUPS FPK 均通过包结构检查及 SHA-256 校验。安装、升级和外设打印仍需两种架构的飞牛真机验收。

候选提交 `9ea78c1` 的 Web、Web Lite 和独立 CUPS 镜像均完成 `linux/arm/v7` 构建。Web 和 Web Lite 在 QEMU 中启动，版本接口和 gzip 压缩的 WASM 资源响应正常。Lite 的 32 位 ARM 可执行文件为 15,138,978 字节，低于 20 MiB 上限。独立 CUPS 的 32 位 `cupsd` 在 QEMU 中通过 `cupsd -t` 配置检查。

候选提交 `06721dc` 在 BuildKit 中重建了 ARM64 的 Web、Web Lite 和独立 CUPS，以及 ARMv7 的 Web Lite。ARM64 Web 和两个 ARM Lite 运行时在 QEMU 中均能启动，版本接口和 gzip 压缩的 WASM 资源响应正常。ARM64 的 `cupsd -t` 通过。Lite 的 ARM64 和 ARMv7 可执行文件分别为 14,745,762 和 15,138,978 字节。以同批 ARM64 Web 和 CUPS 镜像生成的两个 FPK 均通过结构和 SHA-256 校验。

交接候选 `c3b6dc6` 通过 Go 文档库测试、完整版和 Lite 服务端测试及 95 项前端测试。60 份文档样本的 372 页通过原生 Go 与浏览器 WASM 的一致性检查，PDF 水印、修复和图像版也各通过一页。该提交重建了三个 amd64 镜像，Web 与 CUPS 的 amd64 FPK 通过结构和 SHA-256 校验。Web Lite 的 amd64、arm64 和 arm/v7 可执行文件分别为 15,667,362、14,745,762 和 15,138,978 字节。

同一候选通过桥接 Compose 与无头 Chromium 145 的打印联调。完整版的原文档回退经过用户确认，Lite 拒绝服务端接收源文档，八份浏览器转换产物的 14 页预览与实际提交给 CUPS 的可搜索 PDF 一致。矢量修复和图像版确认也通过联调。

候选提交 `eeb745f` 的 Web Lite 生产构建在无头 Chromium 159 中验证了 DOC、DOCX、XLS、XLSX、PPT、PPTX、OFD 和 TXT 各一个仓库样本，共 14 页。转换在浏览器内完成，每份 PDF 均能渲染预览并提取文字。使用模拟打印队列捕获请求，确认每次提交的 PDF 与预览 PDF 的 SHA-256 相同，且没有上传原文档。五个样本需确认布局可能变化。

随后对同批七个 Office 和 OFD 样本运行 `check-parity -reference-dir`。Office 参考 PDF 由隔离环境中的 LibreOffice 25.2.3.2 生成，OFD 使用数科参考 PDF。原生 Go 与 WASM 的 13 页全部一致。与参考相比，七份文件的页数和可搜索字符数量均一致。`SampleDoc.doc` 和 `.docx` 的页框宽 0.05 pt、高 0.11 pt，`SampleSS.xls` 和 `.xlsx` 的页框窄 0.02 pt。`SampleShow.ppt` 和 `.pptx` 的第 2 页文字提取顺序有变化。13 页的 72 DPI 渲染均有像素差异，仍需视觉验收。 [OFD 参考 PDF](https://github.com/zc310/ofd-fixtures/blob/981fb916f570c436dad2177f9075c01aef4fb2e7/testdata/suwell/hello.pdf)

用安装了 Carlito 和 Caladea 的 LibreOffice 26.8.3.1 重新导出 `SampleDoc.docx`、`SampleSS.xlsx` 和 `SampleShow.pptx`。三份样本各有两页，和参考 PDF 的规范化字符计数一致。`SampleSS.xlsx` 第 2 页保留黄色单元格背景和蓝色粗体文字。`SampleShow.pptx` 从母版继承标题的垂直居中，按版式主题显示灰色副标题，并让第 2 页的项目符号与正文共用基线。PDF.js 和 MuPDF 提取的三条列表按原幻灯片顺序排列，`check-parity` 使用的 Go PDF 提取器仍会把第三条提前。`SampleDoc.docx` 第 2 页首行仍比参考低约 29 pt，16 pt 弯引号的字宽为 16 pt，参考约为 5.1 pt。这些差异保留在 Web Lite 的版式验收记录中。

更新 DOCX 转换库后，`SampleDoc.docx` 的硬分页符不再把一个空行和段后间距带到下一页。使用项目字体复测，第 2 页首行上移约 25 pt，仍比参考低约 4 pt。16 pt 弯引号的字宽缩至 5.07 pt，与参考一致。输出仍为两页，保留可搜索文字。替代字体造成的版式差异仍需视觉验收。

在 `9527950` 上用 MuPDF 独立渲染参考 PDF 和浏览器 worker 输出，抽查八份 Office 样本。原生 Go 与 WASM 对照一致。视觉抽查记录如下。

- `SampleDoc.doc` 和 `.docx` 首页保留相同的正文内容和行序。`Word6_sections2.doc` 首页的参考 PDF 有标题横线，WASM 输出缺少横线，段落的折行和间距也有差异。参考 PDF 的页脚使用验收时的文件路径，WASM 使用文档保存的路径。
- `SampleSS.xls` 和 `.xlsx` 首页的参考 PDF 将 `This one is red` 显示为红色，WASM 输出为黑色。`SimpleScatterChart.xls` 在两端保留嵌入图表和独立图表页。参考 PDF 将嵌入图表右缘排到额外一页，WASM 在同一页排下整张图，但散点标记的颜色和形状有差异。
- `SampleShow.ppt` 的 WASM 输出在标题与正文占位框周围多画了边框，首页绿字失去斜体。PPT 与 PPTX 的第 2 页在弯引号附近出现额外字距。另测 `pictures.ppt`，原生 Go 与 WASM 的 5 页一致，LibreOffice 25.2.3.2 未能加载该样本，因此缺少独立参考。

后续修复了 `SampleSS.xls` 和 `.xlsx` 的红字问题。普通 XLS 单元格按保存的字体和 BIFF 调色板取色，XLSX 普通单元格沿用富文本的直接颜色、索引色和主题色解析。两份样本现在都保留红色文字，文字仍可搜索。

旧 XLS 的折线、雷达和散点图会读取系列保存的标记形状、边框色、填充色和大小。`SimpleScatterChart.xls` 的嵌入图表和独立图表页都按原文件绘制 5 pt 的青绿色矢量圆点。嵌入图表跨页的差异仍待复核。 [BIFF 图表标记记录](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/28ad6229-e22f-477d-bc14-03cd93220277)

Word 6/95 复合文档现在按 2 字节读取段落边框。相邻段落使用相同的上下边线和缩进，且没有侧边框或段间边框时，共用最外侧的横线。`Word6_sections2.doc` 首页恢复了标题区上下两条矢量横线，正文仍可搜索，页数仍为两页。折行和段距仍待对照。 [Word 6 边框操作数](https://docs.libreoffice.org/sw/html/ww8scan_8cxx_source.html) · [Word 段落边框](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-doc/484822ee-a9d9-4af4-8423-29fda67a6a58)

Word 6/95 的左缩进、右缩进和首行缩进各自继承样式，并保留显式的零值覆盖。`Word6_sections2.doc` 的正文首段按文件保存的悬挂缩进排版，首行从页边距起排，续行向右缩进 36 pt。

`SampleShow.ppt` 的占位框也已修复。旧 PPT 会从 `hspMaster` 指向的母版形状继承是否填充和描边，幻灯片上的显式设置优先。没有绘制属性的矩形文本占位框保持透明。 [OfficeArt 形状与母版标志](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-odraw/8a7e7be3-0582-4461-9400-29d7eda8497d)

旧 PPT 没有匹配的字体族时，会按文档保存的粗体与斜体标志选择对应的替代字体。`SampleShow.ppt` 首页的 `This bit is in italic green` 按文件的 Calibri 斜体设置使用内嵌的 Carlito Italic，保留绿色和可搜索文字。

PPT 和 PPTX 中，默认字体使用全角字宽时，拉丁字母之间的弯引号改用比例字形，保留原 Unicode 字符。`SampleShow.ppt` 和 `SampleShow.pptx` 第 2 页的 `They’re` 和 `aren’t` 均可连续搜索。

后续用 `check-parity -reference-dir` 复查上述样本，优先确认旧 Word 的分节分页和 Excel 图表的打印范围。每项记录文件、页码及参考 PDF。早期 PowerPoint 的原始样本及剩余覆盖缺口见下文。上述版式差异和样本缺口留待跟进，候选包可继续验证构建、安装及打印流程。

候选提交 `3031914` 对上述七份 Office 和 OFD 样本以及 `SimpleScatterChart.xls` 重新对照。Office 参考来自安装了 Carlito 和 Caladea 的 LibreOffice 26.8.3.1 环境。八份文件共 15 页，原生 Go 与 WASM 一致，各文件的页数和可见字符数量均与独立参考一致。散点图样本在本次参考中为两页。散点图的两页和两份 PowerPoint 样本的第 2 页仍有文字顺序差异，全部 15 页仍有 72 DPI 像素差异。

在同一 LibreOffice 26.8.3.1 环境中单独复测 `SimpleScatterChart.xls`，基础字体配置导出三页，安装 Carlito 和 Caladea 后导出两页。文档、LibreOffice 版本和导出命令相同，两次各用新配置目录。验收散点图的分页时需记录参考环境的字体。

候选提交 `dd38c97` 用正式发布的 amd64 `v0.2.34` 一体化镜像作为升级前参考。通过旧镜像的 `/api/convert` 生成上述七份基本格式样本以及 `SimpleScatterChart.xls` 和 `Word6_sections2.doc` 的参考 PDF。九份样本的 17 页通过候选原生 Go 与 WASM 对照。七份基本样本与旧发布版的页数和可见字符数量一致。按页码比较的 17 对页面均有 72 DPI 像素差异。用 MuPDF 1.25.5 独立复核后，记录以下版式差异。

- `SimpleScatterChart.xls` 的旧输出共三页，第 2 页仅包含嵌入图表右缘。候选把嵌入图表完整放在第 1 页，第 2 页为独立图表。MuPDF 在两份输出中提取到相同的非空白字符。图表外框、图例位置和分布仍有版式差异。
- `Word6_sections2.doc` 两端均为两页，标题横线得到保留。旧输出的页脚采用转换时的临时路径，候选采用文档保存的原路径。排除每份 PDF 的两条页脚路径后，MuPDF 提取的非空白字符及数量一致。正文的折行、段距和缩进仍有差异。
- `SampleSS.xls` 和 `SampleSS.xlsx` 的第 1 页在两端都能提取到红色的 `This one is red`。`SampleShow.ppt` 的第 1 页在两端都保留绿色斜体，第 2 页小字号项目符号所用字体的字重仍有差异。
- `hello.ofd` 的页数和非空白字符数量一致。旧输出以楷体排出蓝色英文标题，候选用 Noto Sans SC 回退字体时部分字形相互重叠。该样本仍需通过浏览器版式验收。

OFD 声明了未内嵌的简体中文楷体时，Go 服务端和浏览器优先尝试字宽匹配的 AR PL UKai CN 子集。子集覆盖所用文字时，`hello.ofd` 标题的字符仍按原文件的 9 mm 步进定位，拉丁字形宽度适合该步进，文字仍可搜索。字体由原包的 CN 字体面提取，仅保留 GB2312、拉丁字符和常用标点，浏览器资源同时分发该字体的许可。遇到子集未覆盖的字形时使用文档转换器的通用回退字体。 [字体来源与许可](https://sources.debian.org/src/fonts-arphic-ukai/0.2.20080216.2-5/debian/copyright/)

发布联调用 Chromium 在 Web 和 Web Lite 中本地转换 `hello.ofd`，核对字体许可资源可访问、标题能连续搜索、打印 PDF 嵌入楷体替代字体，以及 CUPS 收到的 PDF 与预览一致。测试还核对 Worker、WASM、Go 运行桥接脚本和字体使用同一个基于文件内容的版本，避免浏览器在升级后复用旧资源。

候选提交 `50e92f6` 使用 Web 生产镜像的 Go 转换 API 和镜像内的 WASM Worker，对照同一提交的 OFD 源文件和独立 PDF。MuPDF 1.25.5 验证五份文档共 23 页，原生 Go 与 WASM 的文字和 72 DPI 渲染逐页一致，页数和页框尺寸均与参考 PDF 一致。以下文字数量不计空白字符。 [OFD 样本与参考 PDF](https://github.com/zc310/ofd-fixtures/tree/981fb916f570c436dad2177f9075c01aef4fb2e7/testdata)

| OFD | 页数 | 参考 PDF 提取字符 | Go / WASM 提取字符 | 抽查 |
| --- | ---: | ---: | ---: | --- |
| `hello.ofd` | 1 | 19 | 19 | 标题和副标题位置、颜色与参考一致。替代楷体字形略有变化，标题无重叠。 |
| `999.ofd` | 5 | 3,223 | 3,244 | 首页的表格、二维码和印章可见。多提取的 21 个字符均出现在首页。 |
| `ano.ofd` | 3 | 6,802 | 6,800 | 首页的斜排水印和标题可见。少提取的两个字符均在第 2 页。 |
| `zsbk.ofd` | 2 | 1,030 | 1,030 | 首页证照的表格、二维码和印章可见。 |
| `GBT_38540-2020.ofd` | 12 | 9,169 | 4,045 | 第 3 和 11 页的正文可见。缺少 Unicode 映射的字形以轮廓输出。 |

在 `516e387` 上，用 OFD 阅读器的 `Text` 接口逐页统计可见文字，并用 MuPDF 1.25.5 提取转换后的 PDF。原生 Go 逐页保留全部 4,045 个可映射的非空白字符，WASM 的文字和渲染逐页一致。另有 5,144 个 `TextCode` 值使用私用区码点指向 `CGTransform` 字形，第 3 页有 317 个，第 11 页有 913 个。关联的自定义 CFF 字体使用 `G25` 等字形名称，参考 PDF 也缺少这些字体的 `ToUnicode`，其 9,169 个字符包含自定义编码值。验收此样本时，按源文件可映射字符核对文字，并用 MuPDF 抽查第 3 和 11 页的字形与版式。 [OFD 源文件](https://github.com/zc310/ofd-fixtures/blob/981fb916f570c436dad2177f9075c01aef4fb2e7/testdata/pdf2ofd/GBT_38540-2020.ofd) · [参考 PDF](https://github.com/zc310/ofd-fixtures/blob/981fb916f570c436dad2177f9075c01aef4fb2e7/testdata/standards/GBT_38540-2020.pdf)

在隔离环境中，用 Go 1.27.4 直接运行上游 `zc310/ofd` v0.3.1 的 `RenderPDF`。该样本仍为 12 页、4,045 个可搜索字符。候选版本继续使用原来的 Go 工具链和 OFD 库。 [上游版本](https://github.com/zc310/ofd/releases/tag/v0.3.1)

## 版本管理

使用 `bump-version.sh` 打 tag：

```bash
./bump-version.sh patch    # 默认
./bump-version.sh minor
./bump-version.sh major
```

## Go 文档处理与 PDF

`docconvert` 以同一套 Go 代码构建原生服务端库和浏览器 WASM，覆盖 DOC/DOCX、XLS/XLSX、PPT/PPTX 与 OFD。无需配置转换引擎环境变量。浏览器优先生成预览和打印共用的 PDF；API 与定时任务由 Go 服务端处理。浏览器转换失败后，完整版会先询问再上传原文档；Web Lite 只接收准备好的 PDF。

PDF 修复与缩放优先保留矢量和可搜索文字。无法安全修复时，完整版征得用户同意后才将原始文件上传服务端。图像版 PDF 必须单独确认，并使用 PDF 所提供的可打印批注外观。仅供屏幕查看的批注会从图像版中排除。CUPS 独立镜像为部分打印过滤器保留 Ghostscript；Web 转换和 PDF 处理不调用 Ghostscript。

运行 `make docconvert-wasm` 生成浏览器资源。发布前对 DOC/DOCX、XLS/XLSX、PPT/PPTX、OFD 和 TXT 样本验证原生 Go 与 WASM 的页面尺寸、可搜索文字和渲染一致性。当前实现范围和验收工具见下文。

使用 Go 1.26 和 Node.js 22，可以对本地样本运行原生和 WASM 输出的一致性检查。命令在 Node.js 中加载前端实际使用的 worker，并逐页比较尺寸、可搜索文字和 72 DPI 渲染结果。它会列出带有可搜索文字的页数和原生转换警告。样本在本地读取。可传入 `-reference-dir`，将Go 结果与历史或已验收的 PDF 对照。参考文件名在源文件全名后加 `.pdf`，例如 `book.xls.pdf`。报告逐页列出尺寸、文字顺序和 72 DPI 渲染差异，并统计整份文档缺失和新增的可见字符，避免把重新分页误计为文字丢失。报告用于版式复核。原生 Go 与 WASM 不一致、参考文件缺失或不可读时，命令会失败。

```sh
make docconvert-wasm
make test-docconvert
make test-docconvert-parity
go run github.com/hanxi/docconvert/cmd/check-parity -worker frontend/public/docconvert-worker.js -assets frontend/public/docconvert /path/to/corpus/*
go run github.com/hanxi/docconvert/cmd/check-parity -worker frontend/public/docconvert-worker.js -assets frontend/public/docconvert -reference-dir /path/to/references /path/to/corpus/*
go run github.com/hanxi/docconvert/cmd/check-parity -worker frontend/public/docconvert-worker.js -assets frontend/public/docconvert -reference-dir /path/to/references -render-dir /path/to/review /path/to/corpus/*
go run github.com/hanxi/docconvert/cmd/check-parity -worker frontend/public/docconvert-worker.js -assets frontend/public/docconvert -reference-dir /path/to/approved-pdfs -require-reference-match /path/to/corpus/*
```

在联调工作区运行 `make test-docconvert-parity`，命令从当前 `docconvert` 模块的 `testdata/legacy/` 和 `testdata/office/` 读取样本。Office 样本共 82 份、422 页，含原有 43 份旧版、补充的 3 份旧版中文和 36 份现代 Office 文件。六种格式都有中文样本。逐份记录和独立参考差异见该模块的 `docs/office-audit.md`。发布构建使用根目录 `go.mod` 固定的模块版本，跨仓联调步骤见[开发约定](conventions.md)。

要核对服务端打印，先用 `make all` 生成后端嵌入的前端资源，再运行 `make test-office-print`。它会遍历同一批六种格式的 Office 文件，把 `/api/convert` 返回的 PDF 与定时任务交给本地模拟 IPP 打印机的 PDF 逐页渲染并比对。此检查不向实体打印机发任务。

`-render-dir` 会为每份文档创建独立目录，保存逐页参考图 `page-0001-reference.png` 和 Go 输出图 `page-0001-go.png`。报告列出目录路径，页数不同时也会保存未配对的页。默认只报告差异，指定该选项才会写出 PNG。

`-require-reference-match` 适用于要求与已验收参考完全匹配的回归。页数不同，或任一对应页的尺寸、规范化文字、72 DPI 像素不同，命令会返回非零状态。页框应用下文的舍入容差。可同时指定 `-render-dir` 保留差异页供复查。比较独立排版引擎的输出时，可以先用报告和逐页图验收版式。

Go/WASM 发布回归也会用实际浏览器 worker 对照 PDF 普通修复与图像版。可用 `-pdf-prepare repair` 或 `-pdf-prepare image` 单独复测 PDF 样本，另有 `-pdf-prepare repair-fonts` 用于对照已授权的字体修复。

独立参考 PDF 的页框比较允许 0.01 pt 的导出舍入差，原生 Go 与 WASM 的页框仍进行精确比对。

镜像、可执行文件和飞牛 FPK 的发布工作流在构建前运行前端打印与上传确认测试，并运行 `make test-docconvert-parity`，使用实际前端 worker 逐页比对仓库中的 DOC、DOCX、XLS、XLSX、PPT、PPTX 和 OFD 样例。新增样例覆盖 Word 页眉页脚和表格、Excel 图表页和工作表内嵌图片及基本矢量形状、PowerPoint 图表及主题表格，以及 OFD 多文档和渐变。原版打印版式仍通过参考 PDF 单独核对。[样例来源和许可](https://github.com/hanxi/docconvert/blob/v0.1.0/testdata/office/SOURCES.md)

新增的 13 份 Apache POI 旧版 Office 样例覆盖 Word 分节、合并表格、脚注和浮动图片，Excel 多图表、散点图和数组公式，以及 PowerPoint 母版、背景和表格。这 13 份均已纳入发布前 Go/WASM 回归。旧版 XLS 图表支持从单一系列名称生成文档标记的自动标题。独立图表页读取保存的纸张、方向和页边距。散点图样例在 Go 和 WASM 均输出 2 页，包含工作表上的嵌入图表和独立图表页。LibreOffice 26.8.3.1 将嵌入图表最右侧的两个刻度排到额外一页，自动散点图的 X 轴（0–1.2）和 Y 轴（0–1.6）刻度与参考一致。XLS 和 XLSX 的数值轴也会应用文档保存的主刻度间隔，刻度文字仍可搜索。Word 2.0 样例 `word2.doc` 的样式表末尾缺少两条继承记录，转换器仍可使用样式自身的段落和字符格式。该样例的 Go、WASM 和 LibreOffice 参考均输出 4 页。可见非空白字符的数量一致，文字顺序和渲染仍有差异。混合字体 PPT 样例中的增补平面汉字 `𠮟` 在两端生成的 PDF 中均可搜索。[样例来源与复测命令](https://github.com/hanxi/docconvert/blob/v0.1.0/testdata/legacy/SOURCES.md)

对照数科版式阅读器导出的 PDF，`hello.ofd`、`ano.ofd`、`999.ofd`、`intro.ofd` 和 `zsbk.ofd` 共 53 页，页数一致，逐页宽高差均在 0.5 pt 以内。用 MuPDF 独立复核参考页，确认 `intro.ofd` 第 18 页的参考 PDF 为纯黑背景，Go 输出保留了源文件声明的背景图片。`999.ofd` 的两份 PDF 首页均显示红色印章，Go 输出可多提取 21 个字符。`hello.ofd` 和 `999.ofd` 的部分参考字体未嵌入，MuPDF 可用替代字体显示 Go 验收渲染器漏画的中文，因此判断实际版式差异时还要核对字体和渲染器。[OFD 样例与参考 PDF](https://github.com/zc310/ofd-fixtures/tree/981fb916f570c436dad2177f9075c01aef4fb2e7/testdata)

`minimal_fonts` 构建只打包一份压缩的中文兜底字体，网页与原生转换共用。字体以 Noto Sans SC 常规字重为基础，选取 GB 2312 常用字、标点、数字和常用符号，补充少量繁体字、生僻字与演示文稿箭头。字体按 SIL OFL 1.1 分发，版权与许可文件随包保留。安装 fontTools 后可运行 `python3 scripts/build/fallback-font.py ../docconvert cmd/server/assets/fonts/NotoSansSC.ttf` 重新生成。下文 Office 和 OFD 字体对照记录采用完整字库，精简构建的字重和分页可能不同。

默认 Noto Sans SC 使用原有可变字体在字重 400 生成的静态 Regular 实例。原生 Go 和 WASM 使用同一份字体，保留全部 30,890 个 Unicode 字符映射，未嵌入字体的 OFD 文档使用常规字重。用 FontTools 4.65.0 执行 `python -m fontTools.varLib.instancer <source-font> wght=400 --update-name-table --output NotoSansSC.ttf` 可以重建。[原始字体](https://github.com/hanxi/cups-web/blob/3cc4c1f0888e67ca7dac2e238ae8eda57dd06909/cmd/server/assets/fonts/NotoSansSC.ttf) · [字体许可](../cmd/server/assets/fonts/NotoSansSC-OFL.txt)

对于 Noto Sans SC 缺少的字符，Office 转换的字形回退还可使用 CJK 补充字体。该字体按 Noto Sans CJK JP 2.004 的 Regular 字重生成，仅保留默认 Noto Sans SC 中缺少的 13,920 个字符。压缩字体嵌入完整版 Go 转换器与 WASM，Web Lite 的服务端可执行文件不包含转换库。[上游字体](https://github.com/notofonts/noto-cjk/blob/165c01b46ea533872e002e0785ff17e44f6d97d8/Sans/Variable/TTF/NotoSansCJKjp-VF.ttf) · [字体许可](https://github.com/hanxi/docconvert/blob/v0.1.0/assets/CJKFallback-OFL.txt)

Office 中文粗体缺少原字形时，转换器按需加载 Noto Sans SC 的 700 字重。它与常规字重由同一份可变字体生成，保留相同的字符映射。浏览器只在需要时下载约 6.1 MiB 的压缩文件。混合打印的各文档共用一次下载。资源不可用时保留常规字重，并提示检查版式。

DOCX 西文粗体和斜体回退时使用 Go 后端与 WASM 共用的 DejaVu Sans。中文粗体在 PDF 中保留单份可搜索文字，包括表格、页眉和跨页标题。

Word 6/95 的二进制 DOC 使用保存的字号、粗体、斜体和调色板文字颜色，Times New Roman 使用 Liberation Serif。较新的二进制 DOC 也保留保存的 24 位文字颜色。已确认 `Word95.doc` 中的红字、蓝色粗体及其后的黑字均可搜索，`Word6_sections2.doc` 的首页标题使用保存的 14 磅粗体，文档保持两页。[MS-DOC 字符属性](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-doc/7022285b-9621-42e9-ad4d-4e02c115ef18)

另用 LibreOffice 26.8.3.1 对照四份 DOC，页数全部一致。`Word6_sections2.doc` 的正文在归一化空白后与参考一致，纸张沿用源文件保存的 595.35 × 842 pt。文件名字段使用上传文件名；要求完整路径的 `FILENAME \p` 继续使用源文件中的缓存结果。Word 6/95 读取样式表中的继承字号，`Word95.doc` 的红字与蓝色粗体均继承 12 pt，与参考一致。[Word 6 样式表](https://fileformats.org/document/word-processing/doc/word6/text/#styles-and-fonts)

XLSX 打印沿用工作表保存的默认行高、单独指定的行高和普通单元格字号。图表、形状和图片的行内偏移也按同一份行高计算。未保存独立行高的行可以随换行文本增高。 自动确定打印区域时，末列的非换行文本可以延伸到同页的空白区域。显式打印范围仍按指定列裁切。已确认 `SampleSS.xls` 的 B2 完整显示「2nd row 2nd column」。

PPTX 使用图表部件保存的数据绘制受支持的二维图表，图形保持矢量，系列名称和分类标签仍可搜索。图表没有保存所需的数据点时会报告转换错误。

使用隔离的 LibreOffice 26.8.3.1 对仓库里的 28 份 Office 样例尝试生成参考 PDF，其中 27 份可导出。修正早期 Excel 的分页后，`testEXCEL_3.xls` 与参考同为 2 页，`testEXCEL_4.xls` 与参考同为 9 页。后者已按原始宽度绘制跨列居中表头，参考 PDF 的部分文字仍有差异。`WithChartSheet.xlsx` 修正后输出 9 页，参考 PDF 为 10 页。Go 按保存的列宽分页并打印缓存的数据透视表单元格。参考工具重新布局了其中一张数据透视表，列宽、统计标签和数字格式仍有差异。`PowerPoint4.pp40.ppt` 的 87 页均保留可搜索文字。逐页核对发现，参考 PDF 多出的 756 个字符全部来自 86 页上重复写入的标题阴影。Go 使用矢量字形绘制标题阴影，原文字仍只输出一次。`pictures.ppt` 无法通过该版本的 LibreOffice 生成参考文件。以上对照用于发现版式问题，参考工具只在测试环境中运行。

随后在 Debian 13 上用 LibreOffice Calc 26.8.3.1、Carlito 和 Caladea 复测 `WithChartSheet.xlsx`。Go 和这次参考 PDF 均为 9 页。参考 PDF 仍会给透视表数值加上货币格式，Go 沿用工作表缓存。例如源文件的 `889017` 使用常规格式，Calc 显示为 `$889,017`。不同参考环境的页数需要与字体和导出设置一并记录。

新版布局按实际替代字体的数字字宽计算未指定的列宽。复测 `WithChartSheet.xlsx` 仍为 9 页，第 1 页完整显示 `Electronics`，`2007` 表头与两列数据同页，独立图表采用工作簿保存的绝对锚点。手动分页继续优先，避免为了保持合并表头而增加页数。

另对仓库中的 38 份 DOC、XLS、PPT 样例尝试生成参考 PDF，36 份成功，35 份与 Go PDF 的页数相同。`backgrounds.ppt` 与 `pictures.ppt` 无法导出参考 PDF。旧版 XLS 图表使用保存的相对位置和排列方向绘制图例。日期轴使用工作簿的 1900 或 1904 日期系统，支持按天、月或年设置基准单位及主刻度。使用月或年为基准时，同一月或年的数据点落在同一位置，显式轴界限按保存的单位读取。将 `SimpleChart.xls` 的日期轴和源日期改为按月及按年定位后，两份测试文件均与 LibreOffice 参考一样输出两页，图表各有五个日期组。日期轴有 IFmtRecord 时，刻度采用它指定的内置或自定义格式，包括没有对应源单元格的日期。对照两份改写了轴格式的样本，内置格式的 Jan-00 至 May-00 和自定义格式的 Jan-2000 至 May-2000 均与 LibreOffice 一致。其余情况下，已有源日期的标签沿用原显示格式。自动刻度根据实际标签宽度或高度调整间隔。显式保存的主刻度继续按原间隔绘制，空间不足时只显示容得下的完整标签。跨页时，日期标签留在刻度所在的页。日期轴与源格式保持关联时，CrtMlFrt 扩展格式优先于普通 IFmtRecord，并保留 Unicode 标签。显式断开格式关联时沿用普通记录。`SimpleChart.xls` 跨页打印时，第一页末尾的日期标签完整可搜索，第二页保留右侧图例。自动生成的系列名称仍与参考有差异。[MS-XLS Pos 记录](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/b2311d21-5bad-4525-b759-cacc13d394cf) · [MS-XLS AxcExt 记录](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/91c0fd3c-16e7-438e-bfc1-96b738535991) · [MS-XLS XmlTkFormatCodeFrt](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/cfb8c017-2256-4c95-addf-66a606944f88)

XLS 和 XLSX 的普通雷达图及填充雷达图使用矢量线条和多边形，分类标签及图例保留可搜索文字。打印沿用文件中的径向刻度范围。数据点标记统一绘制为小方形。Calc 保存的三份 XLS 测试文件在 Go 输出和 Calc 参考 PDF 中均为一页，五个分类和两个图例条目一致。[MS-XLS Radar](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/70d7a9ee-374a-4bd2-a4d5-d9a73e9d6263) · [MS-XLS RadarArea](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/1a4e9fc7-c9c1-421a-807b-17dfc972c236)

XLS 和 XLSX 的二维气泡图读取横坐标、纵坐标和大小，按保存的面积或直径模式及缩放比例绘制矢量气泡。未开启负值显示时省略负值气泡，开启后以空心圆显示。Go 与 Calc 的样例均输出两页，三个可见气泡的相对直径同为 1:2:3。绝对圆径还受两端绘图区布局影响，立体光照效果仍待支持。[MS-XLS Scatter](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/25feb64b-ec3e-4c3a-9c48-8ea25e0df8b5) · [OOXML BubbleChart](https://learn.microsoft.com/en-us/dotnet/api/documentformat.openxml.drawing.charts.bubblechart)

XLS 和 XLSX 的数值图表可按文件保存的对数底、范围与反向设置绘制主刻度，图中跳过对数轴上的零和负值。BIFF 读取 ValueRange 中以 10 为底存储的边界，并应用扩展记录中的自定义底和边界。底数 10 的 XLS 样例与 Calc 参考均为一页，两个轴的 1、10、100、1000 主刻度以及四个可见数据点一致。底数 2 的 XLSX 在横轴保留 1、2、4、8。对数坐标轴的次刻度和交叉位置仍待支持。[MS-XLS ValueRange](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/8a75a0b4-9985-443a-a154-308516fa359a) · [OOXML LogBase](https://learn.microsoft.com/en-us/dotnet/api/documentformat.openxml.drawing.charts.logbase)

XLS 和 XLSX 的堆积折线图和面积图继续保留矢量和可搜索标签。普通堆积按系列顺序累加有符号值。百分比堆积以各类别的绝对值总量为分母。带负值的样例中，三个系列的累计位置与 Calc 参考一致。系列样式和日期轴上空缺值的插值仍有待完善。[MS-XLS Line](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/fec39530-4bd5-4a46-9cec-5e4ffae452c9) · [MS-XLS ShtProps](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-xls/8de5048d-5e78-4a8d-a328-8a8293e1fe40)

`docconvert` 模块的 `testdata/legacy/` 收录 Apache POI 的 Apache-2.0 样例，覆盖 Word 6/95/97+、Excel BIFF3/4/5/8 和 PowerPoint 95/97–2003。回归测试确认每份文件可生成有效 PDF、第一页可渲染，并检查代表性正文仍可搜索；上面的 WASM 命令逐页比对原生与浏览器的页面尺寸、文字和渲染结果。样例来源与许可记录在该目录的 `SOURCES.md`。`PowerPoint4.pp40.ppt` 覆盖 PowerPoint 4.0 的 `PP40` 流。Go 读取头部区域目录，沿文档区和 slide list 找出各页，再从每页的文字区解析 ANSI 文字、原始矩形、跨段落的字符字号、手动换行、方案及用户调色板中的字色，以及段落对齐、行距和段前段后距；同时读取方案背景，按框顺序关联文字并绘制基本几何形状及纯色填充和描边。带阴影标记的文字输出矢量阴影，正文保留可搜索。flat PowerPoint 3.0 入口复用 3.x/4.0 zone graph，并已用公开镜像上的真实 `nii.ppt` 做过一次手工检查：原生 Go 和浏览器 WASM 均输出 23 页，逐页尺寸、文字和 72 DPI 渲染结果一致，23 页均包含可搜索文字。该样本未纳入仓库，因为来源未说明再分发许可；它仍需纳入可重复的兼容性语料验收。Windows 和 Macintosh 的 PP40 文本读取保存的字体名称、粗体和斜体。Arial 与 Times 系列分别使用 Liberation Sans 和 Liberation Serif，Arial Black 使用 DejaVu Sans 的粗体。替代字体的字宽和文字位置仍可能与参考输出不同。PowerPoint 3/4 的基本图形可按保存的配色和明暗值输出线性、对称和矩形渐变。Windows PowerPoint 3.0 的配色表使用其原始表头，`nii.ppt` 的背景、文字和渐变按保存的配色解析。PowerPoint 3/4 按幻灯片的设置继承母版配色，并在正文下绘制支持的母版图形和文字，跳过标题和正文占位提示。自动日期和时间使用同一次转换的 UTC 时间，格式为 YYYY-MM-DD 和 HH:mm。页码使用幻灯片顺序。PowerPoint 3/4 还会按原始顶点、源矩形和图形框输出封闭多边形与开放折线。纯色、渐变和双色 8×8 图案保留为矢量，图案裁切在形状内部。`nii.ppt` 的 143 个幻灯片多边形和 4 个母版多边形已在 PDF 中验证。自由轮廓的复合描边目前按总线宽输出为单线。组合图形在父组的位置依次绘制其子图形，支持嵌套，并沿用子图形保存的幻灯片坐标。牛津样例第 26 页的组内箭头先于随后的椭圆绘制。`nii.ppt` 第 9 页含有嵌套组。部分 OLE 对象预览和组级效果仍需补齐；区域图或文字记录不可读时仍保留旧的全文扫描恢复路径。Windows PowerPoint 2.0 按链接读取母版和放映顺序，保留横向页面、方案配色、文字字号和常见字形、8×8 矢量图案及受支持的 WMF 预览。安装盘中的 Columbus 样例为 11 页，首页是 Business Plan，末页是 Advantages for Spain，各页沿用母版页码。样例可从安装盘提取供本地复测。文字框读取标尺中的首行与续行缩进、段间距和左对齐、居中、右对齐、小数点制表位。Columbus 的航线清单使用了原始缩进。预算页的字段越过标尺且排不进当前行时会从左边距开始下一行，五项明细各占一行，七个金额对齐同一个小数点制表位。复杂图形和更多真实样例仍需继续验收。 [样例安装盘](https://winworldpc.com/product/powerpoint/20) 解析参考 [PowerPoint 1–4 区域格式说明](https://old-file-viewer.bobpritchett.com/docs/powerpoint-pre97-format)、[早期 PP40 结构记录](https://groups.google.com/g/sky-tone/c/OxZLj_r4RTg)和[nii.ppt 样本镜像](https://www.ftp.funet.fi/pub/doc/netinfo/isoc/charts/nii.ppt)。 [libmwaw 源码](https://deb.debian.org/debian/pool/main/libm/libmwaw/libmwaw_0.3.23.orig.tar.xz)

仓库中的 Excel 3 和 Excel 4 样例通过原生 Go 与生产 WASM 的逐页对照，页面尺寸、可搜索文字和 72 DPI 渲染一致。另用 [Apache OpenOffice 的 BIFF2 单元格样例](https://www.openoffice.org/sc/testdocs/)完成同样检查，可从上游下载样例后用上述命令复现。BIFF2–4 已读取基本打印设置，仍需与原程序输出比较排版。PowerPoint 2.0 和 3.0 仍缺可纳入仓库的真实回归样例。

Windows PowerPoint 2.0 支持 64 和 96 字节的幻灯片记录。原版安装盘中的 `COLUMBUS.PP$`、`HELP1.PP$`、`PRODUCT.PP$` 和 `ANIMALS.PP$` 用 libmspack 0.11 解包后，四份文件共 29 页通过 Go/WASM 对照，每页均保留可搜索文字。安装盘样例仅在验收环境解包。 [Windows PowerPoint 2.0 安装盘档案](https://winworldpc.com/download/22c2bfc3-a655-47c3-bd11-c3a4c28d5870) · [libmspack 0.11 KWAJ 修复](https://sources.debian.org/src/libmspack/0.11-1/ChangeLog)

Macintosh PowerPoint 2.0 支持原始数据分支和带 `SLDS/PPNT` 标记的 MacBinary 文件。转换沿原始链表读取幻灯片和母版，使用保存的坐标、配色和标尺，按 MacRoman 解码文字，并通过 Go 解码受支持的 QuickDraw PICT 图像。英、荷文安装盘中的样本仅在验收环境提取。使用 LibreOffice 26.8.3.1 导出的独立参考，Macintosh 版 `Columbus`（11 页）和 `Leesme eerst`（1 页）与 Go 的页数一致。两份参考的页框更大，均存在文字顺序和像素差异，`Columbus` 的 Go 输出少 8 个可见字符。 [英文 Macintosh 安装盘](https://winworldpc.com/download/6df270e7-1c33-11ec-ad33-0200008a0da4) · [荷文 Macintosh 安装盘](https://winworldpc.com/download/09c3bee2-80b9-2dc3-a9c5-b811c3a5c28f)

原生 Go 将两套 Macintosh 安装盘里的 112 个演示、帮助和模板文件转换为有效 PDF，共 1,364 页。其中 8 份的 133 页通过 Go/WASM 逐页对照，全部保留可搜索文字。样本包括引用空母版文本区的模板，以及包含超出文本框缩进范围的空白段落的模板。

PowerPoint 3.0 的 Macintosh 文件可读取原始数据分支，也可直接读取带 `SLD3/PPT3` 标记的 MacBinary 文件。零宽或零高的空文本框仍占用原有文本编号。用 ISOC 档案的 `metrics2-dos.ppt`、`metrics3-dos.ppt`、`organi2.ppt` 和对应三个 MacBinary 文件验证，六份文件均为 PowerPoint 3.0，共 20 页通过 Go/WASM 对照。档案样本按需下载复验。独立参考 PDF 的版式验收仍待进行。 [ISOC 文件档案](https://www.ftp.funet.fi/index/ISOC/charts/) · [MacBinary 字段说明](https://learn.microsoft.com/en-us/openspecs/exchange_server_protocols/ms-oxcmail/ec1a8b63-ae1e-47d2-ba3e-473a4b27eb45)

早期 Windows Word 1.x/2.0 的平面 DOC 可读取正文、段落和分页符，并按快速保存的片段表恢复正文顺序。转换使用文件保存的纸张尺寸、页边距、分节与等宽栏设置。已启用的文字页眉页脚按分节、首页和奇偶页设置输出，页码字段随 PDF 重新分页计算。段落保留左、中、右对齐、左右缩进、首行或悬挂缩进、行距、段前段后间距及分页设置。正文、页眉和页脚使用保存的制表位与默认制表间距。字符保留混合字号、粗体和斜体，并正确读取省略末尾零字节的早期字符格式记录。没有缓存结果的常见 `SYMBOL` 域输出可搜索符号，保留域内字号及不参与行高计算的设置。Times 系列和未保存字体名称的平面 DOC 使用 Liberation Serif，Arial 和 Helvetica 等使用 Liberation Sans，Go 和 WASM 嵌入相同的字体。单栏正文和文字页眉页脚中的实线段落上下边框按保存的线宽、颜色和间距输出为矢量。NEWS 讲义样例的首页标题线、后续标题线和页脚线分别保留 6、2.25 和 1.5 磅的线宽。原字体外观、字符颜色、其他边框样式、表格、图片和注释仍需进一步实现。用真实 Word 2.0 样例 `NEWSSLID.DOC` 验证时，应用段落和字符格式后，原生 Go 和生产 WASM 均输出 13 页可搜索 PDF，逐页对照一致。样例中的 48 磅标题和 10 磅项目符号按保存的字号输出。原版 Word 的打印效果仍待对照。Word 1.x 和快速保存顺序目前由合成记录测试覆盖。参见 [样例来源](https://github.com/ross-spencer/opf-format-corpus/blob/master/format-corpus/office-examples/Old-Word-file/NEWSSLID.DOC) 和 [文件格式说明](https://old-file-viewer.bobpritchett.com/docs/microsoft-word-windows2-format/)。

以下 OPF 样例的链接固定到同一个上游提交。六份样例均已收录到 `docconvert` 模块的 `testdata/legacy/`，纳入 `make test-docconvert-parity`，其中两份是 PowerPoint 2001 保存的版本。 [样例来源和本地文件名](https://github.com/hanxi/docconvert/blob/v0.1.0/testdata/legacy/SOURCES.md)

| 样例 | Go 与 WASM 验证结果 |
| --- | --- |
| [NEWSSLID.DOC](https://github.com/ross-spencer/opf-format-corpus/blob/70d283ca8c79cf1c991328c0a0b2fcdb09efb19a/format-corpus/office-examples/Old-Word-file/NEWSSLID.DOC) | Word 2.0 DOC，13 页均可搜索，逐页一致。 |
| [Reviews.xls](https://github.com/ross-spencer/opf-format-corpus/blob/70d283ca8c79cf1c991328c0a0b2fcdb09efb19a/format-corpus/office-examples/Old-Access/Reviews.xls) | Excel XLS，12 页均可搜索，逐页一致。 |
| [ecdl paris.ppt](https://github.com/ross-spencer/opf-format-corpus/blob/70d283ca8c79cf1c991328c0a0b2fcdb09efb19a/format-corpus/office-examples/powerpoint4-mac/ecdl%20paris.ppt), [unc- oxford.ppt](https://github.com/ross-spencer/opf-format-corpus/blob/70d283ca8c79cf1c991328c0a0b2fcdb09efb19a/format-corpus/office-examples/powerpoint4-mac/unc-%20oxford.ppt) | Mac PowerPoint 4.0 PPT，分别输出 16 页和 38 页，逐页一致。 |
| [ecdl+paris2001.ppt](https://github.com/ross-spencer/opf-format-corpus/blob/70d283ca8c79cf1c991328c0a0b2fcdb09efb19a/format-corpus/office-examples/powerpoint4-mac/ecdl%2Bparis2001.ppt), [unc-+oxford2001.ppt](https://github.com/ross-spencer/opf-format-corpus/blob/70d283ca8c79cf1c991328c0a0b2fcdb09efb19a/format-corpus/office-examples/powerpoint4-mac/unc-%2Boxford2001.ppt) | 巴黎样例输出 16 页，牛津样例输出 38 页。两份文件均每页可搜索，原生 Go 与 WASM 输出逐页一致。 |

`newsslid.doc` 在 Go 中输出 13 页，与文件保存的分页缓存及逐页标题一致。Helvetica Narrow 用 TeX Gyre Heros Condensed 替代，标题保留在一行，页眉和页脚按文件设置从 0 重新编号，标题页隐藏页码。LibreOffice 26.8.3.1 输出 17 页，副标题换行和页脚表现仍有差异。全文字符计数中，参考 PDF 额外出现的 57 个间隔点对应 Go PDF 的 57 个 Unicode 项目符号。`reviews.xls` 的 Normal 样式使用旧版 MS Sans Serif，转换器使用 DejaVu Sans 的数字宽度计算默认列宽。两端与参考均输出 12 页，横向分为前八列和后两列，字体和文字裁切仍有差异。两份 Mac PPT 的页数分别同为 16 和 38，文字顺序和页面渲染仍有差异。

Macintosh PP40 使用大端区域目录和 MacRoman 文字。转换保留幻灯片顺序、页面尺寸、文字位置及解析到的配色、基本矢量形状和 QuickDraw 图片。牛津样例第 12、13 页的正文只有图片，现已输出，并且第 2 页的母版页脚、自动日期和页码均可搜索。PowerPoint 3/4 使用保存的端点、配色和笔宽绘制实线、支持的点划线、复合线及三角箭头。牛津样例第 26 至 29 页恢复了 59 条矢量线，包括第 27 页的点线和第 28 页的单端箭头。母版段落样式继承、组级效果、图案描边和部分 QuickDraw 操作仍需支持。

Windows PowerPoint 3/4 会沿图片区表读取嵌入的 WMF，按原图形框绘制在幻灯片或母版上。线条和形状保留为 PDF 矢量，已有位图按原像素嵌入，受支持的图表标签保留为可搜索文字。Windows PowerPoint 4 样例的 3 个图片记录和 PowerPoint 3 样例 `nii.ppt` 的 74 处图片均与 libmwaw 识别结果对照。后者第 11 页图表中的 `Mar.93` 和 `Aug.93` 可在生成的 PDF 中搜索。 [libmwaw 源码](https://deb.debian.org/debian/pool/main/libm/libmwaw/libmwaw_0.3.23.orig.tar.xz) · [WMF 状态记录](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-wmf/54e4a2e0-5ca9-4c69-b6a8-dc8f938c68ae)

PowerPoint 3/4 读取每个文本框引用的标尺及段落级别，按原值应用首行和续行缩进。左对齐、居中、右对齐和小数点对齐的制表位由共享的文字排版器处理。项目符号保留颜色和字号，已映射的 Monotype Sorts 与 Wingdings 字符输出为可搜索的 Unicode 字符。巴黎样例第 2、3 页验证了圆形项目符号及嵌套段落。少数符号字形仍使用通用圆点替代。文本框按保存设置自动换行，并应用顶端、居中或底端对齐。牛津样例第 29 页的 `Network` 和 `Gateway 1` 等短标签保持整行可搜索，输入中的手动换行仍保留。 [libmwaw 源码](https://deb.debian.org/debian/pool/main/libm/libmwaw/libmwaw_0.3.23.orig.tar.xz) · [Wingdings 2 字符映射](https://www.alanwood.net/demos/wingdings-2.html) · [Wingdings 3 字符映射](https://www.alanwood.net/demos/wingdings-3.html)

PowerPoint 3/4 的图形投影使用保存的调色板颜色和水平、垂直偏移。文件未提供偏移时使用右下各 6 磅。浮雕沿轮廓绘制相反方向的深浅边缘，透明图形的中心继续透出底图。牛津样例第 29 页的六个浮雕图形包含三个实心椭圆和三个透明矩形。双层颜色与一磅的边缘偏移参考同一文件的 PowerPoint 2001 转存记录。 [libmwaw 源码](https://deb.debian.org/debian/pool/main/libm/libmwaw/libmwaw_0.3.23.orig.tar.xz) · [OfficeArt 阴影类型](https://officeprotocoldoc.z19.web.core.windows.net/files/MS-ODRAW/%5BMS-ODRAW%5D-241112.pdf#page=500)

PowerPoint 3/4 的独立弧形按保存的起始角和扫角输出为贝塞尔曲线。无填充时保留开放弧线，有填充时保留闭合扇形，完整一周保留为椭圆。渐变和双色图案保持矢量，沿曲线的细分轮廓裁切。测试覆盖大端和小端记录。另在牛津样例的临时副本中加入弧形记录，使用 LibreOffice 对照弧线和扇形。 [libmwaw 源码](https://deb.debian.org/debian/pool/main/libm/libmwaw/libmwaw_0.3.23.orig.tar.xz)

QuickDraw 图表中的圆弧、扇区和椭圆以 PDF 矢量路径输出。MacRoman 标签使用 PDF 基础字体替代原字体，并通过 Unicode 映射保留文字搜索。 [Inside Macintosh: QuickDraw](https://dev.os9.ca/techpubs/mac/QuickDraw/QuickDraw-461.html)

旧版 PPT 按 OfficeArt 保存的箭头肩部和箭杆位置绘制右箭头，沿用图形的镜像、填充和描边。QuickDraw 线条支持矩形画笔。 [OfficeArt preset shape types](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-odraw/9c0c5c01-9e90-41aa-ba15-477dacb4cc8e)

PowerPoint 3/4 的两种实心箭头预设按保存的图形框、旋转和镜像输出为矢量。牛津样例第 27 页恢复了六个向右和两个向左的箭头。与 LibreOffice 26.8.3.1 从原始 PPT 导出的参考 PDF 相比，八个箭头的全部顶点坐标差均小于 0.05 pt。 [libmwaw 源码](https://deb.debian.org/debian/pool/main/libm/libmwaw/libmwaw_0.3.23.orig.tar.xz)

旧版 PPT 保留母版继承的字体和字符级的粗体、斜体设置。Book Antiqua 使用 Domitian，Arial Narrow 使用 TeX Gyre Heros Condensed。原生 Go 和 WASM 使用同一套字体测量、换行和嵌入 PDF。标题、正文等幻灯片占位符在溢出时按默认自动适应规则缩小字号，保留原图形尺寸。 [Domitian](https://ctan.org/pkg/domitian), [TeX Gyre](https://www.ctan.org/pkg/tex-gyre)

旧版 PPT 读取版面保存的禁止自动换行设置。对于居中对齐且标称行框溢出的标签，如果字形轮廓能放进原图形，转换会按字形定位整段文字并保留字号和行间距。 [MSOANCHOR](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-odraw/fabbbc36-61b4-45da-9cb6-5aa695f411c9)

旧版 DOC 的单栏正文支持段落孤行控制。页面空间允许时，跨页段落的首行和末行各与相邻一行保持同页。转换器沿用文档样式和段落上的显式开关。

本次联调用 LibreOffice 7.3.2 和 26.8.3.1 对照 `Word6_sections2.doc`。编号后和续行的正文都缩进 36 磅。12 磅 Liberation Serif 每行约 13.80 磅，行末空格溢出不会带走前一个单词。排除页脚后，两页正文共 3,110 个非空白字符，首页 33 行和次页 23 行的折行与两版参考一致。页脚使用文档保存的路径，参考程序会改写该字段。

旧版 DOC 页眉、页脚及其中的表格支持默认制表距离，以及从段落样式继承或直接设置的左对齐、居中、右对齐和点号小数对齐制表位。制表引导符仍需补充样本验收。提供上传文件名时，普通 `FILENAME` 域使用其基名。日期及请求完整路径的文件名域使用文档中的缓存结果。

Word 97 及更新版本保存的 DOC 支持正文的多级编号与常见项目符号。纯 Go 转换保留十进制、罗马数字和拉丁字母编号，按文件记录续排或重启编号，并使用保存的首行缩进、悬挂缩进和制表位。PDF 中的列表标记和正文均可搜索。原文件缺失列表定义时，仍会导出可搜索的段落正文。Word 6/95 列表、图片项目符号、其他地区编号格式和特殊标记对齐仍需补充样本验收。 [Word 列表格式](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-doc/1a0bc623-211f-44f6-828b-51993f16e586)

旧版 DOC 中 Arial Narrow、Arial Black 和 DejaVu Sans 对应的拉丁字符使用随库打包的 DejaVu Sans 或其粗体。服务端和 WASM 使用同一字体计算字宽，并将用到的字形嵌入 PDF，文字仍可搜索。同一段落中的中文和替代字体缺少的字符继续使用文档转换的回退字体。

原生 Go 和 WASM 转换 PPTX 时会为缺少字形的哥特字母嵌入 Noto Sans Gothic，混排文字在 PDF 中可搜索。超出字体覆盖范围的字符会报告缺少字形。启用形状自动扩展的文本框按内容和边距计算尺寸，即使原始高度为零，也会输出框中的文字。

PPTX 文本占位符可沿用版式或母版中的位置和尺寸，并按段落级别继承字符项目符号、图片项目符号和自动编号。幻灯片上的项目符号设置优先，也可以取消继承。编号支持指定起始值、同级续排和嵌套列表重置，支持常用十进制、拉丁字母和罗马数字格式。表格各单元格独立编号。字符项目符号、编号及正文均可搜索，正文换行后沿用列表缩进。尚未支持的编号样式使用十进制标记。

文本框和表格可打印内嵌位图，以及已支持的 WMF 和 EMF 矢量图元。图片标记放在列表段落的首行，按该段设置的比例或点数缩放并保持宽高比。浏览器遇到外链时提示确认，服务端使用普通项目符号且无需访问外链。识别为不支持的图片格式时也使用普通项目符号。

PPTX 幻灯片内嵌表格按行列尺寸与内容排版，并保留横向和纵向合并、单元格边距、显式换行、90° 与 270° 的文字方向和可搜索文字。单元格直接指定的 RGB 及文档内嵌表格样式中的纯色填充、边框和文字颜色支持从幻灯片主题取色。标题行、首尾列和交替底色按表格样式绘制，填色与边框输出为 PDF 矢量。当文件仅提供样式 ID 时，转换器可查找 PowerPoint 的 74 个内置表格样式。表格背景支持纯色和线性渐变，半透明底色保留为 PDF 矢量。单元格内的文字保留不同字号、主题色和直接指定的 RGB 颜色，并支持西文粗体和斜体。换行按各段文字的实际字宽测量。复杂主题效果、其他文字装饰和非西文字体样式仍需补充样本验收。

验收标准打印时，选择文档并点击「转 PDF」，从预览下载生成的 PDF，再开始打印。浏览器转换成功时，网络面板只应看到 `/api/print` 提交成品 PDF，上传文件和预览下载应逐字节相同。完整版可关闭待测格式的浏览器转换来验收回退。先取消上传提示，确认请求未发出，再重新转换并确认，此时 `/api/convert` 应收到原文件。

遇到需要修复的 PDF，先验收修复结果能否提取与输入相同的文字，且页面渲染和原有矢量保持一致。浏览器提供图像版时，取消确认应保留当前预览。确认后检查生成的 PDF 页数、外观和文字提取结果。

发票和证件优先在浏览器拼版，预览和提交打印使用同一份 PDF。完整版只有在用户确认后才会将所选文件上传给服务端拼版，Web Lite 全程在浏览器准备并只提交成品 PDF。Docker 的 Web 和 Web Lite 前端均包含所需 WASM。Docker 镜像和独立可执行文件在打包时对转换模块和 Noto Sans SC 字体预压缩。支持 gzip 的客户端直接接收压缩资源，其他客户端由 Go 服务流式解压。浏览器支持时会边接收边编译 WASM。

完整版的发票和证件拼版使用纯 Go，保留 PDF 矢量、可搜索文字、裁剪、旋转及已提供的可打印批注外观。含可选内容图层或缺少打印外观的可打印批注的 PDF 会报告需要先准备文档。

现代 DOCX 由项目维护的纯 Go [docx2pdf-go fork](https://github.com/hanxi/docx2pdf-go) 渲染。Noto Sans SC 负责正文与 CJK 回退，内置 DejaVu Sans 作为符号字体回退，覆盖常见箭头、数学运算符和符号图形；浏览器 worker 仅在转换或拼版包含 DOCX 时加载这份字体。

DOCX 优先使用文档内嵌字体。其次按字族和样式匹配配置字体，Calibri 与 Cambria 分别用 Carlito 与 Caladea 替代，再使用 Noto Sans SC 等通用字体。浏览器按用到的字族加载替代字体。标准打印页允许为当前 DOCX 选择本地 TTF，这些文件只交给浏览器转换。

管理员上传的字体保存在服务端 `FONTS_DIR`。完整版原生 DOCX 转换可按字族和样式使用其中的 TrueType 字体。要让 Web 和 Web Lite 的浏览器使用同一批字库，在 Compose 的 `.env` 中设置 `DOCX_SHARE_UPLOADED_FONTS=true` 并重建 Web 容器。登录用户可以通过同源接口下载这些 TrueType 文件，访客不可访问。启用前请确认上传字体允许在部署范围内分发。TrueType 轮廓的 TTF 或 OTF 可用，TTC 和 CFF 轮廓目前沿用其他回退字体。

原生服务端和浏览器 WASM 共用 `docconvert.OfficeConverter` 处理现代和旧版 Office 文档；不安装 Office 软件，也没有外部软件回退。DOC 和 PPT 的二进制解析及打印布局由项目内的 Go 包处理，XLS 的 Go 读取器沿用 fuzzy_dirstat 的 BIFF 单元格解码，并与打印布局共用同一条工作簿流。旧版 DOC、XLS、PPT 的复合文件流名称按大小写不敏感查找。XLS 输出的页眉和页脚可保留第三方导出器写入的超长工作表名称。API 和定时任务直接返回 Go 转换错误。Web 和 Web Lite 默认在浏览器中启用 DOC、XLS 和 PPT 转换。本地构建前用 `make docconvert-wasm` 生成浏览器资源。已知会重排页面时，界面会请求确认后再使用生成的 PDF。DOC 试验转换已能打印分节页眉页脚、页码、表格和内嵌图片。页眉和页脚中的纯色直线型艺术字水印保留位置、旋转和透明度，并以所选转换字体输出可搜索的 PDF 文字。沿曲线排字和绕排正文的页眉页脚图形仍需进一步实现和验收。部分旧版 DOC 在多个绘图记录中重复写入同一组定位值，转换器会接受这类记录并按原锚点绘制图形。Word 6 和 Word 95 文件可读取分节纸张设置和页眉页脚，并根据文档字符集或语言标记解码中日韩、Mac Roman 和常见 Windows 代码页的文字。依赖逐文字段覆盖字符集的混合编码文件仍需补充样本验收。普通文字脚注和尾注覆盖 Word 6、Word 95 及 Word 97 以后的 DOC。脚注按原文设置排版，尾注放在节末或文档末尾，文字仍可搜索。普通文字脚注和尾注可跨页续排，并保留自定义文字分隔内容和续页提示。按页重新编号、表格中的引用、带图片或表格的注释以及文字与内置分隔线混排的标记仍需补充样本验收。PPT 内嵌 PICT、WMF 和 EMF 的受支持路径保持为 PDF 矢量，常见 QuickDraw 位图按原像素嵌入。PPT 和 PPTX 的试验转换支持嵌套图形组的坐标、缩放、旋转和翻转。已支持的图形仍为矢量，分组中的文字仍可搜索。旧版 PPT 的自由图形支持直线、三次贝塞尔曲线、多子路径和带孔填充。直线和直线连接符支持预设虚线、复合线和常见箭头，保留矢量描边以及分组中的旋转和翻转。基本闭合图形和带显式路径的自由图形也支持单线虚线描边。由单条连续开放路径构成的自由图形，可以沿直线或贝塞尔曲线端点方向绘制矢量箭头。复合线按原文件的总线宽分配各条描边及间隙。带缓存图片的旧版 PPT 嵌入对象可直接打印其外观。文件提供专用打印图时优先使用，EMF、WMF 和 PICT 中已支持的矢量内容仍输出为 PDF 矢量。服务端可使用已安装的字体绘制 EMF 和 WMF 文字，字形外观可能和浏览器转换结果不同。PPT 和 PPTX 的图片裁剪在 PDF 中保留原图内容和分组变换。默认跳过隐藏幻灯片。原文件启用「打印隐藏幻灯片」时，按原顺序输出。可打印的空白幻灯片保留为有效的 PDF 页面。旧版 PPT 的纯色背景以 PDF 矢量输出，拉伸图片背景保留原有图像。幻灯片可继承标题母版和主母版的背景。默认母版引用缺失时，只有文件中存在唯一可用的主母版才会自动恢复。受支持的基本图形以 PDF 矢量保留纯色填充的透明度。线性渐变和矩形渐变使用 PDF 矢量着色，并保留前景和背景之间的透明度变化。常见 8×8 黑白图案按原文件的前景色和背景色输出为矢量，彩色图片纹理按原像素平铺。没有指定尺寸时，按 96 DPI 换算平铺大小。矩形可使用拉伸图片、默认尺寸平铺纹理或与整页对齐的背景填充。拉伸图片可直接读取形状内嵌的图像记录。矩形、椭圆、菱形和三角形支持线性渐变，PDF 将渐变裁切在原图形轮廓内。矢量纹理、特殊平铺定位和其他复杂路径渐变仍需进一步实现和验收。公式驱动的自由图形、部分图形样式和复杂文本排版仍需验收。XLS（BIFF5 和 BIFF8）与 XLSX 工作表支持文字页眉页脚、左中右对齐、字号、工作表名、原始文件名、页码和总页数。BIFF8 与 XLSX 可为首页及偶数页指定不同内容。页码和总页数按单张工作表计算，导出 PDF 后页眉页脚文字可搜索。BIFF2–4 裸工作表可读取文字、数值、布尔值、错误值及公式缓存结果。转换使用保存的列宽、行高、页边距、文字页眉页脚及打印选项。BIFF4 还可应用文件中的纸张、方向和打印比例。固定比例打印保留保存的行高。转换器按早期 XF 记录应用单元格字号、常见水平对齐及自动换行，按文件定义的绝对打印区域和标题范围分页。纯空白分页在没有页眉页脚、网格线或行列标题时省略。跨列居中表头按后续空单元格保存的对齐格式确定跨度，并在横向分页处裁切。数字、日期、时间、百分比和数值型公式缓存结果按文件中的格式输出，日期沿用工作簿的 1900 或 1904 日期系统。复杂条件和会计对齐仍按通用规则显示，旧式嵌入对象尚未还原。使用固定打印比例的 BIFF5/8 XLS 按原列宽计算换页。超出打印宽度的单列独占一页，可见部分按打印区域裁切。XLS 和 XLSX 支持将工作表内容在纸面上水平和垂直居中。固定比例的 XLS 还保留常见的单元格左、中、右对齐。分页前会按有效的页眉页脚预留正文空间，包括首页及偶数页的不同版本。旧版 XLS 会读取原文件的默认页眉页脚字号，并按 Calc 的规则保留文字与正文之间的间距。指定字体、加粗等部分文字样式会用转换器默认字体替代。图片、文件路径等动态字段，以及独立图表页的页眉页脚仍需补充样本验收。 [早期 Excel 二进制格式说明](https://www.openoffice.org/sc/excelfileformat.pdf)

旧版 Office 内嵌 EMF 和 WMF 使用共享渲染路径。原生和浏览器优先使用同一套内置字体，保留图表矢量和可搜索的标签。内置字体缺少字符时，沿用现有图元渲染路径。WMF 彩色位图保留原始像素，PDF 根据彩色或半色调拉伸设置选择是否插值。旧版 PPT 的色带渐变可以用填充颜色的深浅派生渐变色标，PDF 保留矢量填充。

纯 Go 转换还可读取部分 PowerPoint 95 二进制演示文稿，支持原页尺寸、母版背景与图形、常见矢量形状和直线、带箭头的开放路径、内嵌 WMF 图片及可搜索文字。Windows-1252 文字和已识别的符号字体字符保留为 PDF 文字。特殊字符集、部分图形效果和页眉页脚仍需补充样本验收。

旧版 PPT 文本框读取源文件显式设置的内边距与垂直对齐，并保留可识别的段落统一字号、行距、段距和水平居中或右对齐。源文件启用了随文字调整形状大小时，文字框可以向下扩展，PDF 文字仍可搜索。段落标尺控制首行和续行缩进。显式项目符号保留在可搜索 PDF 中，常见 Wingdings 标记转换为 Unicode 符号。文字占位符可从主母版继承项目符号、字号、缩进、对齐和段落间距，并保留源段落的覆盖设置。同一段中的不同字号按原文的字号变化排版，参与换行和行高计算，文字保持可搜索。实际字体使用转换器的默认字体。字符和项目符号支持直接指定的 RGB 颜色或幻灯片配色索引，符合条件的占位符可继承母版颜色。普通两端对齐扩展词间空格，适用于自动换行和段内手动换行，段落末行保持自然宽度。制表位读取段落或标尺定义，支持左对齐、居中、右对齐、按小数点 `.` 对齐及默认间隔。含制表符的行按制表位排版。字符分散对齐、其他小数分隔符、特殊符号字体和图片项目符号仍需补充样本验收。旧版 PPT 会按幻灯片设置绘制母版文字与图形，支持默认页脚、单页页脚覆盖、固定日期及幻灯片编号。编号遵循文档起始编号，跳过打印的隐藏页仍占用原编号。自动日期和时间字段在转换时取一次本地时间，支持常见的美式英语、英式英语及简体中文格式。其他区域设置使用美式英语格式，仍需补充样本验收。

没有幻灯片的有效 PowerPoint 97–2003 文件会按原始幻灯片尺寸生成一页空白 PDF。

旧版 PPT 的预设圆角矩形按文件中保存的调整值绘制。圆角、纯色填充及描边保留为 PDF 矢量，支持半透明填充和虚线描边。框内文字按圆角内接区域排版，并保留为可搜索文字。

纯 Go 转换按旧版 DOC 的表格层级排版，内层表格的行列保留在所属单元格内。表格文字可在 PDF 中搜索。

Word 97 及更新版本保存的 DOC 有时将宽表格的行属性存入 `Data` 流。纯 Go 转换会读取这些属性，按保存的列边界排版，并保留单元格中的可搜索文字。[Word 二进制段落属性](https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-doc/484822ee-a9d9-4af4-8423-29fda67a6a58)

旧版 DOC 的纯文字分栏支持等宽栏、不等宽栏、手动换栏，以及填满一栏后自动流入下一栏。等宽栏可在连续分节处均衡排版最后一页，后续正文接在各栏下方。PDF 保留可搜索文字。分栏中的表格、图形、脚注，以及不等宽或带手动换栏的均衡排版仍需补充样本验收。

旧版 DOC 正文、分栏、表格和注释可在同一段落的拉丁字体度量可识别时使用字体对应的默认单倍行距。已保存的固定行距、倍数和最小行距设置仍参与排版。旧版 DOC 保留直接设置或从样式继承的段前距和段后距。相邻段落按文档的兼容性设置取较大的间距或累加两者。

旧版 DOC 读取直接设置或从样式继承的段前分页、段中不分页及与下段同页。普通正文和顺序排版的分栏会为这些设置预留页面或栏内空间。浮动图文、脚注参与排版以及平衡分栏时的段落分页组合仍需补充样本验收。

旧版 DOC 的 OfficeArt 文本框可以读取历史基线锚点，使用普通的顶部或底部对齐并保留水平居中设置。绘图中已支持的形状和直线可保留预设虚线作为 PDF 矢量。图形组缩放会改变文本框尺寸，字号、行距和内边距仍使用页面单位。文本框随文字长大后可扩大绘制范围和矩形环绕范围，组内其他图形的位置保持原有锚点。自动调整后的文本框超出带自定义环绕轮廓的图形组时，仍需要仍需进一步实现和验收。

Word 97 及更新版本保存的 DOC 支持读取正文、分栏、表格、页眉页脚和文本框中的段内混合字号。转换器解析样式继承和直接字号设置，按每段文字的字号计算占宽，同一行共用基线，并以该行最大字号计算默认行高。正文中的脚注和尾注引用以可搜索的上标绘制，编号完整地落在同一行。注释文字支持混合字号，续页按实际行高为注释和自定义续页提示预留空间。字体替换造成的排版差异仍需补充样本验收。

Word 97 及更新版本保存的二进制 DOC 可在正文打印普通浮动图片，支持上下环绕、四周环绕、紧密环绕和穿越环绕，以及置于文字前方或后方的图片。锚点位于后面段落的背景绘图也会按原层级画在该页正文下方。四周环绕支持两侧、仅左侧、仅右侧和较宽侧，并保留图片与正文之间的间距。紧密环绕和穿越环绕读取原文件保存的轮廓。穿越环绕允许正文进入能容纳整行高度的轮廓空隙。图片随锚点段落分页，正文仍可搜索。可读取由页边距、纸张边缘或单栏正文决定的浮动图形位置。内嵌图片和已支持的浮动图片可裁剪、旋转和翻转，PDF 保留原图像素或矢量。位图支持灰度、黑白、亮度、对比度、伽马及淡化效果，并保留原像素尺寸。正文图形组支持嵌套的基本形状和嵌入图片，保留组内坐标变换和绘制顺序。基本形状及其单偏移、双偏移阴影以 PDF 矢量输出，保留阴影颜色和透明度。正文浮动文本框及图形组中的独立文本框支持普通横排文字、内边距、透明背景和对齐，文字在 PDF 中可搜索。文字使用转换字体。原文件启用随文字调整大小时，独立环绕文本框按换行结果和内边距确定高度，正文环绕与 PDF 绘制使用同一尺寸。文本框可使用纯色、PDF 矢量线性渐变、嵌入图片、双色图案和位图纹理作为背景。普通正文和文本框支持从文档样式继承固定、最小和倍数行距，也支持段落的直接设置。正文保留段后间距，浮动框按锚点段落的行高避开相邻段落已环绕的图形。复杂填充边界、部分着色方式、链接或溢出的文本框、复杂文字格式、竖排、图片和整组阴影、透视阴影，以及沿曲线排字的 WordArt 水印仍需补充样本验收。

XLSX 按工作表的打印选项绘制网格线，默认关闭。单元格使用源文件的换行和左、中、右对齐设置，常规格式的数值靠右对齐。未启用换行的文字可延伸至同一页的相邻空单元格，遇到下一个有内容的单元格时裁切，PDF 中仍可搜索原文。

XLSX 单元格的共享或内联富文本保留字号、RGB 和主题色、西文粗斜体、下划线及删除线。Courier 文字使用等宽替代字体。PDF 使用可搜索文字和矢量线条。

XLS 和 XLSX 启用打印行列标题后，每页都会为源工作表的行号和列字母预留空间。分页和重复打印区域沿用原行列编号，隐藏的行列不显示标题。

XLS 和 XLSX 启用「适应页数」时按工作表指定的横向和纵向页数缩放，任一方向设为 0 时由内容自动决定页数。此模式按内容分页，并继续保留打印区域及每页重复的标题行列。

Excel 5.0/95 和 Excel 97–2003 的 XLS 以及 XLSX 都支持同一工作表内的多个打印区域。每个区域按保存的顺序从新页开始。重复标题按工作表设置绘制，页眉页脚的页码和总页数按整个工作表计算。旧 XLS 的打印区域和标题支持指向当前工作表的绝对引用。[Excel 打印区域](https://support.microsoft.com/en-us/excel/set-or-clear-a-print-area-on-a-worksheet)

XLSX 在工作表未指定纸张大小时，尝试从关联的 Windows 打印机设置中读取受支持的纸张代码，例如 Letter。工作表直接指定的尺寸优先。

XLS 和 XLSX 打印时会省略隐藏的行列，并在分页后重复显示工作簿指定的标题行。旧版 XLS 采用文件中保存的固定打印比例，并在超出纸张宽度时自动按列分页。文件没有保存打印机设置且未启用适应页数时，默认按 100% 打印。BIFF8 工作表在固定比例模式下使用保存的行高和单元格换行设置，分页和绘图锚点共用保存的默认、标准及显式列宽。旧版列宽优先使用 Normal 样式中 Arial、Times New Roman、Courier New 或等宽度替代字体的数字宽度，其他字体使用转换字体的数字宽度。默认列宽按原字号补足单元格间距，绘图锚点使用文件记录的默认行高。旧版工作表缺少纸张边距记录时，左右各留 0.75 英寸，上下各留 1 英寸。未开启换行的文本可延伸到同一页内的相邻空单元格，超出可用区域的内容按单元格边界裁切。XLSX 默认按 100% 打印并读取保存的打印比例；启用适应页数时使用文件的横向和纵向页数限制。没有固定比例或手动列分页符的旧版 XLS 按页面宽度缩放。有手动列分页符时，XLS 和 XLSX 按列拆页，在各列分区使用统一缩放比例，并按工作簿指定的顺序打印。手动行分页符只在其覆盖的列分区生效。行分页符若切过列分区、合并单元格或绘图对象，仍需进一步实现和验收。每页保留适用的标题列，省略标题列与正文之间未选中的列。无标题列的固定比例 XLS 会将横跨列分页的内嵌图片和图表按原尺寸裁切到各页。合并单元格横跨列分页时保留原始宽度、文字对齐和换行，各页裁切到可见范围。仅覆盖部分打印行的列分页符，以及标题列与跨页绘图混排等情况，仍需进一步实现和验收。XLS 与 XLSX 的内嵌图表和独立图表页支持常见二维柱形图、条形图、折线图、面积图、饼图、圆环图和散点图。图形保留为矢量，标题、轴标签及图例保留为可搜索文字。XLSX 独立图表页读取保存的纸张尺寸、方向和边距；未指定方向时使用纵向。图表启用了单系列自动标题时采用系列名称。XLSX 支持共用主坐标轴的柱形图、折线图和面积图组合，图表优先读取工作簿中的源数据。旧版 XLS 支持打印锚定在单元格上的嵌入图片，支持裁剪、旋转、翻转及单独指定的打印图像。矩形、椭圆、菱形、三角形及含直线和三次贝塞尔曲线的自由图形支持纯色填充和描边，输出为 PDF 矢量。文本框和图形中的常见横排文字保留为可搜索文字，支持字号、颜色、对齐、换行及形状旋转。嵌套组合图形保留子图形的坐标和绘制顺序。跨页文字边界、字体匹配和复杂绘图效果仍需补充样本验收。受支持的 WMF、EMF 和 PICT 仍以矢量形式写入 PDF。WMF 和 EMF 的文字依赖运行环境可用的字体，服务端与浏览器的字形和字距仍需对照验收。部分 Mac Office 文件为 PICT 同时存储了 WMF 或 EMF 版本。遇到暂不支持的 QuickDraw 绘图指令时，纯 Go 转换会使用文件自带且受支持的矢量版本。工作簿未启用打印批注时，批注不会影响导出。要求打印批注、图片被打印区域或标题分区切开，以及部分控件、三维图表、双轴图表和复杂版式仍需补充样本验收，转换直接走 Go 路径；未覆盖的内容会报告错误，不会回退到旧引擎。

旧版 XLS 页眉和页脚按 BIFF 规范跳过未知转义，保留后续文字。例如部分导出器写入的 `&[TAB]` 会打印为 `TAB]`。文件中的标准工作表名称转义 `&A` 会打印实际名称。

Web 和 Web Lite 支持在浏览器中对 PDF 按 10%–400% 自定义缩放。预览和打印使用同一份生成的 PDF，打印时不会再应用一次自定义缩放。Go 缩放保留原页面尺寸、裁切区域和方向，以及矢量、可搜索文字和 PDF 提供的可打印批注外观。完整版在本地缩放失败时会询问是否上传文件给服务端。API 可通过 `POST /api/convert` 的单文件 PDF 表单字段 `scale_percent` 请求同样的缩放。服务端 PDF 修复由 Go 实现。标准 Web 和 Lite 默认在浏览器中修复 PDF。字体程序已嵌入时，Go 可以内嵌 `UniGB-UCS2`、`UniGB-UTF16`、`GBK-EUC` 和 `GB-EUC` 的横排与竖排字符映射，保留竖排字距及标点字形。缺少 `ToUnicode` 时会补充文字提取映射，GBK 和 GB-EUC 使用 Adobe 发布的编码表。完整版本在本地修复失败或禁用 `VITE_EXPERIMENTAL_GO_PDF_REPAIR` 时，先请求确认上传原始 PDF，再由 Go 服务端优先修复。选择图像版需另行确认，由浏览器生成。对于缺少字体程序的 Adobe-GB1 PDF，允许替换字体后，Go 可嵌入随应用提供的 Noto Sans SC，保留横排字宽、竖排字距和可搜索文字。竖排圆点等标点使用字体提供的竖排轮廓，破折号也可使用字体中专门编码的竖排字形。浏览器会先询问是否在本地嵌入替代字体，服务端使用现有的字体替换授权。字形外观可能变化。Adobe-GB1 修复只嵌入实际用到的替代字形及其组合部件，避免把整套字体写进每份 PDF。缺少替代字形、使用未覆盖编码、含表单、可选内容图层或需检查的批注外观时，该路径会报告错误。[Adobe CMap 资源](https://github.com/adobe-type-tools/cmap-resources)

明确使用 WinAnsiEncoding 的未嵌入 Type 1 或 TrueType 字体也可在获得字体替换授权后，以 Go Regular 替换。修复支持可在替代字体中找到对应字形的 Differences 映射，多个编码共用一份字体子集。符号字体和无法识别的替代字形仍需兼容处理。修复保留原有字符编码、字宽和文本位置，并在缺少 ToUnicode 时补充可搜索映射。
