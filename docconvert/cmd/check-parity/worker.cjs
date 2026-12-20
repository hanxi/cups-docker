const { readFileSync } = require('node:fs')
const { basename, join } = require('node:path')
const { runInThisContext } = require('node:vm')

const [worker, assets, input, format, watermark, pdfPrepare] = process.argv.slice(1)
// Keep PDF bytes on stdout, including if the WASM runtime logs diagnostics.
console.log = console.error
// Node's eval exposes its real fs globally. Let wasm_exec.js supply the
// browser filesystem instead, including synchronous console writes.
delete globalThis.fs
delete globalThis.path
global.self = global
global.location = { search: '?v=parity' }
const relativeAsset = name => `./docconvert/${name}${location.search}`
global.importScripts = url => {
  if (url !== relativeAsset('wasm_exec.js')) throw new Error(`Unexpected script: ${url}`)
  runInThisContext(readFileSync(join(assets, 'wasm_exec.js'), 'utf8'), { filename: url })
}
global.fetch = async url => {
  switch (url) {
    case relativeAsset('docconvert.wasm'):
      return new Response(readFileSync(join(assets, 'docconvert.wasm')),
        { headers: { 'Content-Type': 'application/wasm' } })
    case relativeAsset('NotoSansSC.ttf'):
      return new Response(readFileSync(join(assets, 'NotoSansSC.ttf')))
    case relativeAsset('DejaVuSans.ttf'):
      return new Response(readFileSync(join(assets, 'DejaVuSans.ttf')))
    default:
      throw new Error(`Unexpected fetch: ${url}`)
  }
}
global.postMessage = result => {
  if (result.error || !(result.data instanceof Uint8Array)) {
    console.error(result.error || 'Worker returned no PDF')
    process.exitCode = 1
    return
  }
  process.stdout.write(result.data)
}

runInThisContext(readFileSync(worker, 'utf8'), { filename: worker })
const data = readFileSync(input)
self.onmessage({ data: {
  task: { ofd: 'ofd', txt: 'text', pdf: pdfPrepare ? 'preparePDF' : 'watermark' }[format] || 'office',
  mode: pdfPrepare,
  text: watermark,
  width: 210,
  height: 297,
  format,
  filename: basename(input),
  bytes: data.buffer.slice(data.byteOffset, data.byteOffset + data.byteLength)
} }).catch(error => {
  console.error(error)
  process.exitCode = 1
})
