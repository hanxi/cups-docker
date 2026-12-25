#!/usr/bin/env bash
# 京瓷 ECOSYS M1025d / FS-1025MFP GDI 一体机驱动（issue #58）：
# 打印（PPD + rastertokpsl filter）+ 扫描（SANE 后端）一次装齐。
#
# ────────────────────────────────────────────────────────────────────
# 驱动来源
# ────────────────────────────────────────────────────────────────────
# 从本仓库自维护的 GitHub Releases 镜像（tag = cups-driver）下载单个 zip，
# 与 install-sharp.sh / install-konica-bizhub.sh 同一策略（厂商 CDN 在 CI 里
# 不稳定）。zip 内容（扁平，四个文件）：
#   kyocera-sane_2.2.1511_amd64.deb   官方 SANE 包：kyocera*.conf、libkm*、
#                                     udev 权限规则、/usr/local/kyocera/scanner
#   libsane-kyocera.so.1.3.1          可用的 SANE 后端（见下）
#   Kyocera_FS-1025MFPGDI.ppd         打印 PPD（MIT，原样再分发）
#   rastertokpsl                      CUPS raster filter
# 升级版本时：① 重新打包 zip 上传到 cups-driver release；② 同步更新下面
# DRIVER_ZIP_SHA256 与四个文件的 MD5 常量。
#
# ────────────────────────────────────────────────────────────────────
# 为什么必须重打包 deb（2026-12 实测，Debian 13 + sane-backends 1.2.1）
# ────────────────────────────────────────────────────────────────────
#   · deb 自带的 libsane-kyocera.so.1.3.1（md5 9e9517c0…）在 USB 设备
#     0482:06ce 接入时 `scanimage -L` 直接段错误（rc=139）；拔掉设备则不崩、
#     只报 "found 0"，说明崩在 attach_one() 打开设备之后。
#   · 只有 zip 里那份 md5 1b1a5017… 的同版本构建能正常枚举并出图。
#   所以本脚本用 dpkg-deb -R 解包 → 替换**两处**后端（/usr/lib/sane 与
#   multiarch 目录，厂商包两份都放）→ dpkg-deb -b 重新打包后再安装。
#
# 为什么必须动 postinst 的 dll.conf 逻辑：
#   · 官方 postinst 直接 `sed -i` / `echo >>` 改 /etc/sane.d/dll.conf 启用 4 个
#     后端。dll.conf 属于**镜像自带包** libsane-common，driver-install 的
#     baseline 守卫不会把它纳入快照，容器重建后就恢复原样 → 扫描仪消失。
#   · 改成包内自带 /etc/sane.d/dll.d/kyocera 片段（sane 的 dll 后端同样会读
#     dll.d/ 目录），该文件归本 deb 所有：包级归档 + purge 天然干净，
#     **不需要**给 driver-install / driver-remove / restore-drivers 放行
#     /etc/sane.d 白名单。
#   · 只启用 `kyocera` 一个后端：M1025d 走这个（kyocera.conf 里
#     `ECOSYS M1025d/PN usb 0x0482 0x06CE`）；gdi_a3 / wc3 / wc3_usb 是其它
#     机型，且同时启用会在同一台机器上重复 attach。
#
# ────────────────────────────────────────────────────────────────────
# 已知限制（厂商后端自身缺陷，非本脚本引入）
# ────────────────────────────────────────────────────────────────────
#   · `scanimage -A` 会让该后端段错误 → cups-web 的扫描参数探测不可用；
#   · `--source` 选项描述符 size=0，传任何值都返回 INVALID ARGUMENT，来源只能
#     走后端默认值（本机只有平板稿台）；
#   · 分辨率只接受 200/300/400/600，传 150 会被后端静默取整到 200。
#
# PPD 侧：`cupstestppd` 会报 8 条 `*UIConstraints` 引用了 PPD 里不存在的
# *InputSlot（厂商 PPD 缺陷，CUPS 运行时忽略无效约束，不影响打印）。PPD 文件头
# 的 MIT 条款要求"内容不得改动"，所以这里**原样安装**，不做任何修补。

set -eo pipefail

