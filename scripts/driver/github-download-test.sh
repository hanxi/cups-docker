#!/usr/bin/env bash
# github-download.sh 的自测：候选地址顺序、GITHUB_PROXY 覆盖、强制 SHA256 与失败回退。
#
# 用法：bash scripts/driver/github-download-test.sh
#
# 全部用本地 HTTP 服务模拟镜像与上游，不访问真实网络；候选列表通过重定义
# github_proxy_urls 固定下来，这样公共镜像（ghproxy.net 等）永远不会被请求。
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=scripts/driver/github-download.sh
. "${HERE}/github-download.sh"

WORK="$(mktemp -d /tmp/github-download-test.XXXXXX)"
PIDS=()
cleanup() {
    for pid in "${PIDS[@]:-}"; do
        [ -n "${pid}" ] && kill "${pid}" 2>/dev/null
    done
    rm -rf "${WORK}"
}
trap cleanup EXIT

failures=0
ok() { echo "ok   - $1"; }
bad() { echo "FAIL - $1"; failures=$((failures + 1)); }
expect_eq() {
    if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (got '$2', want '$3')"; fi
}

# ── 候选地址顺序 ────────────────────────────────────────────────────────
UPSTREAM_URL="https://github.com/hanxi/cups-web/releases/download/cups-driver/x.deb"

unset GITHUB_PROXY
expect_eq "默认：镜像优先、上游兜底" \
    "$(github_proxy_urls "${UPSTREAM_URL}" | tr '\n' ' ')" \
    "https://ghproxy.net/${UPSTREAM_URL} https://gh-proxy.com/${UPSTREAM_URL} ${UPSTREAM_URL} "

GITHUB_PROXY="https://mirror.example.com/" github_proxy_urls "${UPSTREAM_URL}" >"${WORK}/custom.txt"
expect_eq "自定义代理排在最前" "$(head -1 "${WORK}/custom.txt")" "https://mirror.example.com/${UPSTREAM_URL}"
expect_eq "自定义代理仍保留公共镜像与上游兜底" "$(wc -l <"${WORK}/custom.txt" | tr -d ' ')" "4"

for disabled in off direct none; do
    expect_eq "GITHUB_PROXY=${disabled} 只走上游" \
        "$(GITHUB_PROXY="${disabled}" github_proxy_urls "${UPSTREAM_URL}")" "${UPSTREAM_URL}"
done

expect_eq "厂商 CDN 不加镜像前缀" \
    "$(github_proxy_urls "https://gdlp01.c-wss.com/gds/0/x.tar.gz")" \
    "https://gdlp01.c-wss.com/gds/0/x.tar.gz"

# ── 下载与校验 ──────────────────────────────────────────────────────────
serve() {
    local dir="$1" port="$2"
    mkdir -p "${dir}"
    python3 -m http.server "${port}" --bind 127.0.0.1 --directory "${dir}" >/dev/null 2>&1 &
    PIDS+=("$!")
}
serve "${WORK}/mirror-a" 18081
serve "${WORK}/mirror-b" 18082
serve "${WORK}/upstream" 18083
sleep 1

printf 'real driver payload\n' >"${WORK}/upstream/x.deb"
printf 'error page\n' >"${WORK}/mirror-b/x.deb"
# mirror-a 故意不放文件 → 404
WANT="$(sha256sum "${WORK}/upstream/x.deb" | awk '{print $1}')"

MIRROR_A="http://127.0.0.1:18081/x.deb"
MIRROR_B="http://127.0.0.1:18082/x.deb"
UPSTREAM_LOCAL="http://127.0.0.1:18083/x.deb"
# shellcheck disable=SC2317
github_proxy_urls() { printf '%s\n' "${MIRROR_A}" "${MIRROR_B}" "${UPSTREAM_LOCAL}"; }

if github_download "${UPSTREAM_URL}" "${WORK}/out.deb" "${WANT}" >"${WORK}/log.txt" 2>&1; then
    ok "404 与内容不符的镜像都会让位给下一个地址"
else
    bad "应回退到上游：$(cat "${WORK}/log.txt")"
fi
expect_eq "落盘内容来自上游" "$(cat "${WORK}/out.deb" 2>/dev/null)" "real driver payload"
expect_eq "临时文件不残留" "$(ls "${WORK}"/*.part 2>/dev/null | wc -l | tr -d ' ')" "0"

rm -f "${WORK}/out.deb"
if github_download "${UPSTREAM_URL}" "${WORK}/out.deb" "" >/dev/null 2>&1; then
    bad "缺 SHA256 必须拒绝下载"
else
    ok "缺 SHA256 拒绝下载"
fi
expect_eq "拒绝下载时不产生文件" "$([ -e "${WORK}/out.deb" ] && echo present || echo absent)" "absent"

printf 'tampered\n' >"${WORK}/mirror-b/x.deb"
rm -f "${WORK}/upstream/x.deb"
if github_download "${UPSTREAM_URL}" "${WORK}/out.deb" "${WANT}" >/dev/null 2>&1; then
    bad "全部候选都不匹配时必须失败"
else
    ok "全部候选都不匹配时失败"
fi
expect_eq "失败时不留下半截文件" "$([ -e "${WORK}/out.deb" ] && echo present || echo absent)" "absent"

echo
if [ "${failures}" -eq 0 ]; then
    echo "all checks passed"
else
    echo "${failures} check(s) failed"
    exit 1
fi
