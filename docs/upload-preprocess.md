# 上传预处理（`preprocess`）

简体中文 · [English](en/upload-preprocess.md)

`/api/print`、`/api/convert`、`/api/preview-page` 都支持一个默认关闭的上传预处理：管理员填一个可执行脚本，请求带 `preprocess=true` 才在落盘后、类型识别前跑它，原地替换文件，再照原流程打印或回传字节。脚本没填、参数没带，行为跟现在完全一样。

> 第一版只支持一个脚本，不注册多个、不按编号选、不排队跑。参数值和状态字段都留了口子，以后扩展不用改调用方式，见文末「第一版和以后」。

## 配置（管理员）

用 `GET/PUT /api/admin/settings` 读写这两个键（JSON 字段名和设置键名不一样）：

| 设置键 | PUT 字段 | 默认 | 校验 |
| --- | --- | --- | --- |
| `upload_preprocess_cmd` | `uploadPreprocessCmd` | `""` | 空串＝关闭；非空须是绝对路径、单个字段（不含空格或参数串），且保存前脚本得已存在、可执行，否则 `PUT` 返回 `400` |
| `upload_preprocess_timeout_sec` | `uploadPreprocessTimeoutSec` | `30` | 整数 1–60，越界返回 `400` |

- 脚本以 cups-web 服务进程的权限运行；能改这个设置的管理员事实上就是服务进程（一般 root），只填可信脚本。
- 两个字段用指针解析，只提交其中一个也行，没提交的保持原值；`settings` 是 KV 表，加键不用改表结构、不用动迁移。
- 没有 `enabled` 开关，清空命令就停。`GET /api/admin/settings` 回显这两个键；`/api/public-settings` 只回一个能力布尔值，不暴露路径。

> 脚本怎么写、怎么拿到文件并在原地替换，见下面「脚本怎么被调用」；用 py 先确认部署环境有 Python 和依赖的库，缺了会 fail-open（照常打印、处理不生效）。

## 请求参数

两个都是 multipart 表单字段。只有 `preprocess` 精确等于 `"true"` 才跑脚本；只传 `preprocess_timeout` 不会触发。

| 参数 | 取值 | 含义 |
| --- | --- | --- |
| `preprocess` | `"true"` / `"false"` | 只有 `"true"` 跑脚本；不传、空串、`"false"` 和任何别的值（包括以后可能出现的编号 `1`、`1,2,3`）都当本次不处理，不返回 4xx。值语法留了口子。 |
| `preprocess_timeout` | 整数秒，1–60 | 覆盖本次预算，规则见下。不传用默认预算。 |

**预算怎么算**：设置键 `upload_preprocess_timeout_sec`（默认 30、范围 1–60）既是默认预算也是本次上限——默认配置下两个都是 30 秒。请求值先夹到 `[1,60]`，再和设置键上限、调用方剩余预算（`/api/convert` 和 `/api/preview-page` 是 60 秒）取最小值；请求只能缩短预算，抬不到设置键之上。比如设置键保持默认 30，就算传 `preprocess_timeout=45`，实际还是 30 秒；先把设置键调到 45 或以上，请求才可能用到 45 秒。

`preprocess` 和 `preprocess_timeout` 跟 `duplex` / `mirror` / `allow_font_fallback` 是同一套路子，三个接口共用一套解析，第三方客户端不用学两套参数。

## 脚本怎么被调用

三个接口完全一样：

- `exec.CommandContext(ctx, cmdPath, absPath)`：变参、不走 shell，argv 恰好 1 个参数＝待处理文件的绝对路径；请求参数、请求头、查询串都不会进 argv。
- 环境变量是显式白名单，不继承服务进程完整环境（没用 `os.Environ()`），只注入四项：
  - `CUPWEB_HOOK_STAGE=post_upload`
  - `CUPWEB_HOOK_TIMEOUT_SEC=<本次预算秒数>`
  - `PATH=<服务进程的 PATH>`
  - `LANG=C.UTF-8`
