import { createReadStream, createWriteStream } from 'node:fs'
import { access, rename, rm } from 'node:fs/promises'
import { pipeline } from 'node:stream/promises'
import { createGzip, constants } from 'node:zlib'

for (const name of ['docconvert.wasm', 'NotoSansSC.ttf', 'DejaVuSans.ttf']) {
  const source = new URL(`../dist/docconvert/${name}`, import.meta.url)
  const packed = new URL(`${source.href}.gz`)
  try {
    await access(source)
  } catch (error) {
    if (error.code !== 'ENOENT') throw error
    await access(packed)
    continue
  }
  const temp = new URL(`${packed.href}.tmp`)
  try {
    await pipeline(
      createReadStream(source),
      createGzip({ level: constants.Z_BEST_COMPRESSION }),
      createWriteStream(temp)
    )
    await rename(temp, packed)
    await rm(source)
  } finally {
    await rm(temp, { force: true })
  }
}
