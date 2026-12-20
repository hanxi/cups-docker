# Office and OFD regression fixtures / Office 与 OFD 回归样例

The nine Office files are unchanged fixtures from [Apache POI at `e34e5aa20f91862c692afa6f5da86c5f1f32083f`](https://github.com/apache/poi/tree/e34e5aa20f91862c692afa6f5da86c5f1f32083f/test-data).

| Files / 文件 | Upstream directory / 上游目录 |
| --- | --- |
| `SampleDoc.docx`, `SimpleHeadThreeColFoot.docx`, `TestTableCellAlign.docx` | `test-data/document/` |
| `SampleSS.xlsx`, `WithChartSheet.xlsx`, `picture-and-shape-same-size.xlsx` | `test-data/spreadsheet/` |
| `SampleShow.pptx`, `bar-chart.pptx`, `table-with-theme.pptx` | `test-data/slideshow/` |

The three OFD files (`hello.ofd`, `multi-doc.ofd`, and `shading.ofd`) are unchanged [ofd-creator fixtures from `ofd-fixtures` at `981fb916f570c436dad2177f9075c01aef4fb2e7`](https://github.com/zc310/ofd-fixtures/tree/981fb916f570c436dad2177f9075c01aef4fb2e7/testdata/ofd-creator).

Both projects distribute these files under Apache License 2.0. See the [license text](../legacy/LICENSE-APACHE-POI.txt) and the [Apache POI notice](../legacy/NOTICE-APACHE-POI.txt).

上表的九份 Office 样例取自所列 Apache POI 提交。三份 OFD 样例取自所列 `ofd-fixtures` 提交的 `testdata/ofd-creator/` 目录。文件均保留原始内容。两个项目均采用 Apache License 2.0，参见[许可证全文](../legacy/LICENSE-APACHE-POI.txt)和 [Apache POI 声明](../legacy/NOTICE-APACHE-POI.txt)。

`plain-text.txt` is an original project fixture for searchable text conversion. `RadarFilled.xlsx` was generated for this project with XlsxWriter and contains a filled radar chart with five categories and two series.

`plain-text.txt` 由本项目编写，用于验证纯文本转换后的 PDF 仍可搜索。`RadarFilled.xlsx` 由本项目使用 XlsxWriter 生成，包含五个分类和两个系列的填充雷达图。

`BubbleChart.xlsx` was generated with Excelize for this project. The linked sizes are 1, 4, 9, and −16. The first three produce diameters in a 1:2:3 ratio in area mode, and the negative bubble is hidden by default.

`BubbleChart.xlsx` 由本项目使用 Excelize 生成。工作表中链接的气泡大小为 1、4、9 和 −16。面积模式下前三个气泡的直径比例为 1:2:3，负值气泡默认隐藏。

`Log2Scatter.xlsx` was generated with XlsxWriter. Its scatter chart uses base two on the X axis and base ten on the Y axis. It includes one row with a zero X value that the chart should omit.

`Log2Scatter.xlsx` 由本项目使用 XlsxWriter 生成。散点图的横轴以 2 为底，纵轴以 10 为底。样例中含一行横坐标为 0 的数据，图表应跳过对应的数据点。

`PercentStackedArea.xlsx` was generated with XlsxWriter. It exercises percentage ticks and filled bands between successive series, including a negative contribution.

`PercentStackedArea.xlsx` 由本项目使用 XlsxWriter 生成，用来验证百分比刻度以及有负值时各系列间的填充区域。
