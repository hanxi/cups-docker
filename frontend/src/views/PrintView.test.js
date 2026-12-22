import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { parse, compileScript } from '@vue/compiler-sfc'
import { ref, computed, watch, effectScope, nextTick } from 'vue'
import { appendPhotoUploads, isPhotoFile } from '../utils/photo-upload.js'
import { isOfficeFile, isOFDFile } from '../utils/file.js'
import * as printSettings from '../utils/print-settings.js'
import { i18n } from '../i18n.js'

const printComponentStubs = {
  FileUpload: {},
  IdCardUpload: {},
  PrintPreview: {},
  FontMissingModal: {},
  PrintOptions: {},
  PrintPresets: {},
  PrintRecordList: {},
  PrinterStatus: {}
}

function setupPrintView(component, props = {}, settlePreview = true) {
  const state = component.setup(props, { expose: () => {}, emit: () => {} })
  if (settlePreview) {
    watch(state.effectivePreviewUrl, url => { state.settledPreviewUrl.value = url }, { flush: 'post' })
  }
  return state
}

test('single, combined and batch photos submit originals even when a PDF preview exists', async () => {
  const { descriptor } = parse(readFileSync(new URL('./PrintView.vue', import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: 'photo-print-view-test' }).content
  for (const mode of ['single', 'combined', 'batch', 'single-no-mime', 'batch-no-mime']) {
    const requests = []
    const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', {
      capabilities: { nativeConversion: true },
      ref, computed, watch, nextTick, onMounted: () => {}, onUnmounted: () => {},
      useI18n: () => i18n.global,
      readPreference: () => null, writePreference: () => {}, translateError: value => value, jobStateText: () => '', printerChoiceLabel: choice => choice?.label || '',
      File, Blob, FormData, URL,
      appendPhotoUploads, isPhotoFile, ...printSettings,
      useToast: () => ({ add: () => {} }),
      localStorage: { getItem: () => null, setItem: () => {} },
      apiFetch: async (url, options) => {
        requests.push({ url, options })
        return { ok: true, blob: async () => new Blob(['preview PDF'], { type: 'application/pdf' }), json: async () => url === '/api/print-records' ? [] : { ok: true, pages: 1, jobId: '1' } }
      },
      readError: async () => 'error', isOfficeFile: () => false, isOFDFile: () => false,
      paperDimensions: () => ({ width: 152, height: 102 }),
      formatFileSize: () => '', printerLabel: () => '', printerDescription: () => '',
      ...printComponentStubs
    })
    const scope = effectScope()
    const state = scope.run(() => setupPrintView(component))
    try {
      if (mode === 'single') {
        assert.equal(state.previewStartPage.value, null)
        state.pageRange.value = '1'
        assert.equal(state.previewStartPage.value, 1)
        state.pageRange.value = ''
      }
      const original = new File([new Uint8Array([255, 216, 255, 225, 4, 5, 6])], 'original.jpg', { type: mode.endsWith('no-mime') ? '' : 'image/jpeg' })
      state.printer.value = 'http://localhost:631/printers/photo'
      state.selectedFile.value = original
      state.photoDateWatermark.value = true
      state.duplex.value = 'two-sided-short-edge'
      if (mode === 'combined') {
        state.selectedImages.value = [original, original]
        state.imageRotations.value = [0, 90]
        state.imagesPerPage.value = 2
      }
      if (mode.startsWith('batch')) state.batchFiles.value = [original]
      assert.equal(state.paperDimText.value, '102×152mm')
      assert.equal(state.paperPreviewStyle.value.aspectRatio, '102 / 152')
      state.orientation.value = 'landscape'
      assert.equal(state.paperDimText.value, '152×102mm')
      assert.equal(state.paperPreviewStyle.value.aspectRatio, '152 / 102')
      await nextTick()
      if (!mode.startsWith('batch')) {
        await state.convertToPdf()
        assert.ok(state.pdfBlob.value, `${mode}: PDF preview failed`)
        const conversion = requests.find(r => r.url === '/api/convert')
        assert.ok(conversion, `${mode}: missing preview request`)
        assert.equal(conversion.options.body.get('rotations'), mode === 'combined' ? '0,90' : '0')
      } else {
        state.pdfBlob.value = new Blob(['cached PDF preview'], { type: 'application/pdf' })
      }
      const conversions = requests.filter(r => r.url === '/api/convert').length
      await state.uploadAndPrint()
      assert.equal(requests.filter(r => r.url === '/api/convert').length, conversions)
      const prints = requests.filter(r => r.url === '/api/print')
      assert.equal(prints.length, 1, mode)
      const body = prints[0].options.body
      assert.equal(body.get('sides'), 'two-sided-short-edge')
      assert.equal(body.get('duplex'), 'true')
      const photos = body.getAll(mode === 'combined' ? 'files' : 'file')
      assert.equal(photos.length, mode === 'combined' ? 2 : 1)
      for (const photo of photos) {
        assert.equal(photo.name, original.name)
        assert.deepEqual(await photo.arrayBuffer(), await original.arrayBuffer())
      }
      if (mode === 'combined') {
        assert.equal(body.get('rotations'), '0,90')
        assert.equal(body.get('per_page'), '2')
      }
      assert.equal(body.get('photo_date_watermark'), 'true')
      await state.handleReprint({ id: 1, printer: state.printer.value, sides: 'two-sided-short-edge', duplex: true })
      const reprint = requests.find(r => r.url === '/api/print-records/1/reprint')
      assert.ok(reprint)
      assert.equal(JSON.parse(reprint.options.body).sides, 'two-sided-short-edge')
    } finally {
      state.clearFile()
      scope.stop()
    }
  }
})

