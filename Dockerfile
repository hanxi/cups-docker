# syntax=docker/dockerfile:1
#
# Dockerfile: AIO, standalone CUPS, and Web connecting to external CUPS
#
# Default target "runtime" starts cupsd and cups-web in one container.
# Target "web-runtime" starts only cups-web; configure external CUPS_HOST.
# Target "cups-runtime" starts only cupsd. AIO shares its printing stack.
# Target "web-lite-runtime" serves browser conversion assets beside a small Go binary.
#
ARG GOPROXY=https://goproxy.cn,https://proxy.golang.org,direct

# Build stages:
#   1. frontend-build  — Node.js: npm ci + npm run build (Vite)
#   2. java-builder    — OpenJDK 21 + Maven: OFD converter JAR
#   3. builder         — Go 1.26: cups-web binary with embedded frontend
#   4. cups-builder    — Debian: compile CUPS from OpenPrinting source
#   5. font-runtime     — shared print fonts and Ghostscript setup
#   6. web-runtime      — cups-web with document conversion tools
#   7. cups-runtime     — cupsd and printing ecosystem
#   8. runtime          — cups-runtime plus cups-web and scanning

# ═══════════════════════════════════════════════════════════════
# Stage 1: frontend-build
# ═══════════════════════════════════════════════════════════════
# Vue I18n 和 PDF.js 的锁定版本要求 Node 22。node:22-slim 覆盖
# linux/amd64、linux/arm64、linux/arm/v7，npm ci 使用相同的锁文件。
FROM node:22-slim AS frontend-source
WORKDIR /src/frontend
COPY frontend/package*.json ./
RUN npm ci --no-audit --no-fund --prefer-offline
COPY frontend ./
FROM --platform=$BUILDPLATFORM golang:1.26 AS wasm-builder
ARG GOPROXY
WORKDIR /src/docconvert
COPY docconvert ./
RUN mkdir -p /out \
    && GOPROXY="$GOPROXY" GOOS=js GOARCH=wasm go build -trimpath -ldflags='-s -w' -o /out/docconvert.wasm ./cmd/wasm \
    && cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" /out/

FROM frontend-source AS frontend-document-assets
COPY --from=wasm-builder /out ./public/docconvert/
COPY cmd/server/assets/fonts/NotoSansSC.ttf cmd/server/assets/fonts/NotoSansSC-OFL.txt ./public/docconvert/
COPY docconvert/LICENSE-Adobe-CMap.txt docconvert/LICENSE-gpdf.txt docconvert/LICENSE-fuzzy-dirstat docconvert/LICENSE-PDF-Workbench docconvert/LICENSE-DejaVu.txt docconvert/assets/NotoSansGothic-OFL.txt ./public/docconvert/

FROM frontend-document-assets AS frontend-build
ARG VITE_EXPERIMENTAL_GO_OFFICE=true
ARG VITE_EXPERIMENTAL_GO_LEGACY_OFFICE=true
ARG VITE_EXPERIMENTAL_GO_OFD=true
ARG VITE_EXPERIMENTAL_GO_PDF_REPAIR=true
RUN npm run build && node scripts/package-document-assets.js

FROM frontend-document-assets AS frontend-lite-build
ARG VITE_EXPERIMENTAL_GO_LEGACY_OFFICE=false
RUN VITE_WEB_LITE=true npm run build && node scripts/package-document-assets.js

