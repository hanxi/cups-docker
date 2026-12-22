# 🖨️ CUPS Web — 网页打印管理

简体中文 · [English](README.en.md)

[项目网站与文档](https://hanxi.cc/cups-web/)

<div align="center">
<a href="https://hellogithub.com/repository/hanxi/cups-web" target="_blank"><img src="https://api.hellogithub.com/v1/widgets/recommend.svg?rid=259cb1468877433fadafbfc58b036035&claim_uid=U10yCFx7o8gwndN&theme=small" alt="Featured｜HelloGitHub" /></a>

[![GitHub Release](https://img.shields.io/github/v/release/hanxi/cups-web?style=flat-square&logo=github&color=blue)](https://github.com/hanxi/cups-web/releases)
[![Docker Pulls](https://img.shields.io/docker/pulls/hanxi/cups-web?style=flat-square&logo=docker)](https://hub.docker.com/r/hanxi/cups-web)
[![Docker Image Size](https://img.shields.io/docker/image-size/hanxi/cups-web/latest-web?style=flat-square&logo=docker&color=066da5)](https://hub.docker.com/r/hanxi/cups-web)
[![GitHub Stars](https://img.shields.io/github/stars/hanxi/cups-web?style=flat-square&logo=github)](https://github.com/hanxi/cups-web/stargazers)
[![GitHub Forks](https://img.shields.io/github/forks/hanxi/cups-web?style=flat-square&logo=github)](https://github.com/hanxi/cups-web/network/members)
[![GitHub Issues](https://img.shields.io/github/issues/hanxi/cups-web?style=flat-square&logo=github)](https://github.com/hanxi/cups-web/issues)
[![GitHub Last Commit](https://img.shields.io/github/last-commit/hanxi/cups-web?style=flat-square&logo=github)](https://github.com/hanxi/cups-web/commits)
[![GitHub Downloads](https://img.shields.io/github/downloads/hanxi/cups-web/total?style=flat-square&logo=github&color=success)](https://github.com/hanxi/cups-web/releases)
[![License](https://img.shields.io/github/license/hanxi/cups-web?style=flat-square&color=blue)](LICENSE)

[![Go Version](https://img.shields.io/github/go-mod/go-version/hanxi/cups-web?style=flat-square&logo=go)](https://golang.org)
[![Vue 3](https://img.shields.io/badge/Vue-3.5-4FC08D?style=flat-square&logo=vue.js)](https://vuejs.org)
[![Vite](https://img.shields.io/badge/Vite-7-646CFF?style=flat-square&logo=vite)](https://vitejs.dev)
[![Nuxt UI](https://img.shields.io/badge/Nuxt%20UI-v4-00DC82?style=flat-square&logo=nuxt.js)](https://ui.nuxt.com)
[![Tailwind CSS](https://img.shields.io/badge/Tailwind-v4-38B2AC?style=flat-square&logo=tailwind-css)](https://tailwindcss.com)
[![CUPS](https://img.shields.io/badge/CUPS-IPP-orange?style=flat-square)](https://www.cups.org)
[![SQLite](https://img.shields.io/badge/SQLite-WAL-003B57?style=flat-square&logo=sqlite)](https://www.sqlite.org)

🏠 [GitHub](https://github.com/hanxi/cups-web) • 🐳 [Docker Hub](https://hub.docker.com/r/hanxi/cups-web) • 📖 [开发文档](docs/conventions.md) • [版本日志](CHANGELOG.md) • 💬 [微信群](https://github.com/hanxi/cups-web/issues/36) • 💰 [赞赏支持](https://afdian.com/a/imhanxi)

</div>

基于 CUPS 的网页版打印管理工具。通过浏览器上传文件、远程提交打印任务，支持多用户管理与打印记录追踪，适合家庭和小型办公室使用。

## 📸 界面预览

<div align="center">
<table>
  <tr>
    <td align="center"><a href="docs/screenshots/print-desktop.png"><img src="docs/screenshots/print-preview-desktop.png" width="400" alt="打印设置与 PDF 预览"></a><br/><b>打印设置与 PDF 预览</b></td>
    <td align="center"><a href="docs/screenshots/scheduled-desktop.png"><img src="docs/screenshots/scheduled-desktop.png" width="400" alt="照片定时打印队列"></a><br/><b>照片定时打印队列</b></td>
  </tr>
  <tr>
    <td align="center"><a href="docs/screenshots/scan-desktop.png"><img src="docs/screenshots/scan-desktop.png" width="400" alt="扫描设置与扫描记录"></a><br/><b>扫描设置与扫描记录</b></td>
    <td align="center"><a href="docs/screenshots/drivers-desktop.png"><img src="docs/screenshots/drivers-desktop.png" width="400" alt="打印机驱动管理"></a><br/><b>打印机驱动管理</b></td>
  </tr>
</table>
</div>

[查看全部页面的桌面、平板和手机截图](docs/screenshots/README.md)

## ✨ 功能特性

### 打印能力

- **多格式支持**：PDF、图片（JPG/PNG/GIF/HEIC）、Office 文档（doc/docx/xls/xlsx/ppt/pptx）、OFD、纯文本
- **自动转换**：浏览器优先用 Go/WASM 将 Office、OFD、文本和图片生成预览及打印 PDF；API 与定时任务使用 Go 服务端转换
- **多图片合并打印**：一次选择多张图片自动合并为一份 PDF
- **打印选项**：份数、单双面、彩色/黑白、纸张大小（含驱动支持的无边距规格）、介质类型、打印质量、页面方向、页码范围、缩放、镜像打印
- **实时预览**：支持 PDF 预览、纸张方向的可视化预览、页数估算
- **记住设置与打印预置**（[Issue #128](https://github.com/hanxi/cups-web/issues/128)）：标准打印成功后，浏览器记住本次参数（不含水印文字和页码范围）。「打印设置 → 预置」可保存、套用、重命名、覆盖或删除个人预置，登录账号可跨设备使用。管理员可在「管理预置」中将星标对应的预置设为全站默认，所有用户（包括访客）打开标准打印页时优先套用该预置。打开页面时若无全站默认，则恢复浏览器上次的设置。「恢复默认设置」套用全站默认，未设置时回到出厂默认。 [Issue #141](https://github.com/hanxi/cups-web/issues/141)
- **照片定时队列**：在「定时 → 新建定时任务」选择「照片按顺序打印」，批量上传 JPG / PNG / GIF，拖动或用箭头排序，共用打印参数；每天、每周或每月按设定张数提交下一批（1–100 张，默认 1 张），全部提交后结束，也可循环打印。页面显示进度、下一张和最近执行，支持暂停、恢复及提前打印下一批。
- **Bing 每日背景图**：在「定时 → 新建定时任务」选择「Bing 每日背景图」，预览中国区 Bing 当日图片，可设置一次性、每天、每周或每月打印一张。服务端在执行时获取当天的图，需要能访问 `cn.bing.com`。「立即执行」会额外打印一张，原计划照常执行。取图失败时，本次执行会记录失败原因，周期任务继续等待下次计划。

定时任务按服务器本地时区执行，开始日期也按该时区解释。每张成功提交后保存进度；批次中途失败会停止，已成功的照片不会重复提交，下一次从失败照片继续。宕机期间错过时间不会消耗照片；「打印下一批」会提前执行下一次计划，暂停中的任务仍保持暂停。照片与进度保存在现有数据库和上传目录中，容器重启可保留；任务删除时同时清理原图和缩略图。进度表示 CUPS 已接受任务，不表示已经出纸。如果提交过程中服务中断或返回结果不确定，队列保持暂停并显示「结果待确认」，核实打印机后再恢复。

打印页面、重打弹窗和定时任务均会读取目标队列的驱动选项，可用「刷新选项」重新获取。无边距只在驱动或 IPP 明确提供对应规格时显示；图片转 PDF 时会去掉应用额外添加的边距，照片比例与纸张不同时仍可能留白，可先裁剪照片。驱动选项读取失败时显示原因并保留已有选择。接口和兼容约定见 [打印机选项文档](docs/printer-options.md)。

### 扫描能力（[Issue #111](https://github.com/hanxi/cups-web/issues/111)）

扫描需要在本机运行完整版服务，安装 `scanimage` 和对应的 SANE 后端。分体式 Docker 的 Web 容器和飞牛独立 Web FPK 均不提供本地扫描与驱动管理入口。

- **多页 PDF** 支持最多 50 页。平板扫描时可以逐页预览、重扫当前页、继续换纸、取消或完成合成。自动送稿器按设备后端能力连续采集。
- **输出格式** 支持 PNG、JPEG 和 PDF。设备后端支持时可以直接输出 PDF。手动逐页确认或后端不能直接输出 PDF 时，Go 按页序和所选分辨率合成扫描图像。
- **可选参数**：模式（Color / Gray / Lineart）、分辨率（75–600 dpi）、来源（Flatbed / ADF，按设备实际能力显示）
- **异步任务与实时日志** 每 1.5 秒更新进度。每次换纸最多等待 15 分钟，整个任务的超时按页数计算，最长 30 分钟。
- **历史记录持久化**：扫描件默认存到 `SCAN_DIR`，元数据落 `scan_records` 表，普通用户只看得到自己的记录，管理员可看全站
- **设备可用性探测**：`scanimage -L` 会同时列出 `hpaio:` 与 `hpljm1005:` / `escl:` 等多个后端，但 `hpaio:` 在部分 HP 一体机（如 M1005）上打开就报 SANE `Error during device I/O`。选中设备后前端会异步调 `/api/scan/devices/probe` 探测一次；打不开时给出红字提示，请换 `hpljm1005:` / `escl:` 等零配置后端再试
- **设备发现缓存**：`scanimage -L` 需约 17 秒（多个 SANE 后端串行发现累加），结果按 `SCAN_DEVICES_CACHE_TTL`（默认 `60s`）缓存，避免频繁切页重复等待。设备固定时可调大（如 `24h`）；插拔或更换扫描仪后点页面上的「刷新」，前端会带 `?force=1` 强制重新枚举。

HP LaserJet Professional M1136 MFP 等机型通过 HPAIO 扫描时需要 HP HPLIP 插件。在提供本机驱动管理的部署中，以管理员身份打开「驱动管理 → HP HPLIP 插件 → 安装」，阅读 HP 许可后选择「接受并安装」。首次安装会联网下载并校验与容器内 HPLIP 版本匹配的插件。安装程序保留与当前版本及架构匹配的插件。升级导致 HPLIP 版本变化时，在驱动管理中安装匹配的新版本。 [Issue #136](https://github.com/hanxi/cups-web/issues/136)

> ⚠️ **不用 hplip 自带的 `hp-scan`**：容器里 HPLIP daemon 与 dbus 依赖不稳定，即便补启 `dbus-daemon --system --fork` 仍报 `SANE: Error during device I/O (code=9)`。改走标准 SANE 栈的 `scanimage` 子进程，同宿主同硬件（如 HP LaserJet M1005 MFP）已验证可用。
>

### 原生中文打印与字体管理

针对党政公文（仿宋_GB2312、方正小标宋、方正黑体、方正楷体等）及商业文档在打印转换时常因缺少字体导致断行错位、排版走样的痛点，提供完整的原生字体支持与预检机制：

- **外部字体挂载与热刷新**：支持将宿主机中文字体目录挂载至容器 `/data/fonts`（默认对应 `./.data/fonts`）。容器启动时自动同步字体并刷新 fontconfig 缓存；运行期间在 Web 界面点击「刷新字体缓存」即可热加载生效，无需重启容器。
- **Web 可视化字体管理**：管理员登录后可直接访问导航栏「字体」（或 `/#/fonts`）。支持上传 `.ttf`、`.ttc`、`.otf` 格式字体，自动解析 SFNT 二进制 Name 表提取真实字体名、字重及 TTC 子字体集合（即使上传的文件被命名为 `1.ttf`，也能准确识别并展示为 `Arial`），支持按名称快速搜索与安全删除。
- **DOCX 字体选择**。服务端先匹配上传的 TrueType 字体，再查找系统字体。浏览器可选用本机字体文件，也可在管理员开启 `DOCX_SHARE_UPLOADED_FONTS=true` 后使用共享的上传字体。系统字体不会自动分发到浏览器。
- **中文兜底字体**。原生转换依次查找上传目录和系统目录中的常用中文常规字体，最后使用覆盖 9,566 个字符的 Noto Sans SC 子集（SIL OFL 1.1）。繁体字和生僻字可能需要另装字体。设置 `PRINT_FONT_PATH` 为服务器或容器内的 TrueType 字体绝对路径，可指定原生转换的系统兜底字体。修改后重启生效，文件无效时回退到内置字体。
- **未安装字体预检阻断（Preflight）**：在对 `.docx` 或未内嵌字体的 `.pdf` 执行打印转换前，系统自动提取所需字体并比对系统字库。若检测到字体缺失且未启用替换，接口返回 `422` 并在前端弹出缺失字体警告框，提供「取消」「本次允许替换」与「始终允许替换」选项，杜绝静默打出格式错误的废纸。

### 打印机驱动

独立 CUPS 镜像预装了 Debian `printer-driver-all` 等通用驱动包，覆盖大部分常见打印机。对于特定品牌打印机，提供**按需手动安装**的驱动脚本和 Web 管理界面：

**预装通用驱动**（开箱即用）：

- `printer-driver-all`：Debian 维护的驱动 meta 包，包含 splix、c2050、m2300w、ptouch 等
- `printer-driver-cups-pdf`：虚拟 PDF 打印机
- `printer-driver-escpr`：Epson ESC/P-R 标准款（大部分 Epson 喷墨老机型）
- `printer-driver-foo2zjs`：ZjStream / Hiperc / OAKT 协议（部分 HP / Konica / Minolta 老款激光机）
- `printer-driver-brlaser`：Brother 老款激光机
- `foomatic-db-compressed-ppds` + `openprinting-ppds`：海量 PPD 库
- `hplip` + `hpijs-ppds` + `hp-ppd`：HP 全系打印套件
- `ipp-usb` + CUPS 内置 driverless：IPP Everywhere / AirPrint / Mopria 自动识别

**可选厂商驱动**（通过 Web 界面或命令行按需安装，安装后自动持久化）：

| 驱动 | 命令名 | 架构 | 适用机型 |
| --- | --- | --- | --- |
| Canon UFR II | `canon-ufr2` | amd64 / arm64 | i-SENSYS LBP/MF、imageCLASS、imageRUNNER 等 |
| Canon CAPT | `canon-capt` | 全架构 🔧 | LBP2900 / LBP2900B |
| HP LaserJet 1020 固件 | `hp-laserjet1020` | 全架构 | HP LaserJet 1020 / 1020 Plus |
| HP foo2zjs 固件 | `foo2zjs-firmware` | 全架构 🔧 | HP LaserJet 1000/1005/1018/P1005/P1006/P1505 |
| Epson ESC/P-R 2 | `escpr2` | amd64 / armhf / arm64 | ET-18100, L8050, L8160, WF-7840 等 |
| Epson 国行驱动 | `epson-cn` | 仅 amd64 | L380, L455 等国行机型 |
| Konica Minolta bizhub | `konica-bizhub` | amd64 / arm64 | bizhub 3000MF |
| Sharp PostScript | `sharp` | 全架构 | MX-C2622R 等 PostScript 打印机 |
| Gutenprint | `gutenprint` | amd64 / arm64 | 大量 Epson/Canon/HP 老机型 |

> 🔧 = 需要在容器内现场编译，耗时较长（几分钟到十几分钟，ARM 小主机更慢）。其他驱动是下载 + 解包安装，通常几十秒内完成。
>
> Epson ESC/P-R 2 在 amd64 / armhf 上直接安装预编译包，在 **arm64 上会回退到源码编译**，也需要几分钟。
>
> 「架构」列就是实际的硬限制：厂商没有提供对应架构的二进制时，Web 界面会把该驱动的「安装」按钮**禁用**并提示原因，不会让你点一个必然失败的按钮。

### 驱动管理（Web 界面）

驱动管理页面**仅管理员可见**（登录后导航栏的「驱动」入口）：

- **自动检测**：扫描 USB / 网络打印机，自动匹配推荐驱动
- **一键安装**：检测到打印机后一键安装驱动，并自动 `lpadmin` 添加到 CUPS（默认纸张设为 A4）
- **驱动列表**：查看所有可用驱动的安装状态、安装时间与支持架构，一键安装 / 卸载
- **上传自定义驱动**：支持上传 PPD 文件（`.ppd`）或 Debian 包（`.deb`），仅这两种扩展名
- **驱动持久化**：安装的驱动文件自动快照到 `.drivers` 持久卷，容器重建后自动恢复

#### 安装过程是异步的，请耐心等待

点击「安装」后接口会**立刻返回**，真正的安装在后台执行，页面上会出现一个进度卡片，每 2 秒刷新一次并**实时展示编译 / 安装日志**：

- 需要编译的驱动（Canon CAPT、HP foo2zjs 固件、arm64 上的 Epson ESC/P-R 2）可能要**几分钟到十几分钟**，页面一直显示滚动日志是正常的，**不是卡住了**
- 这期间请**不要刷新页面、不要重复点击**。刷新虽然不会中断后台安装，但页面上的实时日志会丢失，只能改用 `docker compose logs -f cups` 观察
- 后台任务的硬超时是 30 分钟，页面等待上限 35 分钟

#### 同一时刻只能跑一个驱动任务

apt / dpkg 本身持有全局锁，并发安装只会互相失败。因此后端限制**同时只允许一个驱动任务**（安装 / 卸载 / 一键安装并添加），任务进行中再发起第二个会被直接拒绝，并提示「已有驱动任务正在执行，请等待其完成后重试」；有任务在跑时上传 `.deb` 也会被同样拒绝。

#### `.ppd` 与 `.deb` 都会自动恢复

| 上传类型 | 容器重启后 |
| --- | --- |
| `.ppd` | ✅ 自动恢复（文件被快照到 `.drivers`，启动时还原到 `/usr/share/cups/model/custom`） |
| `.deb` | ✅ 自动重新安装（原件归档到 `.drivers/custom-deb/packages/`，启动时用 `dpkg -i` 装回来） |

`.deb` 的真正安装动作发生在包内的安装脚本里，光把文件拷回来并不能让驱动生效 —— 所以它走的是"归档整个包、重启时重新安装一遍"的路子，而不是逐个文件还原。重复安装是安全的：已经装上且版本不更旧的包会被跳过。

> 💡 如果某个上传的 `.deb` 始终装不上，它会在每次容器启动时重试一遍（日志里能看到告警）。想彻底移除它，删掉宿主 `./.drivers/custom-deb/packages/` 下对应的文件即可。

> ⚠️ **上传 `.deb` 的安全风险**：安装 `.deb` 时 dpkg 会以 **root 身份执行包内的安装脚本**，等价于在容器里执行任意代码，并且会改动容器的系统状态。这是有意保留给管理员的能力，但也意味着**管理员账号密码等同于容器的 root 凭据**。请只上传来源可信的 `.deb`，并且**不要在不可信的多人环境下开放管理员账号**（普通 `user` 角色看不到也调不到驱动接口）。每次上传都会把上传者用户名写进容器日志，便于事后审计。

> ⚠️ **驱动持久化依赖 `./.drivers` 卷**：手动安装的第三方驱动全部快照在这个目录里。**删掉它（或忘记挂这个卷）= 丢失所有手动安装的驱动**，重启后需要在「驱动」页面重新装一遍。备份时别漏了它。

也可以通过命令行安装驱动（命令行是同步执行的，会一直占用终端直到结束）：

```bash
# 查看可用驱动
docker compose exec cups driver-list

# 安装驱动
docker compose exec cups driver-install canon-ufr2

# 查看已安装驱动
docker compose exec cups driver-list --installed

# 卸载驱动
docker compose exec cups driver-remove canon-ufr2
```

### 用户与权限

- **多用户系统**：支持 `admin` / `user` 两种角色
- **默认管理员**：首次启动自动创建 `admin/admin`，`admin` 账号受保护无法被删除或重命名
- **打印记录**：完整保存每次打印的文件、页数、份数、双面/彩色选项、状态等

### 管理后台

- **用户管理**：创建、编辑、删除用户；修改角色与联系信息
- **打印记录查询**：可按用户名、时间范围过滤
- **数据保留策略**：按天数自动清理过期打印记录和对应文件（每小时巡检一次）
- **字体管理**：查看系统与自定义字体真实家族名（解析 SFNT Name 表）、Web 界面上传/删除字体、一键重新加载字体缓存，并可配置是否阻断缺字文档打印

### 安全

- **Session 认证**：基于 Gorilla `securecookie`（加密 + 签名），密钥自动生成并持久化到数据库
- **CSRF 防护**：对所有非 GET/HEAD/OPTIONS 请求校验 `X-CSRF-Token`
- **密码安全**：bcrypt 加密存储

### API 密钥（[Issue #113](https://github.com/hanxi/cups-web/issues/113)）

面向第三方系统（微信 / 飞书 / 钉钉机器人、家庭自动化脚本等）直接调用打印相关 API，不再依赖浏览器 cookie / CSRF。

- **入口**：登录后顶部导航「密钥」，或直接访问 `/#/api-keys`。
- **管理**：可设备注名、有效期（永不过期 / 7 / 30 / 90 / 365 天），支持删除。明文密钥仅在创建时返回一次，请立即保存。
- **调用**：请求头带 `Authorization: Bearer <密钥>` 或 `X-API-Key: <密钥>`，无需再走登录/CSRF。密钥继承其归属用户的角色（`user` 不能访问管理接口）。
- **限制**：`guest` 访客账号禁止签发或使用密钥；API 密钥自身不能用来创建或删除其他密钥（须在浏览器 UI 上操作）。

```bash
# 列出打印机
curl -H "Authorization: Bearer cw_XXXXXXXX" https://your-host/api/printers
```

自动化脚本可以向 `POST /api/print` 上传文件并提交 `preset_name`，直接套用该账号保存的打印预置。参见[通过 API 使用打印预置](docs/print-preset-api.md)，其中包含查找预置、覆盖参数、切换打印机和批量上传照片的示例。

## 🛠️ 技术栈

- **后端**：Go 1.27.5 · Gorilla Mux · SQLite（`modernc.org/sqlite`，纯 Go 实现，无需 CGO）
- **打印协议**：[OpenPrinting/goipp](https://github.com/OpenPrinting/goipp)（IPP）
- **前端**：Vue 3 · Vite 7 · [Nuxt UI v4](https://ui.nuxt.com/) · Tailwind CSS v4 · Vue Router（hash 模式）
- **文档转换**：纯 Go [`docconvert`](https://github.com/hanxi/docconvert) 库（原生 Go 与浏览器 WASM 共用）
- **静态资源**随包预压缩。反向代理应保留浏览器的 `Accept-Encoding`，让服务端直接发送压缩的 WASM。[构建与代理说明](docs/docker-build.md#web)
- **打印服务**：[CUPS](https://www.cups.org/)（源码编译 2.4.x，覆盖 apt 版本）

## 🚀 快速开始

| 安装方式 | 适用场景 |
| --- | --- |
| [Docker Compose 分开部署 CUPS 和 Web](#docker-部署) | 在 Linux 部署两个独立服务。默认配置支持 USB 和 AirPrint；可用 Lite 覆盖文件启用浏览器文档处理。 |
| [已有 CUPS，仅部署 Web 或 Web Lite](#仅-web-镜像外部-cups) | 通过 TCP 或 Unix Socket 连接已有 CUPS。 |
| [独立二进制](#二进制部署) | 直接运行完整版 Web 程序，并连接 CUPS。 |
| [飞牛原生 FPK](#飞牛-fnos-原生安装) | 在应用中心安装 Web FPK。连接已有 CUPS，或另装 CUPS FPK。 |

### 飞牛 fnOS 原生安装

通过飞牛应用中心手动安装 Web FPK。已有 CUPS 时直接连接，在飞牛上运行打印服务时另装 CUPS FPK，以使用内置驱动、USB 打印及可选的 AirPrint。两个包均提供 amd64 和 arm64 版本。参见[飞牛安装与选包指南](docs/fnos.md)。

### 用 AI 安装

复制下面的提示词，粘贴到你的 AI 助手。

```text ai-install-prompt
请参照 CUPS Web 官方快速开始指南（https://github.com/hanxi/cups-web/blob/master/README.md#-快速开始），根据我的操作系统、打印机连接方式和现有 CUPS 配置选择部署方式，帮我安装 CUPS Web 并验证网页可以访问。
```

---

## Docker 部署

### 前置要求

- Docker 与 Docker Compose
- USB 打印机（若使用本地打印机）

### 1. 选择 Compose 文件

生产环境请从提供分体镜像的[正式版 Release](https://github.com/hanxi/cups-web/releases/latest) 下载附件 `docker-compose.yml`。其中的 CUPS 和 Web 镜像固定为同一发行版本。若最新正式版仍为一体化部署，请先沿用 [v0.2.34 的 Compose 文件](https://github.com/hanxi/cups-web/blob/v0.2.34/docker-compose.yml)，等分体镜像发布后再迁移。

以下是跟随 `master` 的**开发版**配置，默认使用 `dev-cups` 与 `dev-web`。请等 Docker 工作流成功发布两个镜像后再启动。

```bash
wget https://raw.githubusercontent.com/hanxi/cups-web/master/docker-compose.yml
```

Compose 启动两个服务。CUPS 使用宿主网络支持 AirPrint 和局域网发现。Web 通过共享 Unix Socket 连接 CUPS，默认发布宿主端口 `1180`。可用 `WEB_PORT` 调整端口。在 `.env` 设置 `CUPS_WEB_TAG` 可同时指定两个服务使用的已发布分体版本。单独指定的 `CUPS_IMAGE` 和 `WEB_IMAGE` 优先。启动前运行 `docker compose config --images` 核对版本。

若正在验收尚未发布镜像的分支，在该分支的源码目录构建并启动：

```bash
make docker-build-cups docker-build-web
CUPS_IMAGE=cups-web:cups WEB_IMAGE=cups-web:web docker compose up -d
```

#### 从旧版一体化 Docker 镜像迁移

刚创建或修改过打印队列时，请先确认旧 CUPS 已将最新配置写入 `./.etc/printers.conf`。停止旧部署并备份 `./.etc`、`./.drivers`、`./.data` 和 `./.uploads`，再替换 Compose 文件。在同一目录启动新版即可沿用队列、驱动、账号和打印记录。请单独备份 `./.scans`。分体式 Web 容器不提供本地扫描和驱动管理入口。依赖本机扫描时，请先保留原部署，待完整版二进制与 SANE 配置完成后再迁移。驱动在 CUPS 服务中安装。若原部署通过 `LISTEN_ADDR` 修改了 Web 端口，迁移后请改用 `WEB_PORT` 设置对应的宿主端口。

完整版支持[可选的上传预处理](docs/upload-preprocess.md)。如需修复 PDF，请先修复。网页会在把当前 PDF 上传给管理员配置的脚本前征求确认，预览与打印共用处理结果。

### 2. 配置环境变量（可选）

在同目录创建 `.env`：

```bash
CUPSADMIN=print
CUPSPASSWORD=your_cups_password
TZ=Asia/Shanghai
```

### 3. 启动服务

```bash
docker compose up -d
```

### 4. 安装打印机驱动（按需）

CUPS 镜像自带通用驱动。需要专用驱动时，在 CUPS 服务中运行对应的安装脚本。

```bash
docker compose exec cups driver-install canon-ufr2
```

### 5. 配置打印机

访问 CUPS 管理界面：<http://localhost:631>，使用 CUPS 管理员账号登录并添加打印机。

如果打印机接在 Windows 电脑上，可通过 SMB 共享添加到 CUPS。详见 [添加 Windows 共享打印机](docs/windows-shared-printer.md)，其中包含专用账号、驱动安装和只映射 Web 端口的部署方式。

> ⚠️ **重要**：添加打印机后，必须在 CUPS 管理后台将其设为 **Shared（共享）** 状态，否则 Web 端无法发现该打印机。

### 6. 访问 Web

浏览器打开 <http://localhost:1180>，使用默认账号登录：

- 用户名：`admin`
- 密码：`admin`

> ⚠️ **首次登录请立即修改默认密码**。

> 💡 备选 CUPS 镜像：[tzishue/cloud-printer](https://hub.docker.com/r/tzishue/cloud-printer)，提供较丰富的打印机驱动。

---

## 独立 CUPS 镜像

`hanxi/cups-web:latest-cups` 运行 CUPS 打印服务，可单独部署或与 Web 镜像搭配。`docker-compose.split.yml` 通过内部网络连接两个服务，仅发布 Web 端口（默认 1180）。CUPS 队列、队列缓存、驱动与 Web 数据分别持久化。

```bash
docker compose -f docker-compose.split.yml up -d
docker compose -f docker-compose.split.yml exec cups lpstat -p
```

桥接示例适合通过已知地址配置打印机。需要局域网 AirPrint 广播或 USB 热插拔时，使用默认的 `docker-compose.yml`。只部署 CUPS 时，在默认配置所在目录运行 `docker compose up -d cups`。

### 浏览器文档转换组件

Web 和 Web Lite 首次需要在浏览器转换文档时，由服务端从 GitHub 下载匹配的 WASM。直接打印成品 PDF 可以离线使用。离线部署请打开**管理 → 浏览器文档转换组件**，点击**下载当前版本的 WASM 文件**，在同一位置上传原始 `.wasm.br` 文件，无需解压。管理员也可以提前安装或关闭自动下载。详见[组件存储与升级](docs/pdf-pipeline.md#浏览器文档转换组件)。

## Web Lite 预览版

Web Lite 的服务端接收准备好的 PDF，负责登录、打印设置、提交 IPP 和记录。浏览器使用 Go/WASM 转换 DOC、DOCX、XLS、XLSX、PPT、PPTX、OFD、图片和文本，并完成发票与证件拼版。Lite 单文件程序 `cups-web-lite-*` 自带网页和中文兜底字体，可用 `make lite` 构建。

```bash
docker compose -f docker-compose.yml -f docker-compose.web.lite.yml up -d
```

已有 CUPS 时，以 `docker-compose.web.yml` 为基础配置。通过 TCP 连接时设置 `CUPS_HOST`，再应用 Lite 覆盖文件。通过宿主机 Unix Socket 连接时，同时应用 Socket 和 Lite 覆盖文件：

```bash
docker compose -f docker-compose.web.yml -f docker-compose.web.socket.yml \
  -f docker-compose.web.lite.yml up -d
```

Web Lite 容器镜像目前仅提供开发版，请配合开发版 Compose 使用。可在本地用 `make docker-build-web-lite` 构建，并用 `WEB_LITE_IMAGE=cups-web:web-lite` 选用本地镜像。Lite 服务端只接收成品 PDF。照片打印模式和定时任务使用完整版。

## 仅 Web 镜像（外部 CUPS）

如果已有 CUPS 服务，可以使用仅包含 cups-web 服务的镜像。它保留 Web 界面、多用户、打印记录和纯 Go Office / OFD / PDF 文档处理能力，通过 `CUPS_HOST`（TCP）或 `CUPS_SOCKET_PATH`（Unix Socket）连接外部 CUPS。

Web 默认在浏览器准备 Office、OFD 和 PDF。Go 服务端处理 API 与定时任务；Web 镜像不带 Office 软件。遇到浏览器不能处理的文件时，界面会先询问是否上传原文件给 Go 服务端。预览和打印共用生成的 PDF。

| 标签 | 内容 |
| --- | --- |
| `hanxi/cups-web:latest-web` / `dev-web` / `vX.Y.Z-web` | 仅 Web 镜像，连接外部 CUPS |

先在外部 CUPS 中安装驱动、添加并共享打印机，确保 Web 容器能够访问其 IPP 服务。打印机配置、驱动安装和 AirPrint 广播由外部 CUPS 负责；仅 Web 镜像不提供本地 USB 扫描和驱动管理工具，无需 USB 挂载或特权模式。

在 `.env` 中设置外部 CUPS 地址，例如：

```dotenv
CUPS_HOST=192.168.1.100:631
```

使用仓库中的 [docker-compose.web.yml](docker-compose.web.yml) 启动：

```bash
docker compose -f docker-compose.web.yml up -d
```

浏览器访问 <http://localhost:1180>，首次使用 `admin/admin` 登录并修改密码。数据库和上传文件分别持久化到 `./.data`、`./.uploads`。

`CUPS_HOST` 应填写 Web 容器可访问的主机地址或同一 Docker 网络中的 CUPS 服务名，格式为 `host:port`；容器内的 `localhost` 指向 Web 容器自身。若与其他 CUPS 容器配合，请将两个服务加入同一 Docker 网络，并按该 CUPS 镜像的说明配置服务。

### 通过 Unix Socket 连接

同一宿主机上可以共享 CUPS 的运行目录，通过 Unix Socket 通信，无需为 Web 连接开放 CUPS TCP 端口。在外部 CUPS 的 `cupsd.conf` 中启用：

```conf
Listen /var/run/cups/cups.sock
```

连接宿主机 CUPS 时，使用仓库中的 [Socket Compose 配置](docker-compose.web.socket.yml)：

```bash
docker compose -f docker-compose.web.yml -f docker-compose.web.socket.yml up -d
```

默认将宿主机 `/var/run/cups` 只读挂载到 Web 容器中的同一路径；宿主机目录不同时，在 `.env` 中设置 `CUPS_SOCKET_DIR`。该配置自动设置 `CUPS_SOCKET_PATH=/var/run/cups/cups.sock`，无需设置 `CUPS_HOST`。

跨容器部署时，在现有 CUPS Compose 项目中让两个服务挂载同一个运行目录卷。例如，将下列配置合并到已有服务配置中（替换卷名及服务名）：

```yaml
services:
  cupsd:
    volumes:
      - cups_runtime:/var/run/cups
  web:
    image: hanxi/cups-web:latest-web
    ports:
      - "1180:8080"
    environment:
      CUPS_SOCKET_PATH: /var/run/cups/cups.sock
    volumes:
      - cups_runtime:/var/run/cups:ro
      - ./.data:/data
      - ./.uploads:/uploads
    restart: unless-stopped
volumes:
  cups_runtime:
```

挂载包含 socket 的**整个目录**，避免 cupsd 重建 socket 后单文件挂载失效。Web 进程仍需具备该目录的遍历权限和 socket 的连接权限；只读挂载不替代 Unix 文件权限检查。

`CUPS_SOCKET_PATH` 必须是进程可见的绝对文件路径，设置后优先于 `CUPS_HOST`。Socket 不存在、权限不足或连接失败时，请求报错且服务端日志记录原因，不会回退到 TCP。接口中的打印机 URI 保持 HTTP/IPP 格式，Socket 模式下使用 `localhost:631` 作为占位主机，实际连接只走配置的 socket。历史打印记录和定时任务中的队列地址也通过同一 socket 连接；切换 CUPS 服务时需确保原队列名仍存在。

Socket 模式的目标由部署配置固定，`PRINTER_HOST_ALLOWLIST` / `PRINTER_BLOCK_PRIVATE` 仅作用于 TCP 模式。外部 CUPS 的访问策略继续生效；驱动、队列配置和 AirPrint 广播仍由外部 CUPS 管理。

也可以本地构建（尚未发布新标签时可使用此方式）：

```bash
make docker-build-web
# 将 docker-compose.web.yml 的 image 改为 cups-web:web，再执行上面的启动命令。
```

---

## 二进制部署

适合已有 CUPS 服务的场景。

> ⚠️ **裸二进制部署的能力边界**：二进制里只有 Web 服务本身，**CUPS 需要你自己在宿主机上安装并配置好**（含打印机驱动）。镜像特有的功能在这里都不可用：
>
> - **驱动管理页面用不了**：驱动的安装 / 卸载脚本（`driver-install` 等）和持久化目录 `/opt/cups-drivers` 是**镜像内置**的。裸二进制环境下这些文件不存在，「驱动」页面里所有驱动都会显示为未安装、「安装」按钮被禁用并提示「当前镜像缺少该驱动的安装脚本」；如果强行调用接口，任务会以 `no such file or directory` 失败。请直接用宿主机的包管理器（`apt install printer-driver-*`）或 CUPS 管理界面装驱动。
> - **自动检测打印机**依赖 `lpinfo`（`cups-client` 包），缺失时「扫描打印机」会报 `failed to detect printers`。
> - **文档处理**由纯 Go 库实现；浏览器负责预览和打印 PDF，API 与定时任务由 Go 服务端转换。

### 1. 下载二进制

从 [GitHub Releases](https://github.com/hanxi/cups-web/releases) 下载对应平台的二进制：

| 平台 | 架构 | 文件名 |
| --- | --- | --- |
| Linux | amd64 | `cups-web-linux-amd64` |
| Linux | arm64 | `cups-web-linux-arm64` |
| Linux | armv7 | `cups-web-linux-armv7` |
| Linux | loong64 | `cups-web-linux-loong64` |
| macOS | amd64 | `cups-web-darwin-amd64` |
| macOS | arm64 | `cups-web-darwin-arm64` |
| Windows | amd64 | `cups-web-windows-amd64.exe` |

```bash
wget https://github.com/hanxi/cups-web/releases/latest/download/cups-web-linux-amd64
chmod +x cups-web-linux-amd64
```

### 2. 配置并运行

```bash
export CUPS_HOST=localhost:631
export DB_PATH=./data/cups-web.db
export UPLOAD_DIR=./uploads
export LISTEN_ADDR=:8080

./cups-web-linux-amd64
```

或使用命令行参数（优先级高于环境变量）：

```bash
./cups-web-linux-amd64 -addr :8080
```

> 文档转换不需要 LibreOffice、Java 或 Ghostscript。打印机和驱动由外部 CUPS 服务提供。

### 3. 访问 Web

浏览器打开 <http://localhost:8080>，使用 `admin/admin` 登录。

---

## ⚙️ 配置说明

### 环境变量

| 变量名 | 说明 | 默认值 |
| --- | --- | --- |
| `LISTEN_ADDR` | Web 服务监听地址 | `:8080` |
| `WASM_OFFLINE` | 禁止服务端联网下载浏览器转换组件，保留手动上传。 | `false` |
| `DB_PATH` | SQLite 数据库路径 | `data/cups-web.db` |
| `UPLOAD_DIR` | 上传文件目录 | `uploads` |
| `CUPS_HOST` | CUPS 服务地址（Docker 内默认 `localhost`） | `localhost` |
| `CUPS_SOCKET_PATH` | CUPS Unix Socket 的绝对路径；非空时优先于 `CUPS_HOST` | 空（使用 TCP） |
| `CUPSADMIN` | CUPS 管理员用户名 | `print` |
| `CUPSPASSWORD` | CUPS 管理员密码 | `print` |
| `TZ` | 时区 | `Asia/Shanghai` |
| `COOKIE_SECURE` | 会话 / CSRF cookie 的 `Secure` 属性：`auto`（缺省，按每个请求的实际协议判定）/ `true` 恒开 / `false` 恒关 | `auto` |
| `TRUSTED_ORIGINS` | 额外放行的来源，逗号分隔（形如 `https://print.example.com`）。仅在跨源防护误拦时需要 | 空 |
| `OIDC_ENABLED` | 启用 OIDC 单点登录，另需 `OIDC_ISSUER` / `OIDC_CLIENT_ID` / `OIDC_CLIENT_SECRET` / `OIDC_REDIRECT_URL`，可用 `OIDC_LOCAL_LOGIN=admin-only` 仅保留管理员本地登录，详见 [docs/oidc.md](docs/oidc.md) | `false` |
| `PASSKEY_ENABLED` | 启用 Passkey 登录（可发现凭证，免输用户名）。需要 HTTPS + 域名，详见 [docs/passkey.md](docs/passkey.md) | `false` |
| `PASSKEY_RP_ID` | Passkey 的 RP ID，域名（不能是 IP）。启用时必填 | 空 |
| `PASSKEY_RP_ORIGINS` | 允许的完整 origin，逗号分隔；缺省回退 `TRUSTED_ORIGINS` | 空 |
| `PASSKEY_RP_NAME` | Passkey 展示名 | `CUPS Web` |
| `PRINTER_HOST_ALLOWLIST` | 打印机 URI 的主机白名单，逗号分隔。收紧 SSRF 面 | 空（不限制） |
| `PRINTER_BLOCK_PRIVATE` | `true` 时拒绝指向私网地址的打印机 URI | `false` |
| `SCAN_DIR` | 本机部署的扫描件输出目录 | `scans` |
| `SCAN_DEVICES_CACHE_TTL` | 扫描设备发现缓存有效期（Go duration 格式，如 `60s` / `24h`）。`scanimage -L` 需约 17s（多个 SANE 后端串行发现累加），调大可减少切页等待；插拔设备后前端「刷新」会带 `?force=1` 打穿缓存。`<=0` 禁用缓存 | `60s` |
| `FONTS_DIR` | 自定义字体存储目录，Docker 镜像内通常落在 `/data/fonts`，对应挂载卷 `./.data/fonts` | `/data/fonts`（容器）/ `data/fonts`（宿主） |

> 💡 `.env.example` 列了独立 CUPS 服务使用的 `CUPSADMIN` / `CUPSPASSWORD` / `TZ`，以及仅 Web 镜像使用的 `CUPS_HOST` / `CUPS_SOCKET_PATH` 注释示例。CUPS 服务的前三项都有默认值（`print` / `print` / `Asia/Shanghai`），不写 `.env` 也能启动；仅 Web 部署需配置外部 CUPS 的 TCP 地址或 socket。
>
> 💡 `DB_PATH` / `UPLOAD_DIR` 的默认值是**相对路径**，镜像内工作目录是 `/`，所以容器里实际落在 `/data/cups-web.db` 与 `/uploads/`，正好对应下面的卷映射，通常不需要显式设置。
>
>
> 💡 `COOKIE_SECURE` 缺省的 `auto` 会在直连 HTTPS（`r.TLS`）或反代上报 `X-Forwarded-Proto: https` 时自动给 cookie 加 `Secure`，HTTP 内网部署行为不变。若代理错误地上报了 `https` 而浏览器实际走 HTTP，会出现「登录后立刻掉线」，此时显式设 `COOKIE_SECURE=false`。
>
> 💡 `TRUSTED_ORIGINS` 通常**不需要**设置。反向代理下的跨源误拦已由 `X-Forwarded-Host` 自动处理，详见 [docs/reverse-proxy.md](docs/reverse-proxy.md)。

### 命令行参数

| 参数 | 说明 |
| --- | --- |
| `-addr` | 监听地址，优先级高于 `LISTEN_ADDR` |

### Web 监听地址

用 `LISTEN_ADDR` 或 `-addr` 指定 Web 服务的监听地址。

| 地址 | 监听范围 |
| --- | --- |
| `0.0.0.0:1180` | 所有 IPv4 接口 |
| `:1180` | 所有可用接口，在支持双栈的系统上接受 IPv4 和 IPv6 连接 |
| `[::]:1180` | IPv6 通配地址，在支持双栈的系统上也接受 IPv4 连接 |
| `127.0.0.1:1180` / `[::1]:1180` | 对应的 IPv4 / IPv6 回环地址，仅本机可访问 |

如果升级前使用 `0.0.0.0:1180` 接收 IPv6 连接，升级时请改用 `:1180`。

### 默认端口

- CUPS：`631`（管理界面 + IPP 协议）。Docker 部署使用 host 网络模式（[Issue #107](https://github.com/hanxi/cups-web/issues/107)），cupsd 直接占用宿主机 `631`
- Web：二进制部署默认监听 `8080`；`docker-compose.yml` 通过 `WEB_PORT` 发布 Web 宿主端口，默认 `1180`

### 数据持久化目录

Docker 默认卷映射：

| 宿主机路径 | 容器路径 | 说明 |
| --- | --- | --- |
| `./.etc` | `/etc/cups` | CUPS 配置（打印机、PPD 等） |
| `./.data` | `/data` | cups-web 数据库及自定义字体目录（`./.data/fonts` 映射至 `/data/fonts`） |
| `./.uploads` | `/uploads` | 上传的原始文件与转换后 PDF |
| `./.drivers` | `/opt/cups-drivers/data` | 手动安装的打印机驱动快照（⚠️ 删除即丢失全部手动装的驱动） |

此外还有两个**非数据类**的挂载，用于 USB 打印机识别与热插拔：

| 宿主机路径 | 容器路径 | 说明 |
| --- | --- | --- |
| `/dev/bus/usb` | `/dev/bus/usb` | 以**目录**方式挂载（而不是 `devices:`），这样打印机后开机时新建的设备节点能实时传播进容器 |
| `/run/udev` | `/run/udev`（只读） | 让 libusb 读到设备属性，改善识别；宿主机没有该目录时可以删掉这一行 |

> ⚠️ **从旧版升级注意**：旧版 compose 还挂载了 `/run/dbus/system_bus_socket`（[Issue #94](https://github.com/hanxi/cups-web/issues/94)，借用宿主机 avahi 广播 AirPrint），新版已**移除**（[Issue #107](https://github.com/hanxi/cups-web/issues/107)）：宿主机没装 avahi-daemon 时，该挂载会让容器内自己的 dbus/avahi 起不来，网络打印机发现与 AirPrint 广播全部失效。host 网络模式下容器内自启的 avahi 已能直接在局域网发现和广播，无需依赖宿主机任何服务。请同步删除你本地 compose 里的这一行。

### 其他 compose 选项说明

| 选项 | 为什么需要 |
| --- | --- |
| `network_mode: host` | mDNS/DNS-SD 依赖局域网组播（5353/udp），桥接模式下组播出不去也进不来：容器发现不了局域网网络打印机，手机也搜不到 AirPrint（[Issue #107](https://github.com/hanxi/cups-web/issues/107)）。代价是无法自定义端口映射，CUPS 固定占用宿主 `631`；宿主若自装 avahi-daemon 会与容器内 avahi 抢 5353 端口，且宿主 avahi 无法替容器广播（两条独立 D-Bus 总线），需停掉宿主侧 |
| `hostname: CUPS` | avahi 以 `CUPS.local` 在局域网广播 AirPrint / IPP Everywhere 服务 |
| `WEB_PORT=1180` | 宿主机访问 Web 的端口 |
| `user: root` | 容器内要运行 cupsd、`lpadmin`、`dpkg`（驱动安装），还要往 `/usr/lib/cups`、`/usr/share/ppd` 等系统路径写驱动文件 |
| `security_opt: [apparmor:unconfined]` | 解除 AppArmor 限制（[Issue #91](https://github.com/hanxi/cups-web/issues/91)）。PVE (Proxmox VE) LXC 等环境下会出现 `apparmor="DENIED"` 导致打印失败 |
| `device_cgroup_rules: ['c 189:* rmw']` | 放开 USB 字符设备（major 189）的 cgroup 权限（[Issue #81](https://github.com/hanxi/cups-web/issues/81)） |
| `privileged: true` | 特权模式。ARM / 嵌入式平台（树莓派、Amlogic、各类 TV Box 跑 Armbian）上 libusb 需要完整 sysfs 才能枚举 USB 打印机（[Issue #110](https://github.com/hanxi/cups-web/issues/110)）。x86 平台若介意安全隔离可注释掉，仅靠上方 `device_cgroup_rules` 通常已足够 |

---

## 📖 使用指南

### 支持的文件格式

| 类型 | 扩展名 | 处理方式 |
| --- | --- | --- |
| PDF | `.pdf` | 直接打印 |
| 图片 | `.jpg` `.jpeg` `.png` `.gif` `.heic` | 转换为 PDF（支持多张合并） |
| Office | `.doc` `.docx` `.xls` `.xlsx` `.ppt` `.pptx` | 使用纯 Go 转换。遇到字体替换或版式变化提示时，请在预览中核对分页、表格列宽和图片位置。 |
| OFD | `.ofd` | 通过 ofdrw 转换 |
| 文本 | `.txt` `.md` `.html` | 服务端渲染为 PDF |

### 打印流程

1. 选择打印机
2. 上传文件（支持多图）
3. 预览转换后的 PDF、调整打印参数
4. 确认提交，系统自动落库并下发到 CUPS

> 打印前可以用 PDF 工作台合并、拆分、裁剪或压缩 PDF。浏览器在本机处理文件，生成的 PDF 可以上传到 CUPS Web 打印。[PDF 工作台（GitHub）](https://github.com/hanxi/pdf-workbench)

### 管理员功能

- **用户管理**：创建、编辑、删除；默认 `admin` 账号不可删除、不可改名、角色固定
- **打印记录**：查看全站记录，按用户名/日期过滤，下载原始文件
- **系统设置**：数据保留天数（`0` 表示永久保留）
- **驱动管理**：自动检测打印机、安装/卸载驱动、上传自定义 PPD/deb（后台异步执行 + 实时日志，同时只跑一个任务）

---

## 🔧 进阶配置

### 反向代理与 HTTPS

通过反向代理（例如 Nginx）对外提供服务：

```nginx
server {
    listen 443 ssl;
    server_name example.com;

    ssl_certificate     /path/to/cert.pem;
    ssl_certificate_key /path/to/key.pem;

    # 打印文件可能很大，不放开会 413 Request Entity Too Large
    client_max_body_size 200m;

    location / {
        proxy_pass http://localhost:1180;

        proxy_set_header Host              $host;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-Host  $host;

        # 文档转换与驱动安装耗时较长，默认 60s 会中途断开
        proxy_read_timeout    300s;
        proxy_send_timeout    300s;
        proxy_request_buffering off;
    }
}
```

> ⚠️ **上面五个 `proxy_set_header` 都不能省。** 漏掉 `Host` / `X-Forwarded-Host` 会让跨源防护把登录请求当成跨站请求拒掉，页面上表现为**登录提示密码错误**（issue #99）；漏掉 `X-Forwarded-Proto` 会让 HTTPS 部署下的 cookie 拿不到 `Secure` 标记。
>
> 📖 反代下的登录失败排查、Caddy / Traefik 配置、子路径挂载的限制，见 [docs/reverse-proxy.md](docs/reverse-proxy.md)。

### 修改端口

新版默认 host 网络模式（[Issue #107](https://github.com/hanxi/cups-web/issues/107)），**没有端口映射可改**：

- **Web 端口**：改 compose 里的 `LISTEN_ADDR`（默认 `:1180`），或在 `.env` 中设置：
  ```bash
  LISTEN_ADDR=:你的Web端口
  ```
  若只需监听 IPv4，可设置 `LISTEN_ADDR=0.0.0.0:1180`。见 [Web 监听地址](#web-监听地址)。
- **CUPS 端口**：cupsd 固定监听 `631`。确需修改时编辑 `./.etc/cupsd.conf` 中的 `Listen 631` 后重启容器（不推荐，IPP/AirPrint 生态默认按 631 工作）
- 若坚持桥接模式（放弃网络打印机发现与 AirPrint 广播），可改回 `ports: ["你的CUPS端口:631", "你的Web端口:8080"]` 并删除 `network_mode: host` 与 `LISTEN_ADDR`

### 数据备份

```bash
cp ./.data/cups-web.db /backup/location/
tar -czf uploads-backup.tar.gz ./.uploads/
tar -czf cups-config-backup.tar.gz ./.etc/
tar -czf drivers-backup.tar.gz ./.drivers/
```

> 💡 `.drivers` 一定要一起备份——它是所有手动安装的第三方驱动的唯一副本。注意它是**按架构**快照的：把 amd64 上备份的 `.drivers` 恢复到 arm64 机器上，驱动列表会提示「安装于 amd64，与当前架构不符，建议卸载重装」。

---

## ❓ 常见问题

### 忘记管理员密码怎么办？

删除数据库文件后重启即可重置为默认 `admin/admin`（**会丢失全部数据**）：

```bash
docker compose down
rm ./.data/cups-web.db
docker compose up -d
```

### Web 端看不到打印机？

1. 检查打印机是否在 CUPS 中正常列出（<http://localhost:631>）
2. 确认打印机设置为 **Shared**
3. 重启容器：`docker compose restart cups`

### 打印机后开机就识别不到？（USB 热插拔）

使用最新的 `docker-compose.yml` 即可支持热插拔（volume 目录挂载 `/dev/bus/usb` + `device_cgroup_rules` + `privileged: true`）。如果在 x86 平台介意安全隔离，可注释掉 `privileged: true`，仅靠 `device_cgroup_rules` 通常已足够。

### AirPrint 搜不到打印机 / 发现不了局域网网络打印机？

手机 / iPad 的 AirPrint 广播、以及 CUPS 发现局域网网络打印机（`dnssd://xxx._ipp._tcp.local`），都依赖 mDNS 组播（5353/udp）。Docker 默认的 bridge 网络下组播出不去也进不来，因此新版 `docker-compose.yml` 默认使用 `network_mode: host`，由容器内自启的 avahi-daemon 直接在局域网广播和发现（[Issue #107](https://github.com/hanxi/cups-web/issues/107)）。

排查步骤：

1. **确认使用新版 compose**：必须有 `network_mode: host`、且**没有** `ports:` 和 `/run/dbus/system_bus_socket` 挂载。
   > ⚠️ 旧版为借用宿主机 avahi 广播而挂载了宿主机 D-Bus socket（[Issue #94](https://github.com/hanxi/cups-web/issues/94)）。宿主机没装 avahi-daemon 时，该挂载反而让容器内自己的 dbus/avahi 起不来，发现与广播全部失效——升级时务必删掉这一行。
2. **看容器日志**：`docker compose logs cups | grep -i 'dbus\|avahi'`。新版 entrypoint 在 dbus/avahi 启动失败时会打 `WARN`，按提示排查。
3. **宿主机自装了 avahi-daemon？** 容器内 avahi 会与它抢 5353 端口而起不来。注意宿主机 avahi **无法**替容器内的 CUPS 广播或发现（容器与宿主机是两条独立的 D-Bus 总线），必须停掉宿主机侧：`sudo systemctl disable --now avahi-daemon`，然后重启容器。
4. **路由器/交换机屏蔽组播**：部分 AP 开了「组播增强/IGMP 隔离」会丢 mDNS 包，尝试关闭或在同一 AP 下复测。

验证容器内 avahi 是否正常工作：

```bash
# 应能列出局域网打印机的 _ipp._tcp / _pdl-datastream._tcp 等服务
docker compose exec cups avahi-browse -art
# 应能解析出 .local 域名（依赖镜像内的 libnss-mdns）
docker compose exec cups getent hosts CUPS.local
```

### 安装的驱动丢失了？

确认 `docker-compose.yml` 中已配置驱动持久化卷：
```yaml
volumes:
  - ./.drivers:/opt/cups-drivers/data
```

驱动数据保存在 `.drivers` 目录中，容器重建后自动恢复。**删掉该目录就等于丢失全部手动安装的驱动**，需要在「驱动」页面重新安装。

通过「上传自定义驱动」装的 `.ppd` 与 `.deb` 都会自动恢复：`.ppd` 按文件还原，`.deb` 则归档整个包、启动时用 `dpkg -i` 重新安装一遍（已装且版本不更旧的会跳过）。界面上会列出装过哪些包。

### 驱动安装一直在转圈，是卡住了吗？

大概率没有。安装是后台异步执行的，页面上的进度卡片每 2 秒刷新一次并实时显示日志：

- 需要编译的驱动（Canon CAPT、HP foo2zjs 固件、arm64 上的 Epson ESC/P-R 2）在 ARM 小主机上十几分钟都属正常
- 只要日志还在增长就说明在正常推进；**不要刷新页面或重复点击**
- 如果不放心，另开终端看容器日志：`docker compose logs -f cups`
- 后台任务硬超时 30 分钟，页面等待上限 35 分钟；真的超时会明确报错

### 提示「已有驱动任务正在执行」？

apt / dpkg 有全局锁，所以同一时刻只允许一个驱动任务（安装 / 卸载 / 一键安装并添加）；有任务在跑时上传 `.deb` 也会被拒绝。等当前任务在页面上显示完成后再操作即可。

### 某个驱动的「安装」按钮是灰的？

两种原因，鼠标悬停在按钮上会显示具体提示：

- **当前架构 xxx 不支持**：厂商没有提供该 CPU 架构的二进制（例如 Epson 国行驱动仅 amd64、Canon UFR II 仅 amd64/arm64、Gutenprint 在 armhf 上无包）。请改用预装的通用驱动或 driverless/IPP Everywhere
- **当前镜像缺少该驱动的安装脚本**：通常出现在裸二进制部署下（驱动脚本是镜像内置的），或使用了裁剪过的镜像

### 在 PVE LXC 容器中部署时失败？（AppArmor DENIED）

在服务中添加 `security_opt: [apparmor:unconfined]`（最新 `docker-compose.yml` 已包含）。PVE LXC 容器还需开启 `Nesting` 和 `Keyctl` 功能。

### Office / OFD 转换失败？

- 转换有 **60 秒超时**，复杂文档可能超时
- 确认文档本身未损坏；可尝试本地先另存为 PDF 再上传
- 查看日志：`docker compose logs -f cups`

### 中文文档 / 公文排版错乱、提示缺失字体？

CUPS Web 内置了开源思源宋体和思源黑体。若打印的 Office 或 PDF 文档使用了商业专有字体（如仿宋_GB2312、楷体_GB2312、方正小标宋等），可能因缺失字体导致错位、折行异常或文字重叠；当开启预检拦截时，系统会直接阻断提交并给出缺失字体列表。

**解决方法（按场景选择）**：
1. **Web 管理后台上传（推荐，即时生效）**：以管理员登录进入「字体管理」页面（`/#/admin/fonts`），直接上传对应的 `.ttf` / `.otf` / `.ttc` 字体文件。系统会自动解析真实字体家族名并热加载，无需重启容器。
2. **Docker 卷挂载（适合批量预置）**：将字体文件放置于宿主机 `./.data/fonts` 目录（对应容器内 `/data/fonts`），在「字体管理」页面点击「重新加载字体」，或重启容器自动同步字体并刷新 fontconfig 缓存。
3. **允许降级替换（临时打印）**：在「字体管理」页面开启「允许字体自动替换打印」，系统将使用内置的思源字体作为兜底，忽略预检阻断直接打印。

### 如何查看日志？

```bash
docker compose logs -f cups
```

---

## 🤝 贡献

欢迎提 Issue 和 Pull Request。开发流程见[开发约定](docs/conventions.md)。

## 📈 Star History

<div align="center">

[![Star History Chart](https://star-history.dera.page/svg?repos=hanxi/cups-web&type=Date)](https://star-history.dera.page/#hanxi/cups-web&Date)

如果这个项目对你有帮助，欢迎点击右上角的 ⭐ **Star** 让更多人发现它！

</div>

## 💖 支持项目

如果这个项目对你有帮助，欢迎通过以下方式支持：

### ⭐ Star 项目

点击右上角的 ⭐ Star 按钮，让更多人发现这个项目。

### 💰 赞赏支持

- [💝 爱发电](https://afdian.com/a/imhanxi) — 持续支持项目发展
- 扫码请作者喝杯奶茶 ☕

<p align="center">
  <img src="https://i.v2ex.co/7Q03axO5l.png" alt="赞赏码" width="300">
</p>

感谢你的支持！❤️

## 📄 许可证

本项目采用 MIT 许可证，详见 [LICENSE](LICENSE)。
