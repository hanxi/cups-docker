# 通过 API 使用打印预置

简体中文 · [English](en/print-preset-api.md)

`POST /api/print` 接受可选的 multipart 字段 `preset_name`。可以在网页「打印设置 → 预置」中保存参数，再让脚本用同一个账号的 API 密钥提交打印。浏览器会话同样支持，提交时沿用 `X-CSRF-Token` 规则。预置按账号查找，名称区分大小写并去掉首尾空白，访客账号无法使用。 [Issue #141](https://github.com/hanxi/cups-web/issues/141)

完整版的 `preprocess` 和 `preprocess_timeout` 仅作用于当前请求，不写入预置。Web Lite 只接收成品 PDF，传入 `preprocess=true` 会返回 HTTP 422。详见[上传预处理](upload-preprocess.md)。

## 查找或创建预置

将 `CUPS_WEB_URL` 设为 CUPS Web 实例的根地址，`CUPS_WEB_API_KEY` 设为在「密钥」页面为该账号创建的密钥。第一个请求返回当前账号的预置，包含 `name` 和 `settings`。第二个请求返回可用于 `printer` 和 `printerUri` 的打印机 `uri`。

```bash
CUPS_WEB_URL='https://print.example.com'

curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  "$CUPS_WEB_URL/api/print-presets"

curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  "$CUPS_WEB_URL/api/printers"
```

也可以通过 API 创建预置。把示例中的打印机 URI 替换成上一步返回的值。同一账号中已有同名预置时，创建请求返回 `409`。

```bash
curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  -H 'Content-Type: application/json' \
  --data '{"name":"A4 双面","settings":{"printerUri":"http://cups:631/printers/Office","paperSize":"A4","duplex":"two-sided-long-edge","isColor":false}}' \
  "$CUPS_WEB_URL/api/print-presets"
```

## 提交打印

### 使用预置里的打印机和参数

上传一个文件并指定预置名。打印机取自预置的 `settings.printerUri`。

```bash
curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  --form-string 'preset_name=A4 双面' \
  -F 'file=@report.pdf' \
  "$CUPS_WEB_URL/api/print"
```

### 临时覆盖份数、单双面和水印

这次作业打印两份单面的第 1 至 3 页，清除预置水印。预置保存的值可在后续请求中继续使用。

```bash
curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  --form-string 'preset_name=A4 双面' \
  -F 'file=@report.pdf' \
  -F 'copies=2' -F 'sides=one-sided' \
  -F 'watermark_text=' -F 'page_range=1-3' \
  "$CUPS_WEB_URL/api/print"
```

### 选择另一台打印机

显式指定 `printer`，并按需传入目标队列支持的纸盒。没有保存打印机的旧预置也可以用这个方式调用。

```bash
curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  --form-string 'preset_name=A4 双面' \
  -F 'file=@report.pdf' \
  -F 'printer=http://cups:631/printers/Backup' \
  -F 'media_source=tray-2' \
  "$CUPS_WEB_URL/api/print"
```

### 合并打印多张照片

先在同一个账号中保存名为「照片」的预置。重复提交 `files` 字段可上传多张照片。这个请求每页排两张，并覆盖预置的图片压缩设置。

```bash
curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  --form-string 'preset_name=照片' \
  -F 'files=@photo-1.jpg' -F 'files=@photo-2.jpg' \
  -F 'per_page=2' -F 'compress_images=true' \
  "$CUPS_WEB_URL/api/print"
```

### 启用上传预处理

管理员先配好脚本，请求带 `preprocess=true` 才启用；`preprocess_timeout` 只能在上限内缩短预算。响应里的 `preprocessStatus` 说明结果（超时也返回 200，打印已经成功）。

```bash
curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  --form-string 'preset_name=A4 双面' \
  -F 'file=@report.pdf' \
  -F 'preprocess=true' -F 'preprocess_timeout=45' \
  "$CUPS_WEB_URL/api/print"
```

## 参数优先级

1. **请求显式传入的字段**优先。`color=false` 可以关闭彩色，`watermark_text=` 可以清除水印，`page_set=all` 可以恢复整套页面打印。`sides` 与旧字段 `duplex` 都能覆盖预置的单双面，两者同时出现时沿用 `sides` 优先规则。
2. **预置中的有效设置**按下表填补请求省略的字段。`page_range`、`per_page` 和 `rotations` 由本次请求指定。
3. **网页预置默认值**填补旧预置缺失或无效的通用设置，如 A4、彩色、单面、一份和自动缩放。未提交 `preset_name` 的调用继续使用原有打印表单规则。字体替换还遵循系统设置，`allow_font_fallback=false` 表示本次请求未单独允许替换。

`preprocess` 和 `preprocess_timeout` 不算预置字段，不走上面的三级回退：只按本次请求取值，默认不处理、默认 30 秒预算；请求预算还会被 `upload_preprocess_timeout_sec` 夹住（只能缩短，抬不到设置键之上）。

服务端按保存的打印机 URI 关联预置的纸盒和驱动选项。显式传入不同的 URI 时，纸盒默认由目标队列选择，保存的驱动选项也会被清除。同一队列上显式传入 `paper_size` 或 `paper_type` 时，只覆盖继承的对应驱动选项。显式提交 `driver_options` 会整组替换，传 `{}` 可清空继承的驱动选项。选项值可通过 `GET /api/printer-options?uri=<队列 URI>` 查询。

| 预置 `settings` 字段 | 打印表单字段 |
| --- | --- |
| `printerUri`、`driverOptions` | `printer`、`driver_options` |
| `isColor`、`duplex`、`copies`、`orientation` | `color`、`sides`、`copies`、`orientation` |
| `paperSize`、`paperType`、`mediaSource` | `paper_size`、`paper_type`、`media_source` |
| `printScaling`、`scalePercent` | `print_scaling`，自定义缩放用数值百分比，如 `125` |
| `pageSet`、`mirror` | `page_set`、`mirror` |
| `invert`、`compressImages`、`photoDateWatermark` | `invert`、`compress_images`、`photo_date_watermark` |
| `watermarkText`、`allowFontFallback` | `watermark_text`、`allow_font_fallback` |
| `numberUp`、`numberUpLayout`、`pageBorder` | `number_up`、`number_up_layout`、`page_border` |

方向默认是 `auto`。每页一张照片时，页面方向跟随旋转后的照片尺寸；每页多张时使用纵向网格。用 `orientation=portrait` 或 `orientation=landscape` 可覆盖预置的方向。

## 响应与排查

成功仍返回普通打印响应，包含 `ok`、`jobId`、`pages`、`sides`、`isDuplex`、`isColor` 和 `copies`。启用打印历史时，记录本次实际使用的打印参数。

本次带 `preprocess=true` 时，响应还多一个 `preprocessStatus`（`ok` / `failed` / `timeout` / `disabled`；`unchanged` 是第一版预留、不会出现）。脚本超时不会让打印失败，状态 `timeout` 时仍返回 200。

| 状态 | 排查 |
| --- | --- |
| `400` | 检查预置名称是否为空或超过 64 字符。若预置未保存打印机，请传 `printer`。若驱动选项校验失败，请检查当前队列支持的选项。 |
| `401` | 检查 API 密钥或浏览器会话。 |
| `403` | 访客不能使用预置。浏览器请求也需通过常规 CSRF 校验。 |
| `404` | 当前账号没有该名称的预置。用同一个密钥调用 `GET /api/print-presets` 核对名称。 |
| `500` | 检查响应中的错误信息。若存量预置引用的打印队列已失效，可更新预置或显式选择可用的 `printer`。 |
| `preprocessStatus=timeout` / `failed` / `disabled` | 打印已成功，只是这次没处理文件：可以加大 `preprocess_timeout`（先确认设置键上限）、改走 `/api/convert` 预处理拿回字节缓存后再打，或接受原件。详见 [上传预处理](upload-preprocess.md)。 |

## `/api/print` 表单字段

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `file` | file | 待打印文件 |
| `files` | file，可重复 | 上传 1–100 张照片，与 `file` 二选一 |
| `preset_name` | string | 可选，按名称套用当前账号的打印预置，见[参数优先级](#参数优先级) |
| `printer` | string | 打印机 URI，可从预置的 `printerUri` 取得 |
| `sides` | `one-sided` / `two-sided-long-edge` / `two-sided-short-edge` | 单面 / 长边 / 短边，优先于 `duplex` |
| `duplex` | `"true"` / `"false"` | 兼容旧客户端：缺少 `sides` 时，true 为长边双面 |
| `color` | `"true"` / `"false"` | 彩色 |
| `copies` | int | 份数 |
| `orientation` | `auto` / `portrait` / `landscape` | 方向。默认 `auto`，省略 IPP 的 `orientation-requested` |
| `paper_size` | `A4` / `A3` / `5inch`…`10inch` | 纸张尺寸 |
| `driver_options` | JSON string | `pageSize` / `mediaType` / `quality`，从 `/api/printer-options` 选取，服务端校验并保存快照；覆盖对应传统参数 |
| `paper_type` | `plain` / `photo` / … / `auto` | 纸张类型 |
| `media_source` | string | 进纸盒（`auto` 不发送） |
| `print_scaling` | `auto` / `auto-fit` / `fit` / `fill` / `none` / 纯数字 `10`–`400` | 缩放；纯数字＝自定义百分比 |
| `page_range` | string | 页码范围 |
| `page_set` | `all` / `odd` / `even` / `even-reverse` | 页面子集（`all` 不发送） |
| `mirror` | `"true"` / `"false"` | 镜像 |
| `invert` | `"true"` / `"false"` | 照片反色 |
| `compress_images` | `"true"` / `"false"` | 图片压缩，默认关闭；每张图片编码大小不超过 800,000 字节，仅图片转换生效 |
| `photo_date_watermark` | `"true"` / `"false"` | 照片日期水印 |
| `watermark_text` | string | 文字水印，空串清除继承的水印 |
| `allow_font_fallback` | `"true"` / `"false"` | 是否为本次请求允许字体替换，系统设置也可全局允许 |
| `per_page` | `1` / `2` / `4` / `6` / `9` | 每页照片张数，默认 1 |
| `rotations` | 逗号分隔的 `0` / `90` / `180` / `270` | 与照片一一对应的旋转角度，默认全为 0 |
| `name` | string | 合并多张照片时使用的 PDF 文件名 |
| `number_up` | `1` / `2` / `4` / `6` / `9` / `16` | N-up（`1` 不发送） |
| `number_up_layout` | `lrtb` / `rltb` / `tblr` / `tbrl` | N-up 排布 |
| `page_border` | `single` / `none` | N-up 边框 |

纸张、介质和质量设置见[打印机选项](printer-options.md)。