- `stdin` 关掉、`stdout` 丢弃、`stderr` 收进有上限的缓冲区（最多 4096 字节；日志摘录按 rune 截到 200 字符，免得异常脚本刷屏）。
- 退出码 0 只表示脚本正常结束，不表示改了文件；非 0、命令不存在、没执行权限都只记状态、继续原流程（fail-open）。后端不按退出码分支，也不「挑文件」。
- 命中时脚本对原路径做原地原子替换（同目录临时文件 + `os.Rename`），没命中就一个字节都不动；不能改文件名/路径，不能留持久副文件。临时文件名必须唯一（`uploads/YYYYMMDD/` 是共享目录），超时被 kill 时脚本自己清临时文件。脚本必须幂等：预览和打印可能各调一次，重打和定时任务还会再调。
- 日志形如 `[upload-preprocess] path=... cmd=... status=... err=... duration=... size_before=... size_after=... stderr=...`。「是否改动」只按替换前后字节数变没变判断并写日志，不做内容比对，也不单独回传字段。

## 写自己的脚本

能直接跑的文件都行——sh、py、二进制都可以：脚本写 shebang、加执行位（`chmod +x`）。设置里填的是文件的绝对路径，不是文件夹，也不能带参数串（`PUT` 会 400）；想固定带参数或串多步，就写个 wrapper，设置仍只填 wrapper 的路径。

这里放了一个能直接用的单文件示例：[upload-preprocess-example.py](upload-preprocess-example.py)。它用 pikepdf 看「主图旁边有没有水印小图 + 留白 + /Link」，命中就把主图的原始 JPEG 不重编码地搬回原页、同目录临时文件加 `os.replace` 原子替换；认不出就一个字节不动、`exit 0`——0 只表示脚本正常结束，改没改由后端按前后字节数写日志。`chmod +x` 后把它的绝对路径填进 `upload_preprocess_cmd` 就行，不用 wrapper。后端传进来的唯一参数就是落盘文件的绝对路径。

依赖 pikepdf 由部署方自己装好，本项目不带不装，`go.mod`、`Dockerfile` 都不为它改。Docker 官方镜像默认没有 pikepdf（AIO 镜像有 python3，仅 Web 镜像连 python3 都没有），用这个示例就基于官方镜像补装 `python3-pikepdf` 并把文件放进自己的镜像。缺依赖走 fail-open：照常打印、处理不生效，状态 `failed`。照着改自己的脚本时留好这几条：绝对路径、同目录唯一临时文件加清理、`os.replace` 原子替换、幂等、`MAX_PAGES` 保护；env 白名单、stderr、退出码、30 秒预算见上一节「脚本怎么被调用」。

## 三个调用点

| 接口 | 位置 | 之后 |
| --- | --- | --- |
| `/api/print` | `saveUploadedFile` 落盘之后、`detectFileKind` 之前 | 正常识别类型、字体预检、转换并提交打印 |
| `/api/convert` | `saveTempUpload` 之后、`detectFileKind` 之前 | PDF 默认原样回传（除非 `normalize=true`） |
| `/api/preview-page` | `saveTempUpload` 之后、`fileHasPDFHeader` 之前 | gs 渲染单页 PNG |

调用失败、超时、命令缺失都继续走原流程，预处理不新增 5xx 分支。

## 结果怎么看

| 通道 | 载体 | 说明 |
| --- | --- | --- |
| `/api/print` | 响应 JSON 的 `preprocessStatus` 字段 | 只有 `preprocess=true` 且设置读取成功时才有（`omitempty`） |
| `/api/convert`、`/api/preview-page` | 响应头 `X-Preprocess-Status` | 只有触发时才有；没触发不设置 |

状态值：

| 值 | 含义 |
| --- | --- |
| `ok` | 脚本 exit 0（不代表一定改了文件） |
| `failed` | 命令不存在 / 没权限 / 非 0 退出 |
| `timeout` | 超预算被 kill |
| `disabled` | 没配命令、读配置失败、或命令行含参数串 |
| `unchanged` | 第一版预留，现在不会产生 |

超时不返回 5xx：打印已经成功，响应还是 `200` + 状态说明，免得客户端误判成打印失败。脚本耗时和是否改动只写日志，不进响应。