test('print settings are remembered after printing and restored per printer (issue #128)', async () => {
  const { descriptor } = parse(readFileSync(new URL('./PrintView.vue', import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: 'print-settings-view-test' }).content
  const storage = new Map()
  const browser = { localStorage: { getItem: key => storage.get(key) ?? null, setItem: (key, value) => storage.set(key, value) } }
  const mounted = []
  let siteDefault = null
  const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', {
    capabilities: { nativeConversion: true },
    ref, computed, watch, nextTick, onMounted: fn => mounted.push(fn), onUnmounted: () => {},
    useI18n: () => i18n.global,
    readPreference: () => null, writePreference: () => {}, translateError: value => value, jobStateText: () => '', printerChoiceLabel: choice => choice?.label || '',
    File, Blob, FormData, URL, AbortController, setTimeout, clearTimeout, setInterval: () => 0, clearInterval: () => {},
    appendPhotoUploads, isPhotoFile,
    ...printSettings,
    readLastPrintSettings: () => printSettings.readLastPrintSettings(browser),
    writeLastPrintSettings: value => printSettings.writeLastPrintSettings(value, browser),
    useToast: () => ({ add: () => {} }),
    apiFetch: async url => ({
      ok: true,
      json: async () => url === '/api/printers'
        ? [{ uri: 'ipp://h/printers/a' }, { uri: 'ipp://h/printers/b' }]
        : url === '/api/print-default' ? { preset: siteDefault }
        : url === '/api/print-records' ? [] : url.startsWith('/api/printer-info') ? { mediaSourceSupported: ['tray-1'] } : { ok: true, pages: 1, jobId: '1' }
    }),
    readError: async () => 'error', isOfficeFile: () => false, isOFDFile: () => false,
    watermarkPDFLocally: async input => input,
    paperDimensions: () => ({ width: 210, height: 297 }),
    formatFileSize: () => '', printerLabel: () => '', printerDescription: () => '',
    ...printComponentStubs
  })
  const create = (username = 'alice') => {
    mounted.length = 0
    const scope = effectScope()
    const state = scope.run(() => setupPrintView(component, { session: { username } }))
    return { state, scope }
  }

  const pageSize = { attribute: 'PageSize', value: 'A4', label: 'A4', widthMM: 210, heightMM: 297 }
  const first = create()
  try {
    const s = first.state
    s.printer.value = 'ipp://h/printers/b'
    s.isColor.value = false
    s.duplex.value = 'two-sided-long-edge'
    s.copies.value = 2
    s.watermarkText.value = 'Draft'
    s.mediaSource.value = 'tray-1'
    s.driverOptions.value = { pageSize }
    s.processFile(new File(['%PDF'], 'a.pdf', { type: 'application/pdf' }))
    await s.uploadAndPrint()
    const saved = JSON.parse(storage.get(printSettings.LAST_PRINT_SETTINGS_KEY))
    assert.equal(saved.copies, 2)
    assert.equal(saved.printerUri, 'ipp://h/printers/b')
    assert.ok(!('watermarkText' in saved), 'a one-off watermark is not remembered')

    // 套用另一台打印机保存的预置：参数照搬，驱动选项清空并触发重新匹配。
    const rematch = s.driverRematchKey.value
    s.applyPrintSettings({ ...saved, printerUri: 'ipp://h/printers/other', watermarkText: 'Internal' })
    assert.equal(s.watermarkText.value, 'Internal')
    assert.equal(JSON.stringify(s.driverOptions.value), '{}')
    assert.equal(s.driverRematchKey.value, rematch + 1)
    s.applyPrintSettings(saved)
    assert.equal(JSON.stringify(s.driverOptions.value), JSON.stringify({ pageSize }))
    assert.equal(s.watermarkText.value, '', 'missing fields fall back to defaults')

    s.pageRange.value = '2-3'
    s.resetPrintSettings()
    assert.equal(s.isColor.value, true)
    assert.equal(s.copies.value, 1)
    assert.equal(s.pageRange.value, '')

    // 发票模式会改颜色/缩放，切回标准模式恢复上次设置而不是出厂默认。
    s.switchMode('invoice')
    assert.equal(s.isColor.value, false)
    s.switchMode('standard')
    assert.equal(s.isColor.value, false)
    assert.equal(s.copies.value, 2)
    assert.equal(s.duplex.value, 'two-sided-long-edge')
  } finally {
    first.state.clearFile()
    first.scope.stop()
  }

  // 重新进入页面：先恢复参数，确定打印机后再恢复同一台打印机的驱动选项。
  const second = create()
  try {
    assert.equal(second.state.copies.value, 1, 'nothing is applied before mount')
    await mounted[0]()
    assert.equal(second.state.printer.value, 'ipp://h/printers/a')
    assert.equal(second.state.copies.value, 2)
    assert.equal(JSON.stringify(second.state.driverOptions.value), '{}', 'driver options from another printer are not restored')
  } finally {
    second.scope.stop()
  }

  const sharedSettings = {
    printerUri: 'ipp://h/printers/b',
    copies: 3,
    watermarkText: 'Shared',
    mediaSource: 'tray-1',
    driverOptions: { pageSize }
  }
  siteDefault = { id: 1, name: 'Office', settings: sharedSettings }
  const guest = create('guest')
  try {
    await mounted[0]()
    const s = guest.state
    assert.equal(s.canManagePresets.value, false)
    assert.equal(s.printer.value, sharedSettings.printerUri)
    assert.equal(s.copies.value, 3)
    assert.equal(s.mediaSource.value, 'tray-1')
    assert.equal(s.driverOptions.value.pageSize.value, 'A4')

    s.onPrinterSelect('ipp://h/printers/a')
    s.pageRange.value = '2'
    s.copies.value = 4
    s.resetPrintSettings()
    assert.equal(s.printer.value, sharedSettings.printerUri)
    assert.equal(s.copies.value, 3)
    assert.equal(s.pageRange.value, '')
    assert.equal(s.driverOptions.value.pageSize.value, 'A4')

    s.switchMode('invoice')
    assert.equal(s.printer.value, 'ipp://h/printers/a')
    assert.equal(s.copies.value, 2)
    assert.equal(s.watermarkText.value, '')
    s.switchMode('standard')
    assert.equal(s.printer.value, sharedSettings.printerUri)
    assert.equal(s.copies.value, 3)
    assert.equal(s.watermarkText.value, 'Shared')

    const pending = s.loadDefaultPreset()
    s.updateDefaultPreset(null)
    await pending
    assert.equal(s.defaultPreset.value, null)
  } finally {
    guest.scope.stop()
  }

  siteDefault = { ...siteDefault, settings: { ...sharedSettings, printerUri: 'ipp://h/printers/missing' } }
  const missingQueue = create()
  try {
    await mounted[0]()
    assert.equal(missingQueue.state.printer.value, 'ipp://h/printers/a')
    assert.equal(missingQueue.state.copies.value, 3)
    assert.equal(missingQueue.state.mediaSource.value, 'auto')
    assert.equal(JSON.stringify(missingQueue.state.driverOptions.value), '{}')
  } finally {
    missingQueue.scope.stop()
  }
})

