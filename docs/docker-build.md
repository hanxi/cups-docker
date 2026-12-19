# Docker 构建与部署深度说明

> 本文档是 [AGENTS.md](../AGENTS.md)「部署」章节的深度补充，收录构建目标与共享依赖、三架构基础镜像选型史、关键 `Dockerfile` 注释与 CI/CD 细节。docker-compose 配置速查表请回 AGENTS.md。

## Docker 多阶段构建

根目录的 `Dockerfile` 为 `linux/amd64`、`linux/arm64` 和 `linux/arm/v7` 构建三个运行目标。默认目标 `runtime` 运行 AIO，`cups-runtime` 运行独立 CUPS，`web-runtime` 运行 Web 并连接外部 CUPS。
1. `frontend-build`（`node:22-slim` + `npm`）：`npm ci` + `npm run build` 出 Vite dist
2. `java-builder`（`--platform=$BUILDPLATFORM debian:trixie-slim` + apt `openjdk-21-jdk-headless` + Apache Maven tarball）：构建 `ofd-converter.jar`
3. `builder`（`golang:1.26`）：`go build` 输出二进制（`CGO_ENABLED=0`，`-ldflags -X main.Version=$VERSION`）
4. `cups-builder`（`debian:trixie-slim`）：跑 `scripts/build/install-cups.sh` 从 OpenPrinting/cups 源码编译（`CUPS_VERSION=2.4.19`，`--prefix=/usr` + `--libdir=/usr/lib/<multiarch>`），再把编译产物 `tar` 打包成 `/tmp/cups-compiled.tar`
5. `font-runtime` 提供共享字体和 Ghostscript 配置。
6. `web-runtime` 安装 LibreOffice 和 JRE，复制 Go 二进制和 OFD 转换器，直接启动 Web。
7. `cups-runtime` 安装打印驱动和 CUPS 过滤器并覆盖源码编译的 CUPS。入口以前台方式运行 `cupsd`。
8. 默认 `runtime` 在 `cups-runtime` 上加入文档转换工具和 SANE 扫描支持，启动 CUPS 与 Web。

**AIO 运行身份是 root，不是 `nonroot`**：容器内要跑 `cupsd`、`lpadmin`、`dpkg`（运行时安装驱动），还要往 `/usr/lib/cups`、`/usr/share/ppd`、`/lib/firmware` 等系统路径写驱动文件。`docker-compose.yml` 里显式写了 `user: root`。

### Web Lite

`web-lite-runtime` 用 `web_lite` 标签编译服务端，省去原生转换模块和嵌入字体。Vite 的 Lite 构建将浏览器 WASM 单独放在静态目录，镜像通过 `FRONTEND_DIR` 读取，构建时限制 Go 可执行文件不超过 20 MiB。开发工作流使用 `dev-web-lite` 标签，浏览器格式覆盖通过验收后再纳入正式发行。

### 仅 Web 镜像

`make docker-build-web` 等价于 `docker build --target web-runtime --build-arg VERSION=... -t cups-web:web .`。BuildKit 只构建目标所需的阶段，`web-runtime` 不依赖 `cups-builder`，因此不会编译 CUPS。文档转换所需的 `libcups` 共享库可能作为 LibreOffice 的依赖存在，不包含 `cupsd` 服务。