# ═══════════════════════════════════════════════════════════════
# Stage 2: java-builder (OFD converter)
# ═══════════════════════════════════════════════════════════════
#
# 关键点：`FROM --platform=$BUILDPLATFORM ...` 把本阶段锁在 **host 本地架构**（CI 上是 amd64），
# 不跟随 buildx 的 TARGETPLATFORM 走进 QEMU armhf 模拟。这么做的核心理由：
#
#   QEMU 用户态模拟 armhf 下，OpenJDK 17 不稳定。Maven 无论是用 Debian 的 `apt install maven`
#   还是 Apache 官方 Maven 3.9.x 二进制 tarball，启动时都会随机抛
#   `java.lang.ClassNotFoundException: org.apache.maven.cli.MavenCli`（堆栈完全一致，只差
#   classworlds 版本行号），这说明问题在 JVM 层——具体是 QEMU 模拟下的 ClassLoader /
#   JIT 稳定性问题，而非 Maven 安装方式。侧面佐证：Adoptium Temurin JDK 17/21/25 对 Linux
#   ARM 32-bit Hard-Float **官方不支持**（仅 JDK 8/11 有 armhf 二进制），说明 ARM 32-bit 上的
#   现代 JVM 本来就是薄弱环节，在 QEMU 下更是雪上加霜。
#
# 由于 ofd-converter 是纯 Java 项目（maven.compiler.source=1.8 → target JVM bytecode），
# 产物 `.jar` 跨架构通吃，让 java-builder 固定跑在 amd64 上构建一次、各架构的 runtime
# 统一 `COPY --from=java-builder` 这份纯字节码 jar，是 Docker 官方推荐的多架构 Java
# 最佳实践，也是 `BUILDPLATFORM` 这个自动变量最典型的用法。
FROM --platform=$BUILDPLATFORM debian:trixie-slim AS java-builder
ENV DEBIAN_FRONTEND=noninteractive
ENV MAVEN_VERSION=3.9.9
ENV MAVEN_HOME=/opt/maven
ENV PATH=/opt/maven/bin:$PATH
# Maven tarball 来源策略：
# 1) 优先 dlcdn.apache.org（Apache CDN，快）—— 但它只保留 current release，
#    一旦官方发布 3.9.10+，3.9.9 会立即 404，CI 会挂（exit code 22）。
# 2) Fallback 到 Maven Central（包含历史发布版本）。
# 这样日常走 CDN 快，被 dlcdn 抛弃后自动用归档也能跑通，升级 Maven 时只需改 MAVEN_VERSION。
RUN apt-get update && apt-get install -y --no-install-recommends \
      openjdk-21-jdk-headless ca-certificates curl \
    && rm -rf /var/lib/apt/lists/* \
    && ( \
        curl -fsSL "https://dlcdn.apache.org/maven/maven-3/${MAVEN_VERSION}/binaries/apache-maven-${MAVEN_VERSION}-bin.tar.gz" -o /tmp/maven.tar.gz \
        || curl -fsSL "https://repo.maven.apache.org/maven2/org/apache/maven/apache-maven/${MAVEN_VERSION}/apache-maven-${MAVEN_VERSION}-bin.tar.gz" -o /tmp/maven.tar.gz \
       ) \
    && mkdir -p "${MAVEN_HOME}" \
    && tar -xzf /tmp/maven.tar.gz -C "${MAVEN_HOME}" --strip-components=1 \
    && rm -f /tmp/maven.tar.gz \
    && mvn -version
WORKDIR /src/ofd-converter
COPY ofd-converter/pom.xml ./
RUN mvn dependency:go-offline -q
COPY ofd-converter/src ./src
RUN mvn clean package -q -DskipTests

# ═══════════════════════════════════════════════════════════════
# Stage 3: builder (Go binary)
# ═══════════════════════════════════════════════════════════════
FROM golang:1.26 AS server-build-source
WORKDIR /src

# 构建期注入版本号（Issue #26）：
#   - CI (docker-publish.yml) 会通过 `--build-arg VERSION=${{ github.ref_type == 'tag' && github.ref_name || 'dev' }}` 传入
#     形如 `v1.2.3` 的 tag 名；push master 分支时传入 `dev`。
#   - 本地 `make docker-build` 会把 `git describe --tags --always --dirty` 透传进来。
#   - 未指定时保持空字符串，让 main.Version 保持默认 "dev"，便于区分"未注入"与"注入失败"。
ARG VERSION="dev"
ARG BUILD_CHANNEL=""
ARG BUILD_COMMIT=""

# copy go modules and source
COPY go.mod go.sum ./
COPY docconvert/go.mod docconvert/go.sum ./docconvert/
ARG GOPROXY
RUN go env -w GOPROXY="$GOPROXY" && go mod download
COPY . .

FROM server-build-source AS builder
# Copy built frontend assets into expected location for go:embed
COPY --from=frontend-build /src/frontend/dist ./frontend/dist

# Build the Go binary (frontend must be built before this step in CI/local)
RUN CGO_ENABLED=0 GOOS=linux \
    go build \
      -ldflags="-s -w -X main.Version=$VERSION -X main.BuildChannel=$BUILD_CHANNEL -X main.BuildCommit=$BUILD_COMMIT" \
      -o /out/cups-web ./cmd/server

FROM server-build-source AS lite-builder
RUN CGO_ENABLED=0 GOOS=linux go build -tags web_lite -trimpath \
    -ldflags="-s -w -X main.Version=$VERSION -X main.BuildChannel=$BUILD_CHANNEL -X main.BuildCommit=$BUILD_COMMIT" \
    -o /out/cups-web ./cmd/server \
    && bytes="$(wc -c < /out/cups-web)" \
    && echo "Web Lite executable: $bytes bytes" \
    && test "$bytes" -le 20971520

FROM debian:trixie-slim AS web-lite-runtime
COPY --from=lite-builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
ENV LISTEN_ADDR=:8080
ENV DB_PATH=/data/cups-web.db
ENV UPLOAD_DIR=/uploads
ENV SCAN_DIR=/scans
ENV FRONTEND_DIR=/usr/share/cups-web
COPY --from=lite-builder /out/cups-web /cups-web
COPY --from=frontend-lite-build /src/frontend/dist /usr/share/cups-web
EXPOSE 8080
ENTRYPOINT ["/cups-web"]

# ═══════════════════════════════════════════════════════════════
# Stage 4: cups-builder (compile CUPS from OpenPrinting source)
# ═══════════════════════════════════════════════════════════════
# 从 OpenPrinting/cups 源码编译，覆盖安装到 /usr，然后打包成 tar 供 runtime 阶段提取。
# cups-filters 会把 apt 版 cups 作为依赖拉进来，由它负责创建 lp/lpadmin 用户组、
# /etc/cups 目录骨架和 systemd unit 文件等；随后用源码编译出的二进制（同样
# --prefix=/usr）覆盖掉 apt 版的 libcups.so.2 / cupsd / cups-client 等文件，
# 既保留 Debian 侧的集成脚手架，又替换成 OpenPrinting 上游的最新版本，且
# libcups2 ABI 兼容让 cups-filters 和所有 printer-driver-* 可以继续工作。
FROM debian:trixie-slim AS cups-builder
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
      build-essential \
      autoconf \
      automake \
      libtool \
      pkg-config \
      libavahi-client-dev \
      libavahi-common-dev \
      libdbus-1-dev \
      libgnutls28-dev \
      libkrb5-dev \
      libldap-dev \
      libpam0g-dev \
      libssl-dev \
      libsystemd-dev \
      libusb-1.0-0-dev \
      zlib1g-dev \
      wget \
      # install-cups.sh 用 wget 从 GitHub Releases 下载 CUPS tarball，必须有 CA 根证书才能
      # 校验 TLS；debian:trixie-slim 默认不带 ca-certificates，缺失时 wget 直接以退出码 5
      # （SSL verification failure）失败，脚本的 set -euo pipefail 会把整个构建带崩（CI 报
      # "install-cups.sh ... exit code: 5"）。旧的单阶段 cups/Dockerfile 因为运行时依赖里
      # 已经包含它才没暴露这个问题，拆成独立 builder 阶段后必须显式声明——请勿删除。
      ca-certificates \
      cups-daemon \
      cups-filters \
      dpkg-dev \
    && rm -rf /var/lib/apt/lists/*
COPY scripts/build/install-cups.sh /tmp/install-cups.sh
RUN chmod +x /tmp/install-cups.sh && bash /tmp/install-cups.sh
# 将源码编译出的 CUPS 二进制打包成 tar，运行时阶段解包覆盖 apt 版。
# 使用 dpkg-architecture 获取 multiarch triplet，确保 libcups*.so 路径正确。
RUN MULTIARCH=$(dpkg-architecture -qDEB_HOST_MULTIARCH) && \
    tar cf /tmp/cups-compiled.tar \
      /usr/sbin/cupsd \
      /usr/bin/cups* \
      /usr/bin/lp* \
      /usr/bin/cancel \
      /usr/bin/ipptool \
      /usr/bin/ippfind \
      /usr/lib/cups/ \
      /usr/lib/${MULTIARCH}/libcups* \
      /usr/share/cups/ \
      /usr/share/doc/cups/ \
      2>/dev/null || true

# ═══════════════════════════════════════════════════════════════
# Stage 5: font-runtime (shared fonts and PDF print filters)
# ═══════════════════════════════════════════════════════════════
FROM debian:trixie-slim AS font-runtime
ENV DEBIAN_FRONTEND=noninteractive
ENV TZ=Asia/Shanghai

RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates \
      # ── Ghostscript（PDF 处理） ──
      ghostscript \
      # ── 字体：CJK 中文 ──
      fonts-droid-fallback \
      fonts-noto-cjk \
      fonts-arphic-uming \
      fonts-arphic-ukai \
      fonts-wqy-zenhei \
      fonts-wqy-microhei \
      # ── 字体：西文基础 ──
      fonts-dejavu-core \
      fonts-liberation2 \
      fonts-urw-base35 \
      gsfonts \
      fontconfig \
    && fc-cache -f \
    && apt-get clean && rm -rf /var/lib/apt/lists/*

# ────────────────────────────────────────────────────────────────
# Custom fonts: docker-fonts/ 目录中的用户字体
# ────────────────────────────────────────────────────────────────
# 自定义字体：用户可将 SimSun/SimHei 等 Windows 字体放入 docker-fonts/ 目录，
# 构建时自动安装到镜像中，以获得更接近原始 PDF 的字体渲染效果。
# 如果 docker-fonts/ 目录为空（只有 README.md），此步骤不会报错。
COPY docker-fonts/ /tmp/docker-fonts/
RUN mkdir -p /usr/share/fonts/truetype/custom && \
    find /tmp/docker-fonts -type f \( -iname '*.ttf' -o -iname '*.ttc' -o -iname '*.otf' \) \
      -exec cp {} /usr/share/fonts/truetype/custom/ \; && \
    fc-cache -f /usr/share/fonts/truetype/custom 2>/dev/null || true

# 安装 fontconfig 中文字体别名配置（从 docker-fonts/fontconfig-chinese.conf 复制）
# 原因：LibreOffice fallback 渲染路径依赖 fontconfig 查找"宋体""黑体"等中文字体名
# simsun.ttf 用于宋体映射（已从 TTC 替换为 TTF 单体格式，解决 gs 10.x 和 fontconfig 兼容性问题）
RUN cp /tmp/docker-fonts/fontconfig-chinese.conf /etc/fonts/conf.d/05-custom-chinese-fonts.conf 2>/dev/null || true
RUN fc-cache -f 2>/dev/null || true

# ────────────────────────────────────────────────────────────────
# Ghostscript cidfmap.local: GBK 字体名映射
# ────────────────────────────────────────────────────────────────
# 针对 Acrobat/WPS 导出的"空壳 Type0 + UniGB-UCS2-H + GBK 字节 BaseFont"这类 PDF
# （/BaseFont /#ba#da#cc#e5 即"黑体"的 GBK 字节，准考证/国标表格最常见），由我们
# 手动写入 /etc/ghostscript/cidfmap.local，把 8 个 GBK 字节名显式映射到本镜像自带
# 的真实 TrueType 字体。
RUN mkdir -p /etc/ghostscript && \
    cp /tmp/docker-fonts/cidfmap.local /etc/ghostscript/cidfmap.local && \
    rm -rf /tmp/docker-fonts
# 构建期自检：确保文件写入成功、条目数对得上。
RUN test -s /etc/ghostscript/cidfmap.local \
  && echo "[dockerfile] cidfmap.local size: $(wc -c < /etc/ghostscript/cidfmap.local) bytes" \
  && entries=$(grep -cE '^/#' /etc/ghostscript/cidfmap.local) \
  && echo "[dockerfile] cidfmap.local entries: $entries (expect 8)" \
  && test "$entries" = "8"

# 如果用户提供了 SimSun/SimHei/SimKai/SimFang 字体，更新 cidfmap.local 映射，
# 用真实 Windows 字体替换 arphic/wqy 的 fallback 映射，获得更精确的渲染效果。
RUN if [ -f /usr/share/fonts/truetype/custom/simsun.ttf ]; then \
      sed -i 's|/usr/share/fonts/truetype/arphic/uming.ttc) /SubfontID 0|/usr/share/fonts/truetype/custom/simsun.ttf) /SubfontID 0|g' /etc/ghostscript/cidfmap.local; \
      echo "[dockerfile] cidfmap: simsun.ttf mapped (宋体 Regular+Bold, 仿宋 pending)"; \
    fi && \
    if [ -f /usr/share/fonts/truetype/custom/simhei.ttf ]; then \
      sed -i 's|/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc) /SubfontID 0|/usr/share/fonts/truetype/custom/simhei.ttf) /SubfontID 0|g' /etc/ghostscript/cidfmap.local; \
      echo "[dockerfile] cidfmap: simhei.ttf mapped (黑体 Regular+Bold)"; \
    fi && \
    if [ -f /usr/share/fonts/truetype/custom/simkai.ttf ]; then \
      sed -i 's|/usr/share/fonts/truetype/arphic/ukai.ttc) /SubfontID 0|/usr/share/fonts/truetype/custom/simkai.ttf) /SubfontID 0|g' /etc/ghostscript/cidfmap.local; \
      echo "[dockerfile] cidfmap: simkai.ttf mapped (楷体 Regular+Bold)"; \
    fi && \
    if [ -f /usr/share/fonts/truetype/custom/simfang.ttf ]; then \
      sed -i '/^\/#b7#c2#cb#ce[, ]/s|/usr/share/fonts/truetype/custom/simsun.ttf) /SubfontID 0|/usr/share/fonts/truetype/custom/simfang.ttf) /SubfontID 0|' /etc/ghostscript/cidfmap.local; \
      sed -i '/^\/#b7#c2#cb#ce[, ]/s|/usr/share/fonts/truetype/arphic/uming.ttc) /SubfontID 0|/usr/share/fonts/truetype/custom/simfang.ttf) /SubfontID 0|' /etc/ghostscript/cidfmap.local; \
      echo "[dockerfile] cidfmap: simfang.ttf mapped (仿宋 Regular+Bold)"; \
    fi

# 将 cidfmap.local 作为 gs 的默认 cidfmap 安装到 Resource/Init/
# trixie 的 gs 10.05.1 默认不存在 cidfmap（只有 FAPIcidfmap），直接创建即可。
# gs 启动时自动加载 Resource/Init/cidfmap，无需额外命令行参数。
RUN GS_INIT_DIR=$(find /usr/share/ghostscript -path "*/Resource/Init" -type d | head -1) && \
    if [ -n "$GS_INIT_DIR" ] && [ -f /etc/ghostscript/cidfmap.local ]; then \
        cp /etc/ghostscript/cidfmap.local "$GS_INIT_DIR/cidfmap" && \
        echo "[dockerfile] cidfmap.local -> $GS_INIT_DIR/cidfmap"; \
    fi