# ────────────────────────────────────────────────────────────────────
# 架构：rastertokpsl 与 libsane-kyocera 都是 x86-64 ELF，厂商没有其它架构
# ────────────────────────────────────────────────────────────────────
# 退出码约定（全部 install-*.sh 共同遵守）：0 = 成功；3 = 当前架构不支持；
# 其他非零 = 真正的失败。必须用 3 而不是 0 —— driver-install 对 0 会照常写
# manifest.txt，Web UI 于是显示"已安装"。
ARCH="$(dpkg --print-architecture)"
if [ "${ARCH}" != "amd64" ]; then
    echo "[kyocera-m1025d] SKIP: 厂商只提供 amd64 二进制（rastertokpsl / libsane-kyocera 均为 x86-64），当前架构 ${ARCH}"
    exit 3
fi

# ────────────────────────────────────────────────────────────────────
# 配置（升级版本时同步更新这一组）
# ────────────────────────────────────────────────────────────────────
DRIVER_ZIP="kyocera-m1025d-driver.zip"
# zip 里的 deb 会被 dpkg -i 以 root 安装，下载又经过第三方 GitHub 反代，所以按
# SHA256 校验（由 github_download 强制，缺哈希直接拒绝下载）。zip 内部四个文件
# 仍各留一份 MD5：它们参与重打包流程，MD5 能直接定位"哪个文件换了"。
DRIVER_ZIP_SHA256="caf2d9a8fb6540a9344028bc929ccc3630e79bfdb2861cf3689d42f35787ca27"
MIRROR_URL="https://github.com/hanxi/cups-web/releases/download/cups-driver/${DRIVER_ZIP}"

# ── GitHub 下载：镜像优先 + 上游兜底 + 强制 SHA256 ──────────────────────
_GH_LIB="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/github-download.sh"
if [ ! -f "${_GH_LIB}" ]; then
    echo "[kyocera-m1025d] FATAL: 缺少 ${_GH_LIB}"
    exit 1
fi
# shellcheck source=scripts/driver/github-download.sh
. "${_GH_LIB}"

DEB_NAME="kyocera-sane_2.2.1511_amd64.deb"
DEB_MD5="6bf1b5f36e933356023d3d8945f305c2"
BACKEND_NAME="libsane-kyocera.so.1.3.1"
BACKEND_MD5="1b1a5017b0dd554a0e240237d7a1c152"
PPD_NAME="Kyocera_FS-1025MFPGDI.ppd"
PPD_MD5="b11075d03ebf547a40b2500d5809dcd0"
FILTER_NAME="rastertokpsl"
FILTER_MD5="6347a56270d8ba2d954a1fa10942ab74"

# PPD 的 *cupsFilter 写的是绝对路径 /usr/lib/cups/filter/rastertokpsl，不能改。
PPD_INSTALL_DIR="/usr/share/cups/model/Kyocera"
FILTER_INSTALL_PATH="/usr/lib/cups/filter/rastertokpsl"
# 厂商包把后端放了两份（/usr/lib/sane 与 multiarch），两份都要换。
SANE_BACKEND_DIRS=(/usr/lib/sane /usr/lib/x86_64-linux-gnu/sane)
# postinst 会往这些目录 ln/cp 一批库（预检与回滚共用）。usrmerge 下
# /lib/x86_64-linux-gnu 与 /usr/lib/x86_64-linux-gnu 是同一个目录（-ef 判等），
# 只算一份，否则冲突清单会把同一个文件报两遍；非 usrmerge 镜像上才是两份真实目录。
MULTIARCH_DIRS=(/usr/lib/x86_64-linux-gnu)
if [ -d /lib/x86_64-linux-gnu ] && ! [ /lib/x86_64-linux-gnu -ef /usr/lib/x86_64-linux-gnu ]; then
    MULTIARCH_DIRS+=(/lib/x86_64-linux-gnu)
fi

BUILD_DIR="$(mktemp -d /tmp/kyocera-m1025d.XXXXXX)"

