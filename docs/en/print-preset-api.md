# Using print presets through the API

[简体中文](../print-preset-api.md) · English

`POST /api/print` accepts an optional multipart field called `preset_name`. Save your settings under **Print settings → Presets** in the web interface, then submit jobs with an API key from the same account. Browser sessions also work with the usual `X-CSRF-Token` requirement. Preset names are case-sensitive and leading and trailing whitespace is removed. Presets belong to individual accounts, and guest accounts cannot use them. [Issue #141](https://github.com/hanxi/cups-web/issues/141)

## Find or create a preset

Set `CUPS_WEB_URL` to your CUPS Web instance and `CUPS_WEB_API_KEY` to a key created for the account on the **API keys** page. The first request lists the account's presets, including their `name` and `settings`. The second lists printer `uri` values for use in `printer` and `printerUri`.

```bash
CUPS_WEB_URL='https://print.example.com'

curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  "$CUPS_WEB_URL/api/print-presets"

curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  "$CUPS_WEB_URL/api/printers"
```

You can also create a preset through the API. Replace the example printer URI with one returned by the printer list. If the account already has a preset with that name, creation returns `409`.

```bash
curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  -H 'Content-Type: application/json' \
  --data '{"name":"A4 双面","settings":{"printerUri":"http://cups:631/printers/Office","paperSize":"A4","duplex":"two-sided-long-edge","isColor":false}}' \
  "$CUPS_WEB_URL/api/print-presets"
```

## Submit a print job

### Use the preset's printer and settings

Upload a file and pass the preset name. The printer comes from the preset's `settings.printerUri`.

```bash
curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  --form-string 'preset_name=A4 双面' \
  -F 'file=@report.pdf' \
  "$CUPS_WEB_URL/api/print"
```

### Override copies, sides, and watermark for one job

This job prints two single-sided copies of pages 1 through 3 and clears the watermark. Subsequent requests can still use the saved preset values.

```bash
curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  --form-string 'preset_name=A4 双面' \
  -F 'file=@report.pdf' \
  -F 'copies=2' -F 'sides=one-sided' \
  -F 'watermark_text=' -F 'page_range=1-3' \
  "$CUPS_WEB_URL/api/print"
```

### Select a different printer

Pass `printer` explicitly and optionally choose a tray supported by that queue. This also works for older presets saved without a printer.

```bash
curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  --form-string 'preset_name=A4 双面' \
  -F 'file=@report.pdf' \
  -F 'printer=http://cups:631/printers/Backup' \
  -F 'media_source=tray-2' \
  "$CUPS_WEB_URL/api/print"
```

### Print multiple photos together

Save a preset named `照片` (Photos) under the same account. Repeat the `files` field to upload several photos. This request lays out two photos per page and overrides the preset's image compression setting.

```bash
curl --fail-with-body -H "Authorization: Bearer $CUPS_WEB_API_KEY" \
  --form-string 'preset_name=照片' \
  -F 'files=@photo-1.jpg' -F 'files=@photo-2.jpg' \
  -F 'per_page=2' -F 'compress_images=true' \
  "$CUPS_WEB_URL/api/print"
```

## Parameter precedence

1. **Explicit request fields** take priority. Use `color=false` to turn off color, `watermark_text=` to clear a watermark, and `page_set=all` to use all pages. Both `sides` and the legacy `duplex` field can override the preset's sides setting. If both are present, the usual `sides` precedence applies.
2. **Valid preset settings** fill fields the request omits, as shown below. Specify `page_range`, `per_page`, and `rotations` per request.
3. **The web interface's preset defaults** fill missing or invalid general settings in older presets. Examples include A4, color, single-sided, one copy, and automatic scaling. Requests that omit `preset_name` follow the existing print form rules. Font fallback also follows the global setting. Sending `allow_font_fallback=false` leaves the request-level opt-in disabled.

The server pairs the saved input tray and driver options with the saved printer URI. When you pass a different URI, the target queue selects the tray by default and the saved driver options are cleared. On the same queue, an explicit `paper_size` or `paper_type` overrides only the corresponding inherited driver choice. An explicit `driver_options` replaces the whole group. Use `{}` to clear inherited driver options. Query `GET /api/printer-options?uri=<queue URI>` for available options.

| Preset `settings` field | Print form field |
| --- | --- |
| `printerUri`, `driverOptions` | `printer`, `driver_options` |
| `isColor`, `duplex`, `copies`, `orientation` | `color`, `sides`, `copies`, `orientation` |
| `paperSize`, `paperType`, `mediaSource` | `paper_size`, `paper_type`, `media_source` |
| `printScaling`, `scalePercent` | `print_scaling`. Custom scaling uses a numeric percentage such as `125`. |
| `pageSet`, `mirror` | `page_set`, `mirror` |
| `invert`, `compressImages`, `photoDateWatermark` | `invert`, `compress_images`, `photo_date_watermark` |
| `watermarkText`, `allowFontFallback` | `watermark_text`, `allow_font_fallback` |
| `numberUp`, `numberUpLayout`, `pageBorder` | `number_up`, `number_up_layout`, `page_border` |

Orientation defaults to `auto`. Single-photo pages follow each photo's dimensions after rotation, and multi-photo pages use a portrait grid. Set `orientation=portrait` or `orientation=landscape` to override the preset.

## Responses and troubleshooting

Successful submissions return the usual print response with `ok`, `jobId`, `pages`, `sides`, `isDuplex`, `isColor`, and `copies`. When print history is enabled, it stores the settings used for the job.

| Status | What to check |
| --- | --- |
| `400` | Check for an empty name or a name longer than 64 characters. Pass `printer` if the preset has no saved printer. If driver validation fails, check which options the current queue supports. |
| `401` | Check the API key or browser session. |
| `403` | Guest accounts cannot use presets. Browser requests also require the usual CSRF validation. |
| `404` | The current account has no preset with that name. Call `GET /api/print-presets` with the same key to check the name. |
| `500` | Check the response error. If the saved queue is unavailable, update the preset or pass a working `printer` explicitly. |

See the [print form field reference](../../AGENTS.en.md#apiprint-form-fields) and [printer options](printer-options.md) for details.