# ═══════════════════════════════════════════════════════════════
# Stage 6: web-runtime (cups-web only, connects to external CUPS)
# ═══════════════════════════════════════════════════════════════
FROM font-runtime AS web-runtime
RUN --mount=type=bind,source=scripts/build/install-document-runtime.sh,target=/install-document-runtime.sh \
    bash /install-document-runtime.sh
ENV HOME=/root
ENV XDG_CACHE_HOME=/root/.cache
ENV DCONF_USER_CONFIG_DIR=/root/.config/dconf
ENV LISTEN_ADDR=:8080
ENV DB_PATH=/data/cups-web.db
ENV UPLOAD_DIR=/uploads
ENV SCAN_DIR=/scans
# 此镜像没有扫描工具，关闭不适用的启动预热。
ENV SCAN_DEVICES_CACHE_TTL=0
RUN mkdir -p /data /uploads /scans && test ! -e /usr/sbin/cupsd
COPY --from=builder /out/cups-web /cups-web
COPY --from=java-builder /src/ofd-converter/target/ofd-converter.jar /ofd-converter.jar
EXPOSE 8080
ENTRYPOINT ["/cups-web"]

# ═══════════════════════════════════════════════════════════════
# Stage 7: cups-runtime (standalone printer service)
# ═══════════════════════════════════════════════════════════════
FROM font-runtime AS cups-runtime
ENV CUPSADMIN=print
ENV CUPSPASSWORD=print