test('Lite submits saved PDFs from history and prepares requested reprint changes in the browser', async () => {
  const { descriptor } = parse(readFileSync(new URL('./PrintView.vue', import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: 'watermarked-print-view-test' }).content
  const source = new File(['%PDF-1.7 source PDF'], 'source.pdf', { type: 'application/pdf' })
  const stamped = new Blob(['watermarked PDF'], { type: 'application/pdf' })
  const scaled = new Blob(['scaled PDF'], { type: 'application/pdf' })
  const reversed = new Blob(['reversed PDF'], { type: 'application/pdf' })
  const requests = []
  const stages = []
  const notices = []
  const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', {
    ref, computed, watch, nextTick, onMounted: () => {}, onUnmounted: () => {},
    useI18n: () => i18n.global,
    readPreference: () => null, writePreference: () => {}, translateError: value => value,
    File, Blob, FormData, URL, AbortController, setTimeout, clearTimeout,
    appendPhotoUploads, isPhotoFile, isOfficeFile, isOFDFile, ...printSettings, ...printComponentStubs,
    useToast: () => ({ add: notice => notices.push(notice) }),
    localStorage: { getItem: () => null, setItem: () => {} },
    capabilities: { nativeConversion: false },
    paperDimensions: () => ({ width: 210, height: 297 }),
    watermarkPDFLocally: async (file, text) => {
      assert.equal(file, source)
      assert.equal(text, '内部资料')
      stages.push('watermark')
      return stamped
    },
    scalePDFLocally: async (file, percent) => {
      assert.equal(file, stamped)
      assert.equal(percent, 80)
      stages.push('scale')
      return scaled
    },
    reverseEvenPDFLocally: async file => {
      assert.equal(file, scaled)
      stages.push('reverse')
      return reversed
    },
    apiFetch: async (url, options) => {
      requests.push({ url, options })
      return {
        ok: true,
        blob: async () => url === '/api/print-records/3/file' ? new Blob(['original Office document']) : source,
        json: async () => url === '/api/print-records'
          ? [{ id: 1, filename: 'source.pdf' }, { id: 2, filename: 'source.jpg', hasRenderedPDF: true }]
          : { ok: true, pages: 2 }
      }
    }
  })
  const scope = effectScope()
  const state = scope.run(() => setupPrintView(component))
  try {
    const printer = 'ipp://localhost:631/printers/test'
    state.printer.value = printer
    state.processFile(source)
    state.watermarkText.value = '内部资料'
    await state.prepareWatermarkedPDF(source, '内部资料')
    assert.equal(state.watermarkedPreview.value.pdf, stamped)
    await state.uploadAndPrint()
    assert.deepEqual(stages, ['watermark'])
    let print = requests.find(request => request.url === '/api/print').options.body
    assert.equal(await print.get('file').text(), await stamped.text())
    assert.equal(print.has('watermark_text'), false)

    await state.handleReprint({ id: 1, printer, sides: 'two-sided-long-edge', printScaling: '80',
      pageSet: 'even-reverse', watermarkText: '内部资料' })
    assert.deepEqual(stages, ['watermark', 'watermark', 'scale', 'reverse'])
    assert.ok(requests.some(request => request.url === '/api/print-records/1/file'))
    assert.ok(!requests.some(request => request.url === '/api/convert' || request.url.endsWith('/reprint')))
    print = requests.filter(request => request.url === '/api/print').at(-1).options.body
    assert.equal(await print.get('file').text(), await reversed.text())
    assert.equal(print.get('sides'), 'one-sided')
    assert.equal(print.get('print_scaling'), 'none')
    assert.equal(print.has('page_set'), false)
    assert.equal(print.has('watermark_text'), false)

    await state.handleReprint({ id: 1, printer, sides: 'two-sided-short-edge', printScaling: 'fit', pageRange: '2' })
    print = requests.filter(request => request.url === '/api/print').at(-1).options.body
    assert.equal(await print.get('file').text(), await source.text())
    assert.equal(print.get('sides'), 'two-sided-short-edge')
    assert.equal(print.get('print_scaling'), 'fit')
    assert.equal(print.get('page_range'), '2')

    await state.handleReprint({ id: 2, printer, sides: 'one-sided', printScaling: 'none' })
    assert.ok(requests.some(request => request.url === '/api/print-records/2/file?variant=rendered'))
    assert.deepEqual(stages, ['watermark', 'watermark', 'scale', 'reverse'])

    const printsBeforeInvalidRecord = requests.filter(request => request.url === '/api/print').length
    await state.handleReprint({ id: 3, printer, sides: 'one-sided', printScaling: 'none' })
    assert.equal(requests.filter(request => request.url === '/api/print').length, printsBeforeInvalidRecord)
    assert.equal(notices.at(-1).description, i18n.global.t('ui.lite_reprint_requires_saved_pdf'))
    assert.ok(!requests.some(request => request.url === '/api/convert' || request.url.endsWith('/reprint')))
  } finally {
    state.clearFile()
    scope.stop()
  }
})

