# 容器启动流程深度说明

> 本文档是 [AGENTS.md](../AGENTS.md)「容器启动流程」章节的深度补充，收录 entrypoint 各步骤的设计理由、cupsd watchdog 的 127 死循环案例与 restore-drivers 的容错设计。

独立 CUPS 容器通过 `entrypoint.sh` 启动。Web 由同一个 Compose 文件中的独立服务启动。

1. **`restore-drivers`**：恢复 `.drivers` 快照。每个驱动**先包级**（`dpkg -i` 归档的 `.deb`）**再文件级**（按 manifest `cp -aT`）——文件级条目的语义是"覆盖/补充"，必须后落才生效
2. **CUPS 管理员用户**：`/etc/shadow` 里没有 `$CUPSADMIN` 时 `useradd -r -G lpadmin` + `chpasswd`，并按 `$TZ` 配 tzdata
3. **CUPS 配置还原**：`/etc/cups/cupsd.conf` 不存在（挂了空卷）时从镜像内的 `/etc/cups-bak/` 复制；随后**在 if 之外**幂等补 `ssl/` 目录与 `ReadyPaperSizes`（见下方专门说明）
4. **HP 1020 PPD 的 Letter → A4 一次性修补**（issue #48）：只改 `*Product` + `*FoomaticIDs` 双重指纹命中、且当前默认仍是 Letter、且 `*PageSize A4` 存在的存量 PPD，改前备份 `.bak-cupsweb-issue48`
5. **HP host-based 固件监控**：后台启动 `hp-firmware-monitor`，每 15 秒通过 CUPS USB backend 读取设备 ID，按完整 USB URI 为尚未加载固件的 HP 1000/1005/1018/1020/P1005–P1008/P1505 上传固件，覆盖后开机、热插拔和运行中安装固件的场景；日志在 `/var/log/cups/hp-firmware.log`
6. **dbus + avahi + ipp-usb**：后台拉起，用于 driverless / IPP Everywhere 发现与 AirPrint 广播；三者均允许缺失/失败，不影响 cupsd。⚠️ dbus 用**容器内自启**的 `dbus-daemon --system`，不要挂载宿主 `/run/dbus/system_bus_socket`——socket 路径被占会导致容器 dbus 起不来、avahi 跟着失效（issue #107）；dbus/avahi 启动失败现在会打 `WARN` 日志而非静默
7. **旧配置迁移**。当 `cups-browsed.conf` 缺少 `PdftopsRenderer` 时补上 `gs`。
8. **启动 cupsd**。cupsd 作为 PID 1 运行。后台任务等待本地 Unix Socket 就绪，为已有队列配置 Ghostscript 滤镜，并设置匹配的 HP 1020 队列的默认纸型为 A4。纸张候选列表由下文的 `ReadyPaperSizes` 控制。

## HP host-based 固件恢复

