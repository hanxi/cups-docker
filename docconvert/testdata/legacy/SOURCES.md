# Legacy Office regression files / 旧版 Office 回归样例

These unchanged binary samples come from Apache POI's `test-data/document`, `test-data/spreadsheet`, and `test-data/slideshow` directories at commit `e34e5aa20f91862c692afa6f5da86c5f1f32083f`.

| File | Upstream path |
| --- | --- |
| `word2.doc`, `Word6.doc`, `Word95.doc`, `SampleDoc.doc`, `Lists.doc`, `PngPicture.doc`, `Word6_sections2.doc`, `simple-table.doc`, `table-merges.doc`, `footnote.doc`, `FloatingPictures.doc` | `test-data/document/` |
| `testEXCEL_3.xls`, `testEXCEL_4.xls`, `testEXCEL_5.xls`, `testEXCEL_95.xls`, `SampleSS.xls`, `SimpleChart.xls`, `SimpleWithImages.xls`, `SimpleWithPrintArea.xls`, `44010-TwoCharts.xls`, `SimpleScatterChart.xls`, `testArraysAndTables.xls` | `test-data/spreadsheet/` |
| `PPT95.ppt`, `SampleShow.ppt`, `basic_test_ppt_file.ppt`, `bullets.ppt`, `pictures.ppt`, `pp40only.ppt` (stored as `PowerPoint4.pp40.ppt`), `WithMaster.ppt`, `backgrounds.ppt`, `table_test.ppt`, `bug55902-mixedFontChineseCharacters.ppt` | `test-data/slideshow/` |

The Apache POI project distributes its work under Apache License 2.0. The accompanying `LICENSE-APACHE-POI.txt` and `NOTICE-APACHE-POI.txt` preserve its license and notice. These sample documents are included unchanged and are used only for conversion regression checks. `PowerPoint4.pp40.ppt` is Apache POI's `pp40only.ppt` fixture and exercises a PowerPoint 4.0 `PP40` stream.

这些未修改的二进制样例取自 Apache POI 仓库 `test-data/document`、`test-data/spreadsheet` 和 `test-data/slideshow`，版本固定为提交 `e34e5aa20f91862c692afa6f5da86c5f1f32083f`。

Apache POI 项目按 Apache License 2.0 发布。随附的 `LICENSE-APACHE-POI.txt` 和 `NOTICE-APACHE-POI.txt` 保留其许可与声明。样例文档未作修改，仅用于文档转换回归验证。`PowerPoint4.pp40.ppt` 是 Apache POI 的 `pp40only.ppt` 样例，用于覆盖 PowerPoint 4.0 `PP40` 流。

Six additional files are unchanged samples from the [OPF Format Corpus at `70d283ca8c79cf1c991328c0a0b2fcdb09efb19a`](https://github.com/ross-spencer/opf-format-corpus/tree/70d283ca8c79cf1c991328c0a0b2fcdb09efb19a/format-corpus/office-examples). The [upstream readme](https://github.com/ross-spencer/opf-format-corpus/blob/70d283ca8c79cf1c991328c0a0b2fcdb09efb19a/README.md) documents the [CC0 1.0 terms](https://creativecommons.org/publicdomain/zero/1.0/) and Chris Rusbridge’s dedication for the PowerPoint samples.

另外六份样例取自上面链接固定的 OPF Format Corpus 提交，文件内容未作修改。上游说明记录了 CC0 1.0 条款和 Chris Rusbridge 对 PowerPoint 样例的 CC0 声明。

| Local file / 本地文件 | Path under `format-corpus/office-examples/` / 上游相对路径 |
| --- | --- |
| `newsslid.doc` | `Old-Word-file/NEWSSLID.DOC` |
| `reviews.xls` | `Old-Access/Reviews.xls` |
| `ecdl-paris.ppt` | `powerpoint4-mac/ecdl paris.ppt` |
| `unc-oxford.ppt` | `powerpoint4-mac/unc- oxford.ppt` |
| `ecdl-paris2001.ppt` | `powerpoint4-mac/ecdl+paris2001.ppt` |
| `unc-oxford2001.ppt` | `powerpoint4-mac/unc-+oxford2001.ppt` |

`RadarFilled.xls` was generated for this project by exporting [RadarFilled.xlsx](../office/RadarFilled.xlsx) to Excel 97 format with LibreOffice Calc 26.8.3.1. It exercises the BIFF filled radar chart record and its category labels.

`RadarFilled.xls` 由本项目使用 LibreOffice Calc 26.8.3.1 将 [RadarFilled.xlsx](../office/RadarFilled.xlsx) 导出为 Excel 97 格式，用于验证 BIFF 填充雷达图记录和分类标签。

The mixed-font PowerPoint fixture checks that the supplementary-plane character `𠮟` stays searchable in the PDF. Run `make test-docconvert-parity` from the repository root to compare Go and browser output.

混合字体 PPT 样例验证增补平面汉字 `𠮟` 在 PDF 中仍可搜索。从仓库根目录运行 `make test-docconvert-parity` 可对照 Go 与浏览器输出。