# ────────────────────────────────────────────────────────────────────
# 失败回滚
# ────────────────────────────────────────────────────────────────────
# 本脚本一次装两套东西（deb + 打印文件），失败面比单驱动大；而 driver-install
# 在脚本非零退出时只丢弃快照数据、**不会**回滚系统里已经落地的改动。装到一半
# 失败会留下"扫描后端在、打印不在"（或反之）的半残状态，所以这里自己回滚。
# 回滚只删本次安装产生的东西：预检阶段已确认 postinst 的写入目标在安装前
# **不存在**（见 _postinst_targets 那段），所以删掉它们不会误伤系统库。
INSTALL_OK=0

_postinst_targets() {
    # 提取 postinst 会写进 multiarch 目录的文件名（ln -s / ln -sf / cp -f 的目标）。
    # 取 $4 而不是 $NF：这些行尾巴普遍带 `2>/dev/null`，$NF 会取到重定向。
    # cp -f 的目标可能是**目录**（`cp -f /usr/lib/libkmscnapi.so /lib/x86_64-linux-gnu/`），
    # 这时落地的文件名要取源文件的 basename —— 直接对 $4 取 basename 会得到空串，
    # 预检和回滚就都漏掉了这批文件。
    awk '
        function base(p,   n, a) { n = split(p, a, "/"); return a[n] }
        $1 == "ln" && ($2 == "-s" || $2 == "-sf") { print base($4); next }
        $1 == "cp" && $2 == "-f" {
            print ($4 ~ /\/$/) ? base($3) : base($4); next
        }
    ' "$1" | sort -u
}

_rollback() {
    [ "${INSTALL_OK}" = "1" ] && return 0
    echo "[kyocera-m1025d] 安装未完成，回滚本次改动..."

    if dpkg-query -W -f '${Status}' kyocera-sane 2>/dev/null | grep -q ' installed'; then
        DEBIAN_FRONTEND=noninteractive dpkg --purge --force-depends kyocera-sane >/dev/null 2>&1 || true
    fi

    if [ -f "${BUILD_DIR}/build/DEBIAN/postinst" ]; then
        while IFS= read -r name; do
            [ -n "${name}" ] || continue
            for dir in "${MULTIARCH_DIRS[@]}"; do
                rm -f "${dir}/${name}" 2>/dev/null || true
            done
        done < <(_postinst_targets "${BUILD_DIR}/build/DEBIAN/postinst")
    fi

    rm -f "${FILTER_INSTALL_PATH}" 2>/dev/null || true
    rm -f "${PPD_INSTALL_DIR}/${PPD_NAME}" 2>/dev/null || true
    rmdir "${PPD_INSTALL_DIR}" 2>/dev/null || true
    ldconfig 2>/dev/null || true
    return 0
}

# 本脚本唯一的 EXIT trap（bash 对同一信号只保留最后注册的 handler）。
# ⚠️ 顺序不能反：_rollback 要读 ${BUILD_DIR}/build/DEBIAN/postinst 才知道该清哪些
# postinst 产物（postinst 建的 multiarch 库不归 dpkg 管，purge 不会动它们）。
# 先 rm -rf 再回滚的话，那一步会被静默跳过，只剩 ldconfig 顺手清掉悬空链接，
# cp -f 出来的普通文件（libkm*.so、libtiff.so.5.3.0）会全部留在系统里。
trap '_rollback; rm -rf "${BUILD_DIR}"' EXIT

_verify_md5() {
    local file="$1" want="$2" got
    got="$(md5sum "${file}" 2>/dev/null | awk '{print $1}')"
    if [ "${got}" != "${want}" ]; then
        echo "[kyocera-m1025d] FATAL: md5 不匹配：${file}"
        echo "[kyocera-m1025d]   期望 ${want}"
        echo "[kyocera-m1025d]   实际 ${got:-<无法读取>}"
        exit 1
    fi
}

# ────────────────────────────────────────────────────────────────────
# 下载 & 解压 & 校验
# ────────────────────────────────────────────────────────────────────
echo "[kyocera-m1025d] downloading from mirror ${MIRROR_URL}"
github_download "${MIRROR_URL}" "${BUILD_DIR}/${DRIVER_ZIP}" "${DRIVER_ZIP_SHA256}"

