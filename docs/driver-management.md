# 打印机驱动

AIO 和分体部署均可通过管理员网页或 CUPS 容器命令管理驱动。使用外部 CUPS 时，在打印服务器上安装驱动。支持 IPP Everywhere 的设备可先尝试免驱打印。

在 AIO 或分体部署中，管理员可以在「管理 → 驱动 → 添加 Windows 共享打印机」测试 SMB 连接、选择驱动并添加队列。见 [Windows 共享打印机教程](windows-shared-printer.md)。

## 安装与卸载

列出可用驱动，将 `canon-ufr2` 换成匹配的驱动名。安装后在 CUPS 管理页添加队列并试打。

```sh
docker compose exec cups driver-list
docker compose exec cups driver-install canon-ufr2
docker compose exec cups driver-list --installed
```

卸载前先确认没有队列依赖该驱动，再运行 `docker compose exec cups driver-remove canon-ufr2`。

## 持久化

默认挂载 `.drivers` 到 `/opt/cups-drivers/data`。重建容器时保留该目录和 `.etc`。启动时 `restore-drivers` 按以下顺序恢复每个驱动。

1. 按 `packages.txt` 用 `dpkg -i` 安装 `packages/` 中归档的 `.deb`。
2. 按 `manifest.txt` 恢复源码编译文件、固件、PPD 和符号链接。

## 网页管理

AIO 自带 CUPS Agent。分体 Compose 在两个服务中设置 `CUPS_AGENT=1`，升级时需同步更新两个镜像和 Compose 文件。Web 校验管理员权限后，通过 `/run/cups-agent/agent.sock` 将驱动请求转发到 CUPS 容器。访问此套接字可用 root 权限安装软件包，请勿将专用卷共享给其他服务。外接 CUPS 时保持 Agent 关闭，在打印服务器上安装驱动。

管理员可上传 `.ppd` 或 `.deb`，请求上限为 64 MiB。安装 `.deb` 会运行包内脚本，只使用可信来源。

安装、卸载和一键设置共用一个异步任务。查看实时日志，任务完成后再提交下一项。一键设置需要匹配的 PPD 或 `everywhere`。

## 单文件部署

单文件二进制（release 产物）不包含驱动安装脚本，也不包含 `driver-install` / `driver-remove` 命令，它们只随容器镜像分发。`/api/admin/drivers` 随列表一起返回 `capabilities`，网页按能力渲染整块区域，而不是逐行禁用按钮：

- `install` 为 `false`：不显示驱动表格，改为一条说明和两条出路。
- `uploadDeb` 为 `false`：上传控件只接受 `.ppd`。安装 `.deb` 会以 root 在宿主机执行包内脚本，默认关闭；确实需要时设 `CUPS_DRIVER_HOST_INSTALL=1` 放行，接口会返回一条警告，说明该包不受驱动快照管理。
- `cupsClient` 为 `false`（本机缺少 `lpinfo` 或 `lpadmin`）：检测卡片给出提示。`detect` 只看 `lpinfo`，两者分开判断：缺 `lpinfo` 时检测与 PPD 候选接口返回 503，缺 `lpadmin` 时建队列接口返回 503。

两条出路：

1. 改用容器镜像部署（`docker-compose.yml`），得到完整的一键安装、卸载与 `.deb` 归档恢复。
2. 单文件 Web 连接容器里的 CUPS Agent：release 提供 `cups-web-agent-<suffix>`（`-tags cups_agent,minimal_fonts`，仅 Linux）。在带 CUPS 与驱动脚本的容器里启动它，Web 侧设置 `CUPS_AGENT=1` 和 `CUPS_WEB_DEPLOYMENT=docker-web`，并让两侧的 `CUPS_AGENT_SOCKET` 指向同一个 socket。socket 默认 `0600`，跨用户访问时用 `CUPS_AGENT_SOCKET_MODE` 放宽——能访问该 socket 的进程等同于拥有 root 级驱动管理能力。socket 所在目录对 other 不得有写或执行权限（group 共享可用 `0750` 目录 + `0660` socket），否则 agent 拒绝启动——目录权限同时挡住了抢注同名 socket 与权限收紧前的连接窗口。agent 的 `/v1/capabilities` 仍上报 `protocol: 1`（旧 Web 只接受 1，升版会让「旧 Web + 新 agent」掉能力），驱动页能力由 agent 侧的 `/api/admin/drivers` 直接给出。

## 驱动脚本约定

