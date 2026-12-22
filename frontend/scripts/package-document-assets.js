import { createReadStream, createWriteStream } from 'node:fs'
import { access, readFile, readdir, rename, rm } from 'node:fs/promises'
import { join, relative } from 'node:path'
import { pipeline } from 'node:stream/promises'
import { fileURLToPath } from 'node:url'
import { createGzip, constants } from 'node:zlib'

const dist = fileURLToPath(new URL('../dist/', import.meta.url))

async function pack(name, optional = false) {
  const source = join(dist, name)
  const packed = source + '.gz'
  try {
    await access(source)
  } catch (error) {
    if (error.code !== 'ENOENT') throw error
    if (!optional) await access(packed)
    return
  }
  const temp = packed + '.tmp'
  try {
    const compressor = createGzip({ level: constants.Z_BEST_COMPRESSION })
    await pipeline(createReadStream(source), compressor, createWriteStream(temp))
    await rename(temp, packed)
    await rm(source)
  } finally {
    await rm(temp, { force: true })
  }
}

// Keep only the build-pinned manifest in both executables.
const manifest = JSON.parse(await readFile(join(dist, 'docconvert/wasm.json'), 'utf8'))
if (!/^[a-f0-9]{64}$/.test(manifest.sha256) || !Number.isSafeInteger(manifest.size) || manifest.size <= 0) {
  throw new Error('Invalid WASM manifest. Run make docconvert-wasm before packaging.')
}
for (const suffix of ['', '.gz', '.br']) {
  await rm(join(dist, 'docconvert/docconvert.wasm' + suffix), { force: true })
}
await pack('docconvert/NotoSansSC.ttf')
await pack('docconvert/DejaVuSans.ttf', true)
for (const file of await readdir(dist, { recursive: true, withFileTypes: true })) {
  if (file.isFile() && /\.(?:m?js|css)$/.test(file.name)) {
    const source = join(file.parentPath, file.name)
    await pack(relative(dist, source))
  }
}