# -j 忽略 zip 内目录结构；精确点名四个文件，缺任何一个 unzip 都会非零退出。
unzip -j -o "${BUILD_DIR}/${DRIVER_ZIP}" \
    "${DEB_NAME}" "${BACKEND_NAME}" "${PPD_NAME}" "${FILTER_NAME}" \
    -d "${BUILD_DIR}" >/dev/null

_verify_md5 "${BUILD_DIR}/${DEB_NAME}" "${DEB_MD5}"
_verify_md5 "${BUILD_DIR}/${BACKEND_NAME}" "${BACKEND_MD5}"
_verify_md5 "${BUILD_DIR}/${PPD_NAME}" "${PPD_MD5}"
_verify_md5 "${BUILD_DIR}/${FILTER_NAME}" "${FILTER_MD5}"

# ────────────────────────────────────────────────────────────────────
# 重打包 deb：换后端 + 去掉 dll.conf 逻辑 + 自带 dll.d 片段
# ────────────────────────────────────────────────────────────────────
echo "[kyocera-m1025d] repacking deb: 替换段错误后端 + 改用 dll.d 片段"
mv "${BUILD_DIR}/${DEB_NAME}" "${BUILD_DIR}/orig.deb"
mkdir -p "${BUILD_DIR}/build"
dpkg-deb -R "${BUILD_DIR}/orig.deb" "${BUILD_DIR}/build"

replaced=0
for dir in "${SANE_BACKEND_DIRS[@]}"; do
    target="${BUILD_DIR}/build${dir}/${BACKEND_NAME}"
    [ -f "${target}" ] || continue
    # 用 cp 覆盖内容而不是 install：保留原包里该文件的权限/属主。
    cp "${BUILD_DIR}/${BACKEND_NAME}" "${target}"
    replaced=$((replaced + 1))
done
if [ "${replaced}" -eq 0 ]; then
    echo "[kyocera-m1025d] FATAL: deb 里找不到 ${BACKEND_NAME}，包结构与预期不符"
    exit 1
fi
echo "[kyocera-m1025d]   已替换 ${replaced} 处后端"

# postinst 前 8 行全部是改 /etc/sane.d/dll.conf 的 sed/echo；整行删除。
sed -i '/dll\.conf/d' "${BUILD_DIR}/build/DEBIAN/postinst"

mkdir -p "${BUILD_DIR}/build/etc/sane.d/dll.d"
printf 'kyocera\n' > "${BUILD_DIR}/build/etc/sane.d/dll.d/kyocera"
chmod 0644 "${BUILD_DIR}/build/etc/sane.d/dll.d/kyocera"

# 输出文件名必须保持 <pkg>_<ver>_<arch>.deb：driver-install 的包级归档按
# ${CAPTURE_DIR}/<pkg>_*.deb 匹配，改名会归档不上（只能退回 apt 兜底，必然失败）。
dpkg-deb --root-owner-group -b "${BUILD_DIR}/build" "${BUILD_DIR}/${DEB_NAME}" >/dev/null

# ────────────────────────────────────────────────────────────────────
# 预检：postinst 会无条件往 multiarch 目录 ln/cp 一批库
# ────────────────────────────────────────────────────────────────────
# 这些目标**不归 dpkg 管**（postinst 现建的），安装时会被 driver-install 的
# 文件级快照接管；但 postinst 用的是 ln -sf / cp -f，**会直接覆盖系统同名库**
# （libssl.so.1.1 / libtiff.so.5 / libwebp.so.6 之类）。当前镜像这些名字全部
# absent，正常不会触发；一旦未来镜像带了同名库，宁可拒绝安装也不要静默覆盖。
conflicts=()
while IFS= read -r name; do
    [ -n "${name}" ] || continue
    for dir in "${MULTIARCH_DIRS[@]}"; do
        path="${dir}/${name}"
        if [ -e "${path}" ] || [ -L "${path}" ]; then
            conflicts+=("${path}")
        fi
    done
done < <(_postinst_targets "${BUILD_DIR}/build/DEBIAN/postinst")