- 用 `dpkg --print-architecture` 探测架构。安装成功返回 `0`，架构不支持返回 `3`。
- 安装、卸载和恢复都要检查路径白名单和镜像包归属，保护镜像自带的 CUPS 文件。处理符号链接时保留链接本身。
- 编译脚本只注册一次 `EXIT` 清理。`capture-debs` 和 `restore-drivers` 记录错误并返回 `0`，避免中断 apt 或阻止 CUPS 启动。
- 驱动可以在 `scripts/driver/remove-<name>.sh` 放卸载兜底钩子。`driver-remove` 在 purge 包并按 `manifest.txt` 删除之后调用它，钩子失败只告警，不影响卸载结果。

## 驱动包下载与校验

从 GitHub 下载资产的脚本（驱动安装脚本 `scripts/driver/install-*.sh`，以及镜像构建期编译 CUPS 的 `scripts/build/install-cups.sh`）统一 source `scripts/driver/github-download.sh`，用 `github_download <url> <目标文件> <sha256>` 代替裸 `curl` / `wget`：

- 候选地址按 `GITHUB_PROXY` → 内置公共镜像 → GitHub 上游的顺序尝试，每个地址只试一次，低速或失败立刻换下一个。厂商 CDN（Canon UFR II、foo2zjs 固件源等）不加镜像前缀。镜像清单集中在 `scripts/driver/github-download.sh` 的 `GITHUB_MIRROR_PREFIXES` 与 `cmd/server/github_mirror.go` 的 `githubMirrorPrefixes`，新增或下线镜像要同时改这两处，`cmd/server/github_mirror_test.go` 会校验两边一致。
- **SHA-256 是必填参数**：镜像站不是我们的基础设施，而下载物会被 `dpkg -i` 安装或被 `gcc` 编译后以 root 执行。哈希不匹配就换下一个地址，全部失败则脚本非零退出，不会留下半截文件。
- 升级驱动版本时必须同步更新脚本配置段的 SHA-256 常量，否则安装会直接失败。第三方仓库的源码（`Canon-LBP2900B`、`foo2zjs`）已固定到具体 commit，避免上游分支漂移导致哈希失效。
- `GITHUB_PROXY` 形如 `https://mirror.example.com`（拼在原始地址之前），设为 `off` / `direct` / `none` 时只走 GitHub 上游。容器部署时写进 `.env`，`driver-install` 会把它透传给安装脚本；镜像构建期用 `docker build --build-arg GITHUB_PROXY=https://mirror.example.com` 传入，不传则用内置公共镜像。

## 京瓷 ECOSYS M1025d：`kyocera-m1025d`

`kyocera-m1025d` 给 USB 直连的京瓷 GDI 一体机（ECOSYS M1025d、FS-1025MFP GDI 系列，USB ID `0482:06ce`）一次装齐打印与扫描，只支持 amd64。

```sh
docker compose exec cups driver-install kyocera-m1025d
docker compose exec cups lpinfo -m | grep -i kyocera   # 打印 PPD
docker compose exec cups scanimage -L                  # 扫描设备
```

安装内容：

- 打印：`Kyocera_FS-1025MFPGDI.ppd` 装到 `/usr/share/cups/model/Kyocera/`，`rastertokpsl` filter 装到 `/usr/lib/cups/filter/`（PPD 的 `*cupsFilter` 写的是这个绝对路径）。
- 扫描：京瓷官方 SANE 包，提供 `kyocera.conf`、`libkm*`、udev 权限规则与 `/usr/local/kyocera/scanner` 私有库。

脚本会先重打包官方 deb 再安装，原因有两个：

- 官方包自带的 `libsane-kyocera.so.1.3.1` 在设备接入时 `scanimage -L` 直接段错误（rc=139），只有另一份同版本构建可用。脚本会替换 `/usr/lib/sane` 与 multiarch 两处的后端。
- 官方 postinst 直接改 `/etc/sane.d/dll.conf`，而该文件属于镜像自带包 `libsane-common`，不会进驱动快照，容器重建后扫描仪就消失了。脚本改为在包内自带 `/etc/sane.d/dll.d/kyocera` 片段，并删掉 postinst 里改 `dll.conf` 的行。

已知限制，都属于厂商产物自身的缺陷：

- `scanimage -A` 会让后端段错误，cups-web 的扫描参数探测不可用。
- 后端不接受 `--source`，来源由默认值决定（这类机型只有平板稿台）。
- 分辨率只支持 200/300/400/600，传 150 会被取整到 200。
- `cupstestppd` 会报 8 条 `*UIConstraints` 引用了 PPD 里不存在的 `*InputSlot`。CUPS 运行时会忽略无效约束，不影响打印；PPD 文件头的 MIT 条款要求内容不得改动，所以不做修补。

持久化是 hybrid：SANE 包走包级归档（`/etc/sane.d` 与 `/usr/local/kyocera` 都在文件级白名单外），PPD 与 filter 走文件级快照。官方 postinst 还会往 multiarch 目录写一批不归 dpkg 管的库，卸载时由 `remove-kyocera-m1025d.sh` 钩子兜底清理。
