# 常见问题

## 找不到添加 Windows 共享打印机的入口

确认使用管理员账号、配套 AIO 或分体镜像，且 CUPS Agent 可用。运行 `docker compose exec cups test -x /usr/lib/cups/backend/smb` 检查 SMB 后端。外部 CUPS 和 Lite 请在打印服务器上配置。见 [Windows 共享打印机](windows-shared-printer.md)。

## Web 看不到打印机

先确认 CUPS 中已添加并共享打印机。默认部署可运行以下命令检查服务、队列与日志。

```sh
docker compose ps
docker compose exec cups lpstat -p
docker compose logs --tail=100
```

外部 CUPS 请检查 [TCP 地址或 Socket 挂载](quick-start.md)。驱动在 [CUPS 端安装](driver-management.md)。

## USB 或 AirPrint 发现失败

使用默认 Compose。检查 USB 目录 `/dev/bus/usb` 和 `/run/udev` 的挂载。AirPrint 需要局域网组播，检查 CUPS 日志中的 Avahi 和 D-Bus 报错。不要挂载宿主机的 D-Bus Socket。

## 文档转换失败或缺字

在管理页检查[浏览器文档转换组件](pdf-pipeline.md)。离线安装时上传原始 `.wasm.br`。缺字时安装对应字体，或确认替换字体后重新核对版式。

## 登录失败

CUPS 和 Web 账号独立。反代后出现 403、登录循环或上传失败，见[反向代理排查表](reverse-proxy.md)。删除数据库会丢失用户、设置和记录。
