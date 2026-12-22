#!/bin/bash
set -e

# ══════════════════════════════════════════════════════════════
# 1. Restore persisted drivers
# ══════════════════════════════════════════════════════════════
# 驱动恢复是"尽力而为"的操作：快照目录可能只读、可能是旧版本写坏的快照、
# 目标路径可能已被别的包占用成目录。这些都不该阻塞 cupsd 启动。
# restore-drivers 自身已不使用 set -e 并会汇总失败数，这里再加一层 `|| true`
# 语义的兜底，防止它因意外信号/非零退出把 set -e 的 entrypoint 带崩。
/usr/local/bin/restore-drivers || echo "[entrypoint] WARN: restore-drivers 部分失败，继续启动"
/opt/cups-drivers/libexec/hplip-plugin restore || echo "[entrypoint] WARN: HPLIP plug-in restore failed; continuing startup"

# ══════════════════════════════════════════════════════════════
# 1b. Custom fonts initialization (外部挂载字体加载与缓存刷新)
# ══════════════════════════════════════════════════════════════
# 用户可通过挂载卷（如 ./.data/fonts 或单独挂载至 /data/fonts）传入自定义中文字体。
# 启动时检测并将字体软链接到系统字体路径，刷新 fontconfig，并动态修补 Ghostscript cidfmap。
# 容错：目录不存在或为空时跳过，失败不阻断启动。
FONT_SRC="/data/fonts"
FONT_TARGET="/usr/share/fonts/truetype/custom"
if [ -d "$FONT_SRC" ] && [ "$(find "$FONT_SRC" -maxdepth 1 -type f \( -iname '*.ttf' -o -iname '*.ttc' -o -iname '*.otf' \) 2>/dev/null | head -1)" ]; then
    echo "[entrypoint] 发现挂载字体，同步至系统字体目录..."
    mkdir -p "$FONT_TARGET"
    cp -snf "$FONT_SRC"/*.* "$FONT_TARGET/" 2>/dev/null || cp -f "$FONT_SRC"/*.* "$FONT_TARGET/" 2>/dev/null || true
    fc-cache -f "$FONT_TARGET" 2>/dev/null || true

    # 若挂载了真实 simsun/simhei 等字体，同步修补 Ghostscript cidfmap
    GS_CIDFMAP="/etc/ghostscript/cidfmap.local"
    if [ -f "$GS_CIDFMAP" ]; then
        if [ -f "$FONT_TARGET/simsun.ttf" ]; then
            sed -i 's|/usr/share/fonts/truetype/arphic/uming.ttc) /SubfontID 0|/usr/share/fonts/truetype/custom/simsun.ttf) /SubfontID 0|g' "$GS_CIDFMAP" 2>/dev/null || true
        fi
        if [ -f "$FONT_TARGET/simhei.ttf" ]; then
            sed -i 's|/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc) /SubfontID 0|/usr/share/fonts/truetype/custom/simhei.ttf) /SubfontID 0|g' "$GS_CIDFMAP" 2>/dev/null || true
        fi
        if [ -f "$FONT_TARGET/simkai.ttf" ]; then
            sed -i 's|/usr/share/fonts/truetype/arphic/ukai.ttc) /SubfontID 0|/usr/share/fonts/truetype/custom/simkai.ttf) /SubfontID 0|g' "$GS_CIDFMAP" 2>/dev/null || true
        fi
        if [ -f "$FONT_TARGET/simfang.ttf" ]; then
            sed -i '/^\/#b7#c2#cb#ce[, ]/s|/usr/share/fonts/truetype/custom/simsun.ttf) /SubfontID 0|/usr/share/fonts/truetype/custom/simfang.ttf) /SubfontID 0|' "$GS_CIDFMAP" 2>/dev/null || true
            sed -i '/^\/#b7#c2#cb#ce[, ]/s|/usr/share/fonts/truetype/arphic/uming.ttc) /SubfontID 0|/usr/share/fonts/truetype/custom/simfang.ttf) /SubfontID 0|' "$GS_CIDFMAP" 2>/dev/null || true
        fi

        GS_INIT_DIR=$(find /usr/share/ghostscript -path "*/Resource/Init" -type d 2>/dev/null | head -1)
        if [ -n "$GS_INIT_DIR" ]; then
            cp -f "$GS_CIDFMAP" "$GS_INIT_DIR/cidfmap" 2>/dev/null || true
        fi
    fi