test('reverse even printing submits the prepared preview once and uses one-sided printing', async () => {
  const { descriptor } = parse(readFileSync(new URL('./PrintView.vue', import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: 'reverse-print-view-test' }).content
  for (const scenario of ['lite-preview', 'lite-change-source', 'lite-change-printer', 'lite-batch', 'lite-failed', 'web-approved', 'web-declined']) {
    const lite = scenario.startsWith('lite')
    const failed = ['lite-failed', 'web-approved', 'web-declined'].includes(scenario)
    const cancelled = scenario.startsWith('lite-change-')
    const holdPreview = scenario === 'lite-preview' || cancelled
    const source = new File(['original PDF'], 'original.pdf', { type: 'application/pdf' })
    const prepared = new Blob(['reordered PDF'], { type: 'application/pdf' })
    const requests = []
    const prompts = []
    let attempts = 0
    const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', {
      ref, computed, watch, nextTick, onMounted: () => {}, onUnmounted: () => {},
      useI18n: () => i18n.global,
      readPreference: () => null, writePreference: () => {}, translateError: value => value,
      File, Blob, FormData, URL, AbortController, setTimeout, clearTimeout,
      appendPhotoUploads, isPhotoFile, isOfficeFile, isOFDFile, ...printSettings, ...printComponentStubs,
      useToast: () => ({ add: () => {} }),
      localStorage: { getItem: () => null, setItem: () => {} },
      capabilities: { nativeConversion: !lite },
      paperDimensions: () => ({ width: 210, height: 297 }),
      reverseEvenPDFLocally: async (file, width, height, signal) => {
        attempts++
        assert.equal(file, source)
        assert.deepEqual([width, height, signal.aborted], [297, 210, false])
        if (failed) throw new Error('local reverse failed')
        return prepared
      },
      window: { confirm: message => { prompts.push(message); return scenario === 'web-approved' } },
      apiFetch: async (url, options) => {
        requests.push({ url, options })
        return { ok: true, blob: async () => prepared, json: async () => url === '/api/print-records' ? [] : { ok: true, pages: 2 } }
      }
    })
    const scope = effectScope()
    const state = scope.run(() => setupPrintView(component, {}, !holdPreview))
    try {
      state.printer.value = 'ipp://localhost:631/printers/test'
      state.orientation.value = 'landscape'
      state.duplex.value = 'two-sided-long-edge'
      state.pageSet.value = 'even-reverse'
      if (scenario === 'lite-batch') state.batchFiles.value = [source]
      else state.processFile(source)
      if (holdPreview) {
        assert.equal(await state.prepareReversedPDF(source), prepared)
        assert.equal(state.reversedPreview.value.pdf, prepared)
      }
      const submission = state.uploadAndPrint()
      if (holdPreview) {
        await nextTick()
        assert.equal(state.printing.value, true)
        assert.ok(!requests.some(request => request.url === '/api/print'))
        if (scenario === 'lite-change-source') {
          state.processFile(new File(['replacement PDF'], 'replacement.pdf', { type: 'application/pdf' }))
        } else if (scenario === 'lite-change-printer') {
          state.printer.value = 'ipp://localhost:631/printers/other'
        } else {
          state.settledPreviewUrl.value = state.effectivePreviewUrl.value
        }
      }
      await submission
      assert.equal(state.printing.value, false, scenario)
      assert.equal(attempts, 1, scenario)
      assert.equal(prompts.length, !lite && failed ? 1 : 0, scenario)
      const conversions = requests.filter(request => request.url === '/api/convert')
      assert.equal(conversions.length, scenario === 'web-approved' ? 1 : 0, scenario)
      for (const { options: { body } } of conversions) {
        assert.equal(body.get('reverse_even'), 'true')
        assert.equal(await body.get('file').text(), await source.text())
      }
      const prints = requests.filter(request => request.url === '/api/print')
      assert.equal(prints.length, !cancelled && (!failed || scenario === 'web-approved') ? 1 : 0, scenario)
      for (const { options: { body } } of prints) {
        assert.equal(await body.get('file').text(), await prepared.text())
        assert.equal(body.get('sides'), 'one-sided')
        assert.equal(body.get('duplex'), 'false')
        assert.equal(body.has('page_set'), false)
      }
    } finally {
      state.clearFile()
      scope.stop()
    }
  }
})

test('Lite prepares single, combined and batch photos locally', async () => {
  const { descriptor } = parse(readFileSync(new URL('./PrintView.vue', import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: 'lite-photo-print-view-test' }).content
  for (const mode of ['single-preview', 'combined-direct', 'batch']) {
    const requests = []
    let converted = 0
    const prepared = new Blob(['%PDF prepared photos'], { type: 'application/pdf' })
    const photos = [
      new File(['one'], 'one.jpg', { type: 'image/jpeg' }),
      new File(['two'], 'two.png', { type: 'image/png' })
    ]
    const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', {
      ref, computed, watch, nextTick, onMounted: () => {}, onUnmounted: () => {},
      useI18n: () => i18n.global,
      readPreference: () => null, writePreference: () => {}, translateError: value => value,
      File, Blob, FormData, URL, AbortController,
      appendPhotoUploads, isPhotoFile, isOfficeFile, isOFDFile, ...printSettings, ...printComponentStubs,
      useToast: () => ({ add: () => {} }),
      localStorage: { getItem: () => null, setItem: () => {} },
      capabilities: { nativeConversion: false },
      browserOfficeFormat: () => '',
      paperDimensions: () => ({ width: 102, height: 152 }),
      convertPhotosLocally: async (files, options, rotations, signal) => {
        const expectedFiles = mode === 'combined-direct' ? photos : [photos[converted]]
        assert.deepEqual(Array.from(files), expectedFiles)
        assert.equal(options.perPage, mode === 'combined-direct' ? 2 : 1)
        assert.equal(options.orientation, 'landscape')
        assert.equal(options.fill, true)
        assert.equal(options.compress, true)
        assert.equal(options.photoDate, true)
        assert.equal(signal.aborted, false)
        assert.deepEqual(Array.from(rotations), mode === 'combined-direct' ? [0, 90] : [])
        converted++
        return prepared
      },
      apiFetch: async (url, options) => {
        requests.push({ url, options })
        return { ok: true, json: async () => url === '/api/print-records' ? [] : { ok: true, pages: 1 } }
      }
    })
    const scope = effectScope()
    const state = scope.run(() => setupPrintView(component))
    try {
      state.printer.value = 'ipp://localhost:631/printers/test'
      state.orientation.value = 'landscape'
      state.printScaling.value = 'fill'
      state.compressImages.value = true
      state.photoDateWatermark.value = true
      if (mode === 'batch') {
        state.batchFiles.value = photos
      } else if (mode === 'combined-direct') {
        state.processMultipleImages(photos)
        state.setImagesPerPage(2)
        state.rotateImage(1, 90)
      } else {
        state.processFile(photos[0])
        await state.convertToPdf()
        assert.equal(state.pdfBlob.value, prepared)
      }
      await state.uploadAndPrint()
      const prints = requests.filter(request => request.url === '/api/print')
      assert.equal(prints.length, mode === 'batch' ? 2 : 1)
      assert.equal(converted, prints.length)
      assert.equal(requests.filter(request => request.url === '/api/convert').length, 0)
      for (const { options: { body } } of prints) {
        assert.equal(body.get('file').type, 'application/pdf')
        assert.equal(await body.get('file').text(), await prepared.text())
        assert.equal(body.getAll('files').length, 0)
        assert.equal(body.get('print_scaling'), 'none')
      }
    } finally {
      state.clearFile()
      scope.stop()
    }
  }
})

