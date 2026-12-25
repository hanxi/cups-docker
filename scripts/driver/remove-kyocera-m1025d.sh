#!/usr/bin/env bash
# kyocera-m1025d 的卸载兜底钩子：driver-remove 在 purge 包 + 按 manifest 逐条 rm
# 之后调用（见 driver-remove.sh 的钩子段落）。
#
# ────────────────────────────────────────────────────────────────────
# 为什么需要钩子
# ────────────────────────────────────────────────────────────────────
# 官方 SANE 包的 postinst 会往 multiarch 目录 ln/cp 一批库（libssl.so.1.1、
# libtiff.so.5、libkm*.so …）。这些文件**不归 dpkg 管**（不在 dpkg -L 里），
# 正常路径下它们会被 driver-install 的文件级快照（manifest.txt）捕获、卸载时逐条
# rm 掉。本钩子只是**兜底**：快照被手工改坏、跨镜像版本迁移、或存量老快照漏了条目
# 时，卸载后会在 /usr/lib/x86_64-linux-gnu 留下一堆悬空符号链接（指向已被 purge 的
# /usr/local/kyocera/scanner），ldconfig 与后续驱动安装都会被它们干扰。
#
# ────────────────────────────────────────────────────────────────────
# 安全边界：只删"能确认是本驱动创建"的东西
# ────────────────────────────────────────────────────────────────────
# 清单里的名字与 install-kyocera-m1025d.sh 的 _postinst_targets 完全一致
# （20 项）。但**不无条件 rm**：
#   · 符号链接只在指向 /usr/local/kyocera/ 或 libkmip.so.1.0.705 时才删
#     （这两个是本驱动 postinst 的链接特征）；
#   · 普通文件只删 libkm*.so* 与 libtiff.so.5.3.0 这类厂商私有命名。
# 别的驱动或系统包即使碰巧占用了同名文件，也不会被这里误删。
#
# 退出码：始终 0 —— 钩子失败绝不能让 driver-remove 变成"卸载失败"。

set -o pipefail

POSTINST_TARGETS=(
    libcrypto.so.1.1
    libfreeimage.so.3
    libHalf.so.12
    libIex-2_2.so.12
    libIlmImf-2_2.so.22
    libIlmThread-2_2.so.12
    libjpeg.so.8
    libjpegxr.so.0
    libjxrglue.so.0
    libkmadrwapi.so
    libkmcmnapi2.so
    libkmencapi.so
    libkmip.so.1
    libkmip.so.1.0.705
    libkmscnapi.so
    libraw.so.16
    libssl.so.1.1
    libtiff.so.5
    libtiff.so.5.3.0
    libwebp.so.6
)

# /lib/x86_64-linux-gnu 在 usrmerge 下与 /usr/lib/x86_64-linux-gnu 是同一个目录
# （-ef 判等），只过一遍：非 usrmerge 的镜像上它们才是两份真实文件。
MULTIARCH_DIRS=(/usr/lib/x86_64-linux-gnu)
if [ -d /lib/x86_64-linux-gnu ] && ! [ /lib/x86_64-linux-gnu -ef /usr/lib/x86_64-linux-gnu ]; then
    MULTIARCH_DIRS+=(/lib/x86_64-linux-gnu)
fi

PPD_INSTALL_DIR="/usr/share/cups/model/Kyocera"
PPD_NAME="Kyocera_FS-1025MFPGDI.ppd"
FILTER_PATH="/usr/lib/cups/filter/rastertokpsl"

removed=0
skipped=0

for dir in "${MULTIARCH_DIRS[@]}"; do
    [ -d "${dir}" ] || continue
    for name in "${POSTINST_TARGETS[@]}"; do
        path="${dir}/${name}"
        if [ -L "${path}" ]; then
            target="$(readlink "${path}" 2>/dev/null || true)"
            case "${target}" in
                /usr/local/kyocera/*|*libkmip.so.1.0.705)
                    if rm -f "${path}"; then
                        removed=$((removed + 1))
                    fi
                    ;;
                *)
                    echo "[remove-kyocera-m1025d]   skip 符号链接（不属于本驱动）: ${path} -> ${target}"
                    skipped=$((skipped + 1))
                    ;;
            esac
        elif [ -f "${path}" ]; then
            case "${name}" in
                libkm*.so*|libtiff.so.5.3.0)
                    if rm -f "${path}"; then
                        removed=$((removed + 1))
                    fi
                    ;;
                *)
                    echo "[remove-kyocera-m1025d]   skip 普通文件（非本驱动私有命名）: ${path}"
                    skipped=$((skipped + 1))
                    ;;
            esac
        fi
    done
done

# 打印侧的两个文件按理已经在 manifest 里被 rm 过，这里再兜一次（幂等）。
for path in "${FILTER_PATH}" "${PPD_INSTALL_DIR}/${PPD_NAME}"; do
    if [ -e "${path}" ] || [ -L "${path}" ]; then
        if rm -f "${path}"; then
            removed=$((removed + 1))
        fi
    fi
done
rmdir "${PPD_INSTALL_DIR}" 2>/dev/null || true

ldconfig 2>/dev/null || true

echo "[remove-kyocera-m1025d] 兜底清理完成：删除 ${removed} 项，跳过 ${skipped} 项（非本驱动产物）"
exit 0
