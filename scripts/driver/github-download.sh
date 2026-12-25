#!/usr/bin/env bash
# GitHub 下载公共库：镜像优先 + 上游兜底 + 强制 SHA256 校验。
#
# 用法（各 install-*.sh 在配置段之后 source）：
#
#   _GH_LIB="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/github-download.sh"
#   [ -f "${_GH_LIB}" ] || { echo "[<name>] FATAL: 缺少 ${_GH_LIB}"; exit 1; }
#   # shellcheck source=scripts/driver/github-download.sh
#   . "${_GH_LIB}"
#   github_download "<url>" "<dest>" "<sha256>"
#
# ── 镜像清单（新增 / 下线镜像只改这里）──────────────────────────────────
# 下面三个变量与 cmd/server/github_mirror.go 的 githubMirrorPrefixes /
# githubMirrorHosts / githubProxyDisabled 是同一份定义：安装脚本必须能脱离
# 服务端二进制运行（容器内 /opt/cups-drivers/scripts、镜像构建期 /tmp），所以
# shell 侧保留一份副本；cmd/server/github_mirror_test.go 会解析本文件并断言
# 两边一致，改漏一边测试即失败。
#
# 国内网络直连 github.com / raw.githubusercontent.com 常只有几十 KB/s 甚至直接
# 超时，几十 MB 的驱动包会把安装卡死。镜像用 "<前缀>/<原始 URL>" 的形式转发，
# 体积上限与稳定性都够用。
GITHUB_MIRROR_PREFIXES=(
    "https://ghproxy.net/"
    "https://gh-proxy.com/"
)

# 需要加镜像前缀的主机。厂商 CDN（Canon gdlp01.c-wss.com、Sharp 官网、jsDelivr
# 等）不走 GitHub 反代。
GITHUB_MIRROR_HOSTS=(
    "https://github.com/"
    "https://raw.githubusercontent.com/"
    "https://codeload.github.com/"
    "https://gist.githubusercontent.com/"
    "https://objects.githubusercontent.com/"
)

# GITHUB_PROXY 里表示「只走上游」的取值，大小写不敏感。
GITHUB_PROXY_DISABLED="off direct none"

# ── 为什么必须给 SHA256 ────────────────────────────────────────────────
# 镜像站不是我们的基础设施：下载物会被 dpkg -i 安装、或被 gcc 编译后以 root 执行，
# 没有任何校验就等于把宿主机 root 权限交给镜像站。所以 github_download 第三个参数
# 是必填的 SHA256，不匹配就换下一个候选地址，全部失败则非零退出。
# 升级驱动版本时必须同步更新脚本里的哈希常量（见各脚本配置段的注释）。
#
# ── GITHUB_PROXY ───────────────────────────────────────────────────────
#   未设置          → 内置镜像依次尝试，最后走上游
#   https://x       → https://x 优先，其余镜像与上游继续兜底
#   off|direct|none → 只走上游（内网环境、或镜像全部不可信时使用）

# github_is_github_url 判断 URL 是否属于需要反代的 GitHub 主机。
github_is_github_url() {
    local url="$1" host
    for host in "${GITHUB_MIRROR_HOSTS[@]}"; do
        case "${url}" in
            "${host}"*) return 0 ;;
        esac
    done
    return 1
}

# github_proxy_urls 输出候选地址（每行一个），顺序即尝试顺序。
# GITHUB_PROXY 的解析与 cmd/server/github_mirror.go 完全一致：去首尾空白、去全部
# 尾部斜杠、禁用词大小写不敏感，只含斜杠的值视为未设置。
github_proxy_urls() {
    local url="$1" custom lowered prefix
    if ! github_is_github_url "${url}"; then
        printf '%s\n' "${url}"
        return 0
    fi
    custom="${GITHUB_PROXY:-}"
    while [ -n "${custom}" ] && [ "${custom#[[:space:]]}" != "${custom}" ]; do
        custom="${custom#?}"
    done
    while [ -n "${custom}" ] && [ "${custom%[[:space:]]}" != "${custom}" ]; do
        custom="${custom%?}"
    done
    while [ -n "${custom}" ] && [ "${custom%/}" != "${custom}" ]; do
        custom="${custom%/}"
    done
    if [ -n "${custom}" ]; then
        lowered="$(printf '%s' "${custom}" | tr '[:upper:]' '[:lower:]')"
        case " ${GITHUB_PROXY_DISABLED} " in
            *" ${lowered} "*)
                printf '%s\n' "${url}"
                return 0
                ;;
        esac
        printf '%s\n' "${custom}/${url}"
    fi
    for prefix in "${GITHUB_MIRROR_PREFIXES[@]}"; do
        printf '%s\n' "${prefix}${url}"
    done
    printf '%s\n' "${url}"
}

# github_fetch 单次下载到 dest。低速即放弃，让下一个候选地址尽快接手。
github_fetch() {
    local url="$1" dest="$2"
    if command -v curl >/dev/null 2>&1; then
        curl -fL --retry 2 --retry-delay 2 --connect-timeout 20 \
             --speed-limit 1024 --speed-time 60 \
             -o "${dest}" "${url}"
    elif command -v wget >/dev/null 2>&1; then
        wget --tries=2 --timeout=60 --retry-connrefused -O "${dest}" "${url}"
    else
        echo "[github-download] FATAL: 容器里既没有 curl 也没有 wget" >&2
        return 1
    fi
}

# github_download <url> <dest> <sha256>
# 逐个候选地址尝试（每个只试一次），校验通过后原子改名到 dest。
# 返回 0 = 成功；非 0 = 全部候选失败或参数缺失。
github_download() {
    local url="$1" dest="$2" want="$3" candidate got
    if [ -z "${url}" ] || [ -z "${dest}" ]; then
        echo "[github-download] FATAL: github_download 需要 <url> <dest> <sha256>" >&2
        return 1
    fi
    if [ -z "${want}" ]; then
        echo "[github-download] FATAL: ${url} 没有提供 SHA256，拒绝下载（镜像不可信）" >&2
        return 1
    fi
    while IFS= read -r candidate; do
        rm -f "${dest}.part"
        echo "[github-download] trying ${candidate}"
        if github_fetch "${candidate}" "${dest}.part" >/dev/null 2>&1; then
            got="$(sha256sum "${dest}.part" 2>/dev/null | awk '{print $1}')"
            if [ "${got}" = "${want}" ]; then
                mv -f "${dest}.part" "${dest}"
                echo "[github-download] ok ${dest} (sha256 ${got})"
                return 0
            fi
            echo "[github-download] sha256 不匹配，换下一个地址：${candidate}"
            echo "[github-download]   期望 ${want}"
            echo "[github-download]   实际 ${got:-<无法读取>}"
        else
            echo "[github-download] 下载失败，换下一个地址：${candidate}"
        fi
    done < <(github_proxy_urls "${url}")
    rm -f "${dest}.part"
    echo "[github-download] FATAL: 所有候选地址都失败：${url}" >&2
    return 1
}
