# 飞牛 fnOS 安装

在飞牛应用中心手动安装所需的 FPK。提供**一体包（AIO）**和**拆分包（Web + CUPS）**两种形态，均可离线使用，无需 Docker。AIO 单包包含 Web、CUPS、内置驱动、USB 打印和扫描；拆分包适合复用已有 CUPS，或分别启停、升级 Web 与打印服务。同一台设备选择一种形态安装即可。

| 设备架构 | 一体包（AIO） | Web 应用 | CUPS 打印服务 |
| --- | --- | --- | --- |
| Intel / AMD 64 位 | `cups-web-fnos-aio-amd64.fpk` | `cups-web-fnos-web-amd64.fpk` | `cups-web-fnos-cups-amd64.fpk` |
| ARM64 | `cups-web-fnos-aio-arm64.fpk` | `cups-web-fnos-web-arm64.fpk` | `cups-web-fnos-cups-arm64.fpk` |

## 安装与升级

1. 从 [GitHub Releases](https://github.com/hanxi/cups-web/releases) 下载对应架构的 FPK。使用同一发布的 `cups-web-fnos-checksums.txt` 核对 SHA-256。
2. **推荐安装 AIO 一体包**：在「应用中心 → 手动安装」选择 `cups-web-fnos-aio-<架构>.fpk`，设置 `admin` 密码、Web 端口（默认 `1180`）和是否开启「局域网 IPP 和 AirPrint」。安装完成后从飞牛桌面打开 CUPS Web，即可使用文档处理、预览、打印、定时任务、打印队列、内置驱动、USB 打印和扫描。AIO 使用包内自带的 PPD 驱动，也可以在驱动页上传自定义 PPD。
3. 使用拆分包时：
   - 已有 CUPS：只需安装 Web FPK，填写已有服务的 TCP 地址或 NAS 上的 Unix Socket 绝对路径。选择 Socket 时，Web 应用用户需要有访问权限。
   - 需要在飞牛上运行 CUPS：先在「应用中心 → 手动安装」安装并启动 CUPS FPK，再安装 Web FPK。CUPS 默认监听 `127.0.0.1:631`，Web 的 CUPS 地址填 `localhost:631`。若 631 已被占用，可使用已有服务，或为新 CUPS 设置其他端口，并在 Web 中填写同一个端口。
   - 安装 Web FPK 时设定 `admin` 密码和 Web 端口（默认 `1181`）。两包分别保留各自的数据。
4. 升级时安装相同类型和架构的新 FPK（AIO 对 AIO、Web 对 Web、CUPS 对 CUPS）。卸载前备份应用的 `var` 目录。

AIO 的「局域网 IPP 和 AirPrint」默认关闭；开启后 CUPS 监听 TCP `631`。若 `631` 已被其他服务占用，应用会给出提示并保留本机 Web 打印，局域网共享保持关闭。拆分版本的 Web 页面目前没有本机驱动管理和扫描入口；需要本机驱动管理或扫描时请使用 AIO 包。

## 管理打印队列与局域网共享

通过飞牛 SSH 以管理员身份打开包内 CUPS 命令行。以下路径使用 CUPS FPK 在飞牛的 `tmp` 目录；AIO 包把路径中的 `cups-web-cups` 换成 `cups-web-aio`，替换示例中的卷号。

```bash
sudo -i
read -r pid _ < /vol1/@apptemp/cups-web-cups/service/pid
nsenter --target "$pid" --mount --root --wd -- /bin/bash
export PATH=/usr/sbin:/usr/bin:/sbin:/bin CUPS_SERVER=/run/cups/cups.sock
lpinfo -v
lpinfo -m
lpstat -p
```

从 `lpinfo` 结果中选取设备 URI 和相应型号，使用 `lpadmin -p <队列名> -E -v <设备URI> -m <型号>` 建队列。支持 IPP Everywhere 的打印机可使用 `-m everywhere`。

在 AIO 或 CUPS FPK 的应用设置中开启「局域网 IPP 和 AirPrint」，再在包内执行 `lpadmin -p <队列名> -o printer-is-shared=true` 共享指定队列。新队列默认关闭共享。其他设备可通过 `ipp://<NAS 地址>:<IPP 端口>/printers/<队列名>` 添加队列；拆分 CUPS 包的 IPP 端口为安装时设置的端口，AIO 包为 `631`。AirPrint 还需要局域网 UDP 5353 组播，CUPS 优先复用飞牛已有的 Avahi。发现失败时可通过 IPP 地址直连。

## 从旧的飞牛集成包迁移

旧集成包与 AIO 包使用相同的应用 ID（`cups-web-aio`）和 `var` 数据目录结构，旧用户可以直接安装新的 AIO FPK 升级，原有数据库、上传文件、扫描文件和 CUPS 队列配置会保留。升级前建议停止应用并备份 `var` 目录，升级后核对队列名称和历史记录。

如果要改为拆分包，或从拆分包改回 AIO，两个形态使用不同的应用 ID。先停止并备份原应用；新包装好后停止它们。迁移到拆分包时，将旧包的 `database`、`uploads`、`scans` 和 `home` 恢复至 Web 包的 `var` 下，并使用新 Web 包应用账户的 UID/GID；将旧包的 `cups` 和 `ppds` 恢复至 CUPS 包的 `var` 下，保留原文件权限，不迁移待打印的队列文件。先启动 CUPS，再启动 Web，核对队列名称和历史记录。使用自定义端口时，检查定时任务和打印预置引用的队列。AIO 与拆分包不要同时启动，以免争用 `631` 等端口。

## 构建与验证

构建机需要 Docker Buildx、Python 3、ImageMagick 和 curl。以下命令为 amd64 生成三个包，依次对应 Dockerfile 的 `aio-runtime`、`cups-runtime` 和 `web-runtime`。ARM64 将 `linux/amd64`、`--arch amd64` 和文件名中的架构改为 `arm64`。打包脚本校验固定版本的 `fnpack`。安装时需预留运行目录的解包空间。

```bash
for variant in aio cups web; do
  docker buildx build --platform linux/amd64 --target "${variant}-runtime" \
    --build-arg VERSION=v0.2.34 --output "type=tar,dest=/path/to/work/${variant}.tar" .
  python3 integrations/fnos/build.py --variant "$variant" --arch amd64 --version 0.2.34 \
    --runtime "/path/to/work/${variant}.tar" --output bin/fnos
  python3 integrations/fnos/smoke.py "bin/fnos/cups-web-fnos-${variant}-amd64.fpk" \
    --variant "$variant" --arch amd64 --version 0.2.34
done
```

AIO 包基于 `aio-runtime`，同时包含纯 Go 文档处理的 Web 服务、CUPS 打印栈、内置 PPD 驱动、扫描工具和 SMB 后端，不包含 LibreOffice、Java 或 OFD JAR。Web FPK 使用纯 Go 文档处理，不包含 CUPS、LibreOffice、Java、OFD JAR 或 Ghostscript。CUPS FPK 保留部分打印过滤器所需的 Ghostscript。

`smoke.py` 检查运行归档和生命周期脚本，并直接执行包内配置校验钩子，覆盖默认端口、无效端口、AIO 的共享开关校验和 Web 的 Unix Socket 配置。发布工作流还以 root 权限运行 `--check-upgrade`，先用损坏归档验证升级失败且不会留下就绪标记，再用实际打包的归档重试，核对 Web 数据库或 CUPS 队列配置路径下的测试数据得到保留。本地可在与 FPK 相同架构的 Linux 上用 `sudo` 和同一参数执行此项检查。

真机验收适用于两种架构的 fnOS 1.2.1200 或更高版本，覆盖离线安装、AIO 与拆分包的启停和升级、Web 提交打印、USB 打印机、局域网 IPP、AirPrint、A4 纸型以及 AIO 扫描。

当前构建使用 `fnpack build --nosign`。打包工具将产物标为本地调试包。SHA-256 用于校验文件完整性，发布前仍需在目标 fnOS 版本上确认安装及签名要求。