客户端就认明确的 `ok` 是「已处理」；响应头缺失（没触发）或出现未知状态，按「结果没确认」处理、可以重试，别当成成功。官方网页的「应用预处理」按钮就是这么做的。

## 能不能用

`GET /api/public-settings`（不用登录）返回布尔 `preprocessAvailable`：`upload_preprocess_cmd` 去空白后非空就是 `true`。响应不暴露脚本路径。客户端据此决定要不要显示「预处理」选项。以后做成多脚本时可以升级成列表，接口形状不变。

## 预览跟打印一致吗

- 带参数的 `/api/convert`（或 `/api/preview-page`）拿回处理后的字节再渲染，就是所见即所得：脚本原地改临时文件，convert 的 PDF 分支 `outPath=inPath` 原样回传，preview 用同一份文件渲染。
- 只给 `/api/print` 带 `preprocess=true` 不会改变任何预览：官方网页本地 `URL.createObjectURL` 预览服务端碰不到，预览是原件、打印是处理后的文件——服务端预处理都这样。要一致就得主动走 convert / preview 取回字节（官方「应用预处理」按钮就是这个模式）。
- `/api/print-records/{id}/file` 下到的是处理后的文件（原地替换、路径不变）。
- 「应用 GS 规范化」和「应用预处理」是两次独立转换，后点的那份会盖掉前一份的结果；两个按钮不用都点，要一起用就先规范化再去水印——规范化会重编码图像，可能破坏去水印脚本依赖的结构，所以别在去水印之后再用规范化。

## 大文件、超时怎么办

同步插槽的超时是硬边界：单次预算最多 60 秒，而 `http.Server` 的 `WriteTimeout=120s` 是全局硬顶，打印还得留时间给转换和 IPP 提交。页数特别多、处理很慢的文件，光调大超时解决不了——钩子别跑 OCR、大图重编码、联网下载这类重活，那些该走独立的异步任务模型。

客户端这么处理：先 `GET /api/public-settings` 看 `preprocessAvailable`，提交时带 `preprocess=true`（必要时 `preprocess_timeout=45`），再读状态三选一：

1. 重试：加大 `preprocess_timeout`（先确认设置键上限够），或确认脚本本身更快；
2. 改走 `/api/convert`：预处理一次拿回字节缓存起来，之后用缓存的 PDF 打印，没有「一次打印里搞定」的时间压力，可以反复重试；
3. 接受原件：`ok` 之外的状态就按原件继续打。

curl 示例（`$CUPS_WEB_URL` / `$CUPS_WEB_API_KEY` 已设好）：

```bash
# 能力发现（公开接口，无需登录）
curl -sS "$CUPS_WEB_URL/api/public-settings" | jq '.preprocessAvailable'

# 提交打印：jq 直接读结构化状态；超时也是 200，不会是 5xx
curl -sS --fail-with-body \
  -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  -F 'file=@report.pdf' -F 'preprocess=true' -F 'preprocess_timeout=45' \
  "$CUPS_WEB_URL/api/print" | jq '{ok, jobId, preprocessStatus}'

# /api/convert：加 -i 一起看状态行、响应头（含 X-Preprocess-Status）和响应体
curl -i -sS --fail-with-body \
  -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  -F 'file=@report.pdf' -F 'preprocess=true' \
  "$CUPS_WEB_URL/api/convert"

# 只想保存处理后字节：把响应头打到 stdout，响应体写文件
curl -sS --fail-with-body -D - \
  -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  -F 'file=@report.pdf' -F 'preprocess=true' \
  -o processed.pdf \
  "$CUPS_WEB_URL/api/convert"
```

异步预处理不在第一版范围（上传后先返回「处理中」、后台跑脚本、客户端轮询、完成后再打印的 `202` + `jobId` 模型，改动太大），以后可以单独提。

## 第一版和以后

> 第一版只支持一个脚本：管理设置里填一个可执行文件绝对路径，请求带 `preprocess=true` 才启用，不填或不带参数都完全不影响现有行为。参数值和响应状态都留了扩展空间，后面要加「注册多个脚本、按编号选用、按顺序执行多个」不用改现有调用方式；异步预处理（大文件后台跑完再打印）也不在这版范围内。