`docker-compose.web.yml` 使用普通 bridge 网络，将宿主 1180 映射到容器 8080，持久化 `/data` 和 `/uploads`。TCP 模式需配置外部 `CUPS_HOST`；Unix Socket 模式设置 `CUPS_SOCKET_PATH` 并共享 CUPS 运行目录，非空 socket 配置优先于 TCP 地址且连接失败不回退。与 `docker-compose.web.socket.yml` 合用时，默认将宿主 `/var/run/cups` 只读挂载到 Web 容器，宿主目录可用 `CUPS_SOCKET_DIR` 覆盖。跨容器共享卷示例见 [README](../README.md#通过-unix-socket-连接)。外部 CUPS 负责队列、驱动、USB 接入和 AirPrint 广播，Web 容器没有相关管理命令与本地扫描工具。

仅 Web 目标通过 `SCAN_DEVICES_CACHE_TTL=0` 跳过不适用的扫描启动预热。OFD converter 的 Maven Shade 配置会排除依赖 JAR 的签名文件（`META-INF/*.SF` / `*.DSA` / `*.RSA` / `*.EC`）：合并 JAR 和重写 Manifest 后，原签名不再有效，保留它们会导致 Java 报 `Invalid signature file digest for Manifest main attributes` 并拒绝启动。两种镜像共用这份修正后的 converter。

### 为什么 `cups-builder` 要「apt 装一遍 cups 再用源码编译版覆盖」

`cups-filters` 会把 apt 版 `cups` 当依赖拉进来，由 Debian 包负责创建 `lp`/`lpadmin` 用户组、`/etc/cups` 目录骨架、systemd unit 等**集成脚手架**；随后 `make install`（同样 `--prefix=/usr`）用上游编译产物覆盖 `cupsd` / `libcups.so.2` / `cups-client` 等文件。这样既保留 Debian 侧的脚手架，又拿到 OpenPrinting 上游的最新版本，而 `libcups2` ABI 兼容让 `cups-filters` 和所有 `printer-driver-*` 继续可用。runtime 阶段的 overlay 就是 `tar xf /tmp/cups-compiled.tar -C / && ldconfig`；tar 的文件清单里 `libcups*` 路径用 `dpkg-architecture -qDEB_HOST_MULTIARCH`（**构建阶段装了 `dpkg-dev`，这里可以用**；运行时脚本里不行，见 [driver-management.md](driver-management.md) 架构探测约定）。

### 🚨 `cups-builder` 阶段的 `ca-certificates` 请勿删除

`scripts/build/install-cups.sh` 用 `wget` 从 GitHub Releases 下载 CUPS tarball，没有 CA 根证书时 wget 无法校验 TLS，**以退出码 5（SSL verification failure）失败**，而脚本是 `set -euo pipefail`，整个构建当场崩掉（CI 报 `install-cups.sh ... exit code: 5`）。`debian:trixie-slim` 默认不带 `ca-certificates`；旧的单阶段 `cups/Dockerfile` 因为运行时依赖里已经包含它才没暴露这个坑，拆成独立 builder 阶段后**必须显式声明**。这是真实修过的 CI 打包失败根因。

### `HOME` / LibreOffice profile

runtime 阶段显式 `ENV HOME=/root` + `XDG_CACHE_HOME` + `DCONF_USER_CONFIG_DIR` 并预建目录。原因有两条：

1. LibreOffice headless 必须有可写 HOME 来落 user profile，拿不到就**静默退出**、`--convert-to pdf` 返回 0 却不产出 PDF；
2. Docker 只在 `USER` 指向 `/etc/passwd` 里的用户时才隐式给 `HOME`，部署方用 k8s `securityContext.runAsUser` 或 `docker run -u` 换成任意 uid 时 `HOME` 会退化成 `/`，转换开始莫名失败。写死 ENV 后路径至少是确定的、故障可诊断。

## 三架构覆盖的基础镜像选型

历史决策，`bookworm` → `trixie`、JDK 17 → 21 之后结论不变。

最初 `frontend-build` 用 `oven/bun`、`java-builder` 用 `maven:3.9-eclipse-temurin-17`，但这两个基础镜像都不支持 32-bit ARM：

### `oven/bun` → `node:22-slim`

Bun 官方明确不支持 32-bit ARM（[oven-sh/bun#5060](https://github.com/oven-sh/bun/issues/5060) "Closed as not planned"，仅 arm64/x64）。**替代方案**：切到 `node:22-slim`（官方 manifest 覆盖 `amd64`/`arm32v7`/`arm64v8`），用 `npm ci` + `npm run build` 替换 `bun install` + `bun run build`；前端 `package.json` 里 scripts 全是标准 Vite/Node 命令，不依赖 bun 专有 API，迁移无业务代码改动。

代价是必须维护 `frontend/package-lock.json`（和 `bun.lock` 并存；`npm ci` 要求 lockfile 与 `package.json` 严格一致，开发时如果用 `bun add` / `bun remove` 改了依赖，需同步跑一次 `npm install` 更新 `package-lock.json` 再提交，否则 CI 会在 `npm ci` 阶段挂掉）。

### `maven:3.9-eclipse-temurin-17` → `debian:trixie-slim` + apt JDK + Maven tarball

Eclipse Temurin 对 "Linux ARM 32-bit Hard-Float" 仅 JDK 8/11 有二进制，JDK 17/21/25 [官方明确 Not Supported](https://adoptium.net/supported-platforms)；Maven 官方镜像同样没有 armhf manifest。

**现用方案**：`FROM --platform=$BUILDPLATFORM debian:trixie-slim AS java-builder`，把 java-builder 阶段**固定跑在 host 本地架构**（GitHub Actions 上永远是 amd64），apt 装 `openjdk-21-jdk-headless`，Maven 用 Apache 官方 tarball（`MAVEN_VERSION=3.9.9`）；产物 `ofd-converter.jar` 是纯 Java 字节码（`maven.compiler.source=1.8`），在 runtime 阶段被各架构的 JRE 直接 `COPY --from=java-builder` 过来复用，跨架构通吃。

**为什么必须锁 `BUILDPLATFORM`**：QEMU 用户态模拟 armhf 下现代 OpenJDK 不稳定——Maven 无论是用 Debian 的 `apt install maven` 还是用 Apache 官方 tarball 启动都会随机抛 `java.lang.ClassNotFoundException: org.apache.maven.cli.MavenCli`，堆栈完全一致（只差 classworlds 版本行号：Debian 包版的 `SelfFirstStrategy.java:50` vs tarball 版的 `:42`），说明问题在 JVM 层（QEMU 下的 ClassLoader / JIT 稳定性），不是 Maven 安装方式能救的；Adoptium 官方放弃 JDK 17+ armhf 二进制也印证了"ARM 32-bit 上的现代 JVM 本来就是薄弱环节"。让 java-builder 锁 amd64 就彻底绕开了这堵墙，也是 Docker 官方推荐的 multi-arch Java 最佳实践（纯字节码跨架构是 JVM 的第一性原理）。

**为什么顶部需要 `# syntax=docker/dockerfile:1`**：`BUILDPLATFORM` 是 BuildKit 前端注入的自动变量，旧 buildx 环境若缺失该声明会静默把它当成空，`--platform=$BUILDPLATFORM` 退化成默认 target，java-builder 又会落回 QEMU。

**为什么 `FROM debian:trixie-slim AS runtime`（以及 `cups-builder`）不加 `--platform`**：runtime 阶段要装 LibreOffice/JRE/中文字体/打印驱动并真正被各架构的 Docker 节点拉取运行，`cups-builder` 编出的是**架构相关的原生二进制**，两者都必须跟随 `TARGETPLATFORM` 生成三份；锁 amd64 会让 arm64/armhf 节点拉到 amd64 层、QEMU 模拟整个 runtime，完全跑偏。

**Maven 为什么仍用 tarball 而不是 `apt install maven`**：虽然 host amd64 上 `apt install maven` 不会触发 QEMU 坑，但 Debian 包依赖 `dpkg triggers + update-alternatives` 更新软链（[carlossg/docker-maven#213](https://github.com/carlossg/docker-maven/issues/213)），换 base 镜像或升级系统时偶有兼容性问题；Apache tarball 的 `lib/` 自包含所有 jar，不依赖任何 OS 打包细节，一劳永逸。tarball URL 走 dlcdn.apache.org → archive.apache.org 的 fallback 链（前者只保留 current release，后者永久归档），升级 Maven 时只需改 `Dockerfile` 里的 `MAVEN_VERSION`。

## docker-compose 配置理由

`docker-compose.yml` 现在只有**一个** `cups` 服务（原来是 `cups` + `web` 两个），`image: hanxi/cups-web:latest`，`network_mode: host`——CUPS 直接占用宿主 `631`，Web 监听地址由 `LISTEN_ADDR` 环境变量决定（compose 默认 `:1180`，与旧桥接时代 `1180:8080` 映射保持一致）。关键配置及其理由：

| 配置 | 为什么 |
| --- | --- |
| `network_mode: host` + `hostname: CUPS` | issue #107：mDNS/DNS-SD 依赖局域网组播（5353/udp），桥接模式下组播出不去也进不来——容器发现不了局域网网络打印机（`dnssd://…._ipp._tcp.local`），手机也搜不到 AirPrint。host 网络下容器内自启的 avahi 直接在局域网工作。代价：无端口映射、宿主自装 avahi 会抢 5353 |
| `LISTEN_ADDR=:1180` | Web 直接监听宿主机端口 1180。仅监听 IPv4 时，设置 `LISTEN_ADDR=0.0.0.0:1180`。 [Web 监听地址](../README.md#web-监听地址) |
| `user: root` | 要跑 cupsd / lpadmin / dpkg，还要往系统路径写驱动文件 |
| `security_opt: [apparmor:unconfined]` | issue #91：PVE LXC 等环境下 `apparmor="DENIED" … comm="jobs.cgi"` 会导致打印失败；合并单容器后它同时也保护 LibreOffice / OFD 转换子进程 |
| `./.etc:/etc/cups`、`./.data:/data`、`./.uploads:/uploads` | CUPS 配置 / 数据库 / 上传文件持久化 |
| **`./.drivers:/opt/cups-drivers/data`** | **驱动快照持久化**。删掉这个卷 = 重启后丢失所有手动安装的第三方驱动，需要在 Web「驱动」页面重装一遍（见 [driver-management.md](driver-management.md)） |
| `/dev/bus/usb:/dev/bus/usb` + `device_cgroup_rules: ['c 189:* rmw']` | issue #81：USB 打印机热插拔。`devices:` 是启动时一次性绑定，打印机"后开机"时宿主 udev 新建的节点不会传播进容器；改成目录 bind-mount 才能实时反映新节点 |
| `/run/udev:/run/udev:ro` | 让 libusb 读到设备属性，改善识别（宿主无 `/run/udev` 时该挂载可删） |

> ⚠️ **`/run/dbus/system_bus_socket` 挂载已删除**（issue #107，取代 issue #94 的"借宿主 avahi"方案）：宿主没装 avahi-daemon 时，挂进来的 socket 文件会占住路径，entrypoint 里容器自己的 `dbus-daemon --system --fork` 起不来（老代码被 `|| true` 静默吞掉），avahi 跟着失效。host 网络下容器内自启的 dbus + avahi 已能直接发现和广播，不需要宿主任何服务。

## CI/CD

两条 workflow：

- **`build-release.yml`**：push 到任何分支和 tag 时交叉编译 7 平台二进制（`linux/amd64`、`linux/arm64`、`linux/armv7`、`linux/loong64`、`darwin/amd64`、`darwin/arm64`、`windows/amd64`）。v* tag 推送时创建正式 Release；master 分支推送时创建滚动更新 `dev` prerelease（git 标签 `dev`，避免用分支名现 git 标签引来重名冲突）。CI 使用的 Go 版本（`setup-go` 的 `go-version`）与 `go.mod` 保持一致（当前 `1.26`），升级 `go.mod` 时请同步 CI。
- **`docker-publish.yml`** 在同一个 job 中构建三个目标的三架构镜像。AIO 沿用原标签，Web 与独立 CUPS 分别使用 `-web` 和 `-cups` 后缀，构建缓存独立保存。

补充说明：

- `linux/armv7` 使用 `GOARCH=arm` + `GOARM=7`，覆盖树莓派 2/3、主流 ARM SBC 等 32 位硬浮点设备；matrix 里通过 `goarm` 字段声明，Build 步骤已把 `GOARM` 透传到 `env`（其他非 arm 目标此字段为空不生效）。
- `linux/loong64` 依赖 `modernc.org/sqlite` ≥ `v1.34`（`v1.29.0` 尚未支持 loong64 架构）。
- 由于全仓严格 `CGO_ENABLED=0`，新增其他 modernc 已支持的架构（`riscv64` / `s390x` / `ppc64le` 等）只需往 `build-release.yml` 的 matrix 里加一行 `goos/goarch/suffix`，无需额外工具链。

## 版本管理

使用 `bump-version.sh` 打 tag：

```bash
./bump-version.sh patch    # 默认
./bump-version.sh minor
./bump-version.sh major
```

## 试用 Go OFD 转换

服务端设置 `OFD_CONVERTER=go`，即可让预览、打印、预估和定时任务使用原生 Go 库。本地开发时运行 `make docconvert-wasm` 生成浏览器所需的资源。浏览器生成文件失败时会先询问，再把原文件上传给服务端。Go 服务端和浏览器 WASM 为未嵌入字体的 OFD 提供同一份随应用打包的 Noto Sans SC 回退字体。纯 Go 转换可在临时渲染副本中修正部分旧版 OFD 写入的非标准创建和修改日期。默认发布保留 Java 转换路径，直到原生和 WASM 的版式兼容性通过验收。 服务端 PDF 预览默认先用 Go，失败时可回退到 Ghostscript。设置 `PDF_PREVIEW_RENDERER=go` 可在验收时禁用预览的外部回退，设置为 `ghostscript` 可选用原有预览引擎。PDF 修复和打印缩放仍保留 Ghostscript 兼容路径。

### Go Office 与 PDF 试用

在完整版服务端设置 `DOCUMENT_ENGINE=go-only`，可统一验收 Office 和 OFD 转换、PDF 预览、修复及缩放。该设置优先于各引擎的单独选项，覆盖 API 和定时打印。转换失败会返回原生处理错误。自定义百分比缩放失败时，打印、重打和定时任务会中止。CUPS 的驱动和滤镜按部署设置运行。

Web 和 AIO 默认在浏览器准备 Office、OFD 和 PDF。标准打印中，浏览器处理失败或本地转换被禁用时，界面会先询问是否上传原文件。接受后服务端生成 PDF，供预览和打印共用。可使用各格式的 `VITE_EXPERIMENTAL_GO_*` 构建参数禁用对应的浏览器转换。

PDF.js 无法显示 PDF 时，浏览器会用 Go WASM 渲染预览。两个浏览器引擎均失败时，完整版会询问是否将当前 PDF 上传到 `/api/preview-page`，换一份 PDF 后需要重新确认。Web Lite 的预览始终在本地处理。

使用 Go 1.26 和 Node.js 22，可以对本地样本运行原生和 WASM 输出的一致性检查。命令在 Node.js 中加载前端实际使用的 worker，并逐页比较尺寸、可搜索文字和 72 DPI 渲染结果。它会列出带有可搜索文字的页数和原生转换警告。样本在本地读取。可传入 `-reference-dir`，将纯 Go 结果与旧引擎或已验收的 PDF 对照。参考文件名在源文件全名后加 `.pdf`，例如 `book.xls.pdf`。报告逐页列出尺寸、文字顺序和 72 DPI 渲染差异，并统计整份文档缺失和新增的可见字符，避免把重新分页误计为文字丢失。报告用于版式复核。原生 Go 与 WASM 不一致、参考文件缺失或不可读时，命令会失败。

```sh
make docconvert-wasm
cd docconvert
go run ./cmd/check-parity /path/to/corpus/*
go run ./cmd/check-parity -reference-dir /path/to/references /path/to/corpus/*
```

发票和证件优先在浏览器拼版，预览和提交打印使用同一份 PDF。完整版只有在用户确认后才会将所选文件上传给服务端拼版，Web Lite 全程在浏览器准备并只提交成品 PDF。Docker 的 Web、AIO 和 Web Lite 前端均包含所需 WASM。Docker 镜像和独立可执行文件在打包时对转换模块和 Noto Sans SC 字体预压缩。支持 gzip 的客户端直接接收压缩资源，其他客户端由 Go 服务流式解压。浏览器支持时会边接收边编译 WASM。

完整版的发票和证件拼版使用纯 Go，保留 PDF 矢量、可搜索文字、裁剪、旋转及已提供的可打印批注外观。含可选内容图层或缺少打印外观的可打印批注的 PDF 会报告需要先准备文档。

设置服务端 `OFFICE_CONVERTER=go` 试用现代 Office 转换。设置 `LEGACY_OFFICE_CONVERTER=go` 试用旧版 DOC、XLS、PPT，遇到 Go 库不支持的特性时自动走 LibreOffice。原生服务端和浏览器 WASM 共用 `docconvert.OfficeConverter`。DOC 和 PPT 的二进制解析及打印布局由项目内的 Go 包处理，XLS 的 Go 读取器沿用 fuzzy_dirstat 的 BIFF 单元格解码，并与打印布局共用同一条工作簿流。旧版 DOC、XLS、PPT 的复合文件流名称按大小写不敏感查找。XLS 输出的页眉和页脚可保留第三方导出器写入的超长工作表名称。兼容性验收时设为 `LEGACY_OFFICE_CONVERTER=go-only`，API 和定时任务会直接返回 Go 引擎的转换错误。标准 Web 默认启用 `VITE_EXPERIMENTAL_GO_OFFICE` 和 `VITE_EXPERIMENTAL_GO_LEGACY_OFFICE`。构建 Web Lite 时可传入 `--build-arg VITE_EXPERIMENTAL_GO_LEGACY_OFFICE=true`，试验转换全程在浏览器完成。为标准 Web 启用浏览器选项前运行 `make docconvert-wasm`。已知会重排页面时，界面会请求确认后再使用生成的 PDF。DOC 试验转换已能打印分节页眉页脚、页码、表格和内嵌图片。页眉和页脚中的纯色直线型艺术字水印保留位置、旋转和透明度，并以所选转换字体输出可搜索的 PDF 文字。沿曲线排字和绕排正文的页眉页脚图形仍需兼容引擎处理。部分旧版 DOC 在多个绘图记录中重复写入同一组定位值，转换器会接受这类记录并按原锚点绘制图形。Word 6 和 Word 95 文件可读取分节纸张设置和页眉页脚，并根据文档字符集或语言标记解码中日韩、Mac Roman 和常见 Windows 代码页的文字。依赖逐文字段覆盖字符集的混合编码文件仍需兼容性验收。普通文字脚注和尾注覆盖 Word 6、Word 95 及 Word 97 以后的 DOC。脚注按原文设置排版，尾注放在节末或文档末尾，文字仍可搜索。普通文字脚注和尾注可跨页续排，并保留自定义文字分隔内容和续页提示。按页重新编号、表格中的引用、带图片或表格的注释以及文字与内置分隔线混排的标记仍需兼容性验收。PPT 内嵌 PICT、WMF 和 EMF 的受支持路径保持为 PDF 矢量，常见 QuickDraw 位图按原像素嵌入。PPT 和 PPTX 的试验转换支持嵌套图形组的坐标、缩放、旋转和翻转。已支持的图形仍为矢量，分组中的文字仍可搜索。旧版 PPT 的自由图形支持直线、三次贝塞尔曲线、多子路径和带孔填充。直线和直线连接符支持预设虚线、复合线和常见箭头，保留矢量描边以及分组中的旋转和翻转。基本闭合图形和带显式路径的自由图形也支持单线虚线描边。由单条连续开放路径构成的自由图形，可以沿直线或贝塞尔曲线端点方向绘制矢量箭头。复合线按原文件的总线宽分配各条描边及间隙。带缓存图片的旧版 PPT 嵌入对象可直接打印其外观。文件提供专用打印图时优先使用，EMF、WMF 和 PICT 中已支持的矢量内容仍输出为 PDF 矢量。服务端可使用已安装的字体绘制 EMF 和 WMF 文字，字形外观可能和浏览器转换结果不同。PPT 和 PPTX 的图片裁剪在 PDF 中保留原图内容和分组变换。默认跳过隐藏幻灯片。原文件启用「打印隐藏幻灯片」时，按原顺序输出。可打印的空白幻灯片保留为有效的 PDF 页面。旧版 PPT 的纯色背景以 PDF 矢量输出，拉伸图片背景保留原有图像。幻灯片可继承标题母版和主母版的背景。默认母版引用缺失时，只有文件中存在唯一可用的主母版才会自动恢复。受支持的基本图形以 PDF 矢量保留纯色填充的透明度。线性渐变和矩形渐变使用 PDF 矢量着色，并保留前景和背景之间的透明度变化。常见 8×8 黑白图案按原文件的前景色和背景色输出为矢量，彩色图片纹理按原像素平铺。没有指定尺寸时，按 96 DPI 换算平铺大小。矩形可使用拉伸图片、默认尺寸平铺纹理或与整页对齐的背景填充。拉伸图片可直接读取形状内嵌的图像记录。矩形、椭圆、菱形和三角形支持线性渐变，PDF 将渐变裁切在原图形轮廓内。矢量纹理、特殊平铺定位和其他复杂路径渐变仍需兼容引擎处理。公式驱动的自由图形、部分图形样式和复杂文本排版仍需验收。XLS（BIFF5 和 BIFF8）与 XLSX 工作表支持文字页眉页脚、左中右对齐、字号、工作表名、原始文件名、页码和总页数。BIFF8 与 XLSX 可为首页及偶数页指定不同内容。页码和总页数按单张工作表计算，导出 PDF 后页眉页脚文字可搜索。使用固定打印比例的旧版 XLS 按原列宽计算换页。超出打印宽度的单列独占一页，可见部分按打印区域裁切。XLS 和 XLSX 支持将工作表内容在纸面上水平和垂直居中。固定比例的 XLS 还保留常见的单元格左、中、右对齐。分页前会按有效的页眉页脚预留正文空间，包括首页及偶数页的不同版本。旧版 XLS 会读取原文件的默认页眉页脚字号，并按 Calc 的规则保留文字与正文之间的间距。指定字体、加粗等部分文字样式会用转换器默认字体替代。图片、文件路径等动态字段，以及独立图表页的页眉页脚仍需兼容性验收。

旧版 Office 内嵌 WMF 使用共享渲染路径。彩色位图保留原始像素，PDF 根据 WMF 的彩色或半色调拉伸设置选择是否插值。旧版 PPT 的色带渐变可以用填充颜色的深浅派生渐变色标，PDF 保留矢量填充。

纯 Go 转换还可读取部分 PowerPoint 95 二进制演示文稿，支持原页尺寸、母版背景与图形、常见矢量形状和直线、带箭头的开放路径、内嵌 WMF 图片及可搜索文字。Windows-1252 文字和已识别的符号字体字符保留为 PDF 文字。特殊字符集、部分图形效果和页眉页脚仍需兼容性验收。

旧版 PPT 文本框读取源文件显式设置的内边距与垂直对齐，并保留可识别的段落统一字号、行距、段距和水平居中或右对齐。源文件启用了随文字调整形状大小时，文字框可以向下扩展，PDF 文字仍可搜索。段落标尺控制首行和续行缩进。显式项目符号保留在可搜索 PDF 中，常见 Wingdings 标记转换为 Unicode 符号。文字占位符可从主母版继承项目符号、字号、缩进、对齐和段落间距，并保留源段落的覆盖设置。同一段中的不同字号按原文的字号变化排版，参与换行和行高计算，文字保持可搜索。实际字体使用转换器的默认字体。字符和项目符号支持直接指定的 RGB 颜色或幻灯片配色索引，符合条件的占位符可继承母版颜色。普通两端对齐扩展词间空格，适用于自动换行和段内手动换行，段落末行保持自然宽度。制表位读取段落或标尺定义，支持左对齐、居中、右对齐、按小数点 `.` 对齐及默认间隔。含制表符的行按制表位排版。字符分散对齐、其他小数分隔符、特殊符号字体和图片项目符号仍需兼容性验收。旧版 PPT 会按幻灯片设置绘制母版文字与图形，支持默认页脚、单页页脚覆盖、固定日期及幻灯片编号。编号遵循文档起始编号，跳过打印的隐藏页仍占用原编号。自动日期和时间字段在转换时取一次本地时间，支持常见的美式英语、英式英语及简体中文格式。其他区域设置使用美式英语格式，仍需兼容性验收。

纯 Go 转换按旧版 DOC 的表格层级排版，内层表格的行列保留在所属单元格内。表格文字可在 PDF 中搜索。

旧版 DOC 的纯文字分栏支持等宽栏、不等宽栏、手动换栏，以及填满一栏后自动流入下一栏。等宽栏可在连续分节处均衡排版最后一页，后续正文接在各栏下方。PDF 保留可搜索文字。分栏中的表格、图形、脚注，以及不等宽或带手动换栏的均衡排版仍需兼容性验收。

Word 97 及更新版本保存的二进制 DOC 可在正文打印普通浮动图片，支持上下环绕、四周环绕、紧密环绕和穿越环绕，以及置于文字前方或后方的图片。锚点位于后面段落的背景绘图也会按原层级画在该页正文下方。四周环绕支持两侧、仅左侧、仅右侧和较宽侧，并保留图片与正文之间的间距。紧密环绕和穿越环绕读取原文件保存的轮廓。穿越环绕允许正文进入能容纳整行高度的轮廓空隙。图片随锚点段落分页，正文仍可搜索。可读取由页边距、纸张边缘或单栏正文决定的浮动图形位置。内嵌图片和已支持的浮动图片可裁剪、旋转和翻转，PDF 保留原图像素或矢量。位图支持灰度、黑白、亮度、对比度、伽马及淡化效果，并保留原像素尺寸。正文图形组支持嵌套的基本形状和嵌入图片，保留组内坐标变换和绘制顺序。基本形状及其单偏移、双偏移阴影以 PDF 矢量输出，保留阴影颜色和透明度。正文浮动文本框及图形组中的独立文本框支持普通横排文字、内边距、透明背景和对齐，文字在 PDF 中可搜索。文字使用转换字体。原文件启用随文字调整大小时，独立环绕文本框按换行结果和内边距确定高度，正文环绕与 PDF 绘制使用同一尺寸。文本框可使用纯色、PDF 矢量线性渐变、嵌入图片、双色图案和位图纹理作为背景。普通正文和文本框支持从文档样式继承固定、最小和倍数行距，也支持段落的直接设置。正文保留段后间距，浮动框按锚点段落的行高避开相邻段落已环绕的图形。复杂填充边界、部分着色方式、链接或溢出的文本框、复杂文字格式、竖排、图片和整组阴影、透视阴影，以及沿曲线排字的 WordArt 水印仍需兼容性验收。

XLSX 按工作表的打印选项绘制网格线，默认关闭。单元格使用源文件的换行和左、中、右对齐设置，常规格式的数值靠右对齐。未启用换行的文字可延伸至同一页的相邻空单元格，遇到下一个有内容的单元格时裁切，PDF 中仍可搜索原文。

XLSX 单元格的共享或内联富文本保留字号、RGB 和主题色、西文粗斜体、下划线及删除线。Courier 文字使用等宽替代字体。PDF 使用可搜索文字和矢量线条。

XLS 和 XLSX 启用打印行列标题后，每页都会为源工作表的行号和列字母预留空间。分页和重复打印区域沿用原行列编号，隐藏的行列不显示标题。

XLS 和 XLSX 启用「适应页数」时按工作表指定的横向和纵向页数缩放，任一方向设为 0 时由内容自动决定页数。此模式按内容分页，并继续保留打印区域及每页重复的标题行列。

XLSX 在工作表未指定纸张大小时，尝试从关联的 Windows 打印机设置中读取受支持的纸张代码，例如 Letter。工作表直接指定的尺寸优先。

XLS 和 XLSX 打印时会省略隐藏的行列，并在分页后重复显示工作簿指定的标题行。旧版 XLS 采用文件中保存的固定打印比例，并在超出纸张宽度时自动按列分页。文件没有保存打印机设置且未启用适应页数时，默认按 100% 打印。BIFF8 工作表在固定比例模式下使用保存的行高和单元格换行设置，分页和绘图锚点共用保存的默认、标准及显式列宽。旧版列宽以 Normal 样式的字号和转换字体中最宽的数字换算，绘图锚点也使用文件记录的默认行高。未开启换行的文本可延伸到同一页内的相邻空单元格，超出可用区域的内容按单元格边界裁切。未指定固定比例且没有手动列分页符时，工作表按页面宽度缩放。有手动列分页符时，XLS 和 XLSX 按列拆页，在各列分区使用统一缩放比例，并按工作簿指定的顺序打印。手动行分页符只在其覆盖的列分区生效。行分页符若切过列分区、合并单元格或绘图对象，仍需兼容引擎处理。每页保留适用的标题列，省略标题列与正文之间未选中的列。无标题列的固定比例 XLS 会将横跨列分页的内嵌图片和图表按原尺寸裁切到各页。仅覆盖部分打印行的列分页符、切过合并单元格的手动列分页符，以及标题列与跨页绘图混排等情况，仍需兼容引擎处理。XLS 与 XLSX 的内嵌图表和独立图表页支持常见二维柱形图、条形图、折线图、面积图、饼图、圆环图和散点图。图形保留为矢量，标题、轴标签及图例保留为可搜索文字。XLSX 支持共用主坐标轴的柱形图、折线图和面积图组合，图表优先读取工作簿中的源数据。旧版 XLS 支持打印锚定在单元格上的嵌入图片，支持裁剪、旋转、翻转及单独指定的打印图像。矩形、椭圆、菱形、三角形及含直线和三次贝塞尔曲线的自由图形支持纯色填充和描边，输出为 PDF 矢量。文本框和图形中的常见横排文字保留为可搜索文字，支持字号、颜色、对齐、换行及形状旋转。嵌套组合图形保留子图形的坐标和绘制顺序。跨页文字边界、字体匹配和复杂绘图效果仍需兼容性验收。受支持的 WMF、EMF 和 PICT 仍以矢量形式写入 PDF。WMF 和 EMF 的文字依赖运行环境可用的字体，服务端与浏览器的字形和字距仍需对照验收。部分 Mac Office 文件为 PICT 同时存储了 WMF 或 EMF 版本。遇到暂不支持的 QuickDraw 绘图指令时，纯 Go 转换会使用文件自带且受支持的矢量版本。工作簿未启用打印批注时，批注不会影响导出。要求打印批注、图片被打印区域或标题分区切开，以及部分控件、三维图表、双轴图表和复杂版式仍需兼容性验收，正式部署保留现有引擎。

Web、AIO 和 Web Lite 支持在浏览器中对 PDF 按 10%–400% 自定义缩放。预览和打印使用同一份生成的 PDF，打印时不会再应用一次自定义缩放。Go 缩放保留原页面尺寸、裁切区域和方向，以及矢量、可搜索文字和 PDF 提供的可打印批注外观。完整版在本地缩放失败时会询问是否上传文件给服务端。API 可通过 `POST /api/convert` 的单文件 PDF 表单字段 `scale_percent` 请求同样的缩放。服务端可用 `PDF_NORMALIZER=go` 优先修复 PDF 结构。标准 Web 和 Lite 默认在浏览器中修复 PDF。字体程序已嵌入时，Go 可以内嵌 `UniGB-UCS2`、`UniGB-UTF16`、`GBK-EUC` 和 `GB-EUC` 的横排与竖排字符映射，保留竖排字距及标点字形。缺少 `ToUnicode` 时会补充文字提取映射，GBK 和 GB-EUC 使用 Adobe 发布的编码表。完整版本在本地修复失败或禁用 `VITE_EXPERIMENTAL_GO_PDF_REPAIR` 时，先请求确认上传原始 PDF，再由 Go 服务端优先修复。选择图像版需另行确认，由浏览器生成。对于缺少字体程序的 Adobe-GB1 PDF，允许替换字体后，Go 可嵌入随应用提供的 Noto Sans SC，保留横排字宽、竖排字距和可搜索文字。竖排圆点等标点使用字体提供的竖排轮廓，破折号也可使用字体中专门编码的竖排字形。浏览器会先询问是否在本地嵌入替代字体，服务端使用现有的字体替换授权。字形外观可能变化。Adobe-GB1 修复只嵌入实际用到的替代字形及其组合部件，避免把整套字体写进每份 PDF。缺少替代字形、使用未覆盖编码、含表单、可选内容图层或需检查的批注外观时，该路径会报告错误。[Adobe CMap 资源](https://github.com/adobe-type-tools/cmap-resources)

明确使用 WinAnsiEncoding 的未嵌入 Type 1 或 TrueType 字体也可在获得字体替换授权后，以 Go Regular 替换。修复支持可在替代字体中找到对应字形的 Differences 映射，多个编码共用一份字体子集。符号字体和无法识别的替代字形仍需兼容处理。修复保留原有字符编码、字宽和文本位置，并在缺少 ToUnicode 时补充可搜索映射。
