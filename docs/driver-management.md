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

## 驱动脚本约定

- 用 `dpkg --print-architecture` 探测架构。安装成功返回 `0`，架构不支持返回 `3`。
- 安装、卸载和恢复都要检查路径白名单和镜像包归属，保护镜像自带的 CUPS 文件。处理符号链接时保留链接本身。
- 编译脚本只注册一次 `EXIT` 清理。`capture-debs` 和 `restore-drivers` 记录错误并返回 `0`，避免中断 apt 或阻止 CUPS 启动。
