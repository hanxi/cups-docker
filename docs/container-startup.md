# CUPS 容器启动与恢复

`entrypoint.sh` 恢复[驱动](driver-management.md)、创建缺失的管理员账号并初始化 `/etc/cups`。空卷从 `/etc/cups-bak` 复制默认配置。已有配置保留，启动时补齐 `ssl/` 目录和缺失的 `ReadyPaperSizes`。

启动 D-Bus、Avahi 和 ipp-usb 后，入口脚本启动 CUPS 与 Agent。AIO 等待套接字就绪再启动 Web。分体部署由 Compose 等待 CUPS 健康检查。任一受管进程退出时脚本停止其余进程，由容器重启策略恢复。

## AirPrint 纸张

`media-ready` 取 `ReadyPaperSizes` 和 PPD 支持尺寸的交集。缺省补入 `A4,A3,A5,A6,EnvDL`。若手机上缺少 A4，检查这两处，单改队列默认纸型无法改变可选列表。

## HP LaserJet 固件

部分 HP LaserJet（如 1020）每次通电都需要加载固件。安装后，`hp-firmware-monitor` 每 15 秒检查 USB 设备，仅向型号和设备标识匹配且尚未加载固件的打印机上传。

```sh
docker compose exec cups driver-install foo2zjs-firmware
docker compose exec cups tail -n 50 /var/log/cups/hp-firmware.log
```

若重启后仍无法打印，检查 `/lib/firmware/hp/`、USB 挂载和驱动恢复日志。