test('text preview and printing share a PDF in Web and Lite', async () => {
  const { descriptor } = parse(readFileSync(new URL('./PrintView.vue', import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: 'text-print-view-test' }).content
  for (const scenario of ['lite-preview', 'lite-direct', 'lite-quick-text', 'lite-failure', 'web-preview', 'web-declined', 'web-confirmed', 'web-batch']) {
    const lite = scenario.startsWith('lite')
    const failed = ['lite-failure', 'web-declined', 'web-confirmed'].includes(scenario)
    const original = new File(['中文 test'], 'sample.txt', { type: 'text/plain' })
    const prepared = new Blob(['%PDF searchable text'], { type: 'application/pdf' })
    const requests = []
    const confirmations = []
    let attempts = 0
    const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', {
      ref, computed, watch, nextTick, onMounted: () => {}, onUnmounted: () => {},
      useI18n: () => i18n.global,
      readPreference: key => key === 'print_mode' && scenario === 'lite-quick-text' ? 'text' : null,
      writePreference: () => {}, translateError: value => value,
      File, Blob, FormData, URL, AbortController,
      appendPhotoUploads, isPhotoFile, isOfficeFile, isOFDFile, ...printSettings, ...printComponentStubs,
      useToast: () => ({ add: () => {} }),
      localStorage: { getItem: () => null, setItem: () => {} },
      capabilities: { nativeConversion: !lite },
      browserOfficeFormat: () => '',
      paperDimensions: () => ({ width: 210, height: 297 }),
      convertTextLocally: async (file, width, height, signal) => {
        attempts++
        assert.equal(await file.text(), await original.text())
        assert.deepEqual([width, height, signal.aborted], [297, 210, false])
        if (failed) throw new Error('browser text conversion failed')
        return prepared
      },
      window: { confirm: message => { confirmations.push(message); return scenario === 'web-confirmed' } },
      apiFetch: async (url, options) => {
        requests.push({ url, options })
        return { ok: true, blob: async () => prepared, json: async () => url === '/api/print-records' ? [] : { ok: true, pages: 1 } }
      }
    })
    const scope = effectScope()
    const state = scope.run(() => setupPrintView(component))
    try {
      state.printer.value = 'ipp://localhost:631/printers/test'
      state.orientation.value = 'landscape'
      if (scenario === 'web-batch') {
        state.batchFiles.value = [original]
      } else if (scenario === 'lite-quick-text') {
        assert.equal(state.printMode.value, 'text')
        state.quickText.value = await original.text()
        await state.convertQuickText()
        assert.equal(state.pdfBlob.value, prepared)
      } else {
        state.processFile(original)
      }
      if (scenario.endsWith('-preview')) {
        await state.convertToPdf()
        assert.equal(state.pdfBlob.value, prepared)
      }
      await state.uploadAndPrint()
      assert.equal(attempts, 1, scenario)
      assert.equal(confirmations.length, failed && !lite ? 1 : 0, scenario)
      const conversions = requests.filter(({ url }) => url === '/api/convert')
      assert.equal(conversions.length, scenario === 'web-confirmed' ? 1 : 0, scenario)
      if (conversions.length) assert.equal(await conversions[0].options.body.get('file').text(), await original.text())
      const prints = requests.filter(({ url }) => url === '/api/print')
      assert.equal(prints.length, !failed || scenario === 'web-confirmed' ? 1 : 0, scenario)
      if (prints.length) {
        const file = prints[0].options.body.get('file')
        assert.equal(file.type, 'application/pdf')
        assert.equal(await file.text(), await prepared.text())
      }
    } finally {
      state.clearFile()
      scope.stop()
    }
  }
})

test('Office printing uses the prepared PDF and asks before uploading an original', async () => {
  const { descriptor } = parse(readFileSync(new URL('./PrintView.vue', import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: 'legacy-office-print-view-test' }).content
  for (const scenario of ['preview-local', 'declined', 'confirmed', 'batch-local', 'batch-declined',
    'disabled-declined', 'disabled-confirmed', 'batch-disabled-confirmed', 'modern-disabled-declined', 'lite-disabled',
    'replaced-confirmed', 'batch-replaced-confirmed', 'unknown-declined', 'batch-unknown-declined', 'batch-unknown-confirmed']) {
    const requests = []
    const confirms = []
    const notifications = []
    const replaced = scenario.includes('replaced')
    const unknown = scenario.includes('unknown')
    const modern = scenario.startsWith('modern-')
    const lite = scenario.startsWith('lite-')
    const original = new File(['source document bytes'], unknown ? 'sample.unknown' : modern ? 'sample.docx' : 'sample.doc', {
      type: unknown ? 'application/octet-stream' : scenario.startsWith('batch-') ? 'image/jpeg' : 'application/pdf'
    })
    const replacement = new File(['replacement document'], 'replacement.doc')
    const prepared = new Blob(['%PDF browser output'], { type: 'application/pdf' })
    const success = scenario.endsWith('local')
    const acceptsUpload = scenario.endsWith('confirmed')
    let localAttempts = 0
    const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', {
      ref, computed, watch, nextTick, onMounted: () => {}, onUnmounted: () => {},
      useI18n: () => i18n.global,
      readPreference: () => null, writePreference: () => {}, translateError: value => value,
      File, Blob, FormData, URL, AbortController,
      appendPhotoUploads, isPhotoFile, ...printSettings,
      useToast: () => ({ add: notification => notifications.push(notification) }),
      localStorage: { getItem: () => null, setItem: () => {} },
      __CUPS_GO_LEGACY_OFFICE__: modern || !scenario.includes('disabled'),
      __CUPS_GO_OFFICE__: false,
      capabilities: { nativeConversion: !lite },
      browserOfficeFormat: (file, legacy) => file.name.endsWith('.docx') ? 'docx' : legacy ? 'doc' : '',
      isOfficeFile, isOFDFile,
      convertOfficeLocally: async file => {
        localAttempts++
        assert.equal(file, original)
        if (!success) throw new Error('unsupported legacy feature')
        return { pdf: prepared, layoutChanged: true }
      },
      window: { confirm: message => { confirms.push(message); return success || acceptsUpload } },
      apiFetch: async (url, options) => {
        requests.push({ url, options })
        if (url === '/api/convert' && replaced) {
          state.processFile(replacement)
          options.signal?.throwIfAborted()
          return { ok: false, status: 500 }
        }
        return { ok: true, blob: async () => prepared, json: async () => url === '/api/print-records' ? [] : { ok: true, pages: 1 } }
      },
      readError: async () => 'error', paperDimensions: () => ({ width: 210, height: 297 }),
      ...printComponentStubs
    })
    const scope = effectScope()
    const state = scope.run(() => setupPrintView(component))
    try {
      state.printer.value = 'ipp://localhost:631/printers/test'
      if (scenario.startsWith('batch-')) state.batchFiles.value = [original]
      else state.processFile(original)
      if (lite) assert.equal(state.selectedFile.value, null, 'a legacy Office file mislabeled as PDF must not pass the Lite gate')
      if (scenario === 'preview-local') {
        await state.convertToPdf()
        assert.equal(state.pdfBlob.value, prepared)
      }
      if (scenario === 'unknown-declined') await state.convertToPdf()
      else await state.uploadAndPrint()
      assert.equal(localAttempts, unknown || scenario.includes('disabled') ? 0 : 1, scenario)
      assert.equal(confirms.length, lite ? 0 : 1, scenario)
      const conversions = requests.filter(({ url }) => url === '/api/convert')
      assert.equal(conversions.length, acceptsUpload ? 1 : 0, scenario)
      if (acceptsUpload) assert.equal(await conversions[0].options.body.get('file').text(), await original.text())
      if (replaced) {
        assert.equal(conversions[0].options.signal?.aborted, true, scenario)
        assert.equal(state.selectedFile.value, replacement)
        assert.equal(state.pdfBlob.value, null)
        assert.deepEqual(notifications, [])
      }
      const prints = requests.filter(({ url }) => url === '/api/print')
      assert.equal(prints.length, !replaced && (success || acceptsUpload) ? 1 : 0, scenario)
      if (prints.length) {
        assert.equal(await prints[0].options.body.get('file').text(), await prepared.text(), scenario)
        if (!scenario.startsWith('batch-')) assert.equal(state.pdfBlob.value, prepared)
      }
    } finally {
      state.clearFile()
      scope.stop()
    }
  }
})

