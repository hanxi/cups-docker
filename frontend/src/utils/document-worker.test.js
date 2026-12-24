import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'

const script = readFileSync(new URL('../../public/docconvert-worker.js', import.meta.url), 'utf8')
const bytes = new Uint8Array([0, 1, 0, 0, 1])

function createWorker(methods, catalog = [], asset = () => new Response(bytes)) {
  const requests = []
  const registered = []
  const self = {
    location: { search: '?v=test' },
    fs: { stat() {}, open() {}, fstat() {}, read() {}, close() {} },
    cupsWebDOCXStyleFonts: () => ({ bold: bytes, italic: bytes }),
    cupsWebRegisterOfficeFonts: (...args) => { registered.push(...args) },
    ...methods,
  }
  async function fetch(url) {
    requests.push(url)
    if (url === './api/document-fonts') return Response.json(catalog)
    return asset(url)
  }
  const context = { self, fetch, Uint8Array }
  runInNewContext(script, context)
  return { requests, registered, load: context.loadDocumentFonts, loadBold: self.cupsWebLoadCJKBold }
}

test('CJK bold loads on demand and resumes conversion when the optional asset is unavailable', async () => {
  const { requests, loadBold } = createWorker({})
  assert.deepEqual(requests, [])
  assert.deepEqual(await new Promise(loadBold), bytes)
  assert.deepEqual(requests, ['./docconvert/docx-fonts/NotoSansSC/Bold.ttf.gz?v=test'])
  for (const asset of [() => new Response(null, { status: 404 }), () => { throw new Error('offline') }]) {
    const worker = createWorker({}, [], asset)
    assert.equal(await new Promise(worker.loadBold), null)
  }
})

test('Legacy Office, PPTX and XLSX share packaged fonts without reading the DOCX catalog or local files', async () => {
  const seen = []
  function plan(input) {
    seen.push(input[0])
    return { families: ['calibri'], substitutes: ['Carlito'] }
  }
  const { load, registered, requests } = createWorker({
    cupsWebDOCFontPlan: plan, cupsWebXLSFontPlan: plan, cupsWebPPTFontPlan: plan, cupsWebPPTXFontPlan: plan, cupsWebXLSXFontPlan: plan,
  })
  const files = ['doc', 'xls', 'ppt', 'pptx', 'xlsx', 'pdf'].map((format, i) => ({ format, bytes: new Uint8Array([i]).buffer }))
  await load(bytes, files, [bytes])
  assert.deepEqual(seen, [0, 1, 2, 3, 4])
  assert.deepEqual(requests, ['Regular', 'Bold', 'Italic', 'BoldItalic'].map(style =>
    './docconvert/docx-fonts/Carlito/' + style + '.ttf?v=test'))
  assert.deepEqual(registered.map(fonts => fonts.length), [0, 4])
})

test('mixed printing keeps local and catalog fonts separate from bundled substitutes', async () => {
  const { load, registered, requests } = createWorker({
    cupsWebDOCXFontPlan: () => ({ families: ['cambria'], substitutes: ['Caladea'] }),
    cupsWebPPTXFontPlan: () => ({ families: ['calibri'], substitutes: ['Carlito'] }),
  }, [
    { families: ['calibri'], name: 'slides.ttf', size: 5 },
    { families: ['cambria'], name: 'body font.ttf', size: 5 },
    { families: ['cambria'], name: 'oversize.ttf', size: 24 * 1024 * 1024 },
  ])
  await load(bytes, [{ format: 'docx', bytes }, { format: 'pptx', bytes }], [bytes])
  assert.deepEqual(requests.filter(url => url.startsWith('./api/')), [
    './api/document-fonts', './api/document-fonts/body%20font.ttf',
  ])
  assert.deepEqual(registered.map(fonts => fonts.length), [2, 8])
})

test('a cached WASM build with only the DOCX font API still receives a single font list', async () => {
  const received = []
  const { load, requests } = createWorker({
    cupsWebDOCXFontPlan: () => ({ families: [], substitutes: ['Carlito'] }),
    cupsWebRegisterOfficeFonts: undefined,
    cupsWebRegisterDOCXFonts: fonts => { received.push(fonts.length) },
  })
  await load(bytes, [{ format: 'xlsx', bytes }])
  assert.equal(requests.length, 0)
  await load(bytes, [{ format: 'docx', bytes }], [bytes])
  assert.deepEqual(received, [5])
})

test('a failed font plan stops the batch before registering partial font data', async () => {
  const { load, registered } = createWorker({ cupsWebDOCFontPlan: () => ({ error: 'invalid document' }) })
  await assert.rejects(load(bytes, [{ format: 'doc', bytes }]), /invalid document/)
  assert.equal(registered.length, 0)
})

test('缺少可选样式字体接口时仍能转换 DOCX', async () => {
  const { load, registered, requests } = createWorker({
    cupsWebDOCXStyleFonts: undefined,
    cupsWebDOCXFontPlan: () => ({ families: [], substitutes: [] }),
  })
  await load(bytes, [{ format: 'docx', bytes }])
  assert.deepEqual(requests, ['./docconvert/DejaVuSans.ttf?v=test'])
  assert.deepEqual(registered.map(fonts => fonts.length), [0, 0])
})

test('minimal fonts use the mounted regular face and still resolve shared DOCX fonts', async () => {
  const { load, loadBold, requests, registered } = createWorker({
    cupsWebMinimalFonts: true,
    cupsWebDOCXStyleFonts: undefined,
    cupsWebDOCXFontPlan: () => ({ families: ['calibri'], substitutes: ['Carlito'] }),
  }, [{ families: ['carlito'], name: 'custom.ttf', size: bytes.length }])
  await load(bytes, [{ format: 'docx', bytes }], [bytes])
  assert.equal(await new Promise(loadBold), null)
  assert.deepEqual(requests, ['./api/document-fonts', './api/document-fonts/custom.ttf'])
  assert.deepEqual(registered.map(fonts => fonts.length), [2, 0])
})
