# 常见问题

## Web 看不到打印机

先确认 CUPS 中已添加并共享打印机。默认部署可运行以下命令检查服务、队列与日志。

```sh
docker compose ps
docker compose exec cups lpstat -t
docker compose logs --tail=100
```

外部 CUPS 请检查 [TCP 地址或 Socket 挂载](quick-start.md)。驱动在 [CUPS 端安装](driver-management.md)。

## 已提交却没出纸

提交成功表示 CUPS 已接收任务。先检查队列是否暂停、打印机是否缺纸或缺墨，避免重复提交。默认部署可用 `docker compose exec cups lpstat -o` 查看待处理任务。分体部署执行 Compose 命令时加上启动时的 `-f` 文件。

## 纸张或分辨率选项不全

选对队列后点「刷新选项」。「分辨率(dpi)」可能显示驱动提供的质量名称。仍缺选项时，检查[队列驱动和上报能力](printer-options.md)。

## 找不到添加 Windows 共享打印机的入口

确认使用管理员账号、配套 AIO 或分体镜像，且 CUPS Agent 可用。运行 `docker compose exec cups test -x /usr/lib/cups/backend/smb` 检查 SMB 后端。外部 CUPS 和 Lite 请在打印服务器上配置。见 [Windows 共享打印机](windows-shared-printer.md)。

## USB 或 AirPrint 发现失败

使用默认 Compose。检查 USB 目录 `/dev/bus/usb` 和 `/run/udev` 的挂载。AirPrint 需要局域网组播，检查 CUPS 日志中的 Avahi 和 D-Bus 报错。不要挂载宿主机的 D-Bus Socket。

## 文档转换失败或缺字

在管理页检查[浏览器文档转换组件](pdf-pipeline.md)。离线安装时上传原始 `.wasm.br`。缺字时安装对应字体，或确认替换字体后重新核对版式。

组件不可用时，完整版会询问是否上传原文件由服务器转换。Lite 可先在本机导出 PDF 再打印。

## 定时照片队列暂停了

恢复前，先对照已提交张数、CUPS 任务和实际出纸情况。「打印下一批」会提前执行下一批并推进进度。见[定时打印与份数设置](usage.md)。

## 找不到扫描仪或只扫出一页

AIO 和配套分体部署通过 CUPS Agent 扫描。运行 `docker compose exec cups scanimage -L` 检查设备。完整版二进制可调用本机 SANE。单独运行 Web 镜像或 Lite 时没有扫描功能。

平板扫描前先勾选[逐页确认](usage.md)。送稿器选择 PDF 后，若显示「页数」，将默认值 1 改为实际装纸量。未显示时请检查设备来源和后端的多页 PDF 支持。

## 登录失败

默认部署中，631 端口用 CUPS 账号（默认 `print`，密码见 `.env`），1180 端口用 Web 账号（首次登录 `admin` / `admin`，登录后立即改密）。反代后出现 403、登录循环或上传失败，见[反向代理排查表](reverse-proxy.md)。删除数据库会丢失用户、设置和记录。
