# CUPS Web website

[简体中文](README.md) · English

The repository's GitHub Pages site contains the product landing page and documentation. Changes to `docs/`, the bilingual README and changelog files, or the website source on `master` automatically trigger the [publishing workflow](../.github/workflows/pages.yml). You can also run **Publish website** from the Actions tab.

Build and preview from the repository root.

```bash
npm ci --prefix website
npm run build --prefix website
python3 -m http.server 8000 --bind 127.0.0.1 --directory website/dist
```

Open <http://127.0.0.1:8000>. Deploy `website/dist/` at the site root or a subpath.

Put Chinese documents in `docs/` and English translations at the matching path in `docs/en/`. Use a level-one heading as the page title. The builder checks that both languages are present and adds new documents to the navigation and search index. To set the group and order, edit `groups` in `build.mjs`. Use relative paths to link to images and other documents.

## Changelog

After a `vX.Y.Z` tag is published, [Sync changelog](../.github/workflows/changelog.yml) generates both changelogs from published stable versions, updates the changelog section of GitHub Releases, commits both Markdown files to `master`, and starts a GitHub Pages build. It preserves existing release text outside the managed section and leaves the assets in place. The generator compares against the preceding stable release in the tag's history, groups changes by commit type, and uses the original commit subjects.

To backfill older Release descriptions or resync, run **Sync changelog** from `master` in GitHub Actions. With an authenticated GitHub CLI, you can regenerate the local files from the repository root.

```bash
git fetch origin --tags
python3 scripts/release/changelog.py
```

Historical bilingual summaries are maintained in [history.json](../scripts/release/history.json). The site renders the root [English changelog](../CHANGELOG.en.md) and [Chinese changelog](../CHANGELOG.md) directly.
