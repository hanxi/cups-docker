# Legacy Office regression files / 旧版 Office 回归样例

These unchanged binary samples come from Apache POI's `test-data/document`, `test-data/spreadsheet`, and `test-data/slideshow` directories at commit `e34e5aa20f91862c692afa6f5da86c5f1f32083f`.

| File | Upstream path |
| --- | --- |
| `Word6.doc`, `Word95.doc`, `SampleDoc.doc`, `Lists.doc`, `PngPicture.doc`, `Word6_sections2.doc`, `simple-table.doc`, `table-merges.doc`, `footnote.doc`, `FloatingPictures.doc` | `test-data/document/` |
| `testEXCEL_3.xls`, `testEXCEL_4.xls`, `testEXCEL_5.xls`, `testEXCEL_95.xls`, `SampleSS.xls`, `SimpleChart.xls`, `SimpleWithImages.xls`, `SimpleWithPrintArea.xls`, `44010-TwoCharts.xls`, `SimpleScatterChart.xls`, `testArraysAndTables.xls` | `test-data/spreadsheet/` |
| `PPT95.ppt`, `SampleShow.ppt`, `basic_test_ppt_file.ppt`, `bullets.ppt`, `pictures.ppt`, `pp40only.ppt` (stored as `PowerPoint4.pp40.ppt`), `WithMaster.ppt`, `backgrounds.ppt`, `table_test.ppt` | `test-data/slideshow/` |

The Apache POI project distributes its work under Apache License 2.0. The accompanying `LICENSE-APACHE-POI.txt` and `NOTICE-APACHE-POI.txt` preserve its license and notice. These sample documents are included unchanged and are used only for conversion regression checks. `PowerPoint4.pp40.ppt` is Apache POI's `pp40only.ppt` fixture and exercises a PowerPoint 4.0 `PP40` stream.

这些未修改的二进制样例取自 Apache POI 仓库 `test-data/document`、`test-data/spreadsheet` 和 `test-data/slideshow`，版本固定为提交 `e34e5aa20f91862c692afa6f5da86c5f1f32083f`。

Apache POI 项目按 Apache License 2.0 发布。随附的 `LICENSE-APACHE-POI.txt` 和 `NOTICE-APACHE-POI.txt` 保留其许可与声明。样例文档未作修改，仅用于文档转换回归验证。`PowerPoint4.pp40.ppt` 是 Apache POI 的 `pp40only.ppt` 样例，用于覆盖 PowerPoint 4.0 `PP40` 流。

The fixtures in `review/` reproduce open conversion issues. From `docconvert/`, run `go run ./cmd/check-parity testdata/legacy/review/*` after `make -C .. docconvert-wasm`.

`review/` 中的样例用于复现待修复问题。从 `docconvert/` 运行 `make -C .. docconvert-wasm` 后，执行 `go run ./cmd/check-parity testdata/legacy/review/*` 即可复测。

| File / 文件 | Upstream path / 上游路径 | Observed result / 实测结果 |
| --- | --- | --- |
| `review/word2.doc` | `test-data/document/word2.doc` | Go reports an invalid early Word style sheet. The reference converter exports four pages. / Go 报告早期 Word 样式表解析失败，参考转换器可导出 4 页。 |
| `review/bug55902-mixedFontChineseCharacters.ppt` | `test-data/slideshow/bug55902-mixedFontChineseCharacters.ppt` | The worker requests review for missing glyphs. The reference PDF includes the supplementary-plane character `𠮟`. / 浏览器 worker 因缺字要求复核，参考 PDF 包含增补平面汉字 `𠮟`。 |