test('PDF repair uploads only after approval and prepares an image PDF only after confirmation', async () => {
  const { descriptor } = parse(readFileSync(new URL('./PrintView.vue', import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: 'print-pdf-repair-test' }).content
  for (const { browser, failure, missingFont, lite, answers, serverFails, modesExpected, convertExpected, success } of [
    { browser: true, answers: [], modesExpected: ['repair'], success: true },
    { browser: true, failure: true, answers: [true], modesExpected: ['repair'], convertExpected: true, success: true },
    { browser: true, failure: true, serverFails: true, answers: [true, true], modesExpected: ['repair', 'image'], convertExpected: true, success: true },
    { browser: true, failure: true, answers: [false, true], modesExpected: ['repair', 'image'], success: true },
    { browser: true, failure: true, answers: [false, false], modesExpected: ['repair'] },
    { browser: true, missingFont: true, answers: [true], modesExpected: ['repair', 'repair-fonts'], success: true },
    { browser: true, missingFont: true, answers: [false, true], modesExpected: ['repair'], convertExpected: true, success: true },
    { lite: true, missingFont: true, answers: [true], modesExpected: ['repair', 'repair-fonts'], success: true },
    { lite: true, missingFont: true, answers: [false, false], modesExpected: ['repair'] },
    { lite: true, failure: true, answers: [true], modesExpected: ['repair', 'image'], success: true },
    { lite: true, failure: true, answers: [false], modesExpected: ['repair'] },
    { browser: false, answers: [false], modesExpected: [] },
    { browser: false, answers: [true], modesExpected: [], convertExpected: true, success: true }
  ]) {
    const original = new File(['%PDF original'], 'input.pdf', { type: 'application/pdf' })
    const prepared = new Blob(['%PDF prepared'], { type: 'application/pdf' })
    const modes = []
    const uploads = []
    let prompts = 0
    const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', {
      ref, computed, watch, nextTick, onMounted: () => {}, onUnmounted: () => {},
      useI18n: () => i18n.global,
      readPreference: () => null, writePreference: () => {}, translateError: value => value,
      File, Blob, FormData, URL, AbortController,
      appendPhotoUploads, isPhotoFile, isOfficeFile, isOFDFile, ...printSettings,
      useToast: () => ({ add: () => {} }),
      __CUPS_GO_PDF_REPAIR__: browser,
      capabilities: { nativeConversion: !lite },
      preparePDFLocally: async (file, mode) => {
        assert.equal(file, original)
        modes.push(mode)
        if (missingFont && mode === 'repair') throw Object.assign(new Error('missing PDF font'), { code: 'PDF_MISSING_FONT' })
        if (failure && mode === 'repair') throw new Error('unsupported vector repair')
        if (mode === 'image' || mode === 'repair-fonts') assert.equal(answers[prompts - 1], true)
        return prepared
      },
      window: { confirm: () => answers[prompts++] },
      apiFetch: async (url, options) => {
        uploads.push({ url, options })
        if (url === '/api/convert') {
          assert.equal(prompts, missingFont ? 2 : 1)
          assert.equal(answers[prompts - 1], true)
          if (serverFails) return { ok: false, status: 500 }
        }
        return { ok: true, blob: async () => prepared, json: async () => url === '/api/print-records' ? [] : { ok: true, pages: 1 } }
      },
      readError: async () => 'error', paperDimensions: () => ({ width: 210, height: 297 }),
      ...printComponentStubs
    })
    const scope = effectScope()
    const state = scope.run(() => setupPrintView(component))
    try {
      state.printer.value = 'ipp://localhost:631/printers/test'
      state.processFile(original)
      await state.repairPDF()
      const expected = success ? prepared : original
      assert.deepEqual(modes, modesExpected)
      assert.equal(prompts, answers.length)
      assert.equal(state.pdfBlob.value, expected)
      const conversions = uploads.filter(({ url }) => url === '/api/convert')
      assert.equal(conversions.length, convertExpected ? 1 : 0)
      if (conversions.length) assert.equal(await conversions[0].options.body.get('file').text(), await original.text())
      await state.uploadAndPrint()
      const print = uploads.find(({ url }) => url === '/api/print')
      assert.ok(print)
      assert.equal(await print.options.body.get('file').text(), await expected.text())
    } finally {
      state.clearFile()
      scope.stop()
    }
  }
})

