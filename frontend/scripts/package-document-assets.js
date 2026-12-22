import { createReadStream, createWriteStream } from 'node:fs'
import { access, readdir, rename, rm } from 'node:fs/promises'
import { join, relative } from 'node:path'
import { pipeline } from 'node:stream/promises'
import { fileURLToPath } from 'node:url'
import { createBrotliCompress, createGzip, constants } from 'node:zlib'

const dist = fileURLToPath(new URL('../dist/', import.meta.url))

async function pack(name, optional = false) {
  const source = join(dist, name)
  const wasm = name === 'docconvert/docconvert.wasm'
  const packed = source + (wasm ? '.br' : '.gz')
  try {
    await access(source)
  } catch (error) {
    if (error.code !== 'ENOENT') throw error
    if (!optional) await access(packed)
    return
  }
  const temp = packed + '.tmp'
  try {
    const compressor = wasm
      ? createBrotliCompress({ params: {
          [constants.BROTLI_PARAM_QUALITY]: 9,
          [constants.BROTLI_PARAM_LGWIN]: 24
        } })
      : createGzip({ level: constants.Z_BEST_COMPRESSION })
    await pipeline(createReadStream(source), compressor, createWriteStream(temp))
    await rename(temp, packed)
    await rm(source)
  } finally {
    await rm(temp, { force: true })
  }
}

await pack('docconvert/docconvert.wasm')
await pack('docconvert/NotoSansSC.ttf')
await pack('docconvert/DejaVuSans.ttf', true)
for (const file of await readdir(dist, { recursive: true, withFileTypes: true })) {
  if (file.isFile() && /\.(?:m?js|css)$/.test(file.name)) {
    const source = join(file.parentPath, file.name)
    await pack(relative(dist, source))
  }
}