if [ ${#conflicts[@]} -gt 0 ]; then
    echo "[kyocera-m1025d] FATAL: 以下文件已存在，postinst 会覆盖它们（可能污染系统库）："
    printf '%s\n' "${conflicts[@]}" | sort -u | sed 's/^/  /'
    echo "[kyocera-m1025d]   请先确认这些文件属于什么包（dpkg -S），再决定是否继续。"
    exit 1
fi

# ────────────────────────────────────────────────────────────────────
# 安装扫描驱动
# ────────────────────────────────────────────────────────────────────
# ⚠️ 故意不用 `apt-get -f install` 兜底（老实现用过，会污染 CUPS，同
# install-konica-bizhub.sh 的注释）：这个 deb 声明 `Depends: libsane (>= 1.0.21)`，
# 而 trixie 上只有 libsane1 且不 Provides libsane。运行期真正需要的
# libsane.so.1 / sane-utils 镜像里都有，--force-depends 跳过即可。
echo "[kyocera-m1025d] installing ${DEB_NAME} (dpkg -i --force-depends)"
if ! dpkg -i --force-depends "${BUILD_DIR}/${DEB_NAME}"; then
    echo "[kyocera-m1025d] ERROR: dpkg -i --force-depends failed"
    exit 1
fi

# ── 把**修好的** deb 交给 driver-install 归档（包级持久化）──────────────────
# 必须交修好的这一份：交原始 deb 的话，容器重建后 restore-drivers 会把段错误的
# 后端和改 dll.conf 的 postinst 一起装回去，扫描直接失效。
# 本驱动的产物大量落在白名单外（/etc/sane.d、/usr/local/kyocera、/usr/lib/sane），
# 文件级快照一个都抓不到，只有包级归档能完整恢复。
if [ -n "${DRIVER_PKG_DIR:-}" ]; then
    if cp -a "${BUILD_DIR}/${DEB_NAME}" "${DRIVER_PKG_DIR}/" 2>/dev/null; then
        echo "[kyocera-m1025d] 已交接 ${DEB_NAME} 到包级快照"
    else
        echo "[kyocera-m1025d] WARNING: 交接 ${DEB_NAME} 到 ${DRIVER_PKG_DIR} 失败，"
        echo "[kyocera-m1025d] WARNING: 容器重建后扫描部分可能恢复不全（/etc/sane.d、/usr/local/kyocera 不在文件级白名单内）。"
    fi
fi

# ────────────────────────────────────────────────────────────────────
# 安装打印驱动
# ────────────────────────────────────────────────────────────────────
# 两者都落在 driver-install 的文件级白名单内（/usr/share/cups 与 /usr/lib/cups），
# 所以不需要 deb，走文件级快照即可完整恢复；快照用 cp -aT 捕获、restore 用
# cp -aT --remove-destination 恢复，可执行位会保留。
echo "[kyocera-m1025d] installing PPD + rastertokpsl filter"
mkdir -p "${PPD_INSTALL_DIR}"
install -m 0644 -o root -g root "${BUILD_DIR}/${PPD_NAME}" "${PPD_INSTALL_DIR}/${PPD_NAME}"
# CUPS 要求 filter 属主为 root 且 group/other 不可写；zip 里它是 0644，必须显式给可执行位。
install -m 0755 -o root -g root "${BUILD_DIR}/${FILTER_NAME}" "${FILTER_INSTALL_PATH}"

ldconfig 2>/dev/null || true

INSTALL_OK=1
echo "[kyocera-m1025d] installed Kyocera ECOSYS M1025d driver:"
echo "[kyocera-m1025d]   打印 PPD   ${PPD_INSTALL_DIR}/${PPD_NAME}"
echo "[kyocera-m1025d]   打印 filter ${FILTER_INSTALL_PATH}"
echo "[kyocera-m1025d]   扫描后端   kyocera（/etc/sane.d/dll.d/kyocera）"
echo "[kyocera-m1025d]   提示：scanimage -A 会让该后端段错误（厂商缺陷），参数探测不可用。"
# 本脚本不使用 apt，因此无需清理 /var/lib/apt/lists。
