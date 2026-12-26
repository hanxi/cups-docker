# Changelog

[简体中文](CHANGELOG.md) · English

This page covers published stable versions. Commit subjects appear in their original language.

## [v0.3.7](https://github.com/hanxi/cups-web/releases/tag/v0.3.7)

2026-12-26

[Compare versions · v0.3.6…v0.3.7](https://github.com/hanxi/cups-web/compare/v0.3.6...v0.3.7)

### Fixes

- fix(ci): 放宽 wasm 组件下载链接断言以兼容镜像源默认值 ([`38b680b`](https://github.com/hanxi/cups-web/commit/38b680b4141c9aa17cb54fbc4e9142deaead0929))
- fix(ci): 拆分 split smoke 步骤并补齐 playwright 启动诊断 ([`cec311b`](https://github.com/hanxi/cups-web/commit/cec311b24d05f680d1dac45fd52f053a78c97ed1))

### Maintenance

- build: 升级 docconvert v0.3.6 修复 DOCX 多栏排版 ([`430a4dd`](https://github.com/hanxi/cups-web/commit/430a4ddedd17551789e94a99e279d339a5517393))

## [v0.3.6](https://github.com/hanxi/cups-web/releases/tag/v0.3.6)

2026-12-25

[Compare versions · v0.3.5…v0.3.6](https://github.com/hanxi/cups-web/compare/v0.3.5...v0.3.6)

### Features

- feat(download): 驱动、wasm 组件与构建期 CUPS 源码下载支持 GitHub 反代 ([`63246f8`](https://github.com/hanxi/cups-web/commit/63246f81ded1562223145f54e0dd5a7df1cac38b))
- feat(driver): 单文件部署显式化驱动管理能力并打通 CUPS Agent ([`798c52a`](https://github.com/hanxi/cups-web/commit/798c52a469a5a97f6abc805becc701c7ce76b238))

### Maintenance

- refactor(download): 统一 GitHub 镜像清单并让字体一键安装遵循 GITHUB\_PROXY ([`0ee38f4`](https://github.com/hanxi/cups-web/commit/0ee38f421de5d7396b957c9859b55d48bdedaf42))

## [v0.3.5](https://github.com/hanxi/cups-web/releases/tag/v0.3.5)

2026-12-25

[Compare versions · v0.3.4…v0.3.5](https://github.com/hanxi/cups-web/compare/v0.3.4...v0.3.5)

### Features

- feat(fonts): 缺失字体弹窗支持一键安装开源替代字体 ([`2a73aac`](https://github.com/hanxi/cups-web/commit/2a73aacaf7288ade632ad00ab6b07ed3b281604c))
- feat(driver): 新增 kyocera-m1025d 驱动（京瓷 ECOSYS M1025d 打印 + 扫描） ([`be46f32`](https://github.com/hanxi/cups-web/commit/be46f321140490dd551f601daeb99fe0f36d403d))

### Maintenance

- build: 升级 docconvert v0.3.5 支持中西文自动间距与缺失字体上报 ([`e85f4fe`](https://github.com/hanxi/cups-web/commit/e85f4fef0a1d04670be28255881a3efecee43214))

## [v0.3.4](https://github.com/hanxi/cups-web/releases/tag/v0.3.4)

2026-12-25

[Compare versions · v0.3.3…v0.3.4](https://github.com/hanxi/cups-web/compare/v0.3.3...v0.3.4)

### Maintenance

- build: 升级 docconvert v0.3.4 支持标点压缩 ([`b87db1e`](https://github.com/hanxi/cups-web/commit/b87db1eebd7969fb5104f02693b9aa8ee82a6061))

## [v0.3.3](https://github.com/hanxi/cups-web/releases/tag/v0.3.3)

2026-12-25

[Compare versions · v0.3.2…v0.3.3](https://github.com/hanxi/cups-web/compare/v0.3.2...v0.3.3)

### Maintenance

- build: 升级 docconvert v0.3.3 修复缺字形与浮动图片环绕 ([`af13ba0`](https://github.com/hanxi/cups-web/commit/af13ba058b446cc3f260a1628c3e4555f51a8409))

## [v0.3.2](https://github.com/hanxi/cups-web/releases/tag/v0.3.2)

2026-12-25

[Compare versions · v0.3.1…v0.3.2](https://github.com/hanxi/cups-web/compare/v0.3.1...v0.3.2)

### Maintenance

- build: 升级 docx2pdf-go v0.1.2 修复拼音 a 字形 ([`e243886`](https://github.com/hanxi/cups-web/commit/e243886208abf0b64048ef7666383985d3f74d8e))
- build: 升级 docconvert v0.3.1 ([`f6359dd`](https://github.com/hanxi/cups-web/commit/f6359dd32285bfc8646a9f75f18e79b5599f21d1))

## [v0.3.1](https://github.com/hanxi/cups-web/releases/tag/v0.3.1)

2026-12-24

[Compare versions · v0.3.0…v0.3.1](https://github.com/hanxi/cups-web/compare/v0.3.0...v0.3.1)

### Fixes

- fix(frontend): 兼容缺少 DOCX 样式字体接口的转换组件 ([`9d3b5ef`](https://github.com/hanxi/cups-web/commit/9d3b5efc2074e25ae06c389543f25f30d34e6873))
- fix(print): IPP 提交确定失败时把打印记录标为 failed (#153) ([`094dc95`](https://github.com/hanxi/cups-web/commit/094dc95e8516abb2f3d0dc48300572b7298c7032))

### Maintenance

- build: 固定 docconvert v0.2.1 ([`a7e6181`](https://github.com/hanxi/cups-web/commit/a7e61816426a184feccf490bbdc958b57f476d5a))
- build: 升级 DOCX 渲染库 v0.1.1 修复页眉图片位置 ([`da7da1d`](https://github.com/hanxi/cups-web/commit/da7da1dcb60eade25f96bf07eeba53cd4c2625d1))
- build: 升级 docconvert v0.2.0 与 DOCX 渲染库 v0.1.0 ([`5763a2c`](https://github.com/hanxi/cups-web/commit/5763a2c2806b52edb0e5e4ffde8eb89e8f5da045))
- build: 升级 DOCX 渲染库以修复东亚空格和组合图形遮挡 ([`c28b850`](https://github.com/hanxi/cups-web/commit/c28b85052b665c07b163518b51ca5387c870df4c))
- test(print): Web Lite 构建下跳过提交失败状态测试 (#154) ([`f0cef53`](https://github.com/hanxi/cups-web/commit/f0cef53f6d07ec1b34afca3ca384c9d338a42b57))

## [v0.3.0](https://github.com/hanxi/cups-web/releases/tag/v0.3.0)

2026-12-22

[Compare versions · v0.2.34…v0.3.0](https://github.com/hanxi/cups-web/compare/v0.2.34...v0.3.0)

### Features

- feat(fnos): 补充 AIO 一体安装包并更新文档 ([`3243a4c`](https://github.com/hanxi/cups-web/commit/3243a4c3e15c1d3cf83dec032ce4065fc1baf325))
- feat(驱动): 通过 CUPS Agent 添加 Windows 共享打印机 ([`2c78fc9`](https://github.com/hanxi/cups-web/commit/2c78fc99a1eaaddaba34ddcc3ed7ffc809231da8))
- feat(部署): 恢复默认 AIO 镜像并通过 CUPS Agent 统一驱动管理与扫描 ([`1c5bd7a`](https://github.com/hanxi/cups-web/commit/1c5bd7a0e4aaba8d7f70b942f68da5b577f9a80c))
- feat(docx): 浏览器支持本地和共享字体 ([`0ea8381`](https://github.com/hanxi/cups-web/commit/0ea8381b61de6067952638616fe6380aedb73a6f))
- feat(scan): 扫描通用能力：历史清理、PDF 能力探测与逐页多页合成 (#149) ([`4a4d232`](https://github.com/hanxi/cups-web/commit/4a4d2327e3725351082e2b1d0fc7ebd4cc48c299))
- feat(ppt): 支持 Macintosh PowerPoint 2.0 演示文稿 ([`9efa927`](https://github.com/hanxi/cups-web/commit/9efa927bccf7d097a17b7238988248a0997a276f))
- feat(docconvert): 导出参考版式的逐页对照图 ([`12f46e9`](https://github.com/hanxi/cups-web/commit/12f46e91b4e8315fdb414ec91be8631e1aabbf43))
- feat(spreadsheet): 支持堆积折线和面积图并记录发布交接 ([`b8600ae`](https://github.com/hanxi/cups-web/commit/b8600ae561195a5a8a12651ccd5a8466e85c480b))
- feat(spreadsheet): 支持 XLS 和 XLSX 对数坐标轴 ([`24aa3f5`](https://github.com/hanxi/cups-web/commit/24aa3f5bb5178e78fdab63d4a9ef5e9ec52a6288))
- feat(spreadsheet): 支持 XLS 和 XLSX 气泡图打印 ([`5717a11`](https://github.com/hanxi/cups-web/commit/5717a119b85fa2151b400dbeef9e04f610397221))
- feat(spreadsheet): 支持 XLS 和 XLSX 雷达图打印 ([`bc97920`](https://github.com/hanxi/cups-web/commit/bc97920ba80b9230055ed17e0f91e166622cfdb8))
- feat(print): 在浏览器添加 PDF 水印并准备 Lite 重打 ([`78ebfc1`](https://github.com/hanxi/cups-web/commit/78ebfc1ba7ef10c2db6880744685c5b29ca3e91f))
- feat(print): 在浏览器准备手动双面的倒序偶数页 PDF ([`87afd9e`](https://github.com/hanxi/cups-web/commit/87afd9e631bdf0521b8f5e2c6fac194cffd30fe3))
- feat(print): 在 Web Lite 浏览器中准备照片打印 PDF ([`4289380`](https://github.com/hanxi/cups-web/commit/42893802b3bacb9e112e690b202c1dabe3cdfb8c))
- feat(print): 在 Web 和 Lite 浏览器中生成文字打印 PDF ([`e5b2d8d`](https://github.com/hanxi/cups-web/commit/e5b2d8dcdbd14aba81791a7a8f3fd3c09c2e9ff9))
- feat(docconvert): 恢复早期 PowerPoint 图形投影和浮雕 ([`2baffe3`](https://github.com/hanxi/cups-web/commit/2baffe3ae2753f54052641026005479b8d72030b))
- feat(docconvert): 保留早期 Windows PowerPoint 的嵌入图片 ([`8085e14`](https://github.com/hanxi/cups-web/commit/8085e14cd6f42966d649c670a9246d308f3a8a81))
- feat(docconvert): 恢复早期 PowerPoint 标尺缩进和项目符号 ([`d18f04a`](https://github.com/hanxi/cups-web/commit/d18f04a6e26833593e3eba7026d41d211c57612d))
- feat(docconvert): 保留早期 PowerPoint 弧线和扇形 ([`265225d`](https://github.com/hanxi/cups-web/commit/265225dc9cae32ce9ebaf8d3ba0e6cefa734e0f1))
- feat(docconvert): 恢复早期 PowerPoint 多边形及矢量图案 ([`8bf0db0`](https://github.com/hanxi/cups-web/commit/8bf0db0097b3c10437cf0606b1ef45c2ab298732))
- feat(docconvert): 恢复早期 PowerPoint 的矢量连线 ([`cd2fb51`](https://github.com/hanxi/cups-web/commit/cd2fb51f9e12368e3860ae35545075ac1ad789b7))
- feat(docconvert): 保留早期 Word 标题和页脚矢量横线 ([`c17cb1a`](https://github.com/hanxi/cups-web/commit/c17cb1a593667a6065de3dbc9f57b9a4e0cab56b))
- feat(docconvert): 还原早期 PPT 母版并加入真实 Office 样例 ([`98d96eb`](https://github.com/hanxi/cups-web/commit/98d96eb3f826b4f01cb7d2208f64c58444a63aab))
- feat(docconvert): 保留早期 PowerPoint 图形渐变和配色 ([`6b0ef31`](https://github.com/hanxi/cups-web/commit/6b0ef31de94c7c3cf95af506486d9b54d22867eb))
- feat(docconvert): 用公开样例覆盖七种文档格式 ([`0531834`](https://github.com/hanxi/cups-web/commit/0531834801c560517005f328cdaebbbac5339850))
- feat(docconvert): 保留旧 PPT 母版字体并适应占位符 ([`4385066`](https://github.com/hanxi/cups-web/commit/4385066fcef778d7ab0d4e021cb3b8308a147b4c))
- feat(docconvert): 保留旧 PPT 箭头和矩形画笔线条 ([`f943739`](https://github.com/hanxi/cups-web/commit/f9437398aa8d54fd72eb1889835c0c3a390e4e6e))
- feat(docconvert): 保留 QuickDraw 图表的矢量和文字 ([`ccb797a`](https://github.com/hanxi/cups-web/commit/ccb797ad69cec065d63f22268de36fed2f75341d))
- feat(docconvert): 支持 Macintosh PowerPoint 4 的幻灯片与图片 ([`30898c1`](https://github.com/hanxi/cups-web/commit/30898c1706e8be16ab0a261279c7742fc9830c0d))
- feat(docconvert): 保留早期 Word 字符格式并验证真实样例 ([`2bcd0b3`](https://github.com/hanxi/cups-web/commit/2bcd0b3888bd33b78f0a15b9d91174e9f7ef7b49))
- feat(docconvert): apply early Word paragraph styles ([`f5cd8c4`](https://github.com/hanxi/cups-web/commit/f5cd8c4e922ddbcd0214160ba8a0a32e0ad7a4c2))
- feat(docconvert): print early Word headers and footers ([`f9a80f1`](https://github.com/hanxi/cups-web/commit/f9a80f15c9b470de5295558e4ddbfa208b5a8f04))
- feat(docconvert): preserve early Word page geometry ([`d757a3c`](https://github.com/hanxi/cups-web/commit/d757a3cf40f727c4448a80c0f497c53a4c035606))
- feat(docconvert): apply Excel 2–4 numeric formats ([`c637ee1`](https://github.com/hanxi/cups-web/commit/c637ee1ba22479b0db40b49652618d74ef6316ce))
- feat(docconvert): preserve early Excel print geometry ([`27db228`](https://github.com/hanxi/cups-web/commit/27db2280792deae1dafb53724398d495cdf919d1))
- feat(docconvert): read flat Word for Windows documents ([`18d2cb4`](https://github.com/hanxi/cups-web/commit/18d2cb4954de2cb5fbb5f7815372b8232dd43adc))
- feat(docconvert): support Excel BIFF2-4 worksheets ([`6259707`](https://github.com/hanxi/cups-web/commit/62597073b43b9a0883f0386ca6481c3ea959875a))
- feat(docconvert): add PowerPoint 2.0 reader ([`a144c1d`](https://github.com/hanxi/cups-web/commit/a144c1d72aaaa1a1433a24e443c6f92f26f3096e))
- feat(docconvert): render PowerPoint 4 vector frames ([`68fc270`](https://github.com/hanxi/cups-web/commit/68fc270c60f98407c36d355743eeb0ef1d45ef8b))
- feat(docconvert): resolve PowerPoint 4 color schemes ([`2a98df9`](https://github.com/hanxi/cups-web/commit/2a98df9fc22d84875c3d37bb9d0aaeed61fa6b71))
- feat(docconvert): preserve PowerPoint 4 text colors ([`3333ec2`](https://github.com/hanxi/cups-web/commit/3333ec26cce170a00b5bc86f320f32c30c44a9b8))
- feat(docconvert): restore PowerPoint 4 text styles ([`23f182c`](https://github.com/hanxi/cups-web/commit/23f182c1b004accbab5cbe1c29b1b8b06b87b609))
- feat(docconvert): recognize flat PowerPoint 3 files ([`bc3564c`](https://github.com/hanxi/cups-web/commit/bc3564c892376584621079a96d2830609a661da0))
- feat(docconvert): parse PowerPoint 4 slide zones ([`29d3d6b`](https://github.com/hanxi/cups-web/commit/29d3d6bf537b5ebf51e3395d19e00c5a29e47a44))
- feat(docconvert): recover PowerPoint 4.0 PP40 text ([`a5d8eaf`](https://github.com/hanxi/cups-web/commit/a5d8eafcd0805e461b0d46049ce4ad45db8a11a5))
- feat(docconvert): remove office and ghostscript conversion fallbacks ([`f66b6e9`](https://github.com/hanxi/cups-web/commit/f66b6e94b34ed6292bed13c8c01498481e47fab6))
- feat(deploy): publish pure Go Web and split fnOS packages ([`33a734d`](https://github.com/hanxi/cups-web/commit/33a734dbac90737ac6d09b93c05cc27d661174b8))
- feat(docconvert): 保留旧版 DOC 的列表编号和项目符号 ([`6860783`](https://github.com/hanxi/cups-web/commit/6860783c9c014cbec790df59bf087e7576680f70))
- feat(docconvert): 解析旧版 DOC 中分流存储的表格行属性 ([`944858e`](https://github.com/hanxi/cups-web/commit/944858e965c7c67438533cb572ed8bcfb98ea670))
- feat(docconvert): 保留旧版 PPT 中的圆角矩形 ([`7187282`](https://github.com/hanxi/cups-web/commit/7187282c2cbe7fbdaa3b9e49b26272a7ebf39caf))
- feat(docconvert): 保留 Excel 5.0 和 95 的打印区域及标题 ([`32fb52e`](https://github.com/hanxi/cups-web/commit/32fb52ef40d9c6620f1ec6932376c27e45217797))
- feat(docconvert): 打印 XLS 和 XLSX 的多个打印区域 ([`6cdfef9`](https://github.com/hanxi/cups-web/commit/6cdfef973383d6881ed6d8d816794413ab9823d1))
- feat(docconvert): 保留 PowerPoint 表格和混排文字 ([`e709c7d`](https://github.com/hanxi/cups-web/commit/e709c7d7190fa36d8a03f2b266dde24373a694d5))
- feat(docconvert): 还原旧版 DOC 混合字号和段落分页 ([`ed37c3d`](https://github.com/hanxi/cups-web/commit/ed37c3d02cdc318fde83a3f3503cd65552b86bd5))
- feat(deploy): 分离 CUPS 与 Web 容器部署 ([`a3658fa`](https://github.com/hanxi/cups-web/commit/a3658fa39632dfa74c0a222413575eab1a68f05c))
- feat(docconvert): 按 XLS 和 XLSX 的适应页数设置进行打印 ([`5c1edec`](https://github.com/hanxi/cups-web/commit/5c1edecd176d9ba5c980ab385734f88832fa7362))
- feat(docconvert): 打印 XLS 和 XLSX 的行列标题 ([`9f4188f`](https://github.com/hanxi/cups-web/commit/9f4188fd7bc9bb7e79c130e94d689dddb2ca99b3))
- feat(docconvert): 保留 XLSX 单元格富文本样式 ([`57cd205`](https://github.com/hanxi/cups-web/commit/57cd205bfb726f7067e1b42fc5347f28d461bbf5))
- feat(fnos): 支持打包纯 Go Web 运行档案 ([`56b2f85`](https://github.com/hanxi/cups-web/commit/56b2f8586e365341e98bc34972347e771c69b835))
- feat(fnos): 拆分 Web 和 CUPS 原生安装包 ([`f11e1cf`](https://github.com/hanxi/cups-web/commit/f11e1cff2782dac34f482b105efabeeabdbb6659))
- feat(print): 引入纯 Go 文档处理与 Web Lite ([`f940a3f`](https://github.com/hanxi/cups-web/commit/f940a3fdaa374d041ab3a388e16a7906c45d3895))
- feat: 加个上传预处理钩子，默认不开 ([`053299d`](https://github.com/hanxi/cups-web/commit/053299d5e0cfa4ef4a86062ada2a2b2aaec3eac8))
- feat(fnos): 支持飞牛原生安装与局域网打印 ([`89e014d`](https://github.com/hanxi/cups-web/commit/89e014dd54e327e58952c24f318a574babc797fb))

### Fixes

- fix(ui): 移除系统设置页重复的字体管理卡片 ([`45c2eaf`](https://github.com/hanxi/cups-web/commit/45c2eaf7498cd791f5cdddde17fc9f891ce12f81))
- fix(ci): split 冒烟 job 补齐前端依赖以运行浏览器冒烟测试 ([`e0ddf70`](https://github.com/hanxi/cups-web/commit/e0ddf70fa89eecb3eee8326bf21b3ca84f0cef8a))
- fix(ci): split 冒烟 job 中显式构建文档转换 WASM 组件 ([`7116ea3`](https://github.com/hanxi/cups-web/commit/7116ea31604553c97236d5097593e268ff550b4e))
- fix(ci): 修正矩阵工作流中 web-lite 的 tag 跳过条件 ([`acef069`](https://github.com/hanxi/cups-web/commit/acef0696825d0e4ff1bbcd8a21a144ff4777f60e))
- fix(ci): 重试 AIO 启动验证中的连接重置错误 ([`a96b7c0`](https://github.com/hanxi/cups-web/commit/a96b7c05511f33a9d6600d3b69eacd286f8b4ea9))
- fix(frontend): 更新前端依赖并适配 PDF.js 6 的预览资源释放 ([`4d80d51`](https://github.com/hanxi/cups-web/commit/4d80d51941fecb96cb6a47aa217f28ded848392c))
- fix(scan): 隔离同名扫描文件并修复设备切换和送稿器多页扫描 ([`ca6dcdc`](https://github.com/hanxi/cups-web/commit/ca6dcdc54def9d564acbde4b5ea307e358f66b44))
- fix(ui): 打印选项栏目标题改为分辨率(dpi) (#152) ([`b370990`](https://github.com/hanxi/cups-web/commit/b3709909e90136b6507fcf8d5e02b0a5d89d4517))
- fix(office): 保留 DOCX 表格列宽并稳定大文件打印回归 ([`b11efbb`](https://github.com/hanxi/cups-web/commit/b11efbb4da6f822951b01d7af4bfdf6856794bee))
- fix(deploy): 配对分体镜像版本并为正式发行打包 Compose 配置 ([`9d76647`](https://github.com/hanxi/cups-web/commit/9d7664781ef4eb2559bd461a7833d6622c177852))
- fix(print): 统一新旧 Office 浏览器字体加载并核对打印输出 ([`43d4658`](https://github.com/hanxi/cups-web/commit/43d4658054e11bf0ad3152eb86e9b233a79d7443))
- fix(web-lite): 更新 DOCX 段距与 XLSX 图表版式 ([`218114d`](https://github.com/hanxi/cups-web/commit/218114dcfba5064b87001b3f82f126e6622c6157))
- fix(docconvert): 接入 XLSX 打印版式修复 ([`5505945`](https://github.com/hanxi/cups-web/commit/5505945497a6734e5ab068ff6ee924af0c922445))
- fix(docconvert): 正确提供浏览器 DOCX 回退字体 ([`d799286`](https://github.com/hanxi/cups-web/commit/d799286dd27e9997464a31139f67cecf8a8094e6))
- fix(print): PPD 同时有分辨率和打印质量开关时优先分辨率 (#151) ([`fa79a6e`](https://github.com/hanxi/cups-web/commit/fa79a6e2577fc5f86abcdf1cda7166e95b0fce44))
- fix(ci): 使用 Playwright 镜像运行浏览器冒烟测试 ([`35695bd`](https://github.com/hanxi/cups-web/commit/35695bd25b065713f535ce0c17668bb71ee60750))
- fix(docconvert): 更新 Web Lite 的 DOCX 排版 ([`0f0828c`](https://github.com/hanxi/cups-web/commit/0f0828c2fbeb4910dd6099cde78b054bcbb93723))
- fix(docconvert): 更新 XLSX 打印样式并记录验收结果 ([`92f0762`](https://github.com/hanxi/cups-web/commit/92f07626b6bd2928c936f70642193457263e81f7))
- fix(fnos): 解包失败时保留可重试的升级状态 ([`50e92f6`](https://github.com/hanxi/cups-web/commit/50e92f673ac6b130adb782e32d1dd211e0cf2152))
- fix(frontend): 同步文档转换资源的缓存版本 ([`6dde159`](https://github.com/hanxi/cups-web/commit/6dde159480ec9a0a512b3959587009585597f63e))
- fix(ofd): 为缺失的楷体选用字宽匹配的替代字体 ([`bb1d9f0`](https://github.com/hanxi/cups-web/commit/bb1d9f0fde09106b6c128bcaf7283e979e64b122))
- fix(print): 等待预览时切换打印机取消提交 ([`06721dc`](https://github.com/hanxi/cups-web/commit/06721dcd8acec564aa28867a0e0477e449d2b1a9))
- fix(print): 单份 PDF 等待当前预览完成再提交 ([`1873104`](https://github.com/hanxi/cups-web/commit/18731043d6e170cab583c21d78abcd5c786cc535))
- fix(preview): 对渲染失败的 PDF 页面启用 WASM 兜底 ([`3031914`](https://github.com/hanxi/cups-web/commit/30319148cef3ca9b25547a17c401f1a8531da804))
- fix(lite): 从打印历史直接重打已保存的 PDF ([`3d37ded`](https://github.com/hanxi/cups-web/commit/3d37dedb548f468b43f2f58b6676434bddae993b))
- fix(ppt): 支持早期 PowerPoint 原始演示文件 ([`c1f1a67`](https://github.com/hanxi/cups-web/commit/c1f1a67e2b51bb82b458f8526cdacf85f77b2586))
- fix(xls): 按工作簿中的样式绘制图表标记 ([`c3b6dc6`](https://github.com/hanxi/cups-web/commit/c3b6dc61687bcbb74609e1a7a4364b635260abb8))
- fix(doc): 保留 Word 6 和 Word 95 的段落缩进 ([`9058ea8`](https://github.com/hanxi/cups-web/commit/9058ea85db314109627a0195a91009a163291a01))
- fix(doc): 恢复 Word 6 和 Word 95 的段落横线 ([`8cb0dd2`](https://github.com/hanxi/cups-web/commit/8cb0dd2d81508e6b67aad7d2f300e38c23adfb86))
- fix(ppt): 字体回退时保留粗体和斜体 ([`2a08fc4`](https://github.com/hanxi/cups-web/commit/2a08fc4288da0accbbd2b24b3a9233b25cdb0595))
- fix(ppt): 修复拉丁文弯引号的全角字距 ([`1d7da02`](https://github.com/hanxi/cups-web/commit/1d7da020cf02a08187b3563e1e37e755b999aea5))
- fix(ppt): 继承占位框的母版填充和描边状态 ([`6db83d2`](https://github.com/hanxi/cups-web/commit/6db83d2c66c3385f2b8cbdba622fea56ffd78469))
- fix(spreadsheet): 保留普通单元格的字体颜色 ([`21b4c2a`](https://github.com/hanxi/cups-web/commit/21b4c2a8453a1e9b6bd33171fbf8e8771f43107e))
- fix(pdf): 图像版按打印属性生成批注外观 ([`9527950`](https://github.com/hanxi/cups-web/commit/9527950a509ba7cfc36c8f96085c85f5aa7ab33b))
- fix(print): 取消已更换文件的服务端回退转换 ([`2bea184`](https://github.com/hanxi/cups-web/commit/2bea184089328e51bb0fa1ca3eafbc5d42833457))
- fix(spreadsheet): 保留 XLS 扩展日期标签格式 ([`eb60d3d`](https://github.com/hanxi/cups-web/commit/eb60d3d9af11993ab8842860431cc6c0bf0446e5))
- fix(spreadsheet): 避免旧 XLS 日期标签重叠和截断 ([`15df2e7`](https://github.com/hanxi/cups-web/commit/15df2e7d9f30cf16f483a599d888b27a70f65251))
- fix(spreadsheet): 保留旧版 XLS 日期轴的标签格式 ([`205f18b`](https://github.com/hanxi/cups-web/commit/205f18bd88ff6992818f8c99ae1e1dfd483560cf))
- fix(spreadsheet): 支持旧版 XLS 日期轴的月与年基准 ([`68d80c0`](https://github.com/hanxi/cups-web/commit/68d80c021bfe65fd84aeef44238aefc19af73582))
- fix(docconvert): 读取 Word 6 和 95 的段落样式 ([`838b36a`](https://github.com/hanxi/cups-web/commit/838b36a051879c5e9a3e69335f2dc3d11890e142))
- fix(docconvert): 保留二进制 DOC 的字号和文字颜色 ([`723e00f`](https://github.com/hanxi/cups-web/commit/723e00f0db0d5185038d0bc2a3416e322d7b917e))
- fix(spreadsheet): 按日期轴打印旧版 XLS 图表 ([`c530f7e`](https://github.com/hanxi/cups-web/commit/c530f7ea0815a9d225fa6bceae20fc471b4fb7d0))
- fix(spreadsheet): 按 XLS 保存的位置打印图例 ([`69e6ad6`](https://github.com/hanxi/cups-web/commit/69e6ad62cac8e56860f7200a6b87f97b6cdbac9e))
- fix(spreadsheet): 保留自动打印区域末列的溢出文字 ([`e16cae3`](https://github.com/hanxi/cups-web/commit/e16cae3cb7909b0c79f5d06c75efedd3204353e5))
- fix(release): 默认启用 Lite 旧版 Office 并验证浏览器打印流程 ([`772b80a`](https://github.com/hanxi/cups-web/commit/772b80a51991ee5333fa2a990db699ff23bd2579))
- fix(docconvert): 恢复 PowerPoint 3 和 4 的实心箭头 ([`dfd7d54`](https://github.com/hanxi/cups-web/commit/dfd7d54ce8514f33bc646303a26a3cb0cde50a15))
- fix(docconvert): 按保存的字号和行高打印 XLSX ([`3445f10`](https://github.com/hanxi/cups-web/commit/3445f1011d42e63c95b114efbe5cccf88c40e660))
- fix(docconvert): 恢复早期 Word 窄体和保存的幻灯页布局 ([`dae122f`](https://github.com/hanxi/cups-web/commit/dae122f324ef58bf231e90587f87d3219ca2bdbe))
- fix(build): 交叉编译 ARM 镜像并修复旧版 PPT 的 32 位构建 ([`a88651a`](https://github.com/hanxi/cups-web/commit/a88651ace77cb8aba76fed769f7e7b06f12b98ba))
- fix(docconvert): 区分参考 PDF 页框舍入与版式差异 ([`3c44f3c`](https://github.com/hanxi/cups-web/commit/3c44f3c7a5b7a4b502564ab39a68161a669731dd))
- fix(docconvert): 使用常规字重的静态中文回退字体 ([`7445c4d`](https://github.com/hanxi/cups-web/commit/7445c4d82cb4ccfd105cff6047786d8121e1be92))
- fix(docconvert): 对齐 PowerPoint 2.0 预算页的金额 ([`c768b37`](https://github.com/hanxi/cups-web/commit/c768b37c1d2ed87af51a3453099a650f7766839d))
- fix(docconvert): 读取 PowerPoint 2.0 的段落标尺 ([`e9beefd`](https://github.com/hanxi/cups-web/commit/e9beefd66d32186dec40af70111aa5e5b3bc6800))
- fix(docconvert): 按原稿打印 Windows PowerPoint 2.0 幻灯片 ([`6963411`](https://github.com/hanxi/cups-web/commit/696341110e58446709482536655c18bcddb814c0))
- fix(docconvert): 保留早期 PowerPoint 文本框换行和垂直对齐 ([`f823195`](https://github.com/hanxi/cups-web/commit/f8231957f7cc640d5106930fb4b081d25b4ec94c))
- fix(docconvert): 按早期 PowerPoint 组合顺序绘制图形 ([`e3858e9`](https://github.com/hanxi/cups-web/commit/e3858e9801c474cb92a67fd6c3f84782dd154e85))
- fix(docconvert): 保留早期 Word 缩进字号和符号域 ([`ad9406c`](https://github.com/hanxi/cups-web/commit/ad9406cb88f861016f8fe99dbc77d48ea53b60f8))
- fix(docconvert): 按旧版 Excel 默认字体度量分页 ([`3df8306`](https://github.com/hanxi/cups-web/commit/3df8306d9e69567aee714f1c1bc01ae836f38f8f))
- fix(docconvert): 还原 PP40 字体选择和粗斜体 ([`7e9c3d0`](https://github.com/hanxi/cups-web/commit/7e9c3d05893cddc6ac03497a1ce6a8a8c71198c2))
- fix(docconvert): 校正早期 Word 文档字体与分页 ([`47777de`](https://github.com/hanxi/cups-web/commit/47777def9019f2d2a062415ad564daad49616f45))
- fix(docconvert): 保留 Excel 数值轴主刻度间隔 ([`047958f`](https://github.com/hanxi/cups-web/commit/047958fbdbc28f25a8682c93f366af6b6f89390f))
- fix(docconvert): 保留旧版 Excel 图表标题和打印设置 ([`4386d2a`](https://github.com/hanxi/cups-web/commit/4386d2af3daccc9a74c86984026ee3dc7360f831))
- fix(docconvert): 增加中日韩补充字形回退 ([`03a7b75`](https://github.com/hanxi/cups-web/commit/03a7b750f6732287ef0c6d0bd485038ffaef39fa))
- fix(docconvert): 恢复早期 Word 样式与正文制表位 ([`943dbdc`](https://github.com/hanxi/cups-web/commit/943dbdc7d10f7eed2faa9004f52d4bb5d7f9f8dc))
- fix(docconvert): 将 PP40 标题阴影输出为矢量 ([`19f1b0a`](https://github.com/hanxi/cups-web/commit/19f1b0ab443a2be6457e54e074ad5393b84f1983))
- fix(docconvert): 恢复 PP40 文字样式和原始调色板 ([`261bf98`](https://github.com/hanxi/cups-web/commit/261bf989715efb3224be559be0844a17268373bd))
- fix(docconvert): 保留 Excel 横向分页的合并单元格与居中表头 ([`d39d974`](https://github.com/hanxi/cups-web/commit/d39d97491985435fcdd5d6003263f1228612c983))
- fix(docconvert): 按 XLSX 打印比例分页并应用图表页设置 ([`a51c561`](https://github.com/hanxi/cups-web/commit/a51c561ac5fae07f8ba1a30b290963d885b91bdc))
- fix(docconvert): 按早期 Excel 打印设置分页 ([`180d3a7`](https://github.com/hanxi/cups-web/commit/180d3a774e686b3f053aaa06e2abb6a3d20b71a8))
- fix(docconvert): 输出 PPTX 图表并记录独立版式对照 ([`1ba2bc9`](https://github.com/hanxi/cups-web/commit/1ba2bc9eb3faf0b1f781de73b8f6ee7def9ec790))
- fix(docconvert): 保留 DOCX 粗体文字的可搜索性 ([`79a0b12`](https://github.com/hanxi/cups-web/commit/79a0b125c4e2b1f02c5c876f2ce200e2ed2b32a9))
- fix(docconvert): 保留旧 PPT 紧凑标签原字号 ([`672a6cb`](https://github.com/hanxi/cups-web/commit/672a6cb974ea635e393112e2d7cf6837bd7b6322))
- fix(docconvert): verify early Excel files and preserve cached results ([`92cf008`](https://github.com/hanxi/cups-web/commit/92cf008787bd2082fdc1c2acc0d569985d5f9740))
- fix(docconvert): 保留 PowerPoint 2 图案填充形状 ([`842160c`](https://github.com/hanxi/cups-web/commit/842160c578c1c8af2fd4e3030b03ebf4baf36f38))
- fix(docconvert): 保留 PowerPoint 2 图案填充 ([`ac5c0a3`](https://github.com/hanxi/cups-web/commit/ac5c0a385a8e91729477fec43c13c6550419dde0))
- fix(drivers): rename split CUPS runtime install mode ([`ead5ec0`](https://github.com/hanxi/cups-web/commit/ead5ec0038fe7568e3957f0d44b54b843f732b79))
- fix(docconvert): honor PowerPoint 4 frame paint flags ([`956afea`](https://github.com/hanxi/cups-web/commit/956afead9b06c3713ca4748351c9bfb1ea7e9ad1))
- fix(docconvert): preserve searchable symbols in legacy PPT ([`7969b56`](https://github.com/hanxi/cups-web/commit/7969b5634e05439078216c440723bc23444862d5))
- fix(docconvert): 为 DOCX 添加 WASM 符号字体回退 ([`c7dfdfa`](https://github.com/hanxi/cups-web/commit/c7dfdfafa39681e59db1c72494e67b18378b7432))
- fix(docconvert): 限定旧版 PPT 字体回退范围 ([`1c4f256`](https://github.com/hanxi/cups-web/commit/1c4f2562c29836d456c04e274302c4131fa5696e))
- fix(docconvert): 使用内置字体补齐旧版 PPT 缺字 ([`abc7efc`](https://github.com/hanxi/cups-web/commit/abc7efcb1971b403917ba5abaee398a706206434))
- fix(docconvert): parse Word 6 table properties ([`0059316`](https://github.com/hanxi/cups-web/commit/0059316463f2e4375aab91ca7829c65fe608763a))
- fix(docconvert): 保留 DOC 页眉页脚制表位和文件名 ([`88a2e6a`](https://github.com/hanxi/cups-web/commit/88a2e6a8da7431a33bdeccb4de0bd5ed0e63a86b))
- fix(docconvert): 保留 PPTX 图片项目符号 ([`62608ae`](https://github.com/hanxi/cups-web/commit/62608aeb309bae8431f287dbdbfa1c022e157e21))
- fix(docconvert): 保留 PPTX 自动编号和层级续排 ([`0724bc0`](https://github.com/hanxi/cups-web/commit/0724bc0b5ce6b09afa0422c7f319e8d4f610e272))
- fix(docconvert): 保留 PPTX 版式和母版的项目符号 ([`0aa572d`](https://github.com/hanxi/cups-web/commit/0aa572d2c426a044b9462ffb9efb167adf271c19))
- fix(cups): 保留拆分部署的既有队列设置 ([`c181f49`](https://github.com/hanxi/cups-web/commit/c181f4995c9e5e9ce3d690c39e1466a68ceccd3e))
- fix(docconvert): 统一原生与 WASM 的 Windows 图元字体 ([`d048a44`](https://github.com/hanxi/cups-web/commit/d048a445d77476e22f09cfd78a7267d80b5fd644))
- fix(docconvert): 还原旧版 XLS 列宽和页眉页脚 ([`08c267b`](https://github.com/hanxi/cups-web/commit/08c267ba9e3ec734d86eb1f9ecf8c341cba0395e))
- fix(docconvert): 按 XLSX 打印设置处理换行和网格线 ([`9c43983`](https://github.com/hanxi/cups-web/commit/9c439830e7b64de7616a1d741bfe8a6c08f0dae6))
- fix(docconvert): 读取 XLSX 打印机设置中的纸型 ([`878473b`](https://github.com/hanxi/cups-web/commit/878473b3abef119834d4ae891b8b2e4bff290f2a))
- fix(docconvert): 保留 PDF 中增补平面字符的可搜索文字 ([`c000757`](https://github.com/hanxi/cups-web/commit/c0007576e8330b4f4208be0994c1e8242680b626))
- fix(print): 预览优先使用浏览器并确认文件上传 ([`002df7d`](https://github.com/hanxi/cups-web/commit/002df7d620dab6c64b06b687b53fad595691d44c))
- fix: 按钮加个顺序提示和互斥 ([`b3fd4a7`](https://github.com/hanxi/cups-web/commit/b3fd4a739e100a0d418521cc893de9efb34d4ed3))

### Performance

- perf(构建): 精简中文兜底字体并压缩前端资源与文档转换数据 ([`219f479`](https://github.com/hanxi/cups-web/commit/219f479e3b50f50ec34657c5bb0ce21144770fff))

### Documentation

- docs: 恢复 README 赞助二维码和 Star 趋势图，在 README 和官网首页添加商业定制联系方式 ([`181af98`](https://github.com/hanxi/cups-web/commit/181af98e65d02f6fa4a6ba13c76247af310ffcc5))
- docs: 完善中英文打印扫描指南、常见问题和网站入口 ([`489eef1`](https://github.com/hanxi/cups-web/commit/489eef19a6e038024543ac51278b9c3e846d8e3c))
- docs: 统一中英文 README 的 HelloGitHub 推荐徽章样式 ([`6ed5cd7`](https://github.com/hanxi/cups-web/commit/6ed5cd762385d7dba772f15b97632d0ff278e2a4))
- docs: 恢复中英文 README 顶部图标、徽章和快捷链接 ([`3e5714f`](https://github.com/hanxi/cups-web/commit/3e5714f22b9611fc2d24b13df2b5607464390767))
- docs: 精简中英文 README，整理部署与使用文档 ([`8ee0664`](https://github.com/hanxi/cups-web/commit/8ee066416ff1aceae07f8782a34de9828c9245fc))
- docs: 精简代理开发指南并调整文档站入口 ([`447262a`](https://github.com/hanxi/cups-web/commit/447262a361639b2566711103fcccd603ff056c09))
- docs(release): 汇总纯 Go 迁移交接与待验收事项 ([`4003d68`](https://github.com/hanxi/cups-web/commit/4003d6820ce911b2697efa695bc8d3f53191e5dd))
- docs(docconvert): 记录 OFD 独立版式与文字验收结果 ([`c1eefc2`](https://github.com/hanxi/cups-web/commit/c1eefc2d173ff2ea7cea24899635304a885e7f9b))
- docs(docconvert): 对照正式版转换输出记录版式差异 ([`61ee1b7`](https://github.com/hanxi/cups-web/commit/61ee1b781064375c9db803825891220e7c3f17ae))
- docs(release): 记录旧版一体化镜像的 Compose 升级演练 ([`dd38c97`](https://github.com/hanxi/cups-web/commit/dd38c97980897a025013bf728922645faf6319d7))
- docs(release): 记录候选版本的 ARM 构建与飞牛包校验 ([`51bba5b`](https://github.com/hanxi/cups-web/commit/51bba5b6621e8f0462c63f76a16d28defda87f89))
- docs(release): 记录同一候选提交的镜像和飞牛包联调 ([`6cdc530`](https://github.com/hanxi/cups-web/commit/6cdc530ff171638c924f5c000b45de0968cfdd25))
- docs(release): 收敛候选构建与交接步骤 ([`0f007d8`](https://github.com/hanxi/cups-web/commit/0f007d8018cb4e8caf749efe688831992e3b20c9))
- docs(release): 记录纯 Go 打印联调与交接结果 ([`d23e6b2`](https://github.com/hanxi/cups-web/commit/d23e6b2ed697fba7846fd9cd32322bf42a528d5c))
- docs(fnos): 记录打包签名和真机验收要求 ([`0c81ece`](https://github.com/hanxi/cups-web/commit/0c81ecea4b2a8e5b8ee350aace3cbb2db21e7bb0))
- docs(release): 记录 Office 样本的人工版式复核 ([`3db2410`](https://github.com/hanxi/cups-web/commit/3db2410f54b26ab942d637653be56b2f07ec4605))
- docs(release): 记录 armv7 镜像构建和启动验收 ([`3a912e5`](https://github.com/hanxi/cups-web/commit/3a912e50613ff2d252fb2454b7c3b1fcd8ed3164))
- docs(release): 记录 Office 与 OFD 独立参考版式对照 ([`c4ae997`](https://github.com/hanxi/cups-web/commit/c4ae99743d1fb226321020e13828ce47e1fd740f))
- docs(release): 记录 Web Lite 真实浏览器打印演练 ([`b0a739d`](https://github.com/hanxi/cups-web/commit/b0a739dc0ccb98a624a35612f2ddc5eef0d3730a))
- docs(deploy): 补全 Lite 组合部署和未发布分支安装步骤 ([`eeb745f`](https://github.com/hanxi/cups-web/commit/eeb745f695274afadc9b210acb98c19f66d46b9b))
- docs(release): 记录分离部署与飞牛打包演练结果 ([`5552cb6`](https://github.com/hanxi/cups-web/commit/5552cb687a2f608014226d7b685afee220a7caea))
- docs(docconvert): 记录四份 DOC 的打印对照 ([`1241239`](https://github.com/hanxi/cups-web/commit/1241239c93566251aca611119dd836fa1d999066))
- docs(docconvert): 记录早期 PPT 箭头的参考 PDF 对照 ([`879ab0e`](https://github.com/hanxi/cups-web/commit/879ab0ec97d19e312aec7d8b3bdb1d73666cbbee))
- docs(docconvert): clarify legacy format coverage gaps ([`92c919c`](https://github.com/hanxi/cups-web/commit/92c919cec7e566108b3567cb184fd7ac88d9ff82))
- docs(docconvert): 记录旧版文档 WASM parity 验收 ([`3a62e1d`](https://github.com/hanxi/cups-web/commit/3a62e1d6a86ebe07a79b55717a36b9fccf7efcb9))
- docs(docconvert): 更新 PowerPoint 2 图案支持说明 ([`189f288`](https://github.com/hanxi/cups-web/commit/189f288a315b9dac571fb9772e54f2921e9adbba))
- docs: record real PowerPoint 3 parity check ([`4fcc531`](https://github.com/hanxi/cups-web/commit/4fcc5319a64abbec86db405806f46220c63e2a4e))
- docs: identify unsupported PP40 presentations ([`f24f81a`](https://github.com/hanxi/cups-web/commit/f24f81aab42e54b3ab0c1dd8ceabed00f11a2448))
- docs: 更新纯 Go 文档处理和兼容性验收说明 ([`bcba1c8`](https://github.com/hanxi/cups-web/commit/bcba1c860fc40a06de63b8c4312dbebcc666f585))
- docs: 放个能直接用的去水印示例脚本 ([`e46c087`](https://github.com/hanxi/cups-web/commit/e46c087eab39eb2e58f2d259de4a7b1430a1e592))
- docs: 补一段脚本怎么写 ([`d9b21dc`](https://github.com/hanxi/cups-web/commit/d9b21dc290df0c3e338500fafe3a9f77072bd4d6))
- docs: 设置页补一句脚本怎么写 ([`92aee91`](https://github.com/hanxi/cups-web/commit/92aee91915606e9562496e3c0a457d7c6005b482))

### Maintenance

- ci(docker): 并行构建各镜像变体并复用 CUPS 编译缓存 ([`1650a19`](https://github.com/hanxi/cups-web/commit/1650a197f97cabe580381db588ccd6075d61fdc7))
- test(agent): 隔离网页监听测试并为共享测试提供字体 ([`49f8a00`](https://github.com/hanxi/cups-web/commit/49f8a00d8b984ef54ceb3d4b09fb184822ffebe9))
- build: 升级 Go 工具链至 1.27.5 并更新精简字体版 docconvert ([`5f7a745`](https://github.com/hanxi/cups-web/commit/5f7a74528ca9da6eaf9c54f0e1ddd80fcef3ee10))
- chore(deps): 接入新旧 Office 打印兼容性修复 ([`33ecac8`](https://github.com/hanxi/cups-web/commit/33ecac80bf382bfe49dd9328bb621aa1e67c8b1a))
- refactor(build): 通过版本化 Go 模块构建文档转换 ([`827ffb4`](https://github.com/hanxi/cups-web/commit/827ffb4cab795065f56fa2601dfb02b8865adcba))
- ci(release): 自动验证候选镜像并更新版式验收记录 ([`af6def0`](https://github.com/hanxi/cups-web/commit/af6def0d5952331ed3badae3aa2da6b87a6bc848))
- ci(fnos): 功能分支推送后自动生成候选包 ([`c536042`](https://github.com/hanxi/cups-web/commit/c5360428c71b366b8f9a2c6eae6dfbfbb413bd9d))
- chore(docconvert): 同步格式兼容性与回归文档 ([`0207d89`](https://github.com/hanxi/cups-web/commit/0207d89aaa9fb08ed96b8edee496aaaee23a25e3))
- refactor(docconvert): 通过子模块接入独立转换库 ([`516e387`](https://github.com/hanxi/cups-web/commit/516e387cc1ce5b500b869c75418ddfd33d22598f))
- test(release): 验证 Web 和 Lite 的 OFD 楷体替代 ([`ddcbd27`](https://github.com/hanxi/cups-web/commit/ddcbd27aadfcaf15cd770664844e21cfc592a875))
- test(release): 验证切换 Unix Socket 后沿用打印历史 ([`38fc9ff`](https://github.com/hanxi/cups-web/commit/38fc9ffeb8a4be3b9ae0f81f567bfad792176077))
- test(release): 校验 Web、Lite 与 CUPS 镜像的运行依赖 ([`b22b124`](https://github.com/hanxi/cups-web/commit/b22b1240ccda3b56a7349c41839e5c5eac39e8c5))
- test(print): 校验 CUPS 收到的 PDF 与预览一致 ([`d7ed6f6`](https://github.com/hanxi/cups-web/commit/d7ed6f62cf904f0fbbf6d68bde38eb5ecd2ba6d9))
- test(print): 验证 Lite 拼版、缩放和偶数页倒序 ([`9991fd5`](https://github.com/hanxi/cups-web/commit/9991fd5ea9312074ece1066ef480583d0777100c))
- ci(release): 记录飞牛候选包与镜像的源码提交 ([`c761cec`](https://github.com/hanxi/cups-web/commit/c761cec33cedaee608c2e222ff6880b5a4524fa8))
- ci(release): 发布前完整测试 Web 和 Lite 服务端 ([`7980f0a`](https://github.com/hanxi/cups-web/commit/7980f0af9846d45292317dbe64fb1f3232d8e2cf))
- test(docconvert): 增加参考 PDF 严格对照模式 ([`d0f2ed5`](https://github.com/hanxi/cups-web/commit/d0f2ed55afe5ebf63e5b98566199028f0423ea3f))
- ci(print): 验证共享 CUPS Unix Socket 的打印链路 ([`ce167aa`](https://github.com/hanxi/cups-web/commit/ce167aa2b68c04641408a262ee33111e5bcad478))
- ci(fnos): 汇总并校验四个候选安装包 ([`7a4ca43`](https://github.com/hanxi/cups-web/commit/7a4ca43cc2d845636e5616f1e5c628d0e7084718))
- test(release): 验证完整版回退前的上传确认 ([`36aa24f`](https://github.com/hanxi/cups-web/commit/36aa24ff7da0cc910221cf0aa53cdaf7b5e146fd))
- test(release): 验证可搜索 PDF 与图像版确认 ([`57d1e0f`](https://github.com/hanxi/cups-web/commit/57d1e0fb7cc57afcd929e8711991f4369ca59cae))
- test(release): 在 Chromium 回归旧格式预览和打印 ([`4cba5a4`](https://github.com/hanxi/cups-web/commit/4cba5a46eabe3017669d7c2b406f0809bc6370cb))
- test(release): 发布镜像前验证 Web 与独立 CUPS 联调 ([`96a7668`](https://github.com/hanxi/cups-web/commit/96a7668f04a198e5d619fc5ba73a980330d6335a))
- chore(release): 完成文档迁移打包流程交接 ([`c0150f7`](https://github.com/hanxi/cups-web/commit/c0150f7f6aa58be37dc4002dfd3424be959d1d72))
- test(pdf): 纳入矢量修复与图像版的 Go/WASM 回归 ([`b5fb789`](https://github.com/hanxi/cups-web/commit/b5fb78971806cd0d576f3f444252a939247acd5f))
- test(fnos): 校验独立安装包中的配置钩子 ([`9ea78c1`](https://github.com/hanxi/cups-web/commit/9ea78c18127d176c244c07d3a1d4c7dcfea0b81d))
- test(docconvert): 验证原生 API 和定时任务的文档转换 ([`de42b45`](https://github.com/hanxi/cups-web/commit/de42b45efb31f9c397a7a8720e3325c0e02bd62b))
- ci(release): 校验 Compose 配置并为飞牛演练包附带校验和 ([`c71ae60`](https://github.com/hanxi/cups-web/commit/c71ae609b3889ae195599010202e4b021d468b5d))
- ci(release): 增加镜像演练并记录 arm64 打包验收 ([`1c1f8bc`](https://github.com/hanxi/cups-web/commit/1c1f8bc1aaa41bf04c8410e0324c0f810900b16e))
- test(docconvert): 收录两份 PowerPoint 2001 转存样例 ([`e7957d7`](https://github.com/hanxi/cups-web/commit/e7957d7c1fdd22c5132fa7288f9262eeade34b56))
- test(docconvert): 收录旧版 Office 回归与待修复样例 ([`01c982f`](https://github.com/hanxi/cups-web/commit/01c982f7e10f20aec12ac5e7777e7cd725835ce3))
- ci(docconvert): 发布前比对旧版 Office 双端转换 ([`91c18ac`](https://github.com/hanxi/cups-web/commit/91c18ac6abb8cacc97c7758dc9240a2ae74b2562))
- test(server): 区分 Lite 与原生 PDF 修复测试 ([`c570bd3`](https://github.com/hanxi/cups-web/commit/c570bd3edece95703742c0c72f40828ba9dc5f39))
- test(docconvert): run Go document suite in CI ([`9d46174`](https://github.com/hanxi/cups-web/commit/9d46174a20bfa71ce0529788f41a885d7f4e5697))
- test(docconvert): add legacy Office format corpus ([`c62bb49`](https://github.com/hanxi/cups-web/commit/c62bb495475fa0df42a6f8d7c492854873d5a941))
- build: isolate print fonts to CUPS image ([`bcd72f1`](https://github.com/hanxi/cups-web/commit/bcd72f1a7374763708b85c1626d958c4241a3dd2))
- test(ci): 验证 Web Lite 无需嵌入前端资源即可编译 ([`2b503ec`](https://github.com/hanxi/cups-web/commit/2b503ecb116762fb3ce7785a8e21b228abd748ca))
- test(docconvert): 增加旧引擎 PDF 版式对照报告 ([`028ef18`](https://github.com/hanxi/cups-web/commit/028ef18de9f69c6f2d2d509165427aa23d02cb55))
- test(docconvert): 增加原生与 WASM 文档输出对照验收 ([`ba650f0`](https://github.com/hanxi/cups-web/commit/ba650f014f0123a49d80b5799e03f10f491f530d))

### Other changes

- 将密钥、字体和驱动整合到管理页面，按权限显示标签页 ([`66f5b65`](https://github.com/hanxi/cups-web/commit/66f5b65078df88bff5a26e1b7cff5fa28bf99304))
- 拆分按需安装的 WASM 转换组件，统一 Web 与 Lite 前端并修复 CI 测试 ([`c862724`](https://github.com/hanxi/cups-web/commit/c862724465b19dffa0fa9fbd60a94694d8c930e4))
- 平板逐页确认扫描：一页一页扫，随时合成多页 PDF (#150) ([`f554af3`](https://github.com/hanxi/cups-web/commit/f554af3cc1deba96330f334857f6fea16a8876f5))
- Add badges to README for project metrics ([`63d7d55`](https://github.com/hanxi/cups-web/commit/63d7d55226084d8140b5cd69810c64fc71f1f4b2))
- Update README.md with new badges and links ([`3484e65`](https://github.com/hanxi/cups-web/commit/3484e6546da6e6d62182ee702d20f962d43dcc6f))

## [v0.2.34](https://github.com/hanxi/cups-web/releases/tag/v0.2.34)

2026-12-18

[Compare versions · v0.2.33…v0.2.34](https://github.com/hanxi/cups-web/compare/v0.2.33...v0.2.34)

### Fixes

- fix(scan): 修复 HP DeskJet 1050 J410 扫描区域 ([`f7dd87a`](https://github.com/hanxi/cups-web/commit/f7dd87a5f021283a1c8bda11090b4fe565155cb8))

## [v0.2.33](https://github.com/hanxi/cups-web/releases/tag/v0.2.33)

2026-12-16

[Compare versions · v0.2.32…v0.2.33](https://github.com/hanxi/cups-web/compare/v0.2.32...v0.2.33)

### Features

- feat(print): 支持照片逐页自动方向 ([`ad09c37`](https://github.com/hanxi/cups-web/commit/ad09c373c69db3383a625eac71120d055911c5d6))
- feat(i18n): add Arabic locale ([`3c072b7`](https://github.com/hanxi/cups-web/commit/3c072b73038afd14dcd8a9ab4d70a56a5cd67b41))

### Fixes

- fix(server): 显式 IPv4 通配地址仅监听 IPv4 ([`3828759`](https://github.com/hanxi/cups-web/commit/38287596fbd50e1040ee5c16a35928a96cfe5596))

## [v0.2.32](https://github.com/hanxi/cups-web/releases/tag/v0.2.32)

2026-12-11

[Compare versions · v0.2.31…v0.2.32](https://github.com/hanxi/cups-web/compare/v0.2.31...v0.2.32)

### Features

- feat(release): 自动生成版本日志并同步发布说明 ([`9434cd2`](https://github.com/hanxi/cups-web/commit/9434cd23febf3a3cca258187180157d44402da90))
- feat(print): 支持全站默认打印预置 ([`246c250`](https://github.com/hanxi/cups-web/commit/246c250684fbe5eab3e5c1325dc1d07ed9dd37e4))

## [v0.2.31](https://github.com/hanxi/cups-web/releases/tag/v0.2.31)

2026-12-08

Added named print presets to the print API, fixed truncation at the end of M1136 scan PNGs, and switched IPP natural-language tags to lowercase.

[Compare versions · v0.2.30…v0.2.31](https://github.com/hanxi/cups-web/compare/v0.2.30...v0.2.31)

### Features

- feat(print): 支持按名称使用打印预置 ([`702583a`](https://github.com/hanxi/cups-web/commit/702583af4510c62a72b149bad7bc97a5ee1dfc15))

### Fixes

- fix(ipp): 使用小写自然语言标签 ([`fa32bb5`](https://github.com/hanxi/cups-web/commit/fa32bb5429b431d89179979cd2229c483adbb244))
- fix(scan): 修复 M1136 扫描 PNG 尾部截断 ([`c3934b8`](https://github.com/hanxi/cups-web/commit/c3934b83848884b4f8d5c35f520e0e5ad30b6d34))

## [v0.2.30](https://github.com/hanxi/cups-web/releases/tag/v0.2.30)

2026-12-03

Added a PDF Workbench link on the print page and a copyable AI installation prompt on the documentation site.

[Compare versions · v0.2.29…v0.2.30](https://github.com/hanxi/cups-web/compare/v0.2.29...v0.2.30)

### Features

- feat(print): 添加 PDF 工作台推荐入口 ([`1972750`](https://github.com/hanxi/cups-web/commit/1972750bdd8050b7279cc841834d7d80fb5a958c))
- feat(website): 添加可复制的 AI 安装提示词 ([`1edfb07`](https://github.com/hanxi/cups-web/commit/1edfb073a98e77f75538ae9dab0a2959e88559e7))

## [v0.2.29](https://github.com/hanxi/cups-web/releases/tag/v0.2.29)

2026-12-02

Added OIDC sign-in and release-channel-aware update checks, plus online installation and persistence for the HP HPLIP plugin. Limited scan height on the M1136 for compatibility.

[Compare versions · v0.2.28…v0.2.29](https://github.com/hanxi/cups-web/compare/v0.2.28...v0.2.29)

### Features

- feat: 按发布渠道自动检测版本更新 ([`354c71a`](https://github.com/hanxi/cups-web/commit/354c71a5e3fc6e71524ada4cacf0a0b6ab6db7c4))
- feat(auth): 支持 OIDC 单点登录并新增本地登录开关 ([`8739a66`](https://github.com/hanxi/cups-web/commit/8739a66325f19038dba3b117ee65bdb8c6cddd7f))
- feat(driver): 支持 HP HPLIP 插件在线安装和持久化 ([`d511c9a`](https://github.com/hanxi/cups-web/commit/d511c9afa07c48bf9653038617d002cff5a9d370))

### Fixes

- fix(auth): 修复 OIDC 并发建号、组同步和访客登录 ([`743fb9b`](https://github.com/hanxi/cups-web/commit/743fb9b215f6b8e136be634bc67dabe73ca2d5e2))
- fix(auth): 修复 OIDC 评审问题 ([`3430f4b`](https://github.com/hanxi/cups-web/commit/3430f4becc0dd9a97c38172a89cdcdc8886bc146))
- fix(scan): 限制 M1136 的扫描高度为 A4 ([`39a1406`](https://github.com/hanxi/cups-web/commit/39a1406051dff764cee3a17e3aee45d011804cb9))

### Maintenance

- test: 补全打印页面测试的组件替身 ([`dc9f56b`](https://github.com/hanxi/cups-web/commit/dc9f56b2afe5ae1c70ee084ffaf9e07802e89767))

## [v0.2.28](https://github.com/hanxi/cups-web/releases/tag/v0.2.28)

2026-11-27

Added username-free Passkey sign-in and scheduled printing of Bing's daily wallpaper, and launched the bilingual homepage and documentation site.

[Compare versions · v0.2.27…v0.2.28](https://github.com/hanxi/cups-web/compare/v0.2.27...v0.2.28)

### Features

- feat(auth): 支持 Passkey（通行密钥）免用户名登录 (#137) ([`63fdf65`](https://github.com/hanxi/cups-web/commit/63fdf65e5c1f77ad1fa66df0c64e67c2de121a42))
- feat(print): 支持定时打印 Bing 每日背景图 ([`f57f5a8`](https://github.com/hanxi/cups-web/commit/f57f5a83124b3c6316e10324a975354b7973b40b))

### Fixes

- fix(site): 避免缓存旧样式并增大赞赏码 ([`adc2ad2`](https://github.com/hanxi/cups-web/commit/adc2ad2339f552ef065d2a7a5c771af070cac308))

### Documentation

- docs(site): 放大首页赞赏二维码 ([`992ed71`](https://github.com/hanxi/cups-web/commit/992ed71b8b008e3b947e85db7289d68f2c03ce1b))
- docs(site): 整理支持区和图集布局并添加站点图标 ([`d82b40b`](https://github.com/hanxi/cups-web/commit/d82b40b1674f744bbf21fc864699d75c65996e0f))
- docs(site): 添加赞赏与微信群入口并展开截图 ([`a35958b`](https://github.com/hanxi/cups-web/commit/a35958b0ad8a735cf93b60de8b736c61e00cdae3))
- docs(site): 发布双语首页与文档站 ([`8b733f0`](https://github.com/hanxi/cups-web/commit/8b733f0f75e8ab6e26c6b9135a2ad6cdec72155d))

## [v0.2.27](https://github.com/hanxi/cups-web/releases/tag/v0.2.27)

2026-11-15

Added custom font mounts, web font management, and missing-font preflight checks. Fixed false positives for subset-embedded PDF fonts and Ghostscript font fallback.

[Compare versions · v0.2.26…v0.2.27](https://github.com/hanxi/cups-web/compare/v0.2.26...v0.2.27)

### Features

- feat(print): 支持外部字体挂载、预检阻断与Web字体管理，优化多源构建 (#133) ([`7c8aefd`](https://github.com/hanxi/cups-web/commit/7c8aefd33a648d9d26d68134d9d5b2631545e132))

### Fixes

- fix(fonts): 修复PDF子集内嵌字体误判阻断与cidfmap开源字体回退 (#135) ([`b86efe2`](https://github.com/hanxi/cups-web/commit/b86efe2114f9d0aaf2b6dd43e0a9e205c5e384d5))

### Documentation

- docs: 完善自定义中文字体挂载与管理说明 (#134) ([`3d7c264`](https://github.com/hanxi/cups-web/commit/3d7c264b8dfc135ed90afba5813f21d26055c430))

## [v0.2.26](https://github.com/hanxi/cups-web/releases/tag/v0.2.26)

2026-11-02

The preview now jumps to the first page in the selected page range.

[Compare versions · v0.2.25…v0.2.26](https://github.com/hanxi/cups-web/compare/v0.2.25...v0.2.26)

### Features

- feat(frontend): 预览随页码范围跳到对应起始页 ([`0fb37bd`](https://github.com/hanxi/cups-web/commit/0fb37bd4972861c57459dbf1efb80a7b30771f1a))

## [v0.2.25](https://github.com/hanxi/cups-web/releases/tag/v0.2.25)

2026-10-28

Fixed missing short-edge duplex settings and documented the scanner discovery cache environment variable.

[Compare versions · v0.2.24…v0.2.25](https://github.com/hanxi/cups-web/compare/v0.2.24...v0.2.25)

### Fixes

- fix(print): 修复短边双面打印参数丢失 ([`f92bbc7`](https://github.com/hanxi/cups-web/commit/f92bbc727cc3baa79a1b0a790c78747171cb2e3d))

### Documentation

- docs(scan): 补充 SCAN\_DEVICES\_CACHE\_TTL 环境变量说明 (#130) ([`a1a3f6c`](https://github.com/hanxi/cups-web/commit/a1a3f6c9dc6dd3bbf276130073a1ca2a8788f564))

## [v0.2.24](https://github.com/hanxi/cups-web/releases/tag/v0.2.24)

2026-10-21

Added last-used print settings and named presets. A server-rendered preview fallback improves PDF and Office previews on older browsers.

[Compare versions · v0.2.23…v0.2.24](https://github.com/hanxi/cups-web/compare/v0.2.23...v0.2.24)

### Features

- feat(print): 记住上次打印设置并支持命名打印预置 ([`de846fe`](https://github.com/hanxi/cups-web/commit/de846fe81cec129aa37c3605442cd5b839ae146e))

### Fixes

- fix(print): 兼容旧内核浏览器并增加服务端预览兜底，修复 PDF/Office 无法预览 ([`d4c37a5`](https://github.com/hanxi/cups-web/commit/d4c37a5891e652ca7da0de15a63ba6f3e57bc282))

### Maintenance

- chore(frontend): 同步 bun.lock 补齐 vue-i18n 依赖 ([`c6307a2`](https://github.com/hanxi/cups-web/commit/c6307a2cc1fa5d32857fd1f1e1a2704d78127edd))

## [v0.2.23](https://github.com/hanxi/cups-web/releases/tag/v0.2.23)

2026-10-20

Added an English interface, browser language detection, and a language selector.

[Compare versions · v0.2.22…v0.2.23](https://github.com/hanxi/cups-web/compare/v0.2.22...v0.2.23)

### Features

- feat: add English localization and language selector (#127) ([`ce1d49d`](https://github.com/hanxi/cups-web/commit/ce1d49df505da606fd2f26f649730124f6645908))

## [v0.2.22](https://github.com/hanxi/cups-web/releases/tag/v0.2.22)

2026-10-18

Preserved original photos for better PDF print quality and fixed date watermark clipping in fill mode and conversion of files with Chinese names.

[Compare versions · v0.2.21…v0.2.22](https://github.com/hanxi/cups-web/compare/v0.2.21...v0.2.22)

### Features

- feat(print): 保留照片原图并优化 PDF 打印质量 ([`842e45a`](https://github.com/hanxi/cups-web/commit/842e45a7ee0c132279894eb66616ec2763e400bd))

### Fixes

- fix(print): 避免照片填充打印时二次裁切日期水印 ([`c3d4bef`](https://github.com/hanxi/cups-web/commit/c3d4bef03214a9a47b1e305ed5d8a1b79d4f6a1f))
- fix(convert): 修复中文文件名文档转换的 locale 配置 ([`7e4f5bf`](https://github.com/hanxi/cups-web/commit/7e4f5bf6c648e098087b9ce9bc71c23ce843f26e))

## [v0.2.21](https://github.com/hanxi/cups-web/releases/tag/v0.2.21)

2026-10-18

Added capture-date watermarks for photo printing.

[Compare versions · v0.2.20…v0.2.21](https://github.com/hanxi/cups-web/compare/v0.2.20...v0.2.21)

### Features

- feat(print): 支持照片拍摄日期水印 ([`385b29a`](https://github.com/hanxi/cups-web/commit/385b29a6fa52814a1cfe8621b595438fa198f721))

## [v0.2.20](https://github.com/hanxi/cups-web/releases/tag/v0.2.20)

2026-10-15

Fixed off-center cropping when photos fill the paper.

[Compare versions · v0.2.19…v0.2.20](https://github.com/hanxi/cups-web/compare/v0.2.19...v0.2.20)

### Fixes

- fix(print): 修复照片填充纸张未居中裁切的问题 ([`b6cbaaf`](https://github.com/hanxi/cups-web/commit/b6cbaafbb4aeaa42285f522b370a78e7187031e0))

## [v0.2.19](https://github.com/hanxi/cups-web/releases/tag/v0.2.19)

2026-10-14

Added automatic print orientation for scheduled photo queues.

[Compare versions · v0.2.18…v0.2.19](https://github.com/hanxi/cups-web/compare/v0.2.18...v0.2.19)

### Features

- feat(scheduler): 为照片定时队列增加自动方向 ([`3178d02`](https://github.com/hanxi/cups-web/commit/3178d02ddd0fe3070bda9ff4c78f6825f89c8638))

## [v0.2.18](https://github.com/hanxi/cups-web/releases/tag/v0.2.18)

2026-10-14

Added driver-provided paper, media, and quality options and support for multiple photos in a scheduled run.

[Compare versions · v0.2.17…v0.2.18](https://github.com/hanxi/cups-web/compare/v0.2.17...v0.2.18)

### Features

- feat(print): 支持驱动打印选项与照片队列批量执行 ([`567a64a`](https://github.com/hanxi/cups-web/commit/567a64accbdf3fe3ba904ffbcc81d7c71efbdfd0))

## [v0.2.17](https://github.com/hanxi/cups-web/releases/tag/v0.2.17)

2026-10-14

Added Unix socket connections to CUPS, optional 800 KB image compression, and scheduled printing of photo queues one image at a time.

[Compare versions · v0.2.16…v0.2.17](https://github.com/hanxi/cups-web/compare/v0.2.16...v0.2.17)

### Features

- feat(ipp): 支持通过 Unix Socket 连接 CUPS ([`268fb7d`](https://github.com/hanxi/cups-web/commit/268fb7d6f6130f3cc178dd7867773150b08b8e9f))
- feat(print): 增加可选的 800KB 图片压缩 ([`68acc23`](https://github.com/hanxi/cups-web/commit/68acc23f2c6e980c6a736e709a3265d15e9e5914))
- feat(print): 支持照片队列逐张定时打印 ([`13ea9e3`](https://github.com/hanxi/cups-web/commit/13ea9e3488f8f4ef4bef3f395e557af37aaab6d2))

## [v0.2.16](https://github.com/hanxi/cups-web/releases/tag/v0.2.16)

2026-10-12

Added a web-only image for external CUPS. Improved HP firmware recovery, container restarts, scan DPI options, and Unicode filenames, and switched scan PDF assembly to img2pdf.

[Compare versions · v0.2.15…v0.2.16](https://github.com/hanxi/cups-web/compare/v0.2.15...v0.2.16)

### Features

- feat(docker): 新增连接外部 CUPS 的仅 Web 镜像 ([`b2a3082`](https://github.com/hanxi/cups-web/commit/b2a3082b635b7fd2abd0e5efadfdd69609200e52))
- feat(scan): dpi 支持设备上报档位与自定义输入 ([`04ff3b4`](https://github.com/hanxi/cups-web/commit/04ff3b4cf3006d25c3c89843330d27508976bfd7))

### Fixes

- fix(docker): 持续恢复 HP 打印机固件并补充备选镜像链接 ([`93071c7`](https://github.com/hanxi/cups-web/commit/93071c749991a34184b84b9160e4d182a9102671))
- fix(driver): PostScript 类 PPD 不再被自动推荐，优先光栅路径 ([`edadc2a`](https://github.com/hanxi/cups-web/commit/edadc2ae611cc2158b6307b954f928199fd3bfd1))
- fix: prevent stale dbus pid after container restart (#116) ([`cae7075`](https://github.com/hanxi/cups-web/commit/cae7075fe656b417c767621a27edf0382a2aaa25))
- fix(scan): 自定义文件名支持中文等 Unicode 字符 ([`3310420`](https://github.com/hanxi/cups-web/commit/3310420cda9969a75d36a8cd0e37e01ca9ce802e))
- fix(scan): 扫描 PDF 合成从 gs 改用 img2pdf ([`b7d60b3`](https://github.com/hanxi/cups-web/commit/b7d60b30e0e79efb69b4d783293f4830b7da0884))

## [v0.2.15](https://github.com/hanxi/cups-web/releases/tag/v0.2.15)

2026-09-21

Added web scanning and API keys for third-party integrations. Scanner discovery now uses caching, startup warm-up, and availability checks. Fixed scan startup on some eSCL devices.

[Compare versions · v0.2.14…v0.2.15](https://github.com/hanxi/cups-web/compare/v0.2.14...v0.2.15)

### Features

- feat(scan): 新增扫描设备可用性探测,前端提示打不开的 SANE 后端(issue #111) ([`bcec1b4`](https://github.com/hanxi/cups-web/commit/bcec1b43e512c5167f349a89189104596a365d7b))
- feat(auth): 新增 API 密钥鉴权,支持第三方直接调用打印 API(issue #113) ([`ebf1f23`](https://github.com/hanxi/cups-web/commit/ebf1f23eaeb99a29c60bc9d72fa645bce76c5d32))
- feat: 新增扫描 Web 界面 (issue #111) ([`8b888db`](https://github.com/hanxi/cups-web/commit/8b888db482785c4699775a707ca5b4ef665516a5))

### Fixes

- fix(scan): 补 escl 后端扫描区域,修复网络扫描仪 sane\_start Invalid argument(issue #112) ([`774b09d`](https://github.com/hanxi/cups-web/commit/774b09dd2c91a7167fdb722cbb59c34ad42c5884))

### Performance

- perf(scan): 设备发现加 TTL 缓存并启动预热,解决切页 17s 等待(#111) ([`6d34188`](https://github.com/hanxi/cups-web/commit/6d34188c85e84c20cc31d9d113cb288735e34c68))

### Documentation

- docs(dev-flow): 补充阶段七回复 Issue 流程 ([`0e0d34d`](https://github.com/hanxi/cups-web/commit/0e0d34dffe3c0b0c7bb1ceb33899438c051a152c))

## [v0.2.14](https://github.com/hanxi/cups-web/releases/tag/v0.2.14)

2026-09-16

Added scheduled printing with one-time, daily, weekly, and monthly runs.

[Compare versions · v0.2.13…v0.2.14](https://github.com/hanxi/cups-web/compare/v0.2.13...v0.2.14)

### Features

- feat: 新增定时打印功能,支持一次性与每日/每周/每月触发(issue #28) ([`5b1ed81`](https://github.com/hanxi/cups-web/commit/5b1ed81018f32802abd47c6294f905f4684edadb))

## [v0.2.13](https://github.com/hanxi/cups-web/releases/tag/v0.2.13)

2026-09-16

Added guest mode, quick text printing, print-job management, image rotation and inversion, and photo grids. Admins can set custom CSS and per-job page and upload limits. Fixed scaling, invoice layouts, and container startup issues.

[Compare versions · v0.2.12…v0.2.13](https://github.com/hanxi/cups-web/compare/v0.2.12...v0.2.13)

### Features

- feat(auth): 新增访客模式开关，内网免登录直达打印页(issue #55) ([`d445061`](https://github.com/hanxi/cups-web/commit/d445061b7bacb5266eccccbaa19cc2aa2fed9d62))
- feat(admin): 支持自定义 CSS 注入 (#57) ([`8bb2b8d`](https://github.com/hanxi/cups-web/commit/8bb2b8d250722c02204b90ba2b75cb064c641a9e))
- feat(admin): enforce per-job page &amp; upload size limits (#72) ([`d800e08`](https://github.com/hanxi/cups-web/commit/d800e08d1afd253a0843f37747198c87c86e065a))
- feat: 多图合一支持每页 N 张的网格排版(issue #37) ([`77e3074`](https://github.com/hanxi/cups-web/commit/77e30745e9de389017bc3a0b6e7ba4c0af7d9a98))
- feat(frontend): 新增文字速印模式,粘贴文字直接打印(issue #70) ([`431e0f6`](https://github.com/hanxi/cups-web/commit/431e0f6da24c64816e8ca8997272848cfc5446b2))
- feat: 新增 CUPS 任务查看与取消入口,支持自助清理卡住任务(issue #60) ([`1ad2bbf`](https://github.com/hanxi/cups-web/commit/1ad2bbfeb14c51aee42c5b508fe45526279d1930))
- feat: 图片打印支持逐图旋转与黑白反转 (#87) ([`6c01d2d`](https://github.com/hanxi/cups-web/commit/6c01d2d4e290de0f3e9eaf9babcad08361b8a415))

### Fixes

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

Made host networking and privileged mode the container defaults to improve network discovery, .local resolution, and USB detection on ARM. Standardized development builds on the dev tag.

[Compare versions · v0.2.11…v0.2.12](https://github.com/hanxi/cups-web/compare/v0.2.11...v0.2.12)

### Fixes

- fix(docker): 默认启用 privileged 模式，修复 ARM 平台 USB 打印机不被识别的问题 ([`524c895`](https://github.com/hanxi/cups-web/commit/524c895c57be75376b6033e3a3fbad09c92f57a3))
- fix(docker): 改用 host 网络并删除宿主 dbus 挂载，修复网络打印机发现与 .local 解析（issue #107） ([`80ffb11`](https://github.com/hanxi/cups-web/commit/80ffb11c1cb212a6c644e44e9c02467e12964613))

### Documentation

- docs(dev-flow): 新增 cups-web 项目开发流程 skill ([`b3cf8be`](https://github.com/hanxi/cups-web/commit/b3cf8be15ee085c76713fcd4ce1f67cc7ddfc22b))

### Maintenance

- chore(ci): master 分支产物 tag 改用 dev，避免与分支引用重名推送冲突 ([`280ed3f`](https://github.com/hanxi/cups-web/commit/280ed3fa84ef98f99f77ba9b594b40baabea603f))

## [v0.2.11](https://github.com/hanxi/cups-web/releases/tag/v0.2.11)

2026-09-04

Switched the pdftops filter to Ghostscript rendering to fix jobs stuck in processing.

[Compare versions · v0.2.10…v0.2.11](https://github.com/hanxi/cups-web/compare/v0.2.10...v0.2.11)

### Fixes

- fix(docker): pdftops 滤镜改用 Ghostscript 渲染，修复打印任务卡在 processing（issue #105） ([`18f12d2`](https://github.com/hanxi/cups-web/commit/18f12d209f726b5d9958f91aacb2a509c6be190f))

## [v0.2.10](https://github.com/hanxi/cups-web/releases/tag/v0.2.10)

2026-09-02

Improved PPD matching for related printer models such as the HP P1108.

[Compare versions · v0.2.9…v0.2.10](https://github.com/hanxi/cups-web/compare/v0.2.9...v0.2.10)

### Fixes

- fix(driver): PPD 匹配引擎支持 HP P1108 等系列近似型号 ([`c495afe`](https://github.com/hanxi/cups-web/commit/c495afedbdbcc54d3c8de756a85412fd45d036d6))

## [v0.2.9](https://github.com/hanxi/cups-web/releases/tag/v0.2.9)

2026-08-31

Improved the error shown when a document conversion tool is unavailable.

[Compare versions · v0.2.8…v0.2.9](https://github.com/hanxi/cups-web/compare/v0.2.8...v0.2.9)

### Other changes

- 优化文件转换工具缺失时的错误提示 ([`b513bb0`](https://github.com/hanxi/cups-web/commit/b513bb084359aa068308eac3b95600a3149eca8a))

## [v0.2.8](https://github.com/hanxi/cups-web/releases/tag/v0.2.8)

2026-08-25

Fixed false login errors behind reverse proxies. The printer list now shows CUPS queue descriptions to distinguish devices of the same model.

[Compare versions · v0.2.7…v0.2.8](https://github.com/hanxi/cups-web/compare/v0.2.7...v0.2.8)

### Features

- feat: 打印机列表显示 CUPS 描述，区分同型号队列（issue #101） ([`078af9d`](https://github.com/hanxi/cups-web/commit/078af9d26cb41bd3fb652d06ac10489aecea06f6))

### Fixes

- fix: 反向代理后登录误报「密码错误」，跨源防护补 X-Forwarded-Host（issue #99） ([`a8fcac2`](https://github.com/hanxi/cups-web/commit/a8fcac2403bd1320bbe85ef33a92b0022a76a5f6))

## [v0.2.7](https://github.com/hanxi/cups-web/releases/tag/v0.2.7)

2026-08-24

Fixed custom scaling and synchronized it with the preview. Improved driver persistence to avoid removing system libraries during uninstall and restored A4 in AirPrint.

[Compare versions · v0.2.6…v0.2.7](https://github.com/hanxi/cups-web/compare/v0.2.6...v0.2.7)

### Fixes

- fix: 驱动持久化改为包级+文件级双通道，修复卸载删系统库与 AirPrint 无 A4 ([`5bb25de`](https://github.com/hanxi/cups-web/commit/5bb25debdf482c658446766c35145542b4b053eb))
- fix: 修复自定义缩放百分比完全不生效与预览不同步（issue #98） ([`04f2e25`](https://github.com/hanxi/cups-web/commit/04f2e252ecbb59f4a273a09ce46c268dbb5cf2c8))

### Maintenance

- style: gofmt 全仓库 ([`9b2fb2f`](https://github.com/hanxi/cups-web/commit/9b2fb2f2a09de2a43d0583a46e1f70f18040ffd1))

## [v0.2.6](https://github.com/hanxi/cups-web/releases/tag/v0.2.6)

2026-08-20

Added custom scaling percentages to print settings.

[Compare versions · v0.2.5…v0.2.6](https://github.com/hanxi/cups-web/compare/v0.2.5...v0.2.6)

### Features

- feat: 新增自定义缩放百分比功能 ([`968670b`](https://github.com/hanxi/cups-web/commit/968670b2a78eeef898b2681757d304780a063d7f))

### Documentation

- docs: README Star History 图表切换到 star-history.dera.page (#96) ([`044e6cc`](https://github.com/hanxi/cups-web/commit/044e6cc6acbabe5cbad91f095ee4ab43ab056c5b))

## [v0.2.5](https://github.com/hanxi/cups-web/releases/tag/v0.2.5)

2026-08-10

Corrected the D-Bus socket mount to /run/dbus/system_bus_socket.

[Compare versions · v0.2.4…v0.2.5](https://github.com/hanxi/cups-web/compare/v0.2.4...v0.2.5)

### Fixes

- fix: D-Bus 挂载点改为 /run/dbus/system\_bus\_socket（issue #94） ([`adf75bb`](https://github.com/hanxi/cups-web/commit/adf75bbf25bd1b23026e151b256bc06cdc58cf8f))

## [v0.2.4](https://github.com/hanxi/cups-web/releases/tag/v0.2.4)

2026-08-10

Enabled AirPrint discovery by mounting the host D-Bus socket.

[Compare versions · v0.2.3…v0.2.4](https://github.com/hanxi/cups-web/compare/v0.2.3...v0.2.4)

### Other changes

- 挂载宿主机 D-Bus socket 以支持 AirPrint 发现（issue #94） ([`c7e4ded`](https://github.com/hanxi/cups-web/commit/c7e4ded5e5ff1f076e420e6bc875cb988917141b))

## [v0.2.3](https://github.com/hanxi/cups-web/releases/tag/v0.2.3)

2026-07-30

Uses the same commit as [v0.2.2](https://github.com/hanxi/cups-web/releases/tag/v0.2.2).

## [v0.2.2](https://github.com/hanxi/cups-web/releases/tag/v0.2.2)

2026-07-28

Combined CUPS and cups-web into one container, added web-based driver installation with persistence, and introduced PPD candidate matching and IPP Everywhere support.

[Compare versions · v0.2.0…v0.2.2](https://github.com/hanxi/cups-web/compare/v0.2.0...v0.2.2)

### Features

- feat(driver): PPD 候选打分引擎 + IPP Everywhere 支持 + 候选选择 UI ([`c16551f`](https://github.com/hanxi/cups-web/commit/c16551fe40bfc406e1655240c564363781d0f2f3))
- feat: 合并 CUPS + cups-web 为单容器，驱动手动安装持久化 + Web 管理界面 ([`c301a4c`](https://github.com/hanxi/cups-web/commit/c301a4cdeb79b395fd8b542171402e2aeca05328))

### Fixes

- fix(driver): 修复 renamedFrom 逻辑反转、mediaSourceCount 覆盖、err 遮蔽与 limit 解析 ([`97c4294`](https://github.com/hanxi/cups-web/commit/97c42940a57503284e963a1118110bd55f6d2cef))
- fix(scripts): 修复 cupsd 重启风暴、EXIT trap 覆盖与 manifest 污染系统文件 ([`cb78941`](https://github.com/hanxi/cups-web/commit/cb78941f99417faa2b7e86bdfe17913867217609))
- fix(driver): 修复驱动管理 API 契约错位、同步安装被超时掐断等问题 ([`af76f31`](https://github.com/hanxi/cups-web/commit/af76f3194b571732fd4ddbdadc4b46539d8e2872))
- fix(docker): cups-builder 阶段补 ca-certificates，修复镜像构建失败 ([`47c3d98`](https://github.com/hanxi/cups-web/commit/47c3d9818f90d3e902b696a6c8ba68febaabaabe))
- fix(docker): add apparmor:unconfined security\_opt for PVE LXC compatibility (#91) ([`96708d2`](https://github.com/hanxi/cups-web/commit/96708d255bf6164f6850532bca566cd47e881030))
- fix: polyfill Promise.withResolvers 修复旧内核浏览器 PDF 预览失败 (Issue #89) ([`1017026`](https://github.com/hanxi/cups-web/commit/1017026c5e40df97f612b365b3000d52d2873326))

### Documentation

- docs: 精简 AGENTS.md，深度内容拆分到 docs/ 目录 ([`242f8ef`](https://github.com/hanxi/cups-web/commit/242f8ef43626fa8007ce6bd78ae9d5496d8ee2e6))
- docs: 同步单容器与驱动管理的文档，补回被删的 compose 注释 ([`5e2f577`](https://github.com/hanxi/cups-web/commit/5e2f577768dfc8f9b571a894d3d3bc117c245129))

## [v0.2.0](https://github.com/hanxi/cups-web/releases/tag/v0.2.0)

2026-07-10

Added tray selection, N-up printing, collated copies, and reprinting with full settings. Improved USB hot-plugging, HP 1020 AirPrint, PDF previews in older browsers, the mobile menu, and request protections.

[Compare versions · v0.1.12…v0.2.0](https://github.com/hanxi/cups-web/compare/v0.1.12...v0.2.0)

### Features

- feat: 重新打印支持完整打印选项并精确预填首次设置 (Issue #68) ([`ecd0be5`](https://github.com/hanxi/cups-web/commit/ecd0be550d24938428177d16f583ae617741b0d5))
- feat: 打印支持选择进纸盒 (Issue #75) ([`1294a64`](https://github.com/hanxi/cups-web/commit/1294a641ff135516d016cef06550f0b326290506))
- feat: 一张多页(N-up)打印 (Issue #78) ([`aac193d`](https://github.com/hanxi/cups-web/commit/aac193d594f273b951a821dcd698571d511287c4))
- feat: prioritize Noto Sans font on Windows OS (#84) ([`718bce6`](https://github.com/hanxi/cups-web/commit/718bce698bb4113d6742537c1da69dbb2e66f05b))

### Fixes

- fix: lucide 图标离线内联，修复移动端汉堡菜单按钮不可见 ([`1727780`](https://github.com/hanxi/cups-web/commit/1727780e7764c0d36107bb03ded8a1ef9c6821e3))
- fix: polyfill Uint8Array base64/hex 修复旧内核浏览器 PDF 预览失败 (Issue #86) ([`df8ce65`](https://github.com/hanxi/cups-web/commit/df8ce65b855beea0ce57dbca745a7081852c48fb))
- fix: CSP connect-src 补充 blob: 以修复 PDF 预览加载失败 (Issue #86) ([`d1f7c29`](https://github.com/hanxi/cups-web/commit/d1f7c29e487d8ce3e80b2f372d54096d42b87b8e))
- fix: HP 1020 队列显式设 media-ready=A4 修复 AirPrint 无法选 A4 (Issue #82) ([`bde6658`](https://github.com/hanxi/cups-web/commit/bde6658a3d9ec6bede53ac9b62e26c1b5da849bc))
- fix: 安全加固(SSRF/登录限速/CSRF/安全响应头等) ([`75491b2`](https://github.com/hanxi/cups-web/commit/75491b23f315532be96359c52cf99c1481ed7d92))
- fix: USB 打印机支持热插拔 (Issue #81) ([`f210364`](https://github.com/hanxi/cups-web/commit/f21036444c3866e12796fa27bd303d0cf34be9a1))
- fix: 多份打印改为逐份整理输出 (Issue #85) ([`03b4b2b`](https://github.com/hanxi/cups-web/commit/03b4b2bffb3f2e3957dc58c837f76c80e31fd58b))

### Maintenance

- refactor: 移动端顶栏打印/管理/登出折叠为汉堡菜单 ([`52e398a`](https://github.com/hanxi/cups-web/commit/52e398a780dfea2fde96de2bb2875f65fd275aed))
- refactor: potential path traversal in file uploads (#74) ([`f245ee4`](https://github.com/hanxi/cups-web/commit/f245ee460f2c4979f24e35155c97973b133d7b15))

## [v0.1.12](https://github.com/hanxi/cups-web/releases/tag/v0.1.12)

2026-06-17

Added print watermarks and bundled additional fonts in the cups-web image. Fixed disk-space failures in Docker CI.

[Compare versions · v0.1.11…v0.1.12](https://github.com/hanxi/cups-web/compare/v0.1.11...v0.1.12)

### Features

- feat: 打印水印功能 (Issue #73) ([`5550806`](https://github.com/hanxi/cups-web/commit/55508067f8b706017deefd14713b7c6b0339369b))
- feat: cups-web 镜像补齐 cups 镜像的字体包 ([`a5167b2`](https://github.com/hanxi/cups-web/commit/a5167b2a8b35a64d6441251ffb7aa197ce62e675))

### Fixes

- fix: Docker CI 释放磁盘空间 + 升级 actions 解决 Node.js 20 弃用 ([`7879624`](https://github.com/hanxi/cups-web/commit/7879624f3cf06d454992d887f2c424a711a3f3c7))

## [v0.1.11](https://github.com/hanxi/cups-web/releases/tag/v0.1.11)

2026-06-16

Added reprinting from history and an option to disable history, and fixed history cleanup. Expanded CUPS drivers, HP foo2zjs firmware, and Chinese and Western fonts.

[Compare versions · v0.1.10…v0.1.11](https://github.com/hanxi/cups-web/compare/v0.1.10...v0.1.11)

### Features

- feat: 补充 CUPS 驱动包、HP foo2zjs 固件和中西文字体 ([`6226561`](https://github.com/hanxi/cups-web/commit/6226561078643b6c4ca043f5284871f727e0c39a))
- feat: 打印记录重新打印 + 清理修复 + 不保存历史选项 (Issue #68, #69) ([`d5fcb5c`](https://github.com/hanxi/cups-web/commit/d5fcb5cc79858aaca5f485b5343c2da4612823e9))

### Documentation

- docs: AGENTS.md 补充 Git 提交约定，禁止 AI 署名行 ([`afaf259`](https://github.com/hanxi/cups-web/commit/afaf25953139c94a9723fc45212d008c34ec4de7))

## [v0.1.10](https://github.com/hanxi/cups-web/releases/tag/v0.1.10)

2026-06-13

Added arbitrary-angle rotation when cropping ID cards.

[Compare versions · v0.1.9…v0.1.10](https://github.com/hanxi/cups-web/compare/v0.1.9...v0.1.10)

### Features

- feat: 身份证裁剪支持任意角度旋转 (Issue #67) ([`111418c`](https://github.com/hanxi/cups-web/commit/111418cc0cc4131bfe5b4ad6a263fdc5dbe3c14b))

## [v0.1.9](https://github.com/hanxi/cups-web/releases/tag/v0.1.9)

2026-06-12

Added cropping, rotation, and A5 layout for ID cards. Fixed repeated content when combining invoices and crashes while parsing some PDFs.

[Compare versions · v0.1.8…v0.1.9](https://github.com/hanxi/cups-web/compare/v0.1.8...v0.1.9)

### Features

- feat: 身份证打印支持裁剪旋转和 A5 版面 ([`8dd6eb6`](https://github.com/hanxi/cups-web/commit/8dd6eb6fbafe974d9edbf7420c49d28e4c39c728))

### Fixes

- fix: 发票拼接多张 PDF 显示相同内容 + gofpdi 解析异常 PDF 崩溃 ([`e010591`](https://github.com/hanxi/cups-web/commit/e010591331cd8353c2ddd74c837d1ee9454a1a76))

## [v0.1.8](https://github.com/hanxi/cups-web/releases/tag/v0.1.8)

2026-06-11

Fixed Docker builds by adding the missing cropperjs lockfile entries.

[Compare versions · v0.1.7…v0.1.8](https://github.com/hanxi/cups-web/compare/v0.1.7...v0.1.8)

### Fixes

- fix: 同步 package-lock.json，补充 cropperjs 依赖修复 Docker 构建 ([`1b5ae10`](https://github.com/hanxi/cups-web/commit/1b5ae10bbeaac8926e47045bcfa4734e1b4ad030))

## [v0.1.7](https://github.com/hanxi/cups-web/releases/tag/v0.1.7)

2026-06-11

Added standard, invoice, and ID card printing modes and fixed garbled Chinese text in Chrome PDF previews with system font fallback.

[Compare versions · v0.1.6…v0.1.7](https://github.com/hanxi/cups-web/compare/v0.1.6...v0.1.7)

### Features

- feat: 支持打印模式切换（标准/发票/身份证）(Issue #65) ([`f731b2e`](https://github.com/hanxi/cups-web/commit/f731b2eb87aa4c791d5215aac535aa41f884a53f))

### Fixes

- fix: PDF 预览启用系统字体回退，修复 Chrome 中文乱码 (Close #66) ([`4088cc0`](https://github.com/hanxi/cups-web/commit/4088cc0df87952a29becd52b891c4d636552b370))

## [v0.1.6](https://github.com/hanxi/cups-web/releases/tag/v0.1.6)

2026-06-09

Added mixed-file batch printing and reverse even-page order, raised the upload limit from 64 MB to 512 MB, and added manual history cleanup. Improved printer status timing and persistence of the advanced-options panel.

[Compare versions · v0.1.5…v0.1.6](https://github.com/hanxi/cups-web/compare/v0.1.5...v0.1.6)

### Features

- feat: 支持手动双面打印偶数页倒序 (Issue #56) ([`6c261d7`](https://github.com/hanxi/cups-web/commit/6c261d74a5342bbcd24341a3e0e528bac3826fb9))
- feat: 实现多个 issue 修复和功能增强 ([`94b6583`](https://github.com/hanxi/cups-web/commit/94b6583a27e188e6abea3854bccab7ab4640b4bd))

### Fixes

- fix: 页面子集选项去掉多余的"仅"字 ([`6aa246e`](https://github.com/hanxi/cups-web/commit/6aa246e960b6eaad90f48634ce1ac2e7bf0adce2))

## [v0.1.5](https://github.com/hanxi/cups-web/releases/tag/v0.1.5)

2026-05-20

Added firmware loading at container startup for the HP LaserJet 1020.

[Compare versions · v0.1.4…v0.1.5](https://github.com/hanxi/cups-web/compare/v0.1.4...v0.1.5)

### Fixes

- fix: 尝试修复问题 #48 ([`538f5e8`](https://github.com/hanxi/cups-web/commit/538f5e86345a62fd6ba31efc8427fcce2f97ebad))

## [v0.1.4](https://github.com/hanxi/cups-web/releases/tag/v0.1.4)

2026-05-19

Fixed CI and build workflows.

[Compare versions · v0.1.3…v0.1.4](https://github.com/hanxi/cups-web/compare/v0.1.3...v0.1.4)

### Fixes

- fix: CI ([`d09ce17`](https://github.com/hanxi/cups-web/commit/d09ce17432aad97e5ef39bf804b3a193deb80b83))
- fix: CI ([`e2f03bf`](https://github.com/hanxi/cups-web/commit/e2f03bff77ab1fe162eb4f08c93289d91b704613))
- fix: CI ([`3e7880c`](https://github.com/hanxi/cups-web/commit/3e7880cf46fcb5c53cd83585ecbb0aa8eeba5e89))
- fix: CI ([`3cead32`](https://github.com/hanxi/cups-web/commit/3cead321fdca3770c449b48e9c88984ba6cff115))

## [v0.1.3](https://github.com/hanxi/cups-web/releases/tag/v0.1.3)

2026-05-19

Fixed binary startup on some devices, upload limits when combining large images, and unavailable A4 paper on HP 1020 via AirPrint. Added the full Epson ESC/P-R 2 driver.

[Compare versions · v0.1.2…v0.1.3](https://github.com/hanxi/cups-web/compare/v0.1.2...v0.1.3)

### Fixes

- fix: 部分设备二进制安装报错 #49 ([`0f1fd39`](https://github.com/hanxi/cups-web/commit/0f1fd39bf7e2019212f76cdc2b28a7afb12e888b))
- fix: 不自动gs处理pdf #47 ([`8a84c6f`](https://github.com/hanxi/cups-web/commit/8a84c6f2b3e7b5fc5ce397f7df08ac0bc9e3189a))
- fix: 苹果 AirPrint 选不到 A4 纸（HP1020 默认纸张 Letter→A4） #48 ([`3c2ba42`](https://github.com/hanxi/cups-web/commit/3c2ba420adcd382f431a9f3a3f0f5fd242d48149))
- fix: 多张大图合并成PDF时报错：服务端转换失败：Request Entity Too Large #42 ([`8021506`](https://github.com/hanxi/cups-web/commit/80215064c09a3aad826d47f556cc99d309faa89a))

### Other changes

- Epson ESC/P-R 2 完整驱动 #30 ([`3d21045`](https://github.com/hanxi/cups-web/commit/3d21045271f910a6811e076500b8982ddcf63dc7))

## [v0.1.2](https://github.com/hanxi/cups-web/releases/tag/v0.1.2)

2026-05-12

Added drivers for the Sharp MX-C2622R, HP LaserJet 1020/1020 Plus, and Canon LBP2900. Fixed print-history downloads and Canon driver installation.

[Compare versions · v0.1.1…v0.1.2](https://github.com/hanxi/cups-web/compare/v0.1.1...v0.1.2)

### Features

- feat: 夏普Sharp-MX-C2622R驱动 #39 ([`a39d17c`](https://github.com/hanxi/cups-web/commit/a39d17c8aeecf6046367f2b04dacfd511556b4c8))
- feat: HP1020/HP1020PLUS驱动支持 #40 ([`975d531`](https://github.com/hanxi/cups-web/commit/975d531c78337062f2735b0eba9ffd4fc67e6236))
- feat: 新增佳能LBP2900驱动 #43 ([`0f90f52`](https://github.com/hanxi/cups-web/commit/0f90f52187a077c889563287080fdab04633183b))

### Fixes

- fix: 修复下载历史文件失败问题 #44 ([`f53c832`](https://github.com/hanxi/cups-web/commit/f53c83239e888a26404f2b013ae1fc4205c263b5))
- fix: 驱动安装失败问题 #34 ([`d90e280`](https://github.com/hanxi/cups-web/commit/d90e280c9da8ce6f09a7e2ad2da139d8980f0bc8))

### Other changes

- Update README.md ([`a7a8776`](https://github.com/hanxi/cups-web/commit/a7a877664b0527bef963b8b7700991a0773a0407))

## [v0.1.1](https://github.com/hanxi/cups-web/releases/tag/v0.1.1)

2026-05-06

Added drivers for the Konica Minolta bizhub 3000MF and Canon UFR II/UFR II LT.

[Compare versions · v0.1.0…v0.1.1](https://github.com/hanxi/cups-web/compare/v0.1.0...v0.1.1)

### Features

- feat: 新增 柯尼卡美能达 bizhub 3000MF 驱动 close #35 ([`f124ab1`](https://github.com/hanxi/cups-web/commit/f124ab129dc1270eab990ed1199c723064c07699))
- feat: 新增 柯尼卡美能达 bizhub 3000MF 驱动 close #35 ([`710a119`](https://github.com/hanxi/cups-web/commit/710a1196d0fd17fe1911910ec3115e55f91e8e6f))

### Other changes

- CI ([`1bd5414`](https://github.com/hanxi/cups-web/commit/1bd5414820f338fd7637144aa0d27d233245f7d8))
- doc ([`8613cd9`](https://github.com/hanxi/cups-web/commit/8613cd98d94aa66f9eb036a38ba1100da9d52074))
- 新增佳能 UFR II/UFRII LT的驱动 close #34 ([`4fc2fe5`](https://github.com/hanxi/cups-web/commit/4fc2fe5620cc7d42b17787d3b5d0aa28aab9315b))

## [v0.1.0](https://github.com/hanxi/cups-web/releases/tag/v0.1.0)

2026-05-06

Fixed Epson ESC/P-R 2 builds on Debian trixie with GCC 15 and added a driver download mirror.

[Compare versions · v0.0.22…v0.1.0](https://github.com/hanxi/cups-web/compare/v0.0.22...v0.1.0)

### Fixes

- fix: resolve escpr2 gcc C23 compilation errors by wrapping compiler with -std=gnu17 ([`a3658df`](https://github.com/hanxi/cups-web/commit/a3658df3342261631acfe823f2bbb984e910b212))
- fix: 将 CFLAGS/CXXFLAGS 直接传入 configure 参数，修复 GCC 15 C23 严格模式编译错误 ([`80b3468`](https://github.com/hanxi/cups-web/commit/80b34687767a49d2c9ca5eee759a1b96d4ea3a14))
- fix: 修复 ESC/P-R 2 驱动在 gcc 15/Debian trixie 下的 C23 编译错误 ([`4eba168`](https://github.com/hanxi/cups-web/commit/4eba1682694a999d623a7aab686d40fa0804eafa))
- fix: CI ([`a2758a2`](https://github.com/hanxi/cups-web/commit/a2758a2ff15e9be37e4616a75e7605f739ec57cd))

### Maintenance

- ci: add escpr2 mirror release URL and prefer mirror in cups/Dockerfile; enforce gnu17 when building escpr2 ([`b4815b0`](https://github.com/hanxi/cups-web/commit/b4815b08dbbe0f25f45fb9769ed75665a42de13a))

### Other changes

- CI ([`9c0ec60`](https://github.com/hanxi/cups-web/commit/9c0ec60cafc699fd3734e6bb91ca54cd642e3a21))
- CI ([`7d4bb04`](https://github.com/hanxi/cups-web/commit/7d4bb0488e05ced5c313fb417e981d7644d7e117))
- CI ([`6b1ef00`](https://github.com/hanxi/cups-web/commit/6b1ef00dd804f139754646382ef5fd827696ec33))
- CI ([`18300cf`](https://github.com/hanxi/cups-web/commit/18300cf7790244abc3aa3c9586aec69c3b634f47))

## [v0.0.22](https://github.com/hanxi/cups-web/releases/tag/v0.0.22)

2026-05-05

Added support for IPP Everywhere printers such as the Brother DCP-T425W.

[Compare versions · v0.0.21…v0.0.22](https://github.com/hanxi/cups-web/compare/v0.0.21...v0.0.22)

### Features

- feat(cups): 支持 Brother DCP-T425W 等 IPP Everywhere 机型 (#32) ([`617ef94`](https://github.com/hanxi/cups-web/commit/617ef944d1d475e909677326d7e18ee2eae63f19))

### Other changes

- CI ([`de0d2bb`](https://github.com/hanxi/cups-web/commit/de0d2bb55d0cf1e2a2f40ca2505d506f4863b702))

## [v0.0.21](https://github.com/hanxi/cups-web/releases/tag/v0.0.21)

2026-05-04

Improved Chinese font handling and expanded Epson driver support.

[Compare versions · v0.0.20…v0.0.21](https://github.com/hanxi/cups-web/compare/v0.0.20...v0.0.21)

### Features

- feat: 优化中文字体问题 ([`2d4e6a2`](https://github.com/hanxi/cups-web/commit/2d4e6a2f754789e62940bea5cf3926cdc965cc21))
- feat: 新增驱动 #30 ([`70ec37c`](https://github.com/hanxi/cups-web/commit/70ec37c90a15e122c7f5bf0a9de087d21f55902f))

### Fixes

- fix: 中文乱码问题 ([`f152d3c`](https://github.com/hanxi/cups-web/commit/f152d3c6f27a41a01593e7ebd19df9e75de72806))
- fix: 中文乱码问题 ([`6dd1e78`](https://github.com/hanxi/cups-web/commit/6dd1e783f2f82f812028b480031b1b1174eccea9))
- fix: 中文乱码问题 ([`22aa866`](https://github.com/hanxi/cups-web/commit/22aa8660f665efc07cf2676483b817b29b0ef45a))
- fix: 中文乱码问题 ([`5332ce6`](https://github.com/hanxi/cups-web/commit/5332ce6c2c566b52f61150805fad9a9e55bd3697))
- fix: 中文乱码问题 ([`99d4103`](https://github.com/hanxi/cups-web/commit/99d4103df8ad353928b83b9dd1a1b8edd5e6269e))
- fix: 优化字体显示 #24 ([`8d991ff`](https://github.com/hanxi/cups-web/commit/8d991ffc476c1756940e9a9f456e76eaf7302ad2))
- fix: 优化字体显示 #24 ([`7679215`](https://github.com/hanxi/cups-web/commit/767921573e857db98c1a87e2d5bc7f4661531fdb))
- fix: 尝试修复中文字体问题 ([`a2398d6`](https://github.com/hanxi/cups-web/commit/a2398d61dbf565e5b3aab899241336f487ff6ee5))

### Other changes

- CI ([`ee1c52a`](https://github.com/hanxi/cups-web/commit/ee1c52aeb8620708a93f2b1cb78bbe790627b985))
- CI ([`3708fb7`](https://github.com/hanxi/cups-web/commit/3708fb76f4b9fdb775c17284a0b359e02fdef801))

## [v0.0.20](https://github.com/hanxi/cups-web/releases/tag/v0.0.20)

2026-05-03

Added odd-only and even-only printing.

[Compare versions · v0.0.19…v0.0.20](https://github.com/hanxi/cups-web/compare/v0.0.19...v0.0.20)

### Features

- feat: 支持奇数偶数页打印 close #27 ([`089734f`](https://github.com/hanxi/cups-web/commit/089734f32d461074d38479d918d342fa3f8d4cc5))

### Other changes

- doc ([`f1280bd`](https://github.com/hanxi/cups-web/commit/f1280bd59182aaf110e54695255f3ebd5077ab1f))

## [v0.0.19](https://github.com/hanxi/cups-web/releases/tag/v0.0.19)

2026-04-30

Added a version display, more build platforms, and the Epson ESC/P-R driver. Updated PDF processing and Docker builds.

[Compare versions · v0.0.18…v0.0.19](https://github.com/hanxi/cups-web/compare/v0.0.18...v0.0.19)

### Features

- feat: 新增版本号显示 close #26 ([`4baf836`](https://github.com/hanxi/cups-web/commit/4baf83654aba733f153346c3d33e48596dec917c))
- feat: 支持更多平台 ([`5a6f0a9`](https://github.com/hanxi/cups-web/commit/5a6f0a9a981467fc20470f4560d40e36484f474c))

### Fixes

- fix: close #25 ([`1bd2380`](https://github.com/hanxi/cups-web/commit/1bd2380d9b12287c24ad72fe521d557f6c017732))
- fix: docker编译问题 ([`b8c6e4d`](https://github.com/hanxi/cups-web/commit/b8c6e4d366dc9174970a319d47afa7a08892ac45))

### Other changes

- CI ([`20cba7b`](https://github.com/hanxi/cups-web/commit/20cba7b68e8919de61a3b450f77b64f145ef205d))
- CI ([`14ade54`](https://github.com/hanxi/cups-web/commit/14ade54df1501a8b9d8e84f674cb179c9f422b44))
- CI ([`a37974c`](https://github.com/hanxi/cups-web/commit/a37974c5d979d1c18a57b2e5cd0ec14d56820e8a))
- Update lenientArgs for PDF processing settings ([`ed0a852`](https://github.com/hanxi/cups-web/commit/ed0a852c35e68e767bbc69cbee06bdd21baaf9d2))

## [v0.0.18](https://github.com/hanxi/cups-web/releases/tag/v0.0.18)

2026-04-30

Further improved compatibility with unusual PDF formats.

[Compare versions · v0.0.17…v0.0.18](https://github.com/hanxi/cups-web/compare/v0.0.17...v0.0.18)

### Fixes

- fix: 尝试兼容特殊 PDF 格式 see #24 ([`90acbd0`](https://github.com/hanxi/cups-web/commit/90acbd0f7a35369f588bb15937d1a5464f90c75f))

## [v0.0.17](https://github.com/hanxi/cups-web/releases/tag/v0.0.17)

2026-04-30

Improved compatibility with unusual PDFs and conversion of large images to PDF.

[Compare versions · v0.0.16…v0.0.17](https://github.com/hanxi/cups-web/compare/v0.0.16...v0.0.17)

### Fixes

- fix: 尝试兼容部分 PDF 格式 see #24 , 优化大图片转 PDF 问题 see #22 ([`93a3f29`](https://github.com/hanxi/cups-web/commit/93a3f29a47af8b7ac48e4b37c7d740ac777e3859))
- fix: 兼容部分 PDF 格式 #24 ([`bc9ac98`](https://github.com/hanxi/cups-web/commit/bc9ac982a5d8e18b54f8b44239e9f369affa3869))

## [v0.0.16](https://github.com/hanxi/cups-web/releases/tag/v0.0.16)

2026-04-29

Moved file conversion to the server so browsers that could not convert files to PDF can preview them.

[Compare versions · v0.0.15…v0.0.16](https://github.com/hanxi/cups-web/compare/v0.0.15...v0.0.16)

### Fixes

- fix: 改为使用后端转换格式，彻底解决部分浏览器无法转pdf的问题 close #22 ([`c747364`](https://github.com/hanxi/cups-web/commit/c74736463a258e723ae47101e6818dfbf8cb7aad))

### Other changes

- doc ([`59bae23`](https://github.com/hanxi/cups-web/commit/59bae2379544614c4f99b09402dfe8d5a85a02fc))

## [v0.0.15](https://github.com/hanxi/cups-web/releases/tag/v0.0.15)

2026-04-29

Added a sponsorship entry and updated the project documentation.

[Compare versions · v0.0.14…v0.0.15](https://github.com/hanxi/cups-web/compare/v0.0.14...v0.0.15)

### Other changes

- sponsor ([`f32a37b`](https://github.com/hanxi/cups-web/commit/f32a37b0c6c4f8add9ee9465e8c12472c45d30bd))
- doc ([`f5b572b`](https://github.com/hanxi/cups-web/commit/f5b572ba645018bcbea9e85edc4571623504875e))
- doc ([`e2be29c`](https://github.com/hanxi/cups-web/commit/e2be29ca124962426597d3bf8a220611cf310a10))

## [v0.0.14](https://github.com/hanxi/cups-web/releases/tag/v0.0.14)

2026-04-28

Refined the layout and fixed the preview page-number controls on mobile.

[Compare versions · v0.0.13…v0.0.14](https://github.com/hanxi/cups-web/compare/v0.0.13...v0.0.14)

### Features

- feat: 继续优化布局 ([`5518bcf`](https://github.com/hanxi/cups-web/commit/5518bcf00b5aad870dffb3b711743acbdaac4bb4))

### Fixes

- fix: 移动端预览页码布局问题 ([`1533f9d`](https://github.com/hanxi/cups-web/commit/1533f9d1f4c6587d6b187388a01fcdb1bb5e9cea))

## [v0.0.13](https://github.com/hanxi/cups-web/releases/tag/v0.0.13)

2026-04-28

Fixed previewing PDFs converted from images on mobile and refined the layout.

[Compare versions · v0.0.12…v0.0.13](https://github.com/hanxi/cups-web/compare/v0.0.12...v0.0.13)

### Features

- feat: 优化布局 see #21 ([`bfe978a`](https://github.com/hanxi/cups-web/commit/bfe978a2d377627c3f8be5d7360f2495b886f2f8))

### Fixes

- fix: 修复手机上图片转pdf无法预览问题 close #22 ([`7ec2f43`](https://github.com/hanxi/cups-web/commit/7ec2f4354758bd1e927f5fcc6331b886b9959b98))

## [v0.0.12](https://github.com/hanxi/cups-web/releases/tag/v0.0.12)

2026-04-26

Fixed web print jobs being counted as one extra page in CUPS.

[Compare versions · v0.0.11…v0.0.12](https://github.com/hanxi/cups-web/compare/v0.0.11...v0.0.12)

### Fixes

- fix: 通过网页打印，cups后台页码会+1 close #20 ([`819ae20`](https://github.com/hanxi/cups-web/commit/819ae20c4d7155f5dedf721db6e1c5500f9c85d8))

## [v0.0.11](https://github.com/hanxi/cups-web/releases/tag/v0.0.11)

2026-04-26

Added multi-image selection for printing and fixed excessive page length and portrait previews on mobile.

[Compare versions · v0.0.10…v0.0.11](https://github.com/hanxi/cups-web/compare/v0.0.10...v0.0.11)

### Features

- feat: 支持选择多个图片打印 close #18 ([`83d55b3`](https://github.com/hanxi/cups-web/commit/83d55b3598ba6778638f43a1d0ef4e71eed2d48d))

### Fixes

- fix: 移动端页面首页太长 close #17 ([`d65a82f`](https://github.com/hanxi/cups-web/commit/d65a82fec9d88eb7c02a5b56509ad12d34e5e0ab))
- fix: 修复移动端竖向预览问题 close #13 ([`5483aae`](https://github.com/hanxi/cups-web/commit/5483aae95ca0fa67fc5e8b9b3030c1e112cf89e1))

## [v0.0.10](https://github.com/hanxi/cups-web/releases/tag/v0.0.10)

2026-04-25

Improved the mobile layout.

[Compare versions · v0.0.9…v0.0.10](https://github.com/hanxi/cups-web/compare/v0.0.9...v0.0.10)

### Features

- feat: 优化移动端布局 ([`ac0656b`](https://github.com/hanxi/cups-web/commit/ac0656bcbaafc3653c21bb75c974eeb008c01c86))

## [v0.0.9](https://github.com/hanxi/cups-web/releases/tag/v0.0.9)

2026-04-24

Updated the Go toolchain and refined the page layout.

[Compare versions · v0.0.8…v0.0.9](https://github.com/hanxi/cups-web/compare/v0.0.8...v0.0.9)

### Features

- feat: 优化布局 ([`0ec6e7a`](https://github.com/hanxi/cups-web/commit/0ec6e7ac9a2603571aaa07b270a5e4cac34714f7))

### Other changes

- update go ([`dce9b8c`](https://github.com/hanxi/cups-web/commit/dce9b8c67de1e05160a0babcd5c9c11f1491cb77))

## [v0.0.8](https://github.com/hanxi/cups-web/releases/tag/v0.0.8)

2026-04-17

Fixed a PDF preview issue.

[Compare versions · v0.0.7…v0.0.8](https://github.com/hanxi/cups-web/compare/v0.0.7...v0.0.8)

### Fixes

- fix: pdf预览问题修复 ([`f066dcd`](https://github.com/hanxi/cups-web/commit/f066dcde82a99b32e59bdb487ddfe10000fa5ec7))

## [v0.0.7](https://github.com/hanxi/cups-web/releases/tag/v0.0.7)

2026-04-17

Fixed landscape printing and related print issues.

[Compare versions · v0.0.6…v0.0.7](https://github.com/hanxi/cups-web/compare/v0.0.6...v0.0.7)

### Fixes

- fix: 修复横向打印问题 close #14 ([`949fcf0`](https://github.com/hanxi/cups-web/commit/949fcf0ce6c713cf9bccfbef4a64a8010b23231a))
- fix: 修复打印问题 ([`cf6360f`](https://github.com/hanxi/cups-web/commit/cf6360ff8ffa3c66388d518ac9487300f1fa562b))

### Other changes

- update ([`567ca38`](https://github.com/hanxi/cups-web/commit/567ca38d58efe134fb4255dbb229e056b59f6c7e))

## [v0.0.6](https://github.com/hanxi/cups-web/releases/tag/v0.0.6)

2026-04-17

Fixed a print submission failure.

[Compare versions · v0.0.5…v0.0.6](https://github.com/hanxi/cups-web/compare/v0.0.5...v0.0.6)

### Fixes

- fix: 打印不了的问题 ([`bef56d9`](https://github.com/hanxi/cups-web/commit/bef56d95435eb10c499b1334cd94e79da98ea2eb))

## [v0.0.5](https://github.com/hanxi/cups-web/releases/tag/v0.0.5)

2026-04-17

Upgraded the Go base image used in Docker builds to 1.25.

[Compare versions · v0.0.4…v0.0.5](https://github.com/hanxi/cups-web/compare/v0.0.4...v0.0.5)

### Other changes

- Upgrade Go base image from 1.24 to 1.25 ([`e180717`](https://github.com/hanxi/cups-web/commit/e180717306c44181b167cde77e1135ba49d68b0d))

## [v0.0.4](https://github.com/hanxi/cups-web/releases/tag/v0.0.4)

2026-04-16

Added OFD printing and live previews of paper orientation and content layout. Fixed missing error text on failed sign-ins.

[Compare versions · v0.0.3…v0.0.4](https://github.com/hanxi/cups-web/compare/v0.0.3...v0.0.4)

### Features

- feat: 预览增加纸张和打印内容纵向横向的实时预览图 close #12 ([`d4f69aa`](https://github.com/hanxi/cups-web/commit/d4f69aab39201ed0f399a877404c0bd0c1f79b30))

### Fixes

- fix: 登陆页面密码或者账号错误提示没有只有个红框 close #13 ([`e303099`](https://github.com/hanxi/cups-web/commit/e303099413e9e4d5d5818e1a209594c112f8e1f2))

### Other changes

- 支持OFD文件打印 #15 ([`1d0c0a3`](https://github.com/hanxi/cups-web/commit/1d0c0a3e0e68a44b43d6c4ac45e0433a874eb34b))

## [v0.0.3](https://github.com/hanxi/cups-web/releases/tag/v0.0.3)

2026-04-15

Follow-up fix for editing user passwords.

[Compare versions · v0.0.2…v0.0.3](https://github.com/hanxi/cups-web/compare/v0.0.2...v0.0.3)

### Other changes

- 修复编辑密码问题 ([`aff69b4`](https://github.com/hanxi/cups-web/commit/aff69b4f2355cdb6a4113f9032f1fd81ce41d2e3))
- update ([`10cf96b`](https://github.com/hanxi/cups-web/commit/10cf96b982eb2060fd58d20108db04dd5b6b46e4))

## [v0.0.2](https://github.com/hanxi/cups-web/releases/tag/v0.0.2)

2026-04-15

Fixed the admin password change flow.

[Compare versions · v0.0.1…v0.0.2](https://github.com/hanxi/cups-web/compare/v0.0.1...v0.0.2)

### Fixes

- fix: 修改管理员密码 ([`d357e3c`](https://github.com/hanxi/cups-web/commit/d357e3c29308b3ff3be324901d5a1c352616cdb3))

## [v0.0.1](https://github.com/hanxi/cups-web/releases/tag/v0.0.1)

2026-04-15

The first stable version provides browser-based printing, an admin console, and print history. It converts images and text to PDF and supports A5 paper, monochrome and color output, and duplex printing.

### Features

- feat: 新增黑白彩色打印，双面打印 #3 ([`a6a1b98`](https://github.com/hanxi/cups-web/commit/a6a1b98cd0acda927956fca494bbabb194b70e05))

### Fixes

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

### Other changes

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