# CUPS 打印生态及驱动管理工具。
RUN apt-get update && apt-get install -y --no-install-recommends \
      # ── CUPS 打印生态（cups-filters 会拉入 apt 版 cups 作为依赖） ──
      cups-filters \
      cups-client \
      cups-daemon \
      cups-ipp-utils \
      printer-driver-all \
      printer-driver-cups-pdf \
      printer-driver-escpr \
      printer-driver-foo2zjs \
      printer-driver-splix \
      printer-driver-postscript-hp \
      printer-driver-hpijs \
      foomatic-db-engine \
      cups-browsed \
      ipp-usb \
      printer-driver-brlaser \
      foomatic-db-compressed-ppds \
      openprinting-ppds \
      hpijs-ppds \
      hp-ppd \
      hplip \
      # HP 固件监控使用 Python 标准库解析 USB backend 的 IEEE-1284 设备 ID。
      python3 \
      acl \
      avahi-daemon \
      # avahi-utils（issue #107）：提供 avahi-browse / avahi-resolve，
      # 排查"发现不了网络打印机 / AirPrint 搜不到"时在容器内直接验证 mDNS。
      avahi-utils \
      dbus \
      # libnss-mdns（issue #107）：让 glibc NSS 能解析 .local 域名。没有它时
      # 添加 dnssd://Brother%20xxx._ipp._tcp.local 这类网络打印机 URI 会因
      # 解析不出 IP 而超时。Debian 的 postinst 会自动把
      # mdns4_minimal [NOTFOUND=return] 写进 /etc/nsswitch.conf 的 hosts 行。
      libnss-mdns \
      # ── 通用工具（驱动安装脚本需要） ──
      curl \
      gpg \
      wget \
      unzip \
      rsync \
    && apt-get clean && rm -rf /var/lib/apt/lists/*

# ────────────────────────────────────────────────────────────────
# Overlay: 用源码编译的 CUPS 二进制覆盖 apt 版
# ────────────────────────────────────────────────────────────────
# apt 版 cups-daemon 已创建好 lp/lpadmin 用户组、/etc/cups 目录骨架等，
# 这里只用源码编译版的二进制和库文件覆盖，获得 OpenPrinting 上游最新版本。
COPY --from=cups-builder /tmp/cups-compiled.tar /tmp/
RUN tar xf /tmp/cups-compiled.tar -C / && rm /tmp/cups-compiled.tar && ldconfig

# ────────────────────────────────────────────────────────────────
# CUPS configuration: 放开监听 + 浏览，备份默认配置供 entrypoint 还原
# ────────────────────────────────────────────────────────────────
# ⚠️ 这里改的 /etc/cups/cupsd.conf **来自 apt 的 cups-daemon**（trixie 2.4.10），
# 不是源码编译那份：cups-builder 阶段打的 cups-compiled.tar 只含 /usr 路径，
# 整个 /etc 都不在里面。所以 Location/Policy 段的出厂内容按 Debian 的来理解。
RUN sed -i 's/Listen localhost:631/Listen 0.0.0.0:631/' /etc/cups/cupsd.conf && \
    sed -i 's/<Location \/>/<Location \/>\n  Allow All/' /etc/cups/cupsd.conf && \
    sed -i 's/<Location \/admin>/<Location \/admin>\n  Allow All/' /etc/cups/cupsd.conf && \
    sed -i 's/<Location \/admin\/conf>/<Location \/admin\/conf>\n  Allow All/' /etc/cups/cupsd.conf && \
    sed -i 's/<Location \/admin\/log>/<Location \/admin\/log>\n  Allow All/' /etc/cups/cupsd.conf && \
    echo "ServerAlias *" >> /etc/cups/cupsd.conf && \
    echo "DefaultEncryption Never" >> /etc/cups/cupsd.conf && \
    echo "ReadyPaperSizes A4,A3,A5,A6,EnvDL" >> /etc/cups/cupsd.conf
# 说明本段每一条的理由（前人踩过的坑，别再改回去）：
#   - Listen 0.0.0.0:631 —— 容器外要能连。
#   - `<Location />` / `/admin` / `/admin/conf` 加 Allow All —— 出厂是
#     `Order allow,deny` 且没有任何 Allow，即默认拒绝远程。
#   - `<Location /admin/log>` 也要加 —— 否则远程打不开 CUPS Web UI 的日志页
#     （403），排查 AirPrint/共享问题时看不到 error_log。
#   - **不再** sed `Browsing Off` → `Browsing On`：出厂文件里写的是 `Browsing Yes`，
#     那条 sed 从来没匹配过，是个空操作（Browsing 本来就是开的）。
#   - **不再**给 `<Location /admin>` 注入 `Require user @SYSTEM`：出厂文件里已经有
#     一行，注入只会产生重复行。
#   - DefaultEncryption Never —— 出厂默认是 Required，那会让远程客户端在需要认证时
#     收到 426 Upgrade Required（表现为"发现得到打印机但无法通信"）。
#   - ReadyPaperSizes —— 见下方 issue #82 的说明。
#
# ── ReadyPaperSizes：iPhone AirPrint 面板里的纸张列表（issue #82 的真正修法）──
# iOS 的纸张候选读的是 IPP 的 `media-ready`（当前已装纸），而 CUPS 里 media-ready
# **只**由 `ReadyPaperSizes` ∩ PPD 支持的尺寸决定（scheduler/printers.c 的 load_ppd
# 里唯一的写入点），跟 `media-default` 毫无关系。
# 🚫 所以 `lpadmin -p X -o media=iso_a4_210x297mm` **修不了这个问题** —— 它只设
#    media-default（影响未指定纸张时的默认值和面板预选项），列表不会变。
# 不配 ReadyPaperSizes 时 cupsd 按 locale 兜底：本镜像没设 LANG/LC_ALL，locale 是 C
# → 走 Letter 分支 → 兜底成 `Letter,Legal,Tabloid,4x6,Env10`，A4 永远不出现。
# 这里显式给 A4 系列。⚠️ 值必须是 **PPD 尺寸名**（A4/A3/A5/A6/EnvDL），不是 PWG 名
# （iso_a4_210x297mm）——cupsd 是拿它跟 PPD 里的 PageSize 名比对的。
# 顺带一个好消息：改 cupsd.conf 会让 var/cache/*.data 里的 PPD 缓存自动失效
# （缓存有效性判据包含 cupsd.conf 的 mtime），不需要手工清缓存。

# ── ssl 目录 ─────────────────────────────────────────────────────────────
# cupsd **不会**自己创建 ServerRoot/ssl：源码里那处 cupsdCheckPermissions 的
# create_dir 参数传的是 0，lstat 失败时既不 mkdir 也不报错，启动静默通过，直到
# 第一次 ipps 握手才炸 `Unable to create server credentials` /
# `Unable to encrypt connection`。而 AirPrint 客户端优先挑 _ipps._tcp。
# 目前这个目录之所以存在，纯粹是因为 Debian 的 cups-daemon 把它作为 package-owned
# 空目录发布了 —— 那是别人的实现细节，不该依赖。显式建出来，并确保它进 cups-bak
# 基线（entrypoint 还原空卷时会带上）。
RUN mkdir -p /etc/cups/ssl && chmod 700 /etc/cups/ssl

# ── cups-browsed: PDF→PostScript 渲染器改用 Ghostscript（issue #105）────
# cups-filters 的 pdftops 滤镜默认用 Poppler 渲染 PDF→PostScript，对某些 PDF
# （gofpdf 生成的、LibreOffice 导出的）会失败，导致打印任务卡在 processing。
# 将渲染器切换为 Ghostscript 可解决此问题。此配置影响 cups-browsed 为 Avahi/DNS-SD
# 自动发现的远程打印机创建的队列（AirPrint 打印走这条路径）。
RUN if [ -f /etc/cups/cups-browsed.conf ] && ! grep -q '^PdftopsRenderer' /etc/cups/cups-browsed.conf; then \
      echo "" >> /etc/cups/cups-browsed.conf && \
      echo "# Use Ghostscript for PDF->PostScript conversion (issue #105)" >> /etc/cups/cups-browsed.conf && \
      echo "PdftopsRenderer gs" >> /etc/cups/cups-browsed.conf; \
    fi

RUN cp -rp /etc/cups /etc/cups-bak

# ────────────────────────────────────────────────────────────────
# Driver management: install scripts + management commands
# ────────────────────────────────────────────────────────────────
# Copy driver install scripts (NOT executed at build time — users install on demand)
COPY scripts/driver/install-*.sh /opt/cups-drivers/scripts/
# Copy driver management commands
COPY scripts/driver/driver-install.sh /usr/local/bin/driver-install
COPY scripts/driver/driver-list.sh /usr/local/bin/driver-list
COPY scripts/driver/driver-remove.sh /usr/local/bin/driver-remove
COPY scripts/driver/restore-drivers.sh /usr/local/bin/restore-drivers
COPY scripts/driver/hp-firmware-monitor.py /usr/local/bin/hp-firmware-monitor
COPY --chmod=755 scripts/driver/hplip-plugin.py /opt/cups-drivers/libexec/hplip-plugin
# apt 的 DPkg::Pre-Install-Pkgs 钩子：driver-install 期间临时挂上，用来归档 apt
# 即将安装的 .deb 原件（包级驱动持久化）。放 libexec 而不是 /usr/local/bin —— 它
# 不是给人用的命令。见 scripts/driver/capture-debs.sh 的文件头注释。
COPY scripts/driver/capture-debs.sh /opt/cups-drivers/libexec/capture-debs
# 预建 /opt/cups-drivers/data：driver-install 把驱动文件持久化到这里、driver-list 靠
# 其下的 <name>/manifest.txt 判断驱动是否已装。正常部署会用 volume 挂载覆盖它，但不挂卷
# 直接 `docker run` 时目录也得存在，驱动安装/列表才不会因缺目录而行为异常（此时数据随容器
# 销毁而丢失，属预期行为）。
RUN chmod +x /usr/local/bin/driver-* /usr/local/bin/restore-drivers /usr/local/bin/hp-firmware-monitor \
             /opt/cups-drivers/scripts/*.sh /opt/cups-drivers/libexec/capture-debs && \
    mkdir -p /opt/cups-drivers/data

# ── baseline 包名快照（驱动管理的第二道安全网）──────────────────────────
# driver-install/remove/restore 的路径白名单按**路径前缀**判断，有个结构性盲区：
# multiarch 目录（/usr/lib/<triplet>）既是驱动共享库的家、也是系统库的家。厂商
# deb 的依赖被 apt 解析时会把无关系统库拖进来（典型是 Epson 国行驱动那个 Qt5 GUI
# 工具的依赖），它们正好落在白名单**内** → 被当成驱动产物写进 manifest → 卸载驱动
# 时把系统库删了、restore 时用旧副本覆盖回去。
# 按路径分不开，按**包属主**分得干干净净：这里记下镜像里当时已安装的全部包名，
# 三个驱动脚本据此把"镜像自带包拥有的文件"一律排除在驱动快照之外。
# ⚠️ 必须放在**所有 apt 安装之后**（否则漏记的包会被误判成"驱动装的"）。
# ⚠️ 必须留在镜像层，**不能**放进 /opt/cups-drivers/data —— 那个目录会被 volume
#    挂载覆盖，届时文件就没了，守卫会降级成"只做路径白名单"。
RUN dpkg-query -W -f '${Package}\n' 2>/dev/null | sort -u > /opt/cups-drivers/baseline-packages.txt && \
    echo "[dockerfile] baseline packages: $(wc -l < /opt/cups-drivers/baseline-packages.txt)"

COPY --chmod=755 entrypoint.sh /entrypoint.sh
EXPOSE 631
ENTRYPOINT ["/entrypoint.sh"]
CMD ["--cups-only"]

# ═══════════════════════════════════════════════════════════════
# Stage 8: runtime (all-in-one, default build target)
# ═══════════════════════════════════════════════════════════════
FROM cups-runtime AS runtime
RUN --mount=type=bind,source=scripts/build/install-document-runtime.sh,target=/install-document-runtime.sh \
    bash /install-document-runtime.sh \
    && apt-get update \
    && apt-get install -y --no-install-recommends sane-utils libsane-hpaio \
    && apt-get clean && rm -rf /var/lib/apt/lists/* \
    && dpkg-query -W -f '${Package}\n' | sort -u > /opt/cups-drivers/baseline-packages.txt
ENV HOME=/root
ENV XDG_CACHE_HOME=/root/.cache
ENV DCONF_USER_CONFIG_DIR=/root/.config/dconf
COPY --from=builder /out/cups-web /cups-web
COPY --from=java-builder /src/ofd-converter/target/ofd-converter.jar /ofd-converter.jar
EXPOSE 8080
CMD []