test('browser composition prints its preview PDF and uploads originals only after consent', async () => {
  const { descriptor } = parse(readFileSync(new URL('./PrintView.vue', import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: 'browser-compose-test' }).content
  const inputs = [new File(['source A'], 'invoice.pdf', { type: 'application/pdf' }),
    new File(['source B'], 'photo.png', { type: 'image/png' })]
  for (const item of [
    { mode: 'invoice', lite: false, local: true },
    { mode: 'id_card', lite: true, local: true },
    { mode: 'invoice', lite: true, local: false },
    { mode: 'invoice', lite: false, local: false, consent: false },
    { mode: 'invoice', lite: false, local: false, consent: true }
  ]) {
    const calls = []
    const prompts = []
    const preview = new Blob(['finished preview'], { type: 'application/pdf' })
    const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', {
      ref, computed, watch, nextTick, onMounted: () => {}, onUnmounted: () => {},
      useI18n: () => i18n.global,
      capabilities: { nativeConversion: !item.lite },
      File, Blob, FormData, URL, AbortController,
      ...printSettings, ...printComponentStubs, isPhotoFile,
      readPreference: () => null, writePreference: () => {}, translateError: value => value,
      window: { confirm: message => { prompts.push(message); return !!item.consent } },
      useToast: () => ({ add: () => {} }),
      apiFetch: async (path, options) => {
        calls.push([path, options])
        return { ok: true, blob: async () => preview, json: async () => [] }
      },
      readError: async () => 'error',
      composeDocumentsLocally: async (files, mode, paper) => {
        assert.equal(mode, item.mode)
        assert.equal(paper, item.mode === 'id_card' ? 'A5' : 'A4')
        assert.equal(files.length, 2)
        if (!item.local) throw new Error('browser conversion failed')
        return { pdf: preview }
      }
    })
    const scope = effectScope()
    const state = scope.run(() => setupPrintView(component))
    try {
      state.printMode.value = item.mode
      state.printer.value = 'ipp://host/printers/main'
      if (item.mode === 'invoice') {
        state.addInvoiceFiles(inputs)
      } else {
        state.onIdCardFront(inputs[0])
        state.onIdCardBack(inputs[1])
        state.setIdCardPaper('A5')
      }
      await state.composeAndPreview()
      assert.equal(prompts.length, !item.local && !item.lite ? 1 : 0)
      const fallback = calls.filter(([path]) => path === '/api/compose')
      assert.equal(fallback.length, item.consent ? 1 : 0)
      if (fallback.length) {
        const sources = fallback[0][1].body.getAll('files')
        assert.deepEqual(sources.map(file => file.name), inputs.map(file => file.name))
        assert.deepEqual(await Promise.all(sources.map(file => file.text())), await Promise.all(inputs.map(file => file.text())))
      }
      if (item.local || item.consent) {
        assert.equal(state.pdfBlob.value, preview)
        await state.uploadAndPrint()
        const [, upload] = calls.find(([path]) => path === '/api/print')
        assert.equal(await upload.body.get('file').text(), await preview.text())
        assert.equal(upload.body.get('paper_size'), item.mode === 'id_card' ? 'A5' : 'A4')
      } else {
        assert.equal(state.pdfBlob.value, null)
      }
    } finally {
      state.clearFile()
      scope.stop()
    }
  }
})

test('changing composition inputs cancels pending work and suppresses stale uploads or previews', async () => {
  const { descriptor } = parse(readFileSync(new URL('./PrintView.vue', import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: 'cancel-compose-test' }).content
  let finish
  let signal
  const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', {
    capabilities: { nativeConversion: true },
    ref, computed, watch, nextTick, onMounted: () => {}, onUnmounted: () => {},
    useI18n: () => i18n.global,
    File, Blob, FormData, URL, AbortController,
    ...printSettings, ...printComponentStubs, isPhotoFile,
    readPreference: () => null, writePreference: () => {}, translateError: value => value,
    window: { confirm: () => assert.fail('stale composition requested upload approval') },
    useToast: () => ({ add: () => {} }),
    apiFetch: async () => assert.fail('stale files were uploaded'),
    composeDocumentsLocally: (_files, _mode, _paper, _legacy, abortSignal) => {
      signal = abortSignal
      return new Promise(resolve => { finish = resolve })
    }
  })
  const scope = effectScope()
  const state = scope.run(() => setupPrintView(component))
  try {
    state.printMode.value = 'invoice'
    state.addInvoiceFiles([new File(['original'], 'invoice.pdf')])
    const pending = state.composeAndPreview()
    state.removeInvoiceFile(0)
    assert.equal(signal.aborted, true)
    finish({ pdf: new Blob(['stale PDF']) })
    await pending
    assert.equal(state.pdfBlob.value, null)
    assert.equal(state.composing.value, false)
  } finally {
    state.clearFile()
    scope.stop()
  }
})

test('custom scaling submits the scaled preview once and confirms server fallback', async () => {
  const { descriptor } = parse(readFileSync(new URL('./PrintView.vue', import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: 'local-pdf-scale-test' }).content
  for (const [lite, local, consent] of [[true, true, false], [false, false, true], [false, false, false], [true, false, false]]) {
    const calls = []
    const scales = []
    const prompts = []
    const original = new File(['original PDF'], 'source.pdf', { type: 'application/pdf' })
    const output = new Blob(['scaled PDF'], { type: 'application/pdf' })
    const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', {
      ref, computed, watch, nextTick, onMounted: () => {}, onUnmounted: () => {},
      capabilities: { nativeConversion: !lite },
      __CUPS_GO_LEGACY_OFFICE__: lite,
      useI18n: () => i18n.global,
      File, Blob, FormData, URL, AbortController, setTimeout, clearTimeout,
      readPreference: () => null, writePreference: () => {}, translateError: value => value,
      ...printSettings, ...printComponentStubs, isPhotoFile,
      useToast: () => ({ add: () => {} }),
      window: { confirm: message => { prompts.push(message); return consent } },
      isOFDFile: () => false,
      browserOfficeFormat: (file, includeLegacy) => includeLegacy ? /\.(doc|xls|ppt)$/i.exec(file.name)?.[1] : '',
      scalePDFLocally: async (source, percent) => {
        assert.equal(source, original)
        scales.push(percent)
        if (!local) throw new Error('scale unavailable locally')
        return output
      },
      apiFetch: async (url, options) => {
        calls.push({ url, options })
        return { ok: true, blob: async () => output, json: async () => url === '/api/print-records' ? [] : { ok: true, pages: 1 } }
      }
    })
    const scope = effectScope()
    const state = scope.run(() => setupPrintView(component))
    try {
      if (lite) {
        for (const format of ['doc', 'xls', 'ppt']) {
          state.selectedFile.value = new File([], `legacy.${format}`)
          assert.equal(state.canConvert.value, true)
        }
      }
      state.selectedFile.value = original
      state.pdfBlob.value = original
      state.printer.value = 'ipp://localhost:631/printers/scale'
      state.applyPrintSettings({ printScaling: 'custom', scalePercent: 65 })
      assert.equal(state.printScaling.value, 'custom')
      await state.uploadAndPrint()
      assert.deepEqual(scales, [65])
      assert.equal(prompts.length, !local && !lite ? 1 : 0)
      const conversions = calls.filter(c => c.url === '/api/convert')
      assert.equal(conversions.length, consent ? 1 : 0)
      if (consent) {
        assert.equal(conversions[0].options.body.get('scale_percent'), '65')
        assert.equal(await conversions[0].options.body.get('file').text(), 'original PDF')
      }
      const prints = calls.filter(c => c.url === '/api/print')
      if (local || consent) {
        assert.equal(prints.length, 1)
        const form = prints[0].options.body
        assert.equal(form.get('print_scaling'), 'none')
        assert.equal(await form.get('file').text(), await output.text())
        assert.equal(state.scaledPreview.value.pdf, output)
        assert.equal(state.pdfBlob.value, original)
        state.scalePercent.value = 100
        assert.equal(state.scaledPreview.value, null)
      } else {
        assert.equal(prints.length, 0)
        assert.equal(state.pdfBlob.value, original)
      }
    } finally {
      state.clearFile()
      scope.stop()
    }
  }
})

