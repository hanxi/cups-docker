# CUPS Web 网站

简体中文 · [English](README.en.md)

仓库的 GitHub Pages 站点包含产品首页和技术文档。`master` 上的 `docs/`、中英文 README 和版本日志，或网站源码变更会自动触发 [发布工作流](../.github/workflows/pages.yml)。也可在 GitHub Actions 手动运行 **Publish website**。

在仓库根目录运行以下命令即可构建并预览。

```bash
npm ci --prefix website
npm run build --prefix website
python3 -m http.server 8000 --bind 127.0.0.1 --directory website/dist
```

打开 <http://127.0.0.1:8000>。`website/dist/` 可以部署到网站根目录或任意子路径。

中文文档直接放入 `docs/`，英文版使用 `docs/en/` 下的同名路径。用一级标题作为页面名称。构建器会检查两种语言是否配对，自动将新文档加入目录和搜索。需要调整分组和顺序时，修改 `build.mjs` 中的 `groups`。文档内可使用相对路径引用图片和其他文档。

## 版本日志

推送 `vX.Y.Z` 标签并成功发布后，[Sync changelog](../.github/workflows/changelog.yml) 会按已发布的正式版本生成中英文日志，更新 GitHub Release 中的日志区块，提交两份 Markdown 到 `master`，再主动触发 GitHub Pages 构建。Release 描述中的其他内容和下载附件会保留。生成器以可追溯的上一正式版本为比较起点，按提交类型组织变更，保留提交标题原文。

需要补写旧版 Release 或重新同步时，在 GitHub Actions 选择 `master` 手动运行 **Sync changelog**。使用已登录的 GitHub CLI，可以在仓库根目录只重新生成两份本地文件。

```bash
git fetch origin --tags
python3 scripts/release/changelog.py
```

历史版本的双语摘要维护在 [history.json](../scripts/release/history.json)，网站直接渲染根目录的 [版本日志](../CHANGELOG.md) 和 [英文版](../CHANGELOG.en.md)。
