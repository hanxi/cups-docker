# 深度文档索引

简体中文 · [English](en/README.md)

本目录收录部署、打印、维护与开发文档。

| 文件 | 内容 |
| --- | --- |
| [飞牛 fnOS 安装](fnos.md) | 选包、原生安装、局域网 IPP 和 AirPrint |
| [architecture.md](architecture.md) | 技术栈选型、纯 Go 文档处理、CUPS 外部依赖与 dpkg-dev 缺失 |
| [pdf-pipeline.md](pdf-pipeline.md) | Go PDF 修复与缩放、矢量和可搜索文字保留、字体替换与 HTTP 超时 |
| [driver-management.md](driver-management.md) | 驱动持久化原理、manifest 白名单翻车案例、CUPS runtime 单一 EXIT trap、退出码由来、架构探测、`.deb` 上传机制、`lpinfo` 解析、异步任务模型 |
| [container-startup.md](container-startup.md) | 独立 CUPS 启动、旧卷配置迁移、队列默认值和驱动恢复 |
| [docker-build.md](docker-build.md) | CUPS、Web、Web Lite 构建目标与依赖、多架构构建、ca-certificates、docker-compose 配置理由、CI/CD |
| [reverse-proxy.md](reverse-proxy.md) | 反代下「登录提示密码错误」的三段成因、两类跨源 403 的分别修法、为什么默认信任 `X-Forwarded-Host`、cookie `Secure` 三态、Caddy/Traefik、子路径限制、限流与真实 IP |
| [oidc.md](oidc.md) | OIDC 单点登录：环境变量、本地登录模式（`OIDC_LOCAL_LOGIN`）与安全要点 |
| [passkey.md](passkey.md) | Passkey 登录：前置条件、环境变量、可发现凭证与防锁死设计 |
| [conventions.md](conventions.md) | 常见开发任务步骤模板（新增 API/DB/页面/文件类型/驱动）、调试测试、Go/Vue 代码风格、Git 提交约定 |
| [printer-options.md](printer-options.md) | 驱动纸张、无边距、介质与质量选项，参数快照及照片队列批量执行（issue #122） |
| [print-preset-api.md](print-preset-api.md) | 按名称使用打印预置，包含认证、参数覆盖、切换打印机及 curl 示例 |
| [upload-preprocess.md](upload-preprocess.md) | 上传预处理：单脚本配置、请求参数、脚本怎么调、结果状态、预览一致性和大文件超时 |
| [upload-preprocess-example.py](upload-preprocess-example.py) | 可直接用的单文件预处理脚本示例：pikepdf 判定、主图 JPEG 不重编码、同目录原子替换、幂等 |
| [windows-shared-printer.md](windows-shared-printer.md) | 将 Windows SMB 共享添加到 CUPS，配置打印专用账号、驱动与 Docker 桥接网络，验证打印链路 |
| [界面截图](screenshots/README.md) | 桌面、平板和手机上的全部页面，以及打印模式和定时任务表单 |
| [版本日志](../CHANGELOG.md) | 正式版本的更新内容和相关提交 |
