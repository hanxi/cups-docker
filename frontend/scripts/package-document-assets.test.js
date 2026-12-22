import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { copyFile, mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import test from 'node:test'
import { brotliDecompressSync, gunzipSync } from 'node:zlib'

test('packaging keeps one reversible copy of each asset across repeated builds', async t => {
  const root = await mkdtemp(join(tmpdir(), 'document-assets-'))
  t.after(() => rm(root, { recursive: true, force: true }))
  const script = join(root, 'scripts/package.mjs')
  await mkdir(dirname(script))
  await copyFile(new URL('./package-document-assets.js', import.meta.url), script)
  const dist = join(root, 'dist')
  const files = {
    'docconvert/docconvert.wasm': '.br',
    'docconvert/NotoSansSC.ttf': '.gz',
    'docconvert/wasm_exec.js': '.gz',
    'docconvert-worker.js': '.gz',
    'assets/nested/worker.mjs': '.gz',
    'assets/app.css': '.gz',
    'index.html': ''
  }
  for (const name of Object.keys(files)) {
    const path = join(dist, name)
    await mkdir(dirname(path), { recursive: true })
    await writeFile(path, name)
  }
  execFileSync(process.execPath, [script])
  execFileSync(process.execPath, [script])
  for (const [name, suffix] of Object.entries(files)) {
    const path = join(dist, name)
    const packed = await readFile(path + suffix)
    if (suffix) await assert.rejects(readFile(path), { code: 'ENOENT' })
    const bytes = suffix === '.br' ? brotliDecompressSync(packed) : suffix ? gunzipSync(packed) : packed
    assert.equal(bytes.toString(), name)
  }
})
