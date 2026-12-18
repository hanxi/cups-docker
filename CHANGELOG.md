# 版本日志

简体中文 · [English](CHANGELOG.en.md)

这里记录已发布的正式版本。提交标题保留原文。

## [v0.2.34](https://github.com/hanxi/cups-web/releases/tag/v0.2.34)

2026-12-18

[比较版本 · v0.2.33…v0.2.34](https://github.com/hanxi/cups-web/compare/v0.2.33...v0.2.34)

### 问题修复

- fix(scan): 修复 HP DeskJet 1050 J410 扫描区域 ([`f7dd87a`](https://github.com/hanxi/cups-web/commit/f7dd87a5f021283a1c8bda11090b4fe565155cb8))

## [v0.2.33](https://github.com/hanxi/cups-web/releases/tag/v0.2.33)

2026-12-16

[比较版本 · v0.2.32…v0.2.33](https://github.com/hanxi/cups-web/compare/v0.2.32...v0.2.33)

### 新功能

- feat(print): 支持照片逐页自动方向 ([`ad09c37`](https://github.com/hanxi/cups-web/commit/ad09c373c69db3383a625eac71120d055911c5d6))
- feat(i18n): add Arabic locale ([`3c072b7`](https://github.com/hanxi/cups-web/commit/3c072b73038afd14dcd8a9ab4d70a56a5cd67b41))

### 问题修复

- fix(server): 显式 IPv4 通配地址仅监听 IPv4 ([`3828759`](https://github.com/hanxi/cups-web/commit/38287596fbd50e1040ee5c16a35928a96cfe5596))

## [v0.2.32](https://github.com/hanxi/cups-web/releases/tag/v0.2.32)

2026-12-11

[比较版本 · v0.2.31…v0.2.32](https://github.com/hanxi/cups-web/compare/v0.2.31...v0.2.32)

### 新功能

- feat(release): 自动生成版本日志并同步发布说明 ([`9434cd2`](https://github.com/hanxi/cups-web/commit/9434cd23febf3a3cca258187180157d44402da90))
- feat(print): 支持全站默认打印预置 ([`246c250`](https://github.com/hanxi/cups-web/commit/246c250684fbe5eab3e5c1325dc1d07ed9dd37e4))

## [v0.2.31](https://github.com/hanxi/cups-web/releases/tag/v0.2.31)

2026-12-08

打印 API 支持按名称使用打印预置，修复 M1136 扫描 PNG 尾部截断，并改用小写 IPP 自然语言标签。

[比较版本 · v0.2.30…v0.2.31](https://github.com/hanxi/cups-web/compare/v0.2.30...v0.2.31)

### 新功能

- feat(print): 支持按名称使用打印预置 ([`702583a`](https://github.com/hanxi/cups-web/commit/702583af4510c62a72b149bad7bc97a5ee1dfc15))

### 问题修复

- fix(ipp): 使用小写自然语言标签 ([`fa32bb5`](https://github.com/hanxi/cups-web/commit/fa32bb5429b431d89179979cd2229c483adbb244))
- fix(scan): 修复 M1136 扫描 PNG 尾部截断 ([`c3934b8`](https://github.com/hanxi/cups-web/commit/c3934b83848884b4f8d5c35f520e0e5ad30b6d34))

## [v0.2.30](https://github.com/hanxi/cups-web/releases/tag/v0.2.30)

2026-12-03

打印页新增 PDF 工作台入口，文档站提供可复制的 AI 安装提示词。

[比较版本 · v0.2.29…v0.2.30](https://github.com/hanxi/cups-web/compare/v0.2.29...v0.2.30)

### 新功能

- feat(print): 添加 PDF 工作台推荐入口 ([`1972750`](https://github.com/hanxi/cups-web/commit/1972750bdd8050b7279cc841834d7d80fb5a958c))
- feat(website): 添加可复制的 AI 安装提示词 ([`1edfb07`](https://github.com/hanxi/cups-web/commit/1edfb073a98e77f75538ae9dab0a2959e88559e7))

## [v0.2.29](https://github.com/hanxi/cups-web/releases/tag/v0.2.29)

2026-12-02

新增 OIDC 单点登录和按发布渠道检查更新，支持在线安装并持久保存 HP HPLIP 插件。限制 M1136 的扫描高度以改善兼容性。

[比较版本 · v0.2.28…v0.2.29](https://github.com/hanxi/cups-web/compare/v0.2.28...v0.2.29)

### 新功能

- feat: 按发布渠道自动检测版本更新 ([`354c71a`](https://github.com/hanxi/cups-web/commit/354c71a5e3fc6e71524ada4cacf0a0b6ab6db7c4))
- feat(auth): 支持 OIDC 单点登录并新增本地登录开关 ([`8739a66`](https://github.com/hanxi/cups-web/commit/8739a66325f19038dba3b117ee65bdb8c6cddd7f))
- feat(driver): 支持 HP HPLIP 插件在线安装和持久化 ([`d511c9a`](https://github.com/hanxi/cups-web/commit/d511c9afa07c48bf9653038617d002cff5a9d370))

### 问题修复

- fix(auth): 修复 OIDC 并发建号、组同步和访客登录 ([`743fb9b`](https://github.com/hanxi/cups-web/commit/743fb9b215f6b8e136be634bc67dabe73ca2d5e2))
- fix(auth): 修复 OIDC 评审问题 ([`3430f4b`](https://github.com/hanxi/cups-web/commit/3430f4becc0dd9a97c38172a89cdcdc8886bc146))
- fix(scan): 限制 M1136 的扫描高度为 A4 ([`39a1406`](https://github.com/hanxi/cups-web/commit/39a1406051dff764cee3a17e3aee45d011804cb9))

### 维护

- test: 补全打印页面测试的组件替身 ([`dc9f56b`](https://github.com/hanxi/cups-web/commit/dc9f56b2afe5ae1c70ee084ffaf9e07802e89767))

## [v0.2.28](https://github.com/hanxi/cups-web/releases/tag/v0.2.28)

2026-11-27

支持 Passkey 免用户名登录和定时打印 Bing 每日背景图，发布双语首页与文档站。

[比较版本 · v0.2.27…v0.2.28](https://github.com/hanxi/cups-web/compare/v0.2.27...v0.2.28)

### 新功能

- feat(auth): 支持 Passkey（通行密钥）免用户名登录 (#137) ([`63fdf65`](https://github.com/hanxi/cups-web/commit/63fdf65e5c1f77ad1fa66df0c64e67c2de121a42))
- feat(print): 支持定时打印 Bing 每日背景图 ([`f57f5a8`](https://github.com/hanxi/cups-web/commit/f57f5a83124b3c6316e10324a975354b7973b40b))

### 问题修复

- fix(site): 避免缓存旧样式并增大赞赏码 ([`adc2ad2`](https://github.com/hanxi/cups-web/commit/adc2ad2339f552ef065d2a7a5c771af070cac308))

### 文档

- docs(site): 放大首页赞赏二维码 ([`992ed71`](https://github.com/hanxi/cups-web/commit/992ed71b8b008e3b947e85db7289d68f2c03ce1b))
- docs(site): 整理支持区和图集布局并添加站点图标 ([`d82b40b`](https://github.com/hanxi/cups-web/commit/d82b40b1674f744bbf21fc864699d75c65996e0f))
- docs(site): 添加赞赏与微信群入口并展开截图 ([`a35958b`](https://github.com/hanxi/cups-web/commit/a35958b0ad8a735cf93b60de8b736c61e00cdae3))
- docs(site): 发布双语首页与文档站 ([`8b733f0`](https://github.com/hanxi/cups-web/commit/8b733f0f75e8ab6e26c6b9135a2ad6cdec72155d))

## [v0.2.27](https://github.com/hanxi/cups-web/releases/tag/v0.2.27)

2026-11-15

新增自定义字体挂载、网页字体管理和缺失字体预检。修复对 PDF 子集嵌入字体的误判及 Ghostscript 字体回退。

[比较版本 · v0.2.26…v0.2.27](https://github.com/hanxi/cups-web/compare/v0.2.26...v0.2.27)

### 新功能

- feat(print): 支持外部字体挂载、预检阻断与Web字体管理，优化多源构建 (#133) ([`7c8aefd`](https://github.com/hanxi/cups-web/commit/7c8aefd33a648d9d26d68134d9d5b2631545e132))

### 问题修复

- fix(fonts): 修复PDF子集内嵌字体误判阻断与cidfmap开源字体回退 (#135) ([`b86efe2`](https://github.com/hanxi/cups-web/commit/b86efe2114f9d0aaf2b6dd43e0a9e205c5e384d5))

### 文档

- docs: 完善自定义中文字体挂载与管理说明 (#134) ([`3d7c264`](https://github.com/hanxi/cups-web/commit/3d7c264b8dfc135ed90afba5813f21d26055c430))

## [v0.2.26](https://github.com/hanxi/cups-web/releases/tag/v0.2.26)

2026-11-02

输入页码范围后，预览跳转到范围的起始页。

[比较版本 · v0.2.25…v0.2.26](https://github.com/hanxi/cups-web/compare/v0.2.25...v0.2.26)

### 新功能

- feat(frontend): 预览随页码范围跳到对应起始页 ([`0fb37bd`](https://github.com/hanxi/cups-web/commit/0fb37bd4972861c57459dbf1efb80a7b30771f1a))

## [v0.2.25](https://github.com/hanxi/cups-web/releases/tag/v0.2.25)

2026-10-28

修复短边双面参数丢失，并补充扫描设备缓存环境变量说明。

[比较版本 · v0.2.24…v0.2.25](https://github.com/hanxi/cups-web/compare/v0.2.24...v0.2.25)

### 问题修复

- fix(print): 修复短边双面打印参数丢失 ([`f92bbc7`](https://github.com/hanxi/cups-web/commit/f92bbc727cc3baa79a1b0a790c78747171cb2e3d))

### 文档

- docs(scan): 补充 SCAN\_DEVICES\_CACHE\_TTL 环境变量说明 (#130) ([`a1a3f6c`](https://github.com/hanxi/cups-web/commit/a1a3f6c9dc6dd3bbf276130073a1ca2a8788f564))

## [v0.2.24](https://github.com/hanxi/cups-web/releases/tag/v0.2.24)

2026-10-21

支持恢复上次的打印设置和保存命名预置。旧浏览器可使用服务端预览兜底，改善 PDF 和 Office 文档预览。

[比较版本 · v0.2.23…v0.2.24](https://github.com/hanxi/cups-web/compare/v0.2.23...v0.2.24)

### 新功能

- feat(print): 记住上次打印设置并支持命名打印预置 ([`de846fe`](https://github.com/hanxi/cups-web/commit/de846fe81cec129aa37c3605442cd5b839ae146e))

### 问题修复

- fix(print): 兼容旧内核浏览器并增加服务端预览兜底，修复 PDF/Office 无法预览 ([`d4c37a5`](https://github.com/hanxi/cups-web/commit/d4c37a5891e652ca7da0de15a63ba6f3e57bc282))

### 维护

- chore(frontend): 同步 bun.lock 补齐 vue-i18n 依赖 ([`c6307a2`](https://github.com/hanxi/cups-web/commit/c6307a2cc1fa5d32857fd1f1e1a2704d78127edd))

## [v0.2.23](https://github.com/hanxi/cups-web/releases/tag/v0.2.23)

2026-10-20

新增英文界面、浏览器语言自动检测和手动切换。

[比较版本 · v0.2.22…v0.2.23](https://github.com/hanxi/cups-web/compare/v0.2.22...v0.2.23)

### 新功能

- feat: add English localization and language selector (#127) ([`ce1d49d`](https://github.com/hanxi/cups-web/commit/ce1d49df505da606fd2f26f649730124f6645908))

## [v0.2.22](https://github.com/hanxi/cups-web/releases/tag/v0.2.22)

2026-10-18

保留照片原图以提升 PDF 打印质量，修复填充模式裁掉日期水印及中文文件名转换的问题。

[比较版本 · v0.2.21…v0.2.22](https://github.com/hanxi/cups-web/compare/v0.2.21...v0.2.22)

### 新功能

- feat(print): 保留照片原图并优化 PDF 打印质量 ([`842e45a`](https://github.com/hanxi/cups-web/commit/842e45a7ee0c132279894eb66616ec2763e400bd))

### 问题修复

- fix(print): 避免照片填充打印时二次裁切日期水印 ([`c3d4bef`](https://github.com/hanxi/cups-web/commit/c3d4bef03214a9a47b1e305ed5d8a1b79d4f6a1f))
- fix(convert): 修复中文文件名文档转换的 locale 配置 ([`7e4f5bf`](https://github.com/hanxi/cups-web/commit/7e4f5bf6c648e098087b9ce9bc71c23ce843f26e))

## [v0.2.21](https://github.com/hanxi/cups-web/releases/tag/v0.2.21)

2026-10-18

支持在打印照片上添加拍摄日期水印。

[比较版本 · v0.2.20…v0.2.21](https://github.com/hanxi/cups-web/compare/v0.2.20...v0.2.21)

### 新功能

- feat(print): 支持照片拍摄日期水印 ([`385b29a`](https://github.com/hanxi/cups-web/commit/385b29a6fa52814a1cfe8621b595438fa198f721))

## [v0.2.20](https://github.com/hanxi/cups-web/releases/tag/v0.2.20)

2026-10-15

修复照片填充纸张时的非居中裁切。

[比较版本 · v0.2.19…v0.2.20](https://github.com/hanxi/cups-web/compare/v0.2.19...v0.2.20)

### 问题修复

- fix(print): 修复照片填充纸张未居中裁切的问题 ([`b6cbaaf`](https://github.com/hanxi/cups-web/commit/b6cbaafbb4aeaa42285f522b370a78e7187031e0))

## [v0.2.19](https://github.com/hanxi/cups-web/releases/tag/v0.2.19)

2026-10-14

定时照片队列支持自动选择打印方向。

[比较版本 · v0.2.18…v0.2.19](https://github.com/hanxi/cups-web/compare/v0.2.18...v0.2.19)

### 新功能

- feat(scheduler): 为照片定时队列增加自动方向 ([`3178d02`](https://github.com/hanxi/cups-web/commit/3178d02ddd0fe3070bda9ff4c78f6825f89c8638))

## [v0.2.18](https://github.com/hanxi/cups-web/releases/tag/v0.2.18)

2026-10-14

支持驱动提供的纸张、介质和质量选项，并可在一次定时任务中打印多张照片。

[比较版本 · v0.2.17…v0.2.18](https://github.com/hanxi/cups-web/compare/v0.2.17...v0.2.18)

### 新功能

- feat(print): 支持驱动打印选项与照片队列批量执行 ([`567a64a`](https://github.com/hanxi/cups-web/commit/567a64accbdf3fe3ba904ffbcc81d7c71efbdfd0))

## [v0.2.17](https://github.com/hanxi/cups-web/releases/tag/v0.2.17)

2026-10-14

支持通过 Unix Socket 连接 CUPS、新增可选的 800 KB 图片压缩，并支持定时逐张打印照片队列。

[比较版本 · v0.2.16…v0.2.17](https://github.com/hanxi/cups-web/compare/v0.2.16...v0.2.17)

### 新功能

- feat(ipp): 支持通过 Unix Socket 连接 CUPS ([`268fb7d`](https://github.com/hanxi/cups-web/commit/268fb7d6f6130f3cc178dd7867773150b08b8e9f))
- feat(print): 增加可选的 800KB 图片压缩 ([`68acc23`](https://github.com/hanxi/cups-web/commit/68acc23f2c6e980c6a736e709a3265d15e9e5914))
- feat(print): 支持照片队列逐张定时打印 ([`13ea9e3`](https://github.com/hanxi/cups-web/commit/13ea9e3488f8f4ef4bef3f395e557af37aaab6d2))

## [v0.2.16](https://github.com/hanxi/cups-web/releases/tag/v0.2.16)

2026-10-12

新增连接外部 CUPS 的仅 Web 镜像。改进 HP 固件恢复、容器重启、扫描 DPI 和 Unicode 文件名支持，改用 img2pdf 合成扫描 PDF。

[比较版本 · v0.2.15…v0.2.16](https://github.com/hanxi/cups-web/compare/v0.2.15...v0.2.16)

### 新功能

- feat(docker): 新增连接外部 CUPS 的仅 Web 镜像 ([`b2a3082`](https://github.com/hanxi/cups-web/commit/b2a3082b635b7fd2abd0e5efadfdd69609200e52))
- feat(scan): dpi 支持设备上报档位与自定义输入 ([`04ff3b4`](https://github.com/hanxi/cups-web/commit/04ff3b4cf3006d25c3c89843330d27508976bfd7))

### 问题修复

- fix(docker): 持续恢复 HP 打印机固件并补充备选镜像链接 ([`93071c7`](https://github.com/hanxi/cups-web/commit/93071c749991a34184b84b9160e4d182a9102671))
- fix(driver): PostScript 类 PPD 不再被自动推荐，优先光栅路径 ([`edadc2a`](https://github.com/hanxi/cups-web/commit/edadc2ae611cc2158b6307b954f928199fd3bfd1))
- fix: prevent stale dbus pid after container restart (#116) ([`cae7075`](https://github.com/hanxi/cups-web/commit/cae7075fe656b417c767621a27edf0382a2aaa25))
- fix(scan): 自定义文件名支持中文等 Unicode 字符 ([`3310420`](https://github.com/hanxi/cups-web/commit/3310420cda9969a75d36a8cd0e37e01ca9ce802e))
- fix(scan): 扫描 PDF 合成从 gs 改用 img2pdf ([`b7d60b3`](https://github.com/hanxi/cups-web/commit/b7d60b30e0e79efb69b4d783293f4830b7da0884))

## [v0.2.15](https://github.com/hanxi/cups-web/releases/tag/v0.2.15)

2026-09-21

新增网页扫描和第三方 API 密钥。扫描设备发现支持缓存、启动预热和可用性探测，并修复部分 eSCL 网络扫描仪启动失败。

[比较版本 · v0.2.14…v0.2.15](https://github.com/hanxi/cups-web/compare/v0.2.14...v0.2.15)

### 新功能

- feat(scan): 新增扫描设备可用性探测,前端提示打不开的 SANE 后端(issue #111) ([`bcec1b4`](https://github.com/hanxi/cups-web/commit/bcec1b43e512c5167f349a89189104596a365d7b))
- feat(auth): 新增 API 密钥鉴权,支持第三方直接调用打印 API(issue #113) ([`ebf1f23`](https://github.com/hanxi/cups-web/commit/ebf1f23eaeb99a29c60bc9d72fa645bce76c5d32))
- feat: 新增扫描 Web 界面 (issue #111) ([`8b888db`](https://github.com/hanxi/cups-web/commit/8b888db482785c4699775a707ca5b4ef665516a5))

### 问题修复

- fix(scan): 补 escl 后端扫描区域,修复网络扫描仪 sane\_start Invalid argument(issue #112) ([`774b09d`](https://github.com/hanxi/cups-web/commit/774b09dd2c91a7167fdb722cbb59c34ad42c5884))

### 性能改进

- perf(scan): 设备发现加 TTL 缓存并启动预热,解决切页 17s 等待(#111) ([`6d34188`](https://github.com/hanxi/cups-web/commit/6d34188c85e84c20cc31d9d113cb288735e34c68))

### 文档

- docs(dev-flow): 补充阶段七回复 Issue 流程 ([`0e0d34d`](https://github.com/hanxi/cups-web/commit/0e0d34dffe3c0b0c7bb1ceb33899438c051a152c))

## [v0.2.14](https://github.com/hanxi/cups-web/releases/tag/v0.2.14)

2026-09-16

新增定时打印，支持一次性、每天、每周或每月执行。

[比较版本 · v0.2.13…v0.2.14](https://github.com/hanxi/cups-web/compare/v0.2.13...v0.2.14)

### 新功能

- feat: 新增定时打印功能,支持一次性与每日/每周/每月触发(issue #28) ([`5b1ed81`](https://github.com/hanxi/cups-web/commit/5b1ed81018f32802abd47c6294f905f4684edadb))

## [v0.2.13](https://github.com/hanxi/cups-web/releases/tag/v0.2.13)

2026-09-16

新增免登录访客模式、文字速印、打印任务查看和取消、图片旋转反色及多图网格。管理员可配置自定义 CSS、单任务页数和上传限制，并修复打印缩放、发票拼版及容器启动等问题。

[比较版本 · v0.2.12…v0.2.13](https://github.com/hanxi/cups-web/compare/v0.2.12...v0.2.13)

### 新功能

- feat(auth): 新增访客模式开关，内网免登录直达打印页(issue #55) ([`d445061`](https://github.com/hanxi/cups-web/commit/d445061b7bacb5266eccccbaa19cc2aa2fed9d62))
- feat(admin): 支持自定义 CSS 注入 (#57) ([`8bb2b8d`](https://github.com/hanxi/cups-web/commit/8bb2b8d250722c02204b90ba2b75cb064c641a9e))
- feat(admin): enforce per-job page &amp; upload size limits (#72) ([`d800e08`](https://github.com/hanxi/cups-web/commit/d800e08d1afd253a0843f37747198c87c86e065a))
- feat: 多图合一支持每页 N 张的网格排版(issue #37) ([`77e3074`](https://github.com/hanxi/cups-web/commit/77e30745e9de389017bc3a0b6e7ba4c0af7d9a98))
- feat(frontend): 新增文字速印模式,粘贴文字直接打印(issue #70) ([`431e0f6`](https://github.com/hanxi/cups-web/commit/431e0f6da24c64816e8ca8997272848cfc5446b2))
- feat: 新增 CUPS 任务查看与取消入口,支持自助清理卡住任务(issue #60) ([`1ad2bbf`](https://github.com/hanxi/cups-web/commit/1ad2bbfeb14c51aee42c5b508fe45526279d1930))
- feat: 图片打印支持逐图旋转与黑白反转 (#87) ([`6c01d2d`](https://github.com/hanxi/cups-web/commit/6c01d2d4e290de0f3e9eaf9babcad08361b8a415))

### 问题修复

- fix(frontend): 刷新按钮同步刷新打印机列表,修复拔插后下拉不更新(issue #50) ([`2aa47ff`](https://github.com/hanxi/cups-web/commit/2aa47ff66ff4843f538aabb92786846fdc12ffa0))
- fix(entrypoint): 单容器与宿主 cupsd 共存时跳过内嵌 cupsd,修复容器不断重启(issue #79) ([`2351431`](https://github.com/hanxi/cups-web/commit/235143166795337a42d451e63bb987efc92a4991))
- fix(entrypoint): 对齐 /etc/cups/ppd 权限为 root:lp,修复挂载卷下读不到 PPD ([`3df3632`](https://github.com/hanxi/cups-web/commit/3df36321c3d0dad1023aa929594bd68fc87fe81e))
- fix(print): 修复批量打印预览区显示占位文字（issue #77） ([`b20a6a3`](https://github.com/hanxi/cups-web/commit/b20a6a36966a26ee8fb0dbef7e0d430d7fd3f999))
- fix(compose): 过滤发票 PDF 稀疏附加页，修复 A5 拼版变 A4（issue #93） ([`6b9c267`](https://github.com/hanxi/cups-web/commit/6b9c267798b549741189705deb04fe0acd58b3cc))
- fix(print): 奇/偶数页强制单面输出，修复间隔空白页（issue #109） ([`50490f8`](https://github.com/hanxi/cups-web/commit/50490f89424feb4fd793e66050ac996da368c871))
- fix(print): 默认 printScaling 改为 auto，修复字体变大 2 页变 3 页（issue #47） ([`ddb8d44`](https://github.com/hanxi/cups-web/commit/ddb8d447550b53e650be2ddf619d2e09a8424bf3))
- fix(ipp): 移除 job-impressions 提示，修复 CUPS 后台页码 +1（issue #20） ([`180c992`](https://github.com/hanxi/cups-web/commit/180c9929857a877de460c7934fee5015c376bdef))
- fix(frontend): 移除打印机状态持续时间的墙钟 fallback ([`801f6dc`](https://github.com/hanxi/cups-web/commit/801f6dc31cb2df6301019d185788b52c2ff027f4))

## [v0.2.12](https://github.com/hanxi/cups-web/releases/tag/v0.2.12)

2026-09-14

容器默认使用 host 网络和 privileged 模式，改善网络发现、.local 解析和 ARM 上的 USB 打印机识别。开发构建统一使用 dev 标签。

[比较版本 · v0.2.11…v0.2.12](https://github.com/hanxi/cups-web/compare/v0.2.11...v0.2.12)

### 问题修复

- fix(docker): 默认启用 privileged 模式，修复 ARM 平台 USB 打印机不被识别的问题 ([`524c895`](https://github.com/hanxi/cups-web/commit/524c895c57be75376b6033e3a3fbad09c92f57a3))
- fix(docker): 改用 host 网络并删除宿主 dbus 挂载，修复网络打印机发现与 .local 解析（issue #107） ([`80ffb11`](https://github.com/hanxi/cups-web/commit/80ffb11c1cb212a6c644e44e9c02467e12964613))

### 文档

- docs(dev-flow): 新增 cups-web 项目开发流程 skill ([`b3cf8be`](https://github.com/hanxi/cups-web/commit/b3cf8be15ee085c76713fcd4ce1f67cc7ddfc22b))

### 维护

- chore(ci): master 分支产物 tag 改用 dev，避免与分支引用重名推送冲突 ([`280ed3f`](https://github.com/hanxi/cups-web/commit/280ed3fa84ef98f99f77ba9b594b40baabea603f))

## [v0.2.11](https://github.com/hanxi/cups-web/releases/tag/v0.2.11)

2026-09-04

将 pdftops 滤镜改为使用 Ghostscript 渲染，解决部分打印任务卡在处理中。

[比较版本 · v0.2.10…v0.2.11](https://github.com/hanxi/cups-web/compare/v0.2.10...v0.2.11)

### 问题修复

- fix(docker): pdftops 滤镜改用 Ghostscript 渲染，修复打印任务卡在 processing（issue #105） ([`18f12d2`](https://github.com/hanxi/cups-web/commit/18f12d209f726b5d9958f91aacb2a509c6be190f))

## [v0.2.10](https://github.com/hanxi/cups-web/releases/tag/v0.2.10)

2026-09-02

PPD 匹配支持 HP P1108 等系列近似机型。

[比较版本 · v0.2.9…v0.2.10](https://github.com/hanxi/cups-web/compare/v0.2.9...v0.2.10)

### 问题修复

- fix(driver): PPD 匹配引擎支持 HP P1108 等系列近似型号 ([`c495afe`](https://github.com/hanxi/cups-web/commit/c495afedbdbcc54d3c8de756a85412fd45d036d6))

## [v0.2.9](https://github.com/hanxi/cups-web/releases/tag/v0.2.9)

2026-08-31

改进服务端找不到文件转换工具时的错误提示。

[比较版本 · v0.2.8…v0.2.9](https://github.com/hanxi/cups-web/compare/v0.2.8...v0.2.9)

### 其他变更

- 优化文件转换工具缺失时的错误提示 ([`b513bb0`](https://github.com/hanxi/cups-web/commit/b513bb084359aa068308eac3b95600a3149eca8a))

## [v0.2.8](https://github.com/hanxi/cups-web/releases/tag/v0.2.8)

2026-08-25

修复反向代理后的登录误报。打印机列表显示 CUPS 队列描述，便于区分同型号设备。

[比较版本 · v0.2.7…v0.2.8](https://github.com/hanxi/cups-web/compare/v0.2.7...v0.2.8)

### 新功能

- feat: 打印机列表显示 CUPS 描述，区分同型号队列（issue #101） ([`078af9d`](https://github.com/hanxi/cups-web/commit/078af9d26cb41bd3fb652d06ac10489aecea06f6))

### 问题修复

- fix: 反向代理后登录误报「密码错误」，跨源防护补 X-Forwarded-Host（issue #99） ([`a8fcac2`](https://github.com/hanxi/cups-web/commit/a8fcac2403bd1320bbe85ef33a92b0022a76a5f6))

## [v0.2.7](https://github.com/hanxi/cups-web/releases/tag/v0.2.7)

2026-08-24

修复自定义缩放未生效及预览不同步的问题。改进驱动持久化，避免卸载时误删系统库，并修复 AirPrint 的 A4 选项。

[比较版本 · v0.2.6…v0.2.7](https://github.com/hanxi/cups-web/compare/v0.2.6...v0.2.7)

### 问题修复

- fix: 驱动持久化改为包级+文件级双通道，修复卸载删系统库与 AirPrint 无 A4 ([`5bb25de`](https://github.com/hanxi/cups-web/commit/5bb25debdf482c658446766c35145542b4b053eb))
- fix: 修复自定义缩放百分比完全不生效与预览不同步（issue #98） ([`04f2e25`](https://github.com/hanxi/cups-web/commit/04f2e252ecbb59f4a273a09ce46c268dbb5cf2c8))

### 维护

- style: gofmt 全仓库 ([`9b2fb2f`](https://github.com/hanxi/cups-web/commit/9b2fb2f2a09de2a43d0583a46e1f70f18040ffd1))

## [v0.2.6](https://github.com/hanxi/cups-web/releases/tag/v0.2.6)

2026-08-20

支持在打印选项中输入自定义缩放百分比。

[比较版本 · v0.2.5…v0.2.6](https://github.com/hanxi/cups-web/compare/v0.2.5...v0.2.6)

### 新功能

- feat: 新增自定义缩放百分比功能 ([`968670b`](https://github.com/hanxi/cups-web/commit/968670b2a78eeef898b2681757d304780a063d7f))

### 文档

- docs: README Star History 图表切换到 star-history.dera.page (#96) ([`044e6cc`](https://github.com/hanxi/cups-web/commit/044e6cc6acbabe5cbad91f095ee4ab43ab056c5b))

## [v0.2.5](https://github.com/hanxi/cups-web/releases/tag/v0.2.5)

2026-08-10

将 D-Bus socket 挂载点修正为 /run/dbus/system_bus_socket。

[比较版本 · v0.2.4…v0.2.5](https://github.com/hanxi/cups-web/compare/v0.2.4...v0.2.5)

### 问题修复

- fix: D-Bus 挂载点改为 /run/dbus/system\_bus\_socket（issue #94） ([`adf75bb`](https://github.com/hanxi/cups-web/commit/adf75bbf25bd1b23026e151b256bc06cdc58cf8f))

## [v0.2.4](https://github.com/hanxi/cups-web/releases/tag/v0.2.4)

2026-08-10

通过挂载宿主机 D-Bus socket 支持 AirPrint 设备发现。

[比较版本 · v0.2.3…v0.2.4](https://github.com/hanxi/cups-web/compare/v0.2.3...v0.2.4)

### 其他变更

- 挂载宿主机 D-Bus socket 以支持 AirPrint 发现（issue #94） ([`c7e4ded`](https://github.com/hanxi/cups-web/commit/c7e4ded5e5ff1f076e420e6bc875cb988917141b))

## [v0.2.3](https://github.com/hanxi/cups-web/releases/tag/v0.2.3)

2026-07-30

与 [v0.2.2](https://github.com/hanxi/cups-web/releases/tag/v0.2.2) 使用同一提交。

## [v0.2.2](https://github.com/hanxi/cups-web/releases/tag/v0.2.2)

2026-07-28

将 CUPS 和 cups-web 合并为一个容器，支持在网页中安装和持久保存驱动，并新增 PPD 候选匹配及 IPP Everywhere 支持。

[比较版本 · v0.2.0…v0.2.2](https://github.com/hanxi/cups-web/compare/v0.2.0...v0.2.2)

### 新功能

- feat(driver): PPD 候选打分引擎 + IPP Everywhere 支持 + 候选选择 UI ([`c16551f`](https://github.com/hanxi/cups-web/commit/c16551fe40bfc406e1655240c564363781d0f2f3))
- feat: 合并 CUPS + cups-web 为单容器，驱动手动安装持久化 + Web 管理界面 ([`c301a4c`](https://github.com/hanxi/cups-web/commit/c301a4cdeb79b395fd8b542171402e2aeca05328))

### 问题修复

- fix(driver): 修复 renamedFrom 逻辑反转、mediaSourceCount 覆盖、err 遮蔽与 limit 解析 ([`97c4294`](https://github.com/hanxi/cups-web/commit/97c42940a57503284e963a1118110bd55f6d2cef))
- fix(scripts): 修复 cupsd 重启风暴、EXIT trap 覆盖与 manifest 污染系统文件 ([`cb78941`](https://github.com/hanxi/cups-web/commit/cb78941f99417faa2b7e86bdfe17913867217609))
- fix(driver): 修复驱动管理 API 契约错位、同步安装被超时掐断等问题 ([`af76f31`](https://github.com/hanxi/cups-web/commit/af76f3194b571732fd4ddbdadc4b46539d8e2872))
- fix(docker): cups-builder 阶段补 ca-certificates，修复镜像构建失败 ([`47c3d98`](https://github.com/hanxi/cups-web/commit/47c3d9818f90d3e902b696a6c8ba68febaabaabe))
- fix(docker): add apparmor:unconfined security\_opt for PVE LXC compatibility (#91) ([`96708d2`](https://github.com/hanxi/cups-web/commit/96708d255bf6164f6850532bca566cd47e881030))
- fix: polyfill Promise.withResolvers 修复旧内核浏览器 PDF 预览失败 (Issue #89) ([`1017026`](https://github.com/hanxi/cups-web/commit/1017026c5e40df97f612b365b3000d52d2873326))

### 文档

- docs: 精简 AGENTS.md，深度内容拆分到 docs/ 目录 ([`242f8ef`](https://github.com/hanxi/cups-web/commit/242f8ef43626fa8007ce6bd78ae9d5496d8ee2e6))
- docs: 同步单容器与驱动管理的文档，补回被删的 compose 注释 ([`5e2f577`](https://github.com/hanxi/cups-web/commit/5e2f577768dfc8f9b571a894d3d3bc117c245129))

## [v0.2.0](https://github.com/hanxi/cups-web/releases/tag/v0.2.0)

2026-07-10

新增进纸盒选择、一张多页、逐份整理及带完整参数的重打；改进 USB 热插拔、HP 1020 AirPrint、旧浏览器 PDF 预览、手机菜单和请求防护。

[比较版本 · v0.1.12…v0.2.0](https://github.com/hanxi/cups-web/compare/v0.1.12...v0.2.0)

### 新功能

- feat: 重新打印支持完整打印选项并精确预填首次设置 (Issue #68) ([`ecd0be5`](https://github.com/hanxi/cups-web/commit/ecd0be550d24938428177d16f583ae617741b0d5))
- feat: 打印支持选择进纸盒 (Issue #75) ([`1294a64`](https://github.com/hanxi/cups-web/commit/1294a641ff135516d016cef06550f0b326290506))
- feat: 一张多页(N-up)打印 (Issue #78) ([`aac193d`](https://github.com/hanxi/cups-web/commit/aac193d594f273b951a821dcd698571d511287c4))
- feat: prioritize Noto Sans font on Windows OS (#84) ([`718bce6`](https://github.com/hanxi/cups-web/commit/718bce698bb4113d6742537c1da69dbb2e66f05b))

### 问题修复

- fix: lucide 图标离线内联，修复移动端汉堡菜单按钮不可见 ([`1727780`](https://github.com/hanxi/cups-web/commit/1727780e7764c0d36107bb03ded8a1ef9c6821e3))
- fix: polyfill Uint8Array base64/hex 修复旧内核浏览器 PDF 预览失败 (Issue #86) ([`df8ce65`](https://github.com/hanxi/cups-web/commit/df8ce65b855beea0ce57dbca745a7081852c48fb))
- fix: CSP connect-src 补充 blob: 以修复 PDF 预览加载失败 (Issue #86) ([`d1f7c29`](https://github.com/hanxi/cups-web/commit/d1f7c29e487d8ce3e80b2f372d54096d42b87b8e))
- fix: HP 1020 队列显式设 media-ready=A4 修复 AirPrint 无法选 A4 (Issue #82) ([`bde6658`](https://github.com/hanxi/cups-web/commit/bde6658a3d9ec6bede53ac9b62e26c1b5da849bc))
- fix: 安全加固(SSRF/登录限速/CSRF/安全响应头等) ([`75491b2`](https://github.com/hanxi/cups-web/commit/75491b23f315532be96359c52cf99c1481ed7d92))
- fix: USB 打印机支持热插拔 (Issue #81) ([`f210364`](https://github.com/hanxi/cups-web/commit/f21036444c3866e12796fa27bd303d0cf34be9a1))
- fix: 多份打印改为逐份整理输出 (Issue #85) ([`03b4b2b`](https://github.com/hanxi/cups-web/commit/03b4b2bffb3f2e3957dc58c837f76c80e31fd58b))

### 维护

- refactor: 移动端顶栏打印/管理/登出折叠为汉堡菜单 ([`52e398a`](https://github.com/hanxi/cups-web/commit/52e398a780dfea2fde96de2bb2875f65fd275aed))
- refactor: potential path traversal in file uploads (#74) ([`f245ee4`](https://github.com/hanxi/cups-web/commit/f245ee460f2c4979f24e35155c97973b133d7b15))

## [v0.1.12](https://github.com/hanxi/cups-web/releases/tag/v0.1.12)

2026-06-17

新增打印水印，补齐 cups-web 镜像的字体，并修复 Docker 构建的磁盘空间问题。

[比较版本 · v0.1.11…v0.1.12](https://github.com/hanxi/cups-web/compare/v0.1.11...v0.1.12)

### 新功能

- feat: 打印水印功能 (Issue #73) ([`5550806`](https://github.com/hanxi/cups-web/commit/55508067f8b706017deefd14713b7c6b0339369b))
- feat: cups-web 镜像补齐 cups 镜像的字体包 ([`a5167b2`](https://github.com/hanxi/cups-web/commit/a5167b2a8b35a64d6441251ffb7aa197ce62e675))

### 问题修复

- fix: Docker CI 释放磁盘空间 + 升级 actions 解决 Node.js 20 弃用 ([`7879624`](https://github.com/hanxi/cups-web/commit/7879624f3cf06d454992d887f2c424a711a3f3c7))

## [v0.1.11](https://github.com/hanxi/cups-web/releases/tag/v0.1.11)

2026-06-16

支持从打印记录重新打印、关闭历史保存，并修复历史清理。补充 CUPS 驱动、HP foo2zjs 固件和中西文字体。

[比较版本 · v0.1.10…v0.1.11](https://github.com/hanxi/cups-web/compare/v0.1.10...v0.1.11)

### 新功能

- feat: 补充 CUPS 驱动包、HP foo2zjs 固件和中西文字体 ([`6226561`](https://github.com/hanxi/cups-web/commit/6226561078643b6c4ca043f5284871f727e0c39a))
- feat: 打印记录重新打印 + 清理修复 + 不保存历史选项 (Issue #68, #69) ([`d5fcb5c`](https://github.com/hanxi/cups-web/commit/d5fcb5cc79858aaca5f485b5343c2da4612823e9))

### 文档

- docs: AGENTS.md 补充 Git 提交约定，禁止 AI 署名行 ([`afaf259`](https://github.com/hanxi/cups-web/commit/afaf25953139c94a9723fc45212d008c34ec4de7))

## [v0.1.10](https://github.com/hanxi/cups-web/releases/tag/v0.1.10)

2026-06-13

身份证裁剪支持任意角度旋转。

[比较版本 · v0.1.9…v0.1.10](https://github.com/hanxi/cups-web/compare/v0.1.9...v0.1.10)

### 新功能

- feat: 身份证裁剪支持任意角度旋转 (Issue #67) ([`111418c`](https://github.com/hanxi/cups-web/commit/111418cc0cc4131bfe5b4ad6a263fdc5dbe3c14b))

## [v0.1.9](https://github.com/hanxi/cups-web/releases/tag/v0.1.9)

2026-06-12

身份证打印支持裁剪、旋转和 A5 版面，修复发票拼接的重复内容及异常 PDF 解析崩溃。

[比较版本 · v0.1.8…v0.1.9](https://github.com/hanxi/cups-web/compare/v0.1.8...v0.1.9)

### 新功能

- feat: 身份证打印支持裁剪旋转和 A5 版面 ([`8dd6eb6`](https://github.com/hanxi/cups-web/commit/8dd6eb6fbafe974d9edbf7420c49d28e4c39c728))

### 问题修复

- fix: 发票拼接多张 PDF 显示相同内容 + gofpdi 解析异常 PDF 崩溃 ([`e010591`](https://github.com/hanxi/cups-web/commit/e010591331cd8353c2ddd74c837d1ee9454a1a76))

## [v0.1.8](https://github.com/hanxi/cups-web/releases/tag/v0.1.8)

2026-06-11

补齐 cropperjs 的锁定依赖，修复 Docker 构建。

[比较版本 · v0.1.7…v0.1.8](https://github.com/hanxi/cups-web/compare/v0.1.7...v0.1.8)

### 问题修复

- fix: 同步 package-lock.json，补充 cropperjs 依赖修复 Docker 构建 ([`1b5ae10`](https://github.com/hanxi/cups-web/commit/1b5ae10bbeaac8926e47045bcfa4734e1b4ad030))

## [v0.1.7](https://github.com/hanxi/cups-web/releases/tag/v0.1.7)

2026-06-11

新增标准、发票和身份证打印模式，并通过系统字体回退修复 Chrome 的中文 PDF 预览乱码。

[比较版本 · v0.1.6…v0.1.7](https://github.com/hanxi/cups-web/compare/v0.1.6...v0.1.7)

### 新功能

- feat: 支持打印模式切换（标准/发票/身份证）(Issue #65) ([`f731b2e`](https://github.com/hanxi/cups-web/commit/f731b2eb87aa4c791d5215aac535aa41f884a53f))

### 问题修复

- fix: PDF 预览启用系统字体回退，修复 Chrome 中文乱码 (Close #66) ([`4088cc0`](https://github.com/hanxi/cups-web/commit/4088cc0df87952a29becd52b891c4d636552b370))

## [v0.1.6](https://github.com/hanxi/cups-web/releases/tag/v0.1.6)

2026-06-09

支持混合文件批量打印和偶数页倒序，上传限制从 64 MB 提至 512 MB。管理页可立即清理历史，打印机状态计时和高级选项折叠状态也有改进。

[比较版本 · v0.1.5…v0.1.6](https://github.com/hanxi/cups-web/compare/v0.1.5...v0.1.6)

### 新功能

- feat: 支持手动双面打印偶数页倒序 (Issue #56) ([`6c261d7`](https://github.com/hanxi/cups-web/commit/6c261d74a5342bbcd24341a3e0e528bac3826fb9))
- feat: 实现多个 issue 修复和功能增强 ([`94b6583`](https://github.com/hanxi/cups-web/commit/94b6583a27e188e6abea3854bccab7ab4640b4bd))

### 问题修复

- fix: 页面子集选项去掉多余的"仅"字 ([`6aa246e`](https://github.com/hanxi/cups-web/commit/6aa246e960b6eaad90f48634ce1ac2e7bf0adce2))

## [v0.1.5](https://github.com/hanxi/cups-web/releases/tag/v0.1.5)

2026-05-20

为 HP LaserJet 1020 补充容器启动时的固件加载流程。

[比较版本 · v0.1.4…v0.1.5](https://github.com/hanxi/cups-web/compare/v0.1.4...v0.1.5)

### 问题修复

- fix: 尝试修复问题 #48 ([`538f5e8`](https://github.com/hanxi/cups-web/commit/538f5e86345a62fd6ba31efc8427fcce2f97ebad))

## [v0.1.4](https://github.com/hanxi/cups-web/releases/tag/v0.1.4)

2026-05-19

修复持续集成和构建流程。

[比较版本 · v0.1.3…v0.1.4](https://github.com/hanxi/cups-web/compare/v0.1.3...v0.1.4)

### 问题修复

- fix: CI ([`d09ce17`](https://github.com/hanxi/cups-web/commit/d09ce17432aad97e5ef39bf804b3a193deb80b83))
- fix: CI ([`e2f03bf`](https://github.com/hanxi/cups-web/commit/e2f03bff77ab1fe162eb4f08c93289d91b704613))
- fix: CI ([`3e7880c`](https://github.com/hanxi/cups-web/commit/3e7880cf46fcb5c53cd83585ecbb0aa8eeba5e89))
- fix: CI ([`3cead32`](https://github.com/hanxi/cups-web/commit/3cead321fdca3770c449b48e9c88984ba6cff115))

## [v0.1.3](https://github.com/hanxi/cups-web/releases/tag/v0.1.3)

2026-05-19

修复部分设备运行二进制失败、多张大图合并超限及 HP 1020 在 AirPrint 中选不到 A4 的问题，补齐 Epson ESC/P-R 2 驱动。

[比较版本 · v0.1.2…v0.1.3](https://github.com/hanxi/cups-web/compare/v0.1.2...v0.1.3)

### 问题修复

- fix: 部分设备二进制安装报错 #49 ([`0f1fd39`](https://github.com/hanxi/cups-web/commit/0f1fd39bf7e2019212f76cdc2b28a7afb12e888b))
- fix: 不自动gs处理pdf #47 ([`8a84c6f`](https://github.com/hanxi/cups-web/commit/8a84c6f2b3e7b5fc5ce397f7df08ac0bc9e3189a))
- fix: 苹果 AirPrint 选不到 A4 纸（HP1020 默认纸张 Letter→A4） #48 ([`3c2ba42`](https://github.com/hanxi/cups-web/commit/3c2ba420adcd382f431a9f3a3f0f5fd242d48149))
- fix: 多张大图合并成PDF时报错：服务端转换失败：Request Entity Too Large #42 ([`8021506`](https://github.com/hanxi/cups-web/commit/80215064c09a3aad826d47f556cc99d309faa89a))

### 其他变更

- Epson ESC/P-R 2 完整驱动 #30 ([`3d21045`](https://github.com/hanxi/cups-web/commit/3d21045271f910a6811e076500b8982ddcf63dc7))

## [v0.1.2](https://github.com/hanxi/cups-web/releases/tag/v0.1.2)

2026-05-12

新增夏普 MX-C2622R、HP LaserJet 1020/1020 Plus 和佳能 LBP2900 驱动，修复历史文件下载及佳能驱动安装。

[比较版本 · v0.1.1…v0.1.2](https://github.com/hanxi/cups-web/compare/v0.1.1...v0.1.2)

### 新功能

- feat: 夏普Sharp-MX-C2622R驱动 #39 ([`a39d17c`](https://github.com/hanxi/cups-web/commit/a39d17c8aeecf6046367f2b04dacfd511556b4c8))
- feat: HP1020/HP1020PLUS驱动支持 #40 ([`975d531`](https://github.com/hanxi/cups-web/commit/975d531c78337062f2735b0eba9ffd4fc67e6236))
- feat: 新增佳能LBP2900驱动 #43 ([`0f90f52`](https://github.com/hanxi/cups-web/commit/0f90f52187a077c889563287080fdab04633183b))

### 问题修复

- fix: 修复下载历史文件失败问题 #44 ([`f53c832`](https://github.com/hanxi/cups-web/commit/f53c83239e888a26404f2b013ae1fc4205c263b5))
- fix: 驱动安装失败问题 #34 ([`d90e280`](https://github.com/hanxi/cups-web/commit/d90e280c9da8ce6f09a7e2ad2da139d8980f0bc8))

### 其他变更

- Update README.md ([`a7a8776`](https://github.com/hanxi/cups-web/commit/a7a877664b0527bef963b8b7700991a0773a0407))

## [v0.1.1](https://github.com/hanxi/cups-web/releases/tag/v0.1.1)

2026-05-06

新增柯尼卡美能达 bizhub 3000MF 和佳能 UFR II/UFR II LT 驱动。

[比较版本 · v0.1.0…v0.1.1](https://github.com/hanxi/cups-web/compare/v0.1.0...v0.1.1)

### 新功能

- feat: 新增 柯尼卡美能达 bizhub 3000MF 驱动 close #35 ([`f124ab1`](https://github.com/hanxi/cups-web/commit/f124ab129dc1270eab990ed1199c723064c07699))
- feat: 新增 柯尼卡美能达 bizhub 3000MF 驱动 close #35 ([`710a119`](https://github.com/hanxi/cups-web/commit/710a1196d0fd17fe1911910ec3115e55f91e8e6f))

### 其他变更

- CI ([`1bd5414`](https://github.com/hanxi/cups-web/commit/1bd5414820f338fd7637144aa0d27d233245f7d8))
- doc ([`8613cd9`](https://github.com/hanxi/cups-web/commit/8613cd98d94aa66f9eb036a38ba1100da9d52074))
- 新增佳能 UFR II/UFRII LT的驱动 close #34 ([`4fc2fe5`](https://github.com/hanxi/cups-web/commit/4fc2fe5620cc7d42b17787d3b5d0aa28aab9315b))

## [v0.1.0](https://github.com/hanxi/cups-web/releases/tag/v0.1.0)

2026-05-06

修复 Epson ESC/P-R 2 驱动在 Debian trixie 和 GCC 15 下的编译问题，并为驱动增加镜像下载地址。

[比较版本 · v0.0.22…v0.1.0](https://github.com/hanxi/cups-web/compare/v0.0.22...v0.1.0)

### 问题修复

- fix: resolve escpr2 gcc C23 compilation errors by wrapping compiler with -std=gnu17 ([`a3658df`](https://github.com/hanxi/cups-web/commit/a3658df3342261631acfe823f2bbb984e910b212))
- fix: 将 CFLAGS/CXXFLAGS 直接传入 configure 参数，修复 GCC 15 C23 严格模式编译错误 ([`80b3468`](https://github.com/hanxi/cups-web/commit/80b34687767a49d2c9ca5eee759a1b96d4ea3a14))
- fix: 修复 ESC/P-R 2 驱动在 gcc 15/Debian trixie 下的 C23 编译错误 ([`4eba168`](https://github.com/hanxi/cups-web/commit/4eba1682694a999d623a7aab686d40fa0804eafa))
- fix: CI ([`a2758a2`](https://github.com/hanxi/cups-web/commit/a2758a2ff15e9be37e4616a75e7605f739ec57cd))

### 维护

- ci: add escpr2 mirror release URL and prefer mirror in cups/Dockerfile; enforce gnu17 when building escpr2 ([`b4815b0`](https://github.com/hanxi/cups-web/commit/b4815b08dbbe0f25f45fb9769ed75665a42de13a))

### 其他变更

- CI ([`9c0ec60`](https://github.com/hanxi/cups-web/commit/9c0ec60cafc699fd3734e6bb91ca54cd642e3a21))
- CI ([`7d4bb04`](https://github.com/hanxi/cups-web/commit/7d4bb0488e05ced5c313fb417e981d7644d7e117))
- CI ([`6b1ef00`](https://github.com/hanxi/cups-web/commit/6b1ef00dd804f139754646382ef5fd827696ec33))
- CI ([`18300cf`](https://github.com/hanxi/cups-web/commit/18300cf7790244abc3aa3c9586aec69c3b634f47))

## [v0.0.22](https://github.com/hanxi/cups-web/releases/tag/v0.0.22)

2026-05-05

支持 Brother DCP-T425W 等可通过 IPP Everywhere 使用的打印机。

[比较版本 · v0.0.21…v0.0.22](https://github.com/hanxi/cups-web/compare/v0.0.21...v0.0.22)

### 新功能

- feat(cups): 支持 Brother DCP-T425W 等 IPP Everywhere 机型 (#32) ([`617ef94`](https://github.com/hanxi/cups-web/commit/617ef944d1d475e909677326d7e18ee2eae63f19))

### 其他变更

- CI ([`de0d2bb`](https://github.com/hanxi/cups-web/commit/de0d2bb55d0cf1e2a2f40ca2505d506f4863b702))

## [v0.0.21](https://github.com/hanxi/cups-web/releases/tag/v0.0.21)

2026-05-04

改进中文字体处理并增补 Epson 打印机驱动。

[比较版本 · v0.0.20…v0.0.21](https://github.com/hanxi/cups-web/compare/v0.0.20...v0.0.21)

### 新功能

- feat: 优化中文字体问题 ([`2d4e6a2`](https://github.com/hanxi/cups-web/commit/2d4e6a2f754789e62940bea5cf3926cdc965cc21))
- feat: 新增驱动 #30 ([`70ec37c`](https://github.com/hanxi/cups-web/commit/70ec37c90a15e122c7f5bf0a9de087d21f55902f))

### 问题修复

- fix: 中文乱码问题 ([`f152d3c`](https://github.com/hanxi/cups-web/commit/f152d3c6f27a41a01593e7ebd19df9e75de72806))
- fix: 中文乱码问题 ([`6dd1e78`](https://github.com/hanxi/cups-web/commit/6dd1e783f2f82f812028b480031b1b1174eccea9))
- fix: 中文乱码问题 ([`22aa866`](https://github.com/hanxi/cups-web/commit/22aa8660f665efc07cf2676483b817b29b0ef45a))
- fix: 中文乱码问题 ([`5332ce6`](https://github.com/hanxi/cups-web/commit/5332ce6c2c566b52f61150805fad9a9e55bd3697))
- fix: 中文乱码问题 ([`99d4103`](https://github.com/hanxi/cups-web/commit/99d4103df8ad353928b83b9dd1a1b8edd5e6269e))
- fix: 优化字体显示 #24 ([`8d991ff`](https://github.com/hanxi/cups-web/commit/8d991ffc476c1756940e9a9f456e76eaf7302ad2))
- fix: 优化字体显示 #24 ([`7679215`](https://github.com/hanxi/cups-web/commit/767921573e857db98c1a87e2d5bc7f4661531fdb))
- fix: 尝试修复中文字体问题 ([`a2398d6`](https://github.com/hanxi/cups-web/commit/a2398d61dbf565e5b3aab899241336f487ff6ee5))

### 其他变更

- CI ([`ee1c52a`](https://github.com/hanxi/cups-web/commit/ee1c52aeb8620708a93f2b1cb78bbe790627b985))
- CI ([`3708fb7`](https://github.com/hanxi/cups-web/commit/3708fb76f4b9fdb775c17284a0b359e02fdef801))

## [v0.0.20](https://github.com/hanxi/cups-web/releases/tag/v0.0.20)

2026-05-03

支持只打印奇数页或偶数页。

[比较版本 · v0.0.19…v0.0.20](https://github.com/hanxi/cups-web/compare/v0.0.19...v0.0.20)

### 新功能

- feat: 支持奇数偶数页打印 close #27 ([`089734f`](https://github.com/hanxi/cups-web/commit/089734f32d461074d38479d918d342fa3f8d4cc5))

### 其他变更

- doc ([`f1280bd`](https://github.com/hanxi/cups-web/commit/f1280bd59182aaf110e54695255f3ebd5077ab1f))

## [v0.0.19](https://github.com/hanxi/cups-web/releases/tag/v0.0.19)

2026-04-30

新增版本号显示和更多构建平台，补充 Epson ESC/P-R 驱动，并调整 PDF 处理和 Docker 构建。

[比较版本 · v0.0.18…v0.0.19](https://github.com/hanxi/cups-web/compare/v0.0.18...v0.0.19)

### 新功能

- feat: 新增版本号显示 close #26 ([`4baf836`](https://github.com/hanxi/cups-web/commit/4baf83654aba733f153346c3d33e48596dec917c))
- feat: 支持更多平台 ([`5a6f0a9`](https://github.com/hanxi/cups-web/commit/5a6f0a9a981467fc20470f4560d40e36484f474c))

### 问题修复

- fix: close #25 ([`1bd2380`](https://github.com/hanxi/cups-web/commit/1bd2380d9b12287c24ad72fe521d557f6c017732))
- fix: docker编译问题 ([`b8c6e4d`](https://github.com/hanxi/cups-web/commit/b8c6e4d366dc9174970a319d47afa7a08892ac45))

### 其他变更

- CI ([`20cba7b`](https://github.com/hanxi/cups-web/commit/20cba7b68e8919de61a3b450f77b64f145ef205d))
- CI ([`14ade54`](https://github.com/hanxi/cups-web/commit/14ade54df1501a8b9d8e84f674cb179c9f422b44))
- CI ([`a37974c`](https://github.com/hanxi/cups-web/commit/a37974c5d979d1c18a57b2e5cd0ec14d56820e8a))
- Update lenientArgs for PDF processing settings ([`ed0a852`](https://github.com/hanxi/cups-web/commit/ed0a852c35e68e767bbc69cbee06bdd21baaf9d2))

## [v0.0.18](https://github.com/hanxi/cups-web/releases/tag/v0.0.18)

2026-04-30

继续改进特殊 PDF 格式的兼容性。

[比较版本 · v0.0.17…v0.0.18](https://github.com/hanxi/cups-web/compare/v0.0.17...v0.0.18)

### 问题修复

- fix: 尝试兼容特殊 PDF 格式 see #24 ([`90acbd0`](https://github.com/hanxi/cups-web/commit/90acbd0f7a35369f588bb15937d1a5464f90c75f))

## [v0.0.17](https://github.com/hanxi/cups-web/releases/tag/v0.0.17)

2026-04-30

改进特殊 PDF 的兼容性和大图转换 PDF 的处理。

[比较版本 · v0.0.16…v0.0.17](https://github.com/hanxi/cups-web/compare/v0.0.16...v0.0.17)

### 问题修复

- fix: 尝试兼容部分 PDF 格式 see #24 , 优化大图片转 PDF 问题 see #22 ([`93a3f29`](https://github.com/hanxi/cups-web/commit/93a3f29a47af8b7ac48e4b37c7d740ac777e3859))
- fix: 兼容部分 PDF 格式 #24 ([`bc9ac98`](https://github.com/hanxi/cups-web/commit/bc9ac982a5d8e18b54f8b44239e9f369affa3869))

## [v0.0.16](https://github.com/hanxi/cups-web/releases/tag/v0.0.16)

2026-04-29

将文件格式转换移至服务端，解决部分浏览器无法生成预览 PDF 的问题。

[比较版本 · v0.0.15…v0.0.16](https://github.com/hanxi/cups-web/compare/v0.0.15...v0.0.16)

### 问题修复

- fix: 改为使用后端转换格式，彻底解决部分浏览器无法转pdf的问题 close #22 ([`c747364`](https://github.com/hanxi/cups-web/commit/c74736463a258e723ae47101e6818dfbf8cb7aad))

### 其他变更

- doc ([`59bae23`](https://github.com/hanxi/cups-web/commit/59bae2379544614c4f99b09402dfe8d5a85a02fc))

## [v0.0.15](https://github.com/hanxi/cups-web/releases/tag/v0.0.15)

2026-04-29

补充赞赏入口并更新项目文档。

[比较版本 · v0.0.14…v0.0.15](https://github.com/hanxi/cups-web/compare/v0.0.14...v0.0.15)

### 其他变更

- sponsor ([`f32a37b`](https://github.com/hanxi/cups-web/commit/f32a37b0c6c4f8add9ee9465e8c12472c45d30bd))
- doc ([`f5b572b`](https://github.com/hanxi/cups-web/commit/f5b572ba645018bcbea9e85edc4571623504875e))
- doc ([`e2be29c`](https://github.com/hanxi/cups-web/commit/e2be29ca124962426597d3bf8a220611cf310a10))

## [v0.0.14](https://github.com/hanxi/cups-web/releases/tag/v0.0.14)

2026-04-28

继续优化布局，修复手机上的预览页码排布。

[比较版本 · v0.0.13…v0.0.14](https://github.com/hanxi/cups-web/compare/v0.0.13...v0.0.14)

### 新功能

- feat: 继续优化布局 ([`5518bcf`](https://github.com/hanxi/cups-web/commit/5518bcf00b5aad870dffb3b711743acbdaac4bb4))

### 问题修复

- fix: 移动端预览页码布局问题 ([`1533f9d`](https://github.com/hanxi/cups-web/commit/1533f9d1f4c6587d6b187388a01fcdb1bb5e9cea))

## [v0.0.13](https://github.com/hanxi/cups-web/releases/tag/v0.0.13)

2026-04-28

修复手机上由图片转换的 PDF 无法预览的问题，并改进布局。

[比较版本 · v0.0.12…v0.0.13](https://github.com/hanxi/cups-web/compare/v0.0.12...v0.0.13)

### 新功能

- feat: 优化布局 see #21 ([`bfe978a`](https://github.com/hanxi/cups-web/commit/bfe978a2d377627c3f8be5d7360f2495b886f2f8))

### 问题修复

- fix: 修复手机上图片转pdf无法预览问题 close #22 ([`7ec2f43`](https://github.com/hanxi/cups-web/commit/7ec2f4354758bd1e927f5fcc6331b886b9959b98))

## [v0.0.12](https://github.com/hanxi/cups-web/releases/tag/v0.0.12)

2026-04-26

修复网页提交的打印任务在 CUPS 中多计一页的问题。

[比较版本 · v0.0.11…v0.0.12](https://github.com/hanxi/cups-web/compare/v0.0.11...v0.0.12)

### 问题修复

- fix: 通过网页打印，cups后台页码会+1 close #20 ([`819ae20`](https://github.com/hanxi/cups-web/commit/819ae20c4d7155f5dedf721db6e1c5500f9c85d8))

## [v0.0.11](https://github.com/hanxi/cups-web/releases/tag/v0.0.11)

2026-04-26

支持一次选择多张图片打印，修复手机首页过长及竖向预览的问题。

[比较版本 · v0.0.10…v0.0.11](https://github.com/hanxi/cups-web/compare/v0.0.10...v0.0.11)

### 新功能

- feat: 支持选择多个图片打印 close #18 ([`83d55b3`](https://github.com/hanxi/cups-web/commit/83d55b3598ba6778638f43a1d0ef4e71eed2d48d))

### 问题修复

- fix: 移动端页面首页太长 close #17 ([`d65a82f`](https://github.com/hanxi/cups-web/commit/d65a82fec9d88eb7c02a5b56509ad12d34e5e0ab))
- fix: 修复移动端竖向预览问题 close #13 ([`5483aae`](https://github.com/hanxi/cups-web/commit/5483aae95ca0fa67fc5e8b9b3030c1e112cf89e1))

## [v0.0.10](https://github.com/hanxi/cups-web/releases/tag/v0.0.10)

2026-04-25

优化手机上的布局。

[比较版本 · v0.0.9…v0.0.10](https://github.com/hanxi/cups-web/compare/v0.0.9...v0.0.10)

### 新功能

- feat: 优化移动端布局 ([`ac0656b`](https://github.com/hanxi/cups-web/commit/ac0656bcbaafc3653c21bb75c974eeb008c01c86))

## [v0.0.9](https://github.com/hanxi/cups-web/releases/tag/v0.0.9)

2026-04-24

更新 Go 工具链并调整网页布局。

[比较版本 · v0.0.8…v0.0.9](https://github.com/hanxi/cups-web/compare/v0.0.8...v0.0.9)

### 新功能

- feat: 优化布局 ([`0ec6e7a`](https://github.com/hanxi/cups-web/commit/0ec6e7ac9a2603571aaa07b270a5e4cac34714f7))

### 其他变更

- update go ([`dce9b8c`](https://github.com/hanxi/cups-web/commit/dce9b8c67de1e05160a0babcd5c9c11f1491cb77))

## [v0.0.8](https://github.com/hanxi/cups-web/releases/tag/v0.0.8)

2026-04-17

修复 PDF 预览问题。

[比较版本 · v0.0.7…v0.0.8](https://github.com/hanxi/cups-web/compare/v0.0.7...v0.0.8)

### 问题修复

- fix: pdf预览问题修复 ([`f066dcd`](https://github.com/hanxi/cups-web/commit/f066dcde82a99b32e59bdb487ddfe10000fa5ec7))

## [v0.0.7](https://github.com/hanxi/cups-web/releases/tag/v0.0.7)

2026-04-17

修复横向打印及其他打印问题。

[比较版本 · v0.0.6…v0.0.7](https://github.com/hanxi/cups-web/compare/v0.0.6...v0.0.7)

### 问题修复

- fix: 修复横向打印问题 close #14 ([`949fcf0`](https://github.com/hanxi/cups-web/commit/949fcf0ce6c713cf9bccfbef4a64a8010b23231a))
- fix: 修复打印问题 ([`cf6360f`](https://github.com/hanxi/cups-web/commit/cf6360ff8ffa3c66388d518ac9487300f1fa562b))

### 其他变更

- update ([`567ca38`](https://github.com/hanxi/cups-web/commit/567ca38d58efe134fb4255dbb229e056b59f6c7e))

## [v0.0.6](https://github.com/hanxi/cups-web/releases/tag/v0.0.6)

2026-04-17

修复打印提交失败的问题。

[比较版本 · v0.0.5…v0.0.6](https://github.com/hanxi/cups-web/compare/v0.0.5...v0.0.6)

### 问题修复

- fix: 打印不了的问题 ([`bef56d9`](https://github.com/hanxi/cups-web/commit/bef56d95435eb10c499b1334cd94e79da98ea2eb))

## [v0.0.5](https://github.com/hanxi/cups-web/releases/tag/v0.0.5)

2026-04-17

将 Docker 构建所用的 Go 基础镜像升级至 1.25。

[比较版本 · v0.0.4…v0.0.5](https://github.com/hanxi/cups-web/compare/v0.0.4...v0.0.5)

### 其他变更

- Upgrade Go base image from 1.24 to 1.25 ([`e180717`](https://github.com/hanxi/cups-web/commit/e180717306c44181b167cde77e1135ba49d68b0d))

## [v0.0.4](https://github.com/hanxi/cups-web/releases/tag/v0.0.4)

2026-04-16

支持 OFD 打印，实时预览纸张方向和内容排布，并修复登录失败时错误文字不显示的问题。

[比较版本 · v0.0.3…v0.0.4](https://github.com/hanxi/cups-web/compare/v0.0.3...v0.0.4)

### 新功能

- feat: 预览增加纸张和打印内容纵向横向的实时预览图 close #12 ([`d4f69aa`](https://github.com/hanxi/cups-web/commit/d4f69aab39201ed0f399a877404c0bd0c1f79b30))

### 问题修复

- fix: 登陆页面密码或者账号错误提示没有只有个红框 close #13 ([`e303099`](https://github.com/hanxi/cups-web/commit/e303099413e9e4d5d5818e1a209594c112f8e1f2))

### 其他变更

- 支持OFD文件打印 #15 ([`1d0c0a3`](https://github.com/hanxi/cups-web/commit/1d0c0a3e0e68a44b43d6c4ac45e0433a874eb34b))

## [v0.0.3](https://github.com/hanxi/cups-web/releases/tag/v0.0.3)

2026-04-15

继续修复用户密码编辑问题。

[比较版本 · v0.0.2…v0.0.3](https://github.com/hanxi/cups-web/compare/v0.0.2...v0.0.3)

### 其他变更

- 修复编辑密码问题 ([`aff69b4`](https://github.com/hanxi/cups-web/commit/aff69b4f2355cdb6a4113f9032f1fd81ce41d2e3))
- update ([`10cf96b`](https://github.com/hanxi/cups-web/commit/10cf96b982eb2060fd58d20108db04dd5b6b46e4))

## [v0.0.2](https://github.com/hanxi/cups-web/releases/tag/v0.0.2)

2026-04-15

修复管理员修改密码的流程。

[比较版本 · v0.0.1…v0.0.2](https://github.com/hanxi/cups-web/compare/v0.0.1...v0.0.2)

### 问题修复

- fix: 修改管理员密码 ([`d357e3c`](https://github.com/hanxi/cups-web/commit/d357e3c29308b3ff3be324901d5a1c352616cdb3))

## [v0.0.1](https://github.com/hanxi/cups-web/releases/tag/v0.0.1)

2026-04-15

首个正式版本提供网页打印、管理员后台和打印记录。图片和文本可转为 PDF，并支持 A5 纸张、黑白和彩色打印以及双面打印。

### 新功能

- feat: 新增黑白彩色打印，双面打印 #3 ([`a6a1b98`](https://github.com/hanxi/cups-web/commit/a6a1b98cd0acda927956fca494bbabb194b70e05))

### 问题修复

- fix: 缺少A5纸张选项 #8 ([`d089c27`](https://github.com/hanxi/cups-web/commit/d089c273902c42acf3b6a0c04c7b5ccfcd99904b))
- fix: 修复页面范围问题 ([`c1ab7f9`](https://github.com/hanxi/cups-web/commit/c1ab7f9bb809ae07e22779265db1d08df6ea8371))
- fix: 修复报错 #7 ([`4875dea`](https://github.com/hanxi/cups-web/commit/4875dea29383c20f795e1fc19097cbdca81113c5))
- fix: 修复中文预览乱码问题 close #4 ([`4825743`](https://github.com/hanxi/cups-web/commit/4825743e31d01fc5a9d656b6d7f841e87d760ee3))
- fix: 修复打印机状态 ([`c93679a`](https://github.com/hanxi/cups-web/commit/c93679a4fd372b482536fe5e827f9e56ebfc5b9f))
- fix: 修复重构报错 ([`d7cad2d`](https://github.com/hanxi/cups-web/commit/d7cad2dc24907c3c0d4a0666bec8d7ba1d81b977))
- fix: ci failed ([`c6369e8`](https://github.com/hanxi/cups-web/commit/c6369e841ebbbee274a6876ef273e7b9500de6fc))
- fix: 修改前端目录 ([`0cd77fb`](https://github.com/hanxi/cups-web/commit/0cd77fbe6c511b65fa6f1c00df3d6b59ea1d0c3f))
- fix(postcss): use @tailwindcss/postcss plugin for Tailwind v4 ([`99b56bc`](https://github.com/hanxi/cups-web/commit/99b56bc96d2a0fb35a3b8cf1b607aadead0da32a))
- fix: url问题 ([`2847b10`](https://github.com/hanxi/cups-web/commit/2847b10f919c81a976d6c7275eb56a29d1a6bb2c))

### 其他变更

- 优化版本发布 ([`3325880`](https://github.com/hanxi/cups-web/commit/33258807d02ad2eb951e4eda1ebeaa51bb086abb))
- 简化代码 ([`e57bba2`](https://github.com/hanxi/cups-web/commit/e57bba2e76bed43e35b17cae7633ef13a080a3a3))
- 更新截图 ([`ace54c2`](https://github.com/hanxi/cups-web/commit/ace54c2f0100e2fbb508d04eb8ac4c2ca63dbb9c))
- update ([`f696aa5`](https://github.com/hanxi/cups-web/commit/f696aa53849b589c97ec5e22db36deaf0ab7e949))
- update ([`0202272`](https://github.com/hanxi/cups-web/commit/020227257bfb7a6f75e6af2a5c4fd6f4a3a9bbe5))
- 删除付费相关 ([`986cabf`](https://github.com/hanxi/cups-web/commit/986cabf72877da70eaf74068ff8009c25b44e885))
- Update README.md ([`2abdd8c`](https://github.com/hanxi/cups-web/commit/2abdd8cd086deac8d5bfb6703e1e8f1d52396f92))
- Update Docker images to use new registry/use root to prevent docker database error ([`b4686c8`](https://github.com/hanxi/cups-web/commit/b4686c851b288df0a44c0a490fe6c473cec5f35e))
- Add PDF page count handling in print handler ([`a7d21b2`](https://github.com/hanxi/cups-web/commit/a7d21b23278f3b16d0b0301a2e206f73db86f14e))
- Revert "Add Windows-specific IPP client implementation" ([`91b5fcd`](https://github.com/hanxi/cups-web/commit/91b5fcd8952cfef7bf539e42531e3044a3875323))
- 更新文档 ([`58638f9`](https://github.com/hanxi/cups-web/commit/58638f9bcf8970ee9ccb72f42a184ba2eb04aef3))
- 添加链接 ([`eeb5558`](https://github.com/hanxi/cups-web/commit/eeb5558c7bcf3195b3d13a6cdf1f46b2db44e5f7))
- Add Windows-specific IPP client implementation ([`2b5aa42`](https://github.com/hanxi/cups-web/commit/2b5aa429a8884e26e674c02a7d59da65e44887e6))
- 更新文档 ([`318ddc1`](https://github.com/hanxi/cups-web/commit/318ddc185ded829d066b54b4d2ecab94dc07ed3d))
- 修复镜像问题 ([`4b8778f`](https://github.com/hanxi/cups-web/commit/4b8778f3c45de772e45d0b7a28b83929bc504d28))
- 缓存镜像 ([`7eac48d`](https://github.com/hanxi/cups-web/commit/7eac48d31465da59e55446d68176db6d88a214bd))
- Add PDF conversion for images and text uploads ([`3cc4c1f`](https://github.com/hanxi/cups-web/commit/3cc4c1f0888e67ca7dac2e238ae8eda57dd06909))
- Implement admin, print, and file handling features ([`e156670`](https://github.com/hanxi/cups-web/commit/e156670d421316ea2e3a2f5c7daeaeea195ff15d))
- 更新文档 ([`b071b68`](https://github.com/hanxi/cups-web/commit/b071b687b38aff05f891677afc5914aec9f37126))
- 修复页面布局问题 ([`065c82d`](https://github.com/hanxi/cups-web/commit/065c82dcf01e30f8cb1aff048a8fe87d5dfc7f25))
- 中文化 ([`c4d3e38`](https://github.com/hanxi/cups-web/commit/c4d3e387b80fe9f901af54a5a964af3be120d944))
- 文档格式转换 ([`0942c76`](https://github.com/hanxi/cups-web/commit/0942c76c76f508710cce99a058f6571ede953a38))
- update ([`1203a10`](https://github.com/hanxi/cups-web/commit/1203a106cf705aebcfc08ce48cb0ef5fbda71691))
- update ([`5e449bb`](https://github.com/hanxi/cups-web/commit/5e449bbb3842ad6f9cf75b71cf8e4ba29837ba09))
- update ([`13773e4`](https://github.com/hanxi/cups-web/commit/13773e44db915df2b37a664a0c964035cb77f09f))
- update ([`193c696`](https://github.com/hanxi/cups-web/commit/193c6965ac2cf4b5aa43ed2e9ac64cd3d18df61f))
- update ci ([`3ec671a`](https://github.com/hanxi/cups-web/commit/3ec671af28ff2de6b0f3b23d471991d31e2509a5))
- update docker ([`8a18b3e`](https://github.com/hanxi/cups-web/commit/8a18b3e4018911c267e4bd105b2240d718583e6e))
- build docker local ([`3e50cc2`](https://github.com/hanxi/cups-web/commit/3e50cc211e47e46f4be7a12a34dcac25acfd9c51))
- update docker ([`af1f9fb`](https://github.com/hanxi/cups-web/commit/af1f9fb416c64159174a392bef1140464ada7d41))
- update docker ([`a6f0976`](https://github.com/hanxi/cups-web/commit/a6f097689a5f3ac731d9e85f2d986514cb35db8a))
- update docker ([`e25ec9f`](https://github.com/hanxi/cups-web/commit/e25ec9fc540921119000bbf84a519d5a3f5bdf6f))
- update docker ([`b7a2a44`](https://github.com/hanxi/cups-web/commit/b7a2a44c629da941f58a7bd3252ea0b5c7691159))
- update ([`7f2606d`](https://github.com/hanxi/cups-web/commit/7f2606d4b1085563e06dc9a4f7a710cff5c92055))
- add frontend ([`aaa0e91`](https://github.com/hanxi/cups-web/commit/aaa0e91aeb2afe0165ccc5c0aee29856e9f2fbb2))
- Create README.md ([`f70160f`](https://github.com/hanxi/cups-web/commit/f70160fe9db2ad38066bd3c27e80c06ab462742a))
- init ([`578f778`](https://github.com/hanxi/cups-web/commit/578f7782e5e917e9286ad8549b92b0c1641f549b))
