import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { runInNewContext } from 'node:vm'
import { compileScript, parse } from '@vue/compiler-sfc'
import { computed, nextTick, ref } from 'vue'
import { isOfficeFile, isOFDFile } from '../../utils/file.js'
import { isPhotoFile } from '../../utils/photo-upload.js'

function setupComponent(name, props, globals = {}, emit = () => {}) {
  const { descriptor } = parse(readFileSync(new URL(name, import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: name }).content
  const component = runInNewContext(script.replace(/^import .*$/gm, '')
    .replace('export default', 'const component =') + '\ncomponent', {
    ref, computed, nextTick, watch() {}, onMounted() {}, onUnmounted() {},
    useI18n: () => ({ t: key => key }), File, Blob, AbortController, FormData, URL,
    console: { error() {} }, ...globals
  })
  return component.setup(props, { expose() {}, emit })
}

test('Office and OFD files labeled as images still use document batch printing', () => {
  const events = []
  const state = setupComponent('./FileUpload.vue', {}, { isOfficeFile, isOFDFile, isPhotoFile },
    (...args) => events.push(args))
  const photo = new File(['photo'], 'photo.jpg', { type: 'image/jpeg' })
  for (const name of ['report.doc', 'budget.xls', 'slides.ppt', 'invoice.ofd']) {
    const files = [photo, new File(['document'], name, { type: 'image/jpeg' })]
    state.onDrop({ dataTransfer: { files } })
    const [event, selected] = events.at(-1)
    assert.equal(event, 'files-batch-selected', name)
    assert.deepEqual(Array.from(selected), files)
  }
  state.onDrop({ dataTransfer: { files: [photo, photo] } })
  assert.equal(events.at(-1)[0], 'files-selected')
})

test('PDF preview tries WASM and uploads only each approved PDF in full Web', async () => {
  for (const { lite, local, approved } of [
    { local: true },
    { approved: false },
    { approved: true },
    { lite: true, approved: true }
  ]) {
    const prompts = []
    const uploads = []
    const renders = []
    const props = { src: 'source-a', startPage: 1, contentScale: 1 }
    const image = new Blob(['image'], { type: 'image/png' })
    const state = setupComponent('./PdfCanvas.vue', props, {
      capabilities: { nativeConversion: !lite },
      pdfjsWorker: '',
      pdfjsLib: { GlobalWorkerOptions: {}, getDocument: () => ({ promise: Promise.reject(new Error('PDF.js failed')), async destroy() {} }) },
      fetch: async src => new Response(src),
      renderPDFPageLocally: async (pdf, page) => {
        renders.push(page)
        if (!local) throw new Error('WASM failed')
        return { image, count: 2 }
      },
      window: { confirm: key => { prompts.push(key); return approved } },
      apiFetch: async (url, { body }) => {
        assert.equal(url, '/api/preview-page')
        uploads.push([await body.get('file').text(), body.get('page')])
        return new Response(image, { headers: { 'X-Page-Count': '2' } })
      }
    })
    state.canvas.value = {}
    await state.renderPdf()
    assert.equal(state.error.value, !local && (!approved || !!lite))
    if (!lite && approved) await state.showFallbackPage(2, 1)
    props.src = 'source-b'
    await state.renderPdf()
    assert.deepEqual(renders, !lite && approved ? [1, 2, 1] : [1, 1])
    assert.deepEqual(prompts, local || lite ? [] : Array(2).fill('ui.pdf_preview_confirm_upload'))
    assert.deepEqual(uploads, !lite && approved ? [['source-a', '1'], ['source-a', '2'], ['source-b', '1']] : [])
    state.resetFallback()
  }
})

test('a later PDF.js page failure previews that page through the consent-gated fallback', async () => {
  for (const { lite, local, approved } of [
    { local: true },
    { approved: false },
    { approved: true },
    { lite: true, approved: true }
  ]) {
    const renders = []
    const uploads = []
    const prompts = []
    const events = []
    const image = new Blob(['image'], { type: 'image/png' })
    const source = 'same-prepared-pdf'
    const doc = {
      numPages: 3,
      async getPage(page) {
        if (page === 2) throw new Error('PDF.js could not render page 2')
        return {
          getViewport: () => ({ width: 100, height: 100 }),
          render: () => ({ promise: Promise.resolve() })
        }
      }
    }
    const state = setupComponent('./PdfCanvas.vue', { src: source, startPage: 1, contentScale: 1 }, {
      capabilities: { nativeConversion: !lite },
      pdfjsWorker: '',
      pdfjsLib: { GlobalWorkerOptions: {}, getDocument: () => ({ promise: Promise.resolve(doc) }) },
      requestAnimationFrame: callback => callback(),
      fetch: async src => new Response(src),
      renderPDFPageLocally: async (file, page) => {
        assert.equal(await file.text(), source)
        renders.push(page)
        if (!local) throw new Error('WASM could not render the page')
        return { image, count: 3 }
      },
      window: { confirm: key => { prompts.push(key); return approved } },
      apiFetch: async (url, { body }) => {
        assert.equal(url, '/api/preview-page')
        uploads.push([await body.get('file').text(), body.get('page')])
        return new Response(image, { headers: { 'X-Page-Count': '3' } })
      }
    }, (...args) => events.push(args))
    state.canvas.value = { style: {}, getContext: () => ({}) }
    state.container.value = { clientWidth: 100, clientHeight: 100 }
    try {
      await state.renderPdf()
      assert.equal(state.currentPage.value, 1)
      assert.equal(state.fallbackMode.value, false)
      await state.nextPage()
      const previewed = local || (!lite && approved)
      assert.equal(state.loading.value, false)
      assert.equal(state.error.value, !previewed)
      assert.equal(state.fallbackMode.value, previewed)
      assert.equal(state.currentPage.value, 2)
      assert.deepEqual(renders, [2])
      assert.deepEqual(prompts, local || lite ? [] : ['ui.pdf_preview_confirm_upload'])
      assert.deepEqual(uploads, !lite && approved ? [[source, '2']] : [])
      assert.equal(events.some(([event]) => event === 'preview-failed'), !previewed)
      if (previewed) {
        const page2 = state.fallbackImgUrl.value
        await state.nextPage()
        assert.equal(state.currentPage.value, 3)
        assert.notEqual(state.fallbackImgUrl.value, page2)
        assert.deepEqual(renders, [2, 3])
        assert.equal(prompts.length, local ? 0 : 1)
      }
    } finally {
      state.resetFallback()
    }
  }
})

test('PDF.js releases loading tasks on source changes and unmount, even before loading finishes', async () => {
  const destroyed = []
  let unmount
  const pending = Promise.withResolvers()
  const props = { src: 'first', startPage: 1, contentScale: 1 }
  const doc = { numPages: 1, getPage: async () => ({ getViewport: () => ({ width: 10, height: 10 }) }) }
  const state = setupComponent('./PdfCanvas.vue', props, {
    pdfjsWorker: '',
    pdfjsLib: {
      GlobalWorkerOptions: {},
      getDocument: ({ url }) => ({
        promise: url === 'first' ? pending.promise : Promise.resolve(doc),
        async destroy() { destroyed.push(url) }
      })
    },
    requestAnimationFrame: cb => cb(),
    onUnmounted: cb => { unmount = cb }
  }, () => {})
  state.canvas.value = {}
  const first = state.renderPdf()
  props.src = 'second'
  await state.renderPdf()
  pending.resolve(doc)
  await first
  assert.deepEqual(destroyed, ['first'])
  props.src = 'third'
  await state.renderPdf()
  unmount()
  assert.deepEqual(destroyed, ['first', 'second', 'third'])
})
