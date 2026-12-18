# 飞牛 fnOS 安装

在飞牛应用中心手动安装 FPK。包内包含 CUPS Web、LibreOffice、Java 和 OFD 转换器、Ghostscript 以及打印字体。NAS 不需要 Docker，也不需要联网下载安装依赖。

| 设备架构 | AIO 版，内置 CUPS | Web 版，连接已有 CUPS |
| --- | --- | --- |
| Intel / AMD 64 位 | `cups-web-fnos-aio-amd64.fpk` | `cups-web-fnos-web-amd64.fpk` |
| ARM64 | `cups-web-fnos-aio-arm64.fpk` | `cups-web-fnos-web-arm64.fpk` |

## 安装与升级

1. 在 [GitHub Releases](https://github.com/hanxi/cups-web/releases) 下载对应 FPK，可用同一发布的 `cups-web-fnos-checksums.txt` 核对 SHA-256。
2. 打开「应用中心 → 手动安装」，选择存储卷，按向导设定 `admin` 密码和 Web 端口。AIO 默认 `1180`，Web 版默认 `1181`。Web 版另需填写已有 CUPS 的主机和端口，或 NAS 上的 Unix Socket 绝对路径。应用用户需要有访问该 Socket 的权限。
3. 从飞牛桌面打开对应应用。AIO 版可在「驱动」中检测设备、选择内置驱动、上传 PPD 并创建打印队列。自定义 PPD 使用包内可用的滤镜。
4. 升级时安装同架构、同版本类型的更高版本 FPK。设置、数据库、上传、自定义字体和 AIO 队列保存在应用数据目录。卸载或切换 AIO/Web 前，停止应用并备份飞牛应用的 `var` 数据目录。两个版本的数据独立。

## 局域网 IPP 与 AirPrint

1. 安装 AIO 版时，或安装后在飞牛「应用设置」中，开启「局域网 IPP 和 AirPrint」。
2. 在 CUPS Web 的「驱动 → 局域网 IPP 和 AirPrint」中，打开要共享的队列。新队列默认不共享。
3. 同网段电脑可通过 `ipp://<NAS 地址>:631/printers/<队列名>` 添加打印机。iPhone 或 iPad 在系统打印菜单中选择已发布的队列。Web 版由外部 CUPS 负责共享。

直接 IPP 使用 TCP 631，AirPrint 发现还需要局域网 UDP 5353 组播。若 TCP 631 已被其他打印服务使用，AIO 版仍可网页打印。若发现不可用，使用 IPP 地址直连并检查应用状态、同网段可达性和路由器的组播设置。AIO 版优先复用飞牛已运行的 Avahi。

## 构建与验证

构建机使用 Docker Buildx 导出项目现有运行阶段的文件系统，飞牛端由应用中心直接启动包内程序，使用独立挂载命名空间和私有运行目录。使用与目标架构匹配的 Linux 构建机，或为 Buildx 配置跨架构支持。另需 Python 3、ImageMagick 和 curl。以下为 amd64 AIO 示例。

```bash
docker buildx build --platform linux/amd64 --target runtime \
  --build-arg VERSION=v0.2.34 --output type=tar,dest=/path/to/work/runtime.tar .
python3 integrations/fnos/build.py --variant aio --arch amd64 --version 0.2.34 \
  --runtime /path/to/work/runtime.tar --output bin/fnos
python3 integrations/fnos/smoke.py bin/fnos/cups-web-fnos-aio-amd64.fpk \
  --variant aio --arch amd64 --version 0.2.34
```

Web 版使用 `--target web-runtime` 和 `--variant web`。ARM64 使用 `linux/arm64` 和 `--arch arm64`。打包会记录 Debian 包清单，默认下载并校验固定版本的 `fnpack`。FPK 内另有一份压缩运行目录，安装时需预留解包空间。

发布前在两种架构的 fnOS 1.2.1200 或更高版本设备上验证离线安装、启停、升级、打印与扫描，并实际从电脑和 iPhone 测试 IPP、AirPrint 和 A4 纸型。