参考 [tzishue/cloud-printer](https://hub.docker.com/r/tzishue/cloud-printer) 中的 `fix-foo2zjs-printer.sh`（用户反馈可恢复 HP LaserJet 1020 打印），借鉴持续监控、固件状态判断和 USB 自动挂起处理。旧启动流程只调用一次上游 `hplj*` 加载脚本，打印机后开机、重新插拔或运行中才安装固件时，容器内没有 udev 来触发第二次加载。

`scripts/driver/hp-firmware-monitor.py` 使用镜像已有的 CUPS USB backend：发现输出含完整 URI 与 IEEE-1284 ID；只处理 URI 和设备 ID 中厂商、型号均匹配的受支持 HP LaserJet。发现 `FWVER` / `FIRMWARE` 字段时跳过，设备 ID 缺失或不完整时也跳过；同一 URI 对应多个设备时拒绝上传。每台设备使用对应固件，保留序列号和接口参数，P1007/P1008 分别使用 P1005/P1006 固件。M1005 MFP 不在处理范围内。

在 CUPS 容器中运行 `driver-install foo2zjs-firmware`，将固件安装到 `/lib/firmware/hp/`，监控会在后续检查中发现新文件。探测超时 20 秒、单次上传超时 30 秒，同一 URI 的上传尝试至少间隔 30 秒；后续通过设备 ID 确认固件状态。监控串行上传，并用 `/run/hp-firmware-monitor.lock` 防止重复实例。固件缺失、设备忙或单台失败不会阻止 CUPS 启动，也不会阻止后续重试。日志只在状态变化时记录。

监控同时按 HP USB VID `03f0` 和受支持机型 PID 将 `power/control` 设为 `on`，减少 USB 自动挂起造成的连接中断；`/sys` 只读时继续固件加载。sysfs 中没有受支持 HP 设备时跳过 USB backend 探测，减少对其他打印机的访问。无需创建 `/dev/usb/lpN`、加载或强制绑定 `usblp`。USB 访问沿用现有 `/dev/bus/usb` 目录挂载与容器权限配置；队列 URI、错误策略和用户作业保持原有设置。

## ⚠️ 第 3 步的两条补丁为什么必须在 `if` 之外

第 3 步的守卫是 `if [ ! -f /etc/cups/cupsd.conf ]` —— **只看一个文件**。用户挂载的 `./.etc` 卷里只要存在一份 `cupsd.conf`（旧版本留下的、从别处拷来的、手工放的），整块 `cp -rpn /etc/cups-bak/*` 就被跳过。于是新版镜像往基线里加的任何东西，**存量用户永远拿不到**。

所以下面两条写在 `if` 外面、每次启动都幂等执行：

### `ssl/` 目录

`cupsd` **不会自己创建** `ServerRoot/ssl`：源码里那处 `cupsdCheckPermissions(ServerRoot, "ssl", …)` 的 `create_dir` 参数传的是 **0**（紧邻的 `"ppd"` 那行传的是 1），`lstat` 失败时既不 mkdir 也不报错，直接 `return 1` —— 启动静默通过。

要到**第一次 ipps 握手**才炸：`cupsMakeServerCredentials()` 用 `cupsFileOpen(keyfile, "w")` 写 `/etc/cups/ssl/<cn>.key`，没有 mkdir → ENOENT → error_log 刷 `Unable to create server credentials` + `Unable to encrypt connection`。而 `_ipps._tcp` 的 DNS-SD 广播**无条件**进行（编译时 `--enable-gnutls`，与证书是否就绪毫无耦合），macOS/iOS 又优先挑 ipps 记录 —— 这就是"Bonjour 里看得到、打不了"的一条经典成因。

以前这个目录之所以一直存在，纯粹是因为 Debian 的 `cups-daemon` 把它作为 package-owned 空目录发布了。那是别人的实现细节，不该依赖。

### `ReadyPaperSizes`（media-ready 的真相）

**iPhone AirPrint 面板的纸张候选列表读 IPP 的 `media-ready`（当前已装纸），而 CUPS 里 `media-ready` 只由 cupsd.conf 的 `ReadyPaperSizes` ∩ PPD 支持的尺寸决定** —— `scheduler/printers.c` 的 `load_ppd()` 里那一处是全 scheduler 唯一的写入点，判据是"PPD 尺寸名在 `ReadyPaperSizes` 里"。

> 🚫 **`lpadmin -p X -o media=iso_a4_210x297mm` 修不了这个问题。** 它只写 `media-default`（影响未指定纸张时的默认值、以及面板的预选项），对 `media-ready` **零影响**。本文档与 `entrypoint.sh` 的注释以前都写着"CUPS 随之把 media-ready 通告成 A4"，**那句话是错的**；issue #82 当时大概率只是"预选项变成 A4 看起来好了"，列表并没有变。

不配 `ReadyPaperSizes` 时 cupsd 按 locale 兜底：`DefaultPaperSize` 未配 → locale 属于 `C/POSIX/en*/en_US/en_CA/fr_CA` 就取 `Letter`，否则 `A4`；然后 Letter 对应 `Letter,Legal,Tabloid,4x6,Env10`，A4 对应 `A4,A3,A5,A6,EnvDL`。本镜像 **没有设 `LANG`/`LC_ALL`** → locale 是 C → 走 Letter 分支 → **A4 永远不出现在 iOS 面板里**。

Debian 的逃生口 `/etc/papersize`（libpaper）在本镜像也**失效**：源码编译时没传 `--enable-libpaper`，`HAVE_LIBPAPER` 未定义，那段分支被编译掉了。

所以真正的修法只有一条：cupsd.conf 里写 `ReadyPaperSizes A4,A3,A5,A6,EnvDL`。⚠️ 值必须是 **PPD 尺寸名**（`A4`），不是 PWG 名（`iso_a4_210x297mm`）。

好消息：**不需要手工清 `var/cache/*.data`**。PPD 缓存的有效性判据包含 `ConfigurationFile`（即 cupsd.conf）的 mtime，改配置就会让缓存失效并重新解析 PPD。

## ⚠️ `restore-drivers` 现在会跑 `dpkg -i`

包级恢复放在 entrypoint **第一步**是有意的，而且比放后面更好：此时 cupsd 还没起来，厂商 postinst 里的 `invoke-rc.d cups restart`（都带 `|| true`）是无害 no-op；等 cupsd 真正启动时 PPD/filter 已经就位，不需要二次 reload。

但它跑在容器启动的关键路径上，所以有四条硬约束：

| 措施 | 不做会怎样 |
| --- | --- |
| `DEBIAN_FRONTEND=noninteractive` + `dpkg -i --force-confold` | conffile 冲突让 dpkg **交互式等输入** → 容器永久卡住起不来，比崩掉更糟 |
| `timeout 600` 包一层 | 驱动恢复是尽力而为，绝不允许无限阻塞启动 |
| 临时 `policy-rc.d`（`exit 101`，仅当原本不存在时接管，结束后删） | 某些厂商 postinst 会 `service cups start`，那会在 watchdog 之外再起一个 cupsd 抢 631 端口 → 重启风暴 |
| 失败梯度 `dpkg -i` → `--force-depends` → `dpkg --configure -a --force-depends` | Canon 的 `cups-bsd`/`libgtk-3-0` 依赖在 trixie 永远满足不了，不降级就装不上；而 `--force-depends` 会解包**并 configure**，Konica 那个靠 postinst 现建的 filter 符号链接就指望这一步 |

> 🚫 **永不在 restore 里跑 `apt-get -f install`**：entrypoint 第一步不保证有网络、镜像的 `/var/lib/apt/lists` 通常是空的，而且 apt 修依赖时会选择**删掉**装不上的厂商包（`install-canon-ufr2.sh` 的注释里记录过这个实际表现）—— 比不修更糟。

## 旧版容器的 cupsd watchdog

bash 的 `wait` 只能等待**当前 shell 自己的子进程**。老实现在主 shell 里 `cupsd -f &` 拿 PID，再在 watchdog 子 shell 里 `wait $CUPSD_PID`——那个 PID 对子 shell 来说是**兄弟进程**，bash 立刻返回 **127**（not a child of this shell）而不阻塞（老代码还用 `|| true` 把这个错误吞了）。于是循环秒进下一轮 → `sleep 2` → 又 fork 一个 cupsd → 631 端口已被占用、新进程秒退 → **每 2 秒一次重启风暴，日志刷满**。

旧版在 `( while true; … ) &` 子 shell 中前台运行 `/usr/sbin/cupsd -f`。cupsd 的父进程就是该子 shell，因此可以等到它退出并读到真实的退出码。

### fast-fail 退避

`CUPSD_MIN_UPTIME=5`、`CUPSD_MAX_FAST_FAILS=5`。存活 < 5s 记一次"短命退出"，连续 5 次就打印醒目中文错误（提示大概率是 `cupsd.conf` 语法错或 631 端口被占用）并 `break` 彻底放弃重启；只要有一次存活超过 5s（说明是偶发崩溃而非配置问题）计数器清零。

独立 CUPS 容器由 Docker 重启策略处理 cupsd 退出。

## ⚠️ `restore-drivers` 必须永远 `exit 0`

`entrypoint.sh` 是 `set -e`，而 `restore-drivers` 是它的**第一步**。驱动恢复是"尽力而为"的操作：快照可能被旧版本写坏、目标路径可能被别的包占成目录、挂载可能只读。这些**都不该阻塞启动**——保留 CUPS 启动和命令行恢复入口。

所以是双层保险：`restore-drivers.sh` 本身**故意不用 `set -e`**（只 `set -uo pipefail`），逐文件记账、结尾汇总 `total_errors` / `total_skipped` 并打印"驱动恢复不完整，但不阻塞容器启动；可在 CUPS 容器中用 `driver-remove` 和 `driver-install` 重装该驱动"，最后**无条件 `exit 0`**；`entrypoint.sh` 那一行再补一层 `|| echo "[entrypoint] WARN: restore-drivers 部分失败，继续启动"` 兜底，防它因意外信号/非零退出把 `set -e` 的 entrypoint 带崩。
