#!/usr/bin/env bash
# 从 OpenPrinting/cups 源码编译并覆盖安装 CUPS 到 /usr。
#
# 设计动机：
# cups-filters 会把 apt 版 cups 作为依赖拉进来，由它负责创建 lp/lpadmin 用户组、
# /etc/cups 目录骨架和 systemd unit 文件等；随后用源码编译出的二进制（同样
# --prefix=/usr）覆盖掉 apt 版的 libcups.so.2 / cupsd / cups-client 等文件，
# 既保留 Debian 侧的集成脚手架，又替换成 OpenPrinting 上游的最新版本，且
# libcups2 ABI 兼容让 cups-filters 和所有 printer-driver-* 可以继续工作。
#
# 下载策略：与驱动安装脚本共用 scripts/driver/github-download.sh（GitHub 反代
# 镜像优先 + 强制 SHA256）。这里编译出来的 cupsd / libcups 会成为整个镜像的打印
# 核心，镜像站不可信，所以哈希是必填的；升级 CUPS_VERSION 时必须同步更新
# CUPS_TARBALL_SHA256（值取自 GitHub API 的 release asset digest）。

set -euo pipefail

# ────────────────────────────────────────────────────────────────────
# 配置
# ────────────────────────────────────────────────────────────────────
CUPS_VERSION="2.4.19"
CUPS_TARBALL_URL="https://github.com/OpenPrinting/cups/releases/download/v${CUPS_VERSION}/cups-${CUPS_VERSION}-source.tar.gz"
CUPS_TARBALL_SHA256="820984b12a67f98705785aae2dd1347fe0ac097828001d4583ff64574aed6389"

# ── GitHub 下载：镜像优先 + 上游兜底 + 强制 SHA256 ──────────────────────
# Dockerfile 把库与本脚本一起 COPY 到 /tmp，所以按 BASH_SOURCE 就能找到。
_GH_LIB="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/github-download.sh"
if [ ! -f "${_GH_LIB}" ]; then
    echo "[cups] FATAL: 缺少 ${_GH_LIB}"
    exit 1
fi
# shellcheck source=scripts/driver/github-download.sh
. "${_GH_LIB}"

# ────────────────────────────────────────────────────────────────────
# 编译 & 安装
# ────────────────────────────────────────────────────────────────────
BUILD_DIR="$(mktemp -d /tmp/cups-build.XXXXXX)"
trap 'rm -rf "${BUILD_DIR}"' EXIT

cd "${BUILD_DIR}"

echo "[cups] downloading ${CUPS_TARBALL_URL}"
github_download "${CUPS_TARBALL_URL}" cups.tar.gz "${CUPS_TARBALL_SHA256}"
tar xzf cups.tar.gz --strip-components=1

MULTIARCH="$(dpkg-architecture -qDEB_HOST_MULTIARCH)"
echo "[cups] building for multiarch triplet: ${MULTIARCH}"

./configure \
    --prefix=/usr \
    --libdir="/usr/lib/${MULTIARCH}" \
    --sysconfdir=/etc \
    --localstatedir=/var \
    --with-cups-user=lp \
    --with-cups-group=lp \
    --with-system-groups=lpadmin \
    --enable-libusb \
    --enable-avahi \
    --enable-dbus \
    --enable-gnutls

make -j"$(nproc)"
make install

ldconfig

/usr/sbin/cupsd -V || true

echo "[cups] installed version ${CUPS_VERSION}"