test('PDF preprocessing needs consent and only a successful current request can change the printed PDF', async () => {
  const { descriptor } = parse(readFileSync(new URL('./PrintView.vue', import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: 'print-pdf-preprocess-test' }).content
  for (const scenario of ['ok', 'original', 'failed', 'timeout', 'disabled', 'unchanged', 'missing-header', 'invalid', 'declined', 'lite', 'reselected']) {
    const lite = scenario === 'lite'
    const original = new File(['%PDF original'], '原始文件.PDF')
    const repaired = new Blob(['%PDF repaired'], { type: 'application/pdf' })
    const processed = new Blob(['%PDF processed'], { type: 'application/pdf' })
    const uploads = []
    let availabilityChecks = 0
    let prompts = 0
    let repairs = 0
    let finishRequest
    const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', {
      ref, computed, watch, nextTick, onMounted: () => {}, onUnmounted: () => {},
      useI18n: () => i18n.global,
      readPreference: () => null, writePreference: () => {}, translateError: value => value,
      File, Blob, FormData, URL, AbortController,
      appendPhotoUploads, isPhotoFile, isOfficeFile, isOFDFile, ...printSettings,
      useToast: () => ({ add: () => {} }),
      capabilities: { nativeConversion: !lite }, __CUPS_GO_PDF_REPAIR__: true,
      preparePDFLocally: async () => { repairs++; return repaired },
      window: { confirm: () => { prompts++; return scenario !== 'declined' } },
      fetch: async () => {
        availabilityChecks++
        return { ok: true, json: async () => ({ preprocessAvailable: true }) }
      },
      apiFetch: async (url, options) => {
        uploads.push({ url, options })
        if (url !== '/api/convert') return { ok: true, json: async () => url === '/api/print-records' ? [] : { jobId: 1, pages: 1 } }
        const status = ['original', 'invalid', 'reselected'].includes(scenario) ? 'ok' : scenario
        return {
          ok: true,
          headers: new Headers(scenario === 'missing-header' ? {} : { 'X-Preprocess-Status': status }),
          blob: async () => {
            if (scenario === 'reselected') await new Promise(resolve => { finishRequest = resolve })
            return scenario === 'invalid' ? new Blob(['error'], { type: 'text/html' }) : processed
          }
        }
      },
      readError: async () => 'error', paperDimensions: () => ({ width: 210, height: 297 }),
      ...printComponentStubs
    })
    const scope = effectScope()
    const state = scope.run(() => setupPrintView(component))
    try {
      state.printer.value = 'ipp://localhost/printers/test'
      state.processFile(original)
      await state.loadPreprocessAvailability()
      assert.equal(availabilityChecks, lite ? 0 : 1, scenario)
      assert.equal(state.preprocessAvailable.value, !lite, scenario)
      if (lite) state.preprocessAvailable.value = true
      const skipRepair = ['original', 'reselected'].includes(scenario)
      if (!skipRepair) await state.repairPDF()
      const source = skipRepair ? original : repaired
      const pending = state.applyPreprocess()
      if (scenario === 'reselected') {
        await nextTick()
        assert.equal(state.preprocessApplying.value, true)
        await state.uploadAndPrint()
        await state.repairPDF()
        assert.equal(repairs, 0)
        assert.equal(uploads.length, 1)
        state.processFile(original)
        assert.equal(uploads[0].options.signal.aborted, true)
        finishRequest()
      }
      await pending
      const success = ['ok', 'original'].includes(scenario)
      assert.equal(state.preprocessApplying.value, false, scenario)
      assert.equal(state.preprocessApplied.value, success, scenario)
      if (success) {
        await state.applyPreprocess()
        await state.repairPDF()
      }
      assert.equal(repairs, skipRepair ? 0 : 1, scenario)
      assert.equal(prompts, lite ? 0 : 1, scenario)
      const conversions = uploads.filter(r => r.url === '/api/convert')
      assert.equal(conversions.length, lite || scenario === 'declined' ? 0 : 1, scenario)
      if (conversions.length) {
        const body = conversions[0].options.body
        assert.equal(body.get('preprocess'), 'true')
        assert.equal(body.get('file').name, original.name)
        assert.equal(await body.get('file').text(), await source.text())
      }
      const expected = success ? processed : source
      assert.equal(state.pdfBlob.value, expected, scenario)
      await nextTick()
      await state.uploadAndPrint()
      const prints = uploads.filter(r => r.url === '/api/print')
      assert.equal(prints.length, 1, scenario)
      assert.equal(prints[0].options.body.has('preprocess'), false)
      assert.equal(await prints[0].options.body.get('file').text(), await expected.text(), scenario)
    } finally {
      state.clearFile()
      scope.stop()
    }
  }
})