fi

# ══════════════════════════════════════════════════════════════
# 2. CUPS admin user setup (from cups/entrypoint.sh)
# ══════════════════════════════════════════════════════════════
if [ $(grep -ci $CUPSADMIN /etc/shadow) -eq 0 ]; then
    useradd -r -G lpadmin -M $CUPSADMIN

    # add password
    echo $CUPSADMIN:$CUPSPASSWORD | chpasswd

    # add tzdata
    ln -fs /usr/share/zoneinfo/$TZ /etc/localtime
    dpkg-reconfigure --frontend noninteractive tzdata
fi

# ══════════════════════════════════════════════════════════════
# 3. CUPS config restore (from cups/entrypoint.sh)
# ══════════════════════════════════════════════════════════════
# restore default cups config in case user does not have any
if [ ! -f /etc/cups/cupsd.conf ]; then
    cp -rpn /etc/cups-bak/* /etc/cups/
fi

# ── 下面两条对**存量卷**做幂等修补 ────────────────────────────────────────
# ⚠️ 上面那个 if 只看 cupsd.conf 一个文件。挂载的 ./.etc 卷里如果已经有一份（旧版本
# 留下的、或用户从别处拷来的）cupsd.conf，整块还原就被跳过 —— 于是新版镜像在基线里
# 加的东西，存量用户永远拿不到。所以需要在 if **之外**单独补。

# ① ssl 目录：cupsd 自己不会建（见 Dockerfile 里的说明），缺了它 ipps/AirPrint
#    握手会失败并在 error_log 刷 "Unable to create server credentials"。
#    无条件保证存在，代价只是一次 mkdir。
mkdir -p /etc/cups/ssl 2>/dev/null || true
chmod 700 /etc/cups/ssl 2>/dev/null || true

# ② ReadyPaperSizes：iPhone AirPrint 面板的纸张列表读 IPP media-ready，而 CUPS 的
#    media-ready 只由 ReadyPaperSizes ∩ PPD 尺寸决定（跟 media-default 无关，所以
#    `lpadmin -o media=` 修不了它）。不配时按 locale 兜底成 Letter,Legal,... → A4
#    永远不出现（issue #82）。
#    只在用户完全没写过这一项时追加，绝不覆盖用户的显式配置。
if [ -f /etc/cups/cupsd.conf ] && ! grep -qiE '^[[:space:]]*ReadyPaperSizes' /etc/cups/cupsd.conf; then
    echo "ReadyPaperSizes A4,A3,A5,A6,EnvDL" >> /etc/cups/cupsd.conf
    echo "[entrypoint] 已为存量配置追加 ReadyPaperSizes（A4 系列），让 AirPrint 面板能选到 A4（issue #82）"
fi

# ③ /etc/cups/ppd 权限对齐（issue #59）
# ── 复现确认（容器实测，非推断）────────────────────────────────────────
#   - 容器默认（非挂载卷）场景：cupsd（root）写出的 PPD 是 640 root:lp，
#     lp 组本可读，不会报错。
#   - 但 docker-compose 把宿主目录 bind-mount 到 /etc/cups 后，卷内 PPD 副本
#     的 owner/group 来自宿主（group 通常不是容器内的 lp / gid=7，或文件是
#     从别的环境迁移来的）。CUPS 处理任务时降权到 lp 去读 PPD，group 不匹配
#     → lp 读不到，打印报
#       "Failed to open PPD: /etc/cups/ppd/<printer>.ppd"。
#   - 修复：cupsd 启动前把 ppd 目录与文件对齐到 root:lp + 组可读。
#     chmod/chown 会写穿 bind-mount 改宿主 inode（已实测：宿主侧 owner 也
#     变成 root:lp，容器内 lp 读取由 Permission denied 转为成功）。
#   - 幂等：已是 root:lp 640 的文件不受影响；失败不阻塞启动。
if [ -d /etc/cups/ppd ]; then
    chown -R root:lp /etc/cups/ppd 2>/dev/null || true
    chmod 775 /etc/cups/ppd 2>/dev/null || true
    find /etc/cups/ppd -maxdepth 1 -name '*.ppd' -type f -exec chmod 640 {} + 2>/dev/null || true
    echo "[entrypoint] 已对齐 /etc/cups/ppd 权限为 root:lp（组可读），修复挂载卷下降权后读不到 PPD 的问题（issue #59）"
fi

# ══════════════════════════════════════════════════════════════
# 4. HP 1020 PPD Letter→A4 patch (from cups/entrypoint.sh)
# ══════════════════════════════════════════════════════════════
# ── 已添加 HP 1020 打印机的默认纸张 Letter → A4 一次性修补 ──
# issue #48：foo2zjs 上游 HP-LaserJet_1020 PPD 的 *DefaultPageSize 是 Letter。
# 苹果设备走 AirPrint（IPP）时按 media-default 渲染首屏纸张，Letter 默认会让
# 国内常用的 A4 在 iPhone 打印面板里被折叠/隐藏，用户反映"无 A4 选项"。
#
# 已通过 install-hp-laserjet1020.sh 在 /usr/share/cups/model/HP/ 安装了 A4-default
# 变体 PPD，新加的打印机可以直接选这版。但已经按"(recommended)"加好的存量打印机
# 不会自动迁移——它们的 PPD 副本在 /etc/cups/ppd/<printer>.ppd，仍是 Letter 默认。
#
# 这里在 cupsd 启动前对存量副本做一次性原地修补：
#   - 仅处理 foo2zjs HP 1020 PPD（用 *Product 和 *FoomaticIDs 双重指纹）
#   - 仅当当前 *DefaultPageSize 是 Letter（用户没在 CUPS UI 里改过默认纸张）
#   - 仅当 *PageSize 列表里确实声明了 A4
#   - 三个条件都满足才把四组 *Default*: Letter 同步改成 A4
# 任何一条不满足就跳过，不会覆盖用户的显式选择，也不会处理非 HP 1020 的 PPD。
# 修改前先备份成 .bak-cupsweb-issue48，方便用户回退。
if [ -d /etc/cups/ppd ]; then
    for ppd in /etc/cups/ppd/*.ppd; do
        [ -f "$ppd" ] || continue
        grep -q '^\*Product:[[:space:]]*"(HP LaserJet 1020)"' "$ppd" || continue
        grep -q '^\*FoomaticIDs:[[:space:]]\+HP-LaserJet_1020[[:space:]]\+foo2zjs-z1' "$ppd" || continue
        grep -q '^\*DefaultPageSize:[[:space:]]\+Letter[[:space:]]*$' "$ppd" || continue
        grep -q '^\*PageSize A4' "$ppd" || continue

        cp -p "$ppd" "${ppd}.bak-cupsweb-issue48"
        sed -i -E '
            s/^\*DefaultPageSize:[[:space:]]+Letter[[:space:]]*$/\*DefaultPageSize: A4/;
            s/^\*DefaultPageRegion:[[:space:]]+Letter[[:space:]]*$/\*DefaultPageRegion: A4/;
            s/^\*DefaultImageableArea:[[:space:]]+Letter[[:space:]]*$/\*DefaultImageableArea: A4/;
            s/^\*DefaultPaperDimension:[[:space:]]+Letter[[:space:]]*$/\*DefaultPaperDimension: A4/
        ' "$ppd"
        echo "[entrypoint] patched $ppd: HP 1020 default paper Letter → A4 (issue #48; backup at ${ppd}.bak-cupsweb-issue48)"
    done
fi

# ══════════════════════════════════════════════════════════════
# 5. HP host-based firmware monitor
# ══════════════════════════════════════════════════════════════
# 容器没有 udev daemon，启动时的一次性 hplj 调用覆盖不了后开机/热插拔，
# 也覆盖不了运行中刚安装固件的场景。参考 tzishue/cloud-printer 的修复脚本，
# 持续检查 IEEE-1284 固件状态，按完整 USB URI 向未加载固件的受支持 HP 型号
# 上传 /lib/firmware/hp/sihp*.dl；有 FWVER/FIRMWARE 或状态未知时跳过。
# 使用镜像已有的 CUPS USB backend，不依赖 /dev/usb/lpN 或额外绑定 usblp。
# 独立后台进程，探测/上传有超时，失败不阻塞 cupsd / cups-web 启动。
mkdir -p /var/log/cups
if [ -x /usr/local/bin/hp-firmware-monitor ]; then
    echo "[entrypoint] starting HP firmware monitor; log: /var/log/cups/hp-firmware.log"
    /usr/local/bin/hp-firmware-monitor >> /var/log/cups/hp-firmware.log 2>&1 &
fi

# ══════════════════════════════════════════════════════════════
# 6. Start dbus + avahi + ipp-usb (from cups/entrypoint.sh)
# ══════════════════════════════════════════════════════════════
# ── 后台拉起 avahi-daemon 与 ipp-usb：用于 driverless / IPP Everywhere 发现 ──
# 其中 ipp-usb 负责把 USB 直连的 IPP Everywhere 打印机（如 Brother DCP-T425W）
# 暴露成本地 http://localhost 的 IPP 端点，让 CUPS 能把它识别为
# "IPP Everywhere (color)" 机型。两者均允许缺失（某些架构 ipp-usb 可能未安装，
# 或容器未拿到 USB 设备），失败不影响 cupsd 启动。
if command -v avahi-daemon >/dev/null 2>&1; then
    # avahi-daemon 依赖 system dbus，由容器内自带的 dbus-daemon 提供。
    # ⚠️ 不要把宿主 /run/dbus/system_bus_socket 挂进来（issue #107）：
    # socket 路径被宿主文件占用后这里的 dbus-daemon 起不来，avahi 跟着失效，
    # CUPS 既发现不了 dnssd:// 网络打印机，AirPrint 也无法广播。
    # 启动失败不再完全静默，打一条 WARN 便于排查（issue #107）。
    mkdir -p /var/run/dbus
    if ! err=$(dbus-daemon --system --fork 2>&1); then
        echo "[entrypoint] WARN: dbus-daemon 启动失败，avahi 不可用——网络打印机发现与 AirPrint 广播将失效（检查是否误挂了宿主 dbus socket）：${err}"
    elif ! err=$(avahi-daemon --daemonize --no-chroot 2>&1); then
        echo "[entrypoint] WARN: avahi-daemon 启动失败——无法发现 dnssd:// 网络打印机，AirPrint 不广播：${err}"
    fi
fi
if command -v ipp-usb >/dev/null 2>&1; then
    # ipp-usb 默认走 systemd，容器里直接前台 --no-fork 失败，用后台模式；
    # 拿不到 USB（未挂 /dev/bus/usb）时会自动退出，不影响 cupsd。
    mkdir -p /var/log/ipp-usb /var/lock/ipp-usb
    (ipp-usb >/var/log/ipp-usb/ipp-usb.log 2>&1 &) || true
fi

# 7. Keep the driver-side PDF-to-PostScript renderer on upgraded CUPS volumes.
if [ -f /etc/cups/cups-browsed.conf ] && ! grep -q '^[[:space:]]*PdftopsRenderer' /etc/cups/cups-browsed.conf; then
    printf '\n# Use Ghostscript for PDF->PostScript conversion (issue #105)\nPdftopsRenderer gs\n' >> /etc/cups/cups-browsed.conf
fi

# 8. Apply queue defaults after the local scheduler starts. Use its Unix socket
# so an external CUPS service or a client.conf override cannot receive changes.
(
    export CUPS_SERVER=/run/cups/cups.sock LC_ALL=C
    for ((attempt = 0; attempt < 30; attempt++)); do
        if timeout 1 lpstat -r 2>/dev/null | grep -Fxq 'scheduler is running'; then
            break
        fi
        sleep 1
    done
    if [ "$attempt" -eq 30 ]; then
        echo "[entrypoint] WARN: local CUPS is unavailable; skipped queue defaults"
        exit 0
    fi

    # Preserve the Ghostscript filter choice for existing local queues (issue #105).
    while read -r printer; do
        current=$(lpoptions -p "$printer" 2>/dev/null || true)
        if [[ " $current " != *" pdftops-renderer=gs "* ]]; then
            if ! lpoptions -p "$printer" -o pdftops-renderer=gs 2>/dev/null; then
                echo "[entrypoint] WARN: failed to set pdftops-renderer=gs on $printer (issue #105)"
            fi
        fi
    done < <(lpstat -p 2>/dev/null | awk '$1 == "printer" {print $2}')

    # Set the default paper for matching HP 1020 queues (issues #48 and #82).
    # ReadyPaperSizes in cupsd.conf separately controls the AirPrint paper list.
    for ppd in /etc/cups/ppd/*.ppd; do
        [ -f "$ppd" ] || continue
        grep -q '^\*Product:[[:space:]]*"(HP LaserJet 1020)"' "$ppd" || continue
        grep -q '^\*FoomaticIDs:[[:space:]]\+HP-LaserJet_1020[[:space:]]\+foo2zjs-z1' "$ppd" || continue
        grep -q '^\*PageSize A4' "$ppd" || continue
        grep -q '^\*DefaultPageSize:[[:space:]]\+A4[[:space:]]*$' "$ppd" || continue
        printer=$(basename "$ppd" .ppd)
        if ! lpadmin -p "$printer" -o media=iso_a4_210x297mm 2>/dev/null; then
            echo "[entrypoint] WARN: failed to set media-default=A4 on $printer (issues #48 and #82)"
        fi
    done
) &

if [[ ! -x /cups-web && ${CUPS_AGENT:-0} != 1 ]]; then
    exec /usr/sbin/cupsd -f
fi

# Keep the private hardware RPC socket separate from the public IPP socket.
install -d -m 0700 /run/cups-agent
/usr/local/bin/cups-agent &
children=("$!")
/usr/sbin/cupsd -f &
children+=("$!")

stop_services() {
    trap - TERM INT
    kill -TERM "${children[@]}" 2>/dev/null || true
    wait "${children[@]}" 2>/dev/null || true
}
trap 'stop_services; exit 0' TERM INT
if [[ -x /cups-web ]]; then
    for ((i=0; i<60; i++)); do
        if [[ -S /run/cups-agent/agent.sock ]] && LC_ALL=C lpstat -h /run/cups/cups.sock -r 2>/dev/null | grep -Fxq 'scheduler is running'; then
            break
        fi
        sleep 1
    done
    if (( i == 60 )); then
        echo "CUPS or agent did not become ready" >&2
        stop_services
        exit 1
    fi
    CUPS_AGENT=1 CUPS_WEB_DEPLOYMENT=docker-web /cups-web &
    children+=("$!")
fi

# Let the container restart policy recover all services together.
wait -n "${children[@]}" || true
stop_services
exit 1
