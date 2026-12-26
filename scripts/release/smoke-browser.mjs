import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { sep } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const [baseURL, variant, fixturesDir] = process.argv.slice(2)
assert.ok(baseURL && ['web', 'lite'].includes(variant) && fixturesDir && process.env.SMOKE_PLAYWRIGHT,
  'Pass the Web URL, variant, and fixture directory, and set SMOKE_PLAYWRIGHT')
const { chromium } = createRequire(import.meta.url)(process.env.SMOKE_PLAYWRIGHT)
const frontendRequire = createRequire(new URL('../../frontend/package.json', import.meta.url))
const pdfjsEntry = pathToFileURL(frontendRequire.resolve('pdfjs-dist/legacy/build/pdf.mjs'))
const { getDocument, OPS } = await import(pdfjsEntry.href)
const standardFontDataUrl = fileURLToPath(new URL('../../standard_fonts/', pdfjsEntry))
const corpus = pathToFileURL(fixturesDir + sep)
const fixtures = [
  ['legacy/SampleDoc.doc', 2],
  ['office/SampleDoc.docx', 2],
  ['legacy/SampleSS.xls', 2],
  ['office/SampleSS.xlsx', 2],
  ['legacy/SampleShow.ppt', 2],
  ['office/SampleShow.pptx', 2],
  ['office/hello.ofd', 1],
  ['office/plain-text.txt', 1]
]
const { ui } = frontendRequire('./src/locales/en.json')
const layoutWarning = ui.office_local_layout_changed
const fontWarning = ui.pdf_font_replacement_confirm
const imageWarning = ui.pdf_image_fallback_confirm
const uploadWarning = ui.local_conversion_failed_confirm_upload

async function withPrintPage(context, name, handleDialog, check, allowUpload = () => false) {
  const page = await context.newPage()
  const blocked = []
  const unexpectedDialogs = []
  try {
    await page.addInitScript(() => {
      localStorage.removeItem('print_settings_last')
      localStorage.removeItem('print_mode')
    })
    await page.route('**/api/**', async route => {
      const request = route.request()
      const path = new URL(request.url()).pathname
      const multipart = request.headers()['content-type']?.startsWith('multipart/form-data')
      if (multipart && path !== '/api/print' && !allowUpload(path)) {
        blocked.push(path)
        await route.abort()
        return
      }
      await route.continue()
    })
    page.on('dialog', async dialog => {
      const action = dialog.type() === 'confirm' && handleDialog(dialog.message())
      if (!action) unexpectedDialogs.push(dialog.message())
      if (action === 'accept') await dialog.accept()
      else await dialog.dismiss()
    })
    await page.goto('/#/print')
    await check(page)
  } catch (error) {
    throw new Error(`${name}: ${error.message}`, { cause: error })
  } finally {
    await page.close()
    assert.deepEqual(blocked, [], `${name}: attempted an unexpected upload`)
    assert.deepEqual(unexpectedDialogs, [], `${name}: unexpected confirmation`)
  }
}

function previewHash(page) {
  return page.locator('a[download][href^="blob:"]').evaluate(async link => {
    const bytes = await (await fetch(link.href)).arrayBuffer()
    const hash = await crypto.subtle.digest('SHA-256', bytes)
    return Array.from(new Uint8Array(hash), value => value.toString(16).padStart(2, '0')).join('')
  })
}

async function submittedFile(request) {
  const form = await new Response(request.postDataBuffer(), {
    headers: { 'content-type': request.headers()['content-type'] }
  }).formData()
  const uploadedFiles = [...form.values()].filter(value => typeof value !== 'string')
  assert.equal(uploadedFiles.length, 1, 'request submits one file')
  assert.equal(form.get('file'), uploadedFiles[0])
  return uploadedFiles[0]
}

function verifyCUPSJob(jobURI, pdf) {
  const id = String(jobURI).split('/').at(-1)
  assert.match(id, /^\d+$/)
  const container = process.env.SMOKE_CUPS_CONTAINER
  if (!container) return
  const spool = `/var/spool/cups/d${id.padStart(5, '0')}-001`
  const output = execFileSync('docker', ['exec', '--user', '0', container, 'sha256sum', spool], { encoding: 'utf8' })
  assert.equal(output.split(/\s+/)[0], createHash('sha256').update(pdf).digest('hex'),
    `CUPS spool for job ${id} contains the submitted PDF`)
}

async function printPreview(page, expectedPages, hashPreview = previewHash) {
  await page.waitForFunction(() => Array.from(document.querySelectorAll('canvas')).some(canvas => {
    if (!canvas.style.width || !canvas.getBoundingClientRect().width) return false
    const { data } = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height)
    return data.some((value, index) => index % 4 === 0 && value < 240 && data[index + 3] > 0)
  }), undefined, { polling: 200 })
  const hash = await hashPreview(page)
  const [response] = await Promise.all([
    page.waitForResponse(reply => new URL(reply.url()).pathname === '/api/print' && reply.request().method() === 'POST'),
    page.getByRole('button', { name: 'Start printing', exact: true }).click()
  ])
  return checkPrintResponse(response, expectedPages, hash)
}

async function checkPrintResponse(response, expectedPages, hash) {
  const file = await submittedFile(response.request())
  assert.match(file.name, /\.pdf$/i)
  const pdf = Buffer.from(await file.arrayBuffer())
  assert.equal(pdf.subarray(0, 5).toString(), '%PDF-')
  assert.equal(createHash('sha256').update(pdf).digest('hex'), hash, 'print and preview use identical bytes')
  assert.ok(response.ok(), `print returned ${response.status()}: ${await response.text()}`)
  const result = await response.json()
  assert.equal(result.ok, true)
  assert.equal(result.pages, expectedPages)
  verifyCUPSJob(result.jobId, pdf)
  return pdf
}

async function checkServerFallback(context) {
  const name = 'SampleDoc.doc'
  const original = await readFile(new URL(`legacy/${name}`, corpus))
  let acceptFallback = false
  let prompts = 0
  let uploads = 0
  function handleDialog(message) {
    if (message !== uploadWarning) return
    prompts++
    return acceptFallback ? 'accept' : 'dismiss'
  }
  function allowUpload(path) {
    if (path !== '/api/convert' || !acceptFallback || prompts !== 2 || uploads !== 0) return false
    uploads++
    return true
  }
  await withPrintPage(context, 'Web server fallback', handleDialog, async page => {
    await page.route(url => url.pathname === '/docconvert/docconvert.wasm', route => route.abort())
    await page.evaluate(() => {
      const fetchFromServer = window.fetch.bind(window)
      window.fetch = async (input, options) => {
        const response = await fetchFromServer(input, options)
        if (response.ok && new URL(response.url).pathname === '/api/convert') {
          window.smokeConversionHash = response.clone().arrayBuffer()
            .then(bytes => crypto.subtle.digest('SHA-256', bytes))
            .then(hash => Array.from(new Uint8Array(hash)))
        }
        return response
      }
    })
    // An in-memory File keeps the source bytes available in Chromium's network trace.
    await page.locator('input[type=file]').setInputFiles({ name, mimeType: 'application/msword', buffer: original })
    const convert = page.getByRole('button', { name: 'Convert to PDF', exact: true })
    await convert.click()
    await convert.and(page.locator(':enabled')).waitFor()
    assert.equal(prompts, 1)
    assert.equal(uploads, 0)
    assert.equal(await page.locator('a[download][href^="blob:"]').count(), 0)

    acceptFallback = true
    const [response] = await Promise.all([
      page.waitForResponse(reply => new URL(reply.url()).pathname === '/api/convert' && reply.request().method() === 'POST'),
      convert.click()
    ])
    assert.ok(response.ok(), `server conversion returned ${response.status()}: ${response.ok() ? '' : await response.text()}`)
    assert.equal(uploads, 1)
    const upload = await submittedFile(response.request())
    assert.equal(upload.name, name)
    const uploadedHash = createHash('sha256').update(Buffer.from(await upload.arrayBuffer())).digest('hex')
    const originalHash = createHash('sha256').update(original).digest('hex')
    assert.equal(uploadedHash, originalHash, 'server receives the approved original')
    const printedHash = createHash('sha256').update(await printPreview(page, 2)).digest('hex')
    const returnedHash = Buffer.from(await page.evaluate(() => window.smokeConversionHash)).toString('hex')
    assert.equal(printedHash, returnedHash, 'print uses the PDF returned by the server')
    console.log('Web server fallback: declined without upload, approved original converted and PDF submitted')
  }, allowUpload)
}

async function inspectPDF(pdf, check) {
  const task = getDocument({ data: Uint8Array.from(pdf), standardFontDataUrl, useSystemFonts: false })
  try {
    await check(await task.promise)
  } finally {
    await task.destroy()
  }
}

async function checkFixture(context, file, expectedPages) {
  await withPrintPage(context, file, message => message === layoutWarning && 'accept', async page => {
    const documentAssets = new Map()
    page.on('request', request => {
      const url = new URL(request.url())
      if (url.pathname === '/docconvert-worker.js' || url.pathname.startsWith('/docconvert/')) {
        documentAssets.set(url.pathname, url.searchParams.get('v'))
      }
    })
    await page.locator('input[type=file]').setInputFiles(fileURLToPath(new URL(file, corpus)))
    await page.getByRole('button', { name: 'Convert to PDF', exact: true }).click()
    const pdf = await printPreview(page, expectedPages)
    await inspectPDF(pdf, async doc => {
      assert.equal(doc.numPages, expectedPages)
      const pages = await Promise.all(Array.from({ length: doc.numPages }, (_, i) => doc.getPage(i + 1)))
      const contents = await Promise.all(pages.map(source => source.getTextContent()))
      assert.ok(contents.some(content => content.items.some(item => item.str?.trim())), 'PDF contains searchable text')
      if (file === 'office/SampleDoc.docx') {
        assert.ok(![...documentAssets.keys()].some(name => name.includes('/docx-fonts/')), 'minimal build needs no bundled Office substitutes')
        const secondPage = contents[1].items.map(item => item.str).join('')
        assert.equal(secondPage.split('’').length - 1, 2, 'page 2 contains both searchable curly apostrophes')
      }
      if (file === 'office/hello.ofd') {
        const revision = documentAssets.get('/docconvert-worker.js')
        assert.match(revision, /^[a-f0-9]{64}$/, 'document worker is loaded by asset revision')
        for (const asset of ['wasm_exec.js', 'docconvert.wasm', 'NotoSansSC.ttf']) {
          assert.equal(documentAssets.get(`/docconvert/${asset}`), revision, `${asset} uses the worker revision`)
        }
        // The compact fallback may split words into several PDF.js runs.
        const text = contents[0].items.map(item => item.str).join('').replace(/\s/g, '')
        assert.equal(text, 'Hello,World!欢迎使用OFD')
        assert.match(pdf.toString('latin1'), /\/BaseFont\s*\/[A-Z]{6}\+NotoSansSC-Regular\b/, 'printed OFD embeds the CJK fallback')
      }
    })
    console.log(`${file}: ${expectedPages} page(s), searchable PDF matches the preview`)
    if (file === 'office/plain-text.txt') {
      await page.getByText('plain-text.pdf', { exact: true }).first().click()
      await page.getByRole('button', { name: 'Print again', exact: true }).click()
      const [response] = await Promise.all([
        page.waitForResponse(reply => new URL(reply.url()).pathname === '/api/print' && reply.request().method() === 'POST'),
        page.getByRole('button', { name: 'Confirm printing', exact: true }).click()
      ])
      assert.ok(response.ok(), `reprint returned ${response.status()}: ${await response.text()}`)
      const result = await response.json()
      assert.equal(result.pages, expectedPages)
      const reprinted = await submittedFile(response.request())
      assert.deepEqual(Buffer.from(await reprinted.arrayBuffer()), pdf, 'reprint submits the saved prepared PDF unchanged')
      verifyCUPSJob(result.jobId, pdf)
      console.log('Web Lite history reprint submitted the saved PDF unchanged.')
    }
  })
}

async function checkLocalPreviewFallback(context) {
  await withPrintPage(context, 'Web Lite WASM preview', message => message === layoutWarning && 'accept', async page => {
    let blockedWorkers = 0
    await page.route('**/pdf.worker*.mjs', route => {
      blockedWorkers++
      return route.abort()
    })
    await page.locator('input[type=file]').setInputFiles(fileURLToPath(new URL('legacy/SampleDoc.doc', corpus)))
    await page.getByRole('button', { name: 'Convert to PDF', exact: true }).click()
    const preview = page.getByRole('img', { name: 'Preview', exact: true })
    await preview.waitFor({ state: 'visible' })
    const first = await preview.getAttribute('src')
    assert.match(first, /^blob:/)
    await page.getByRole('button', { name: 'Next page', exact: true }).click()
    await page.waitForFunction(previous => {
      const image = document.querySelector('img[alt="Preview"]')
      return image?.src.startsWith('blob:') && image.src !== previous && image.complete && image.naturalWidth > 0
    }, first)
    assert.ok(blockedWorkers > 0, 'PDF.js worker was blocked during the preview')
    console.log('Web Lite rendered and paged through a PDF locally with the Go WASM fallback.')
  })
}

// Use ASCII so byte offsets in the PDF cross-reference table match string lengths.
function vectorFixture(font, labels = ['Vector repair smoke']) {
  const pageRefs = labels.map((_, index) => `${4 + index * 2} 0 R`)
  const objects = [
    '<< /Type /Catalog /Pages 2 0 R >>',
    `<< /Type /Pages /Kids [${pageRefs.join(' ')}] /Count ${labels.length} >>`,
    `<< /Type /Font /Subtype /Type1 /BaseFont /${font} /Encoding /WinAnsiEncoding >>`,
    ...labels.flatMap((label, index) => {
      const drawing = `0 0 0 RG 12 20 m 180 20 l S\nBT /F1 16 Tf 12 40 Td (${label}) Tj ET\n`
      return [
        `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Resources << /Font << /F1 3 0 R >> >> /Contents ${5 + index * 2} 0 R >>`,
        `<< /Length ${drawing.length} >>\nstream\n${drawing}endstream`
      ]
    })
  ]
  let pdf = '%PDF-1.4\n'
  const offsets = objects.map((object, index) => {
    const offset = pdf.length
    pdf += `${index + 1} 0 obj\n${object}\nendobj\n`
    return `${String(offset).padStart(10, '0')} 00000 n \n`
  })
  const size = objects.length + 1
  return Buffer.from(`${pdf}xref\n0 ${size}\n0000000000 65535 f \n${offsets.join('')}trailer\n<< /Size ${size} /Root 1 0 R >>\nstartxref\n${pdf.length}\n%%EOF\n`)
}

async function checkPrintAfterPreviewFailure(context) {
  await withPrintPage(context, 'Web Lite print after preview failure', () => {}, async page => {
    const worker = Promise.withResolvers()
    const buffer = vectorFixture('Helvetica')
    let submissions = 0
    await page.route('**/pdf.worker*.mjs', async route => {
      await worker.promise
      await route.abort()
    })
    await page.route(url => url.pathname === '/docconvert/docconvert.wasm', route => route.abort())
    await page.route('**/api/print', route => {
      submissions++
      return route.continue()
    })
    try {
      await page.locator('input[type=file]').setInputFiles({ name: 'unrenderable-preview.pdf', mimeType: 'application/pdf', buffer })
      const printed = page.waitForResponse(reply => new URL(reply.url()).pathname === '/api/print' && reply.request().method() === 'POST')
      const print = page.getByRole('button', { name: 'Start printing', exact: true })
      await print.click()
      await print.and(page.locator(':disabled')).waitFor()
      assert.equal(submissions, 0, 'print waits while the preview attempts to render')
      worker.resolve()
      const pdf = await checkPrintResponse(await printed, 1, createHash('sha256').update(buffer).digest('hex'))
      assert.deepEqual(pdf, buffer)
      assert.equal(submissions, 1)
      await page.getByText('Could not load PDF preview', { exact: true }).waitFor()
    } finally {
      worker.resolve()
    }
    console.log('Web Lite printed the prepared PDF unchanged after both preview renderers failed.')
  })
}

async function checkScaleAndReverse(context) {
  await withPrintPage(context, 'Web Lite scaling and reverse order', () => {}, async page => {
    const buffer = vectorFixture('Helvetica', ['Page one', 'Page two', 'Page three', 'Page four'])
    await page.locator('input[type=file]').setInputFiles({ name: 'pages.pdf', mimeType: 'application/pdf', buffer })
    const download = page.locator('a[download][href^="blob:"]')
    const original = await download.getAttribute('href')
    await page.getByRole('button', { name: /^Advanced options/ }).click()
    await page.getByRole('combobox', { name: 'Scaling', exact: true }).click()
    await page.getByRole('option', { name: 'Custom', exact: true }).click()
    await page.locator('input[type=number][min="10"][max="400"]').fill('65')
    await page.waitForFunction(previous => {
      const href = document.querySelector('a[download][href^="blob:"]')?.href
      return href && href !== previous
    }, original)
    await page.route('**/pdf.worker*.mjs', async route => {
      await new Promise(resolve => setTimeout(resolve, 400))
      await route.continue()
    })
    await page.evaluate(() => {
      const originalFetch = window.fetch.bind(window)
      window.fetch = (url, options) => {
        if (url === '/api/print' && options?.method === 'POST') {
          const canvas = Array.from(document.querySelectorAll('canvas')).find(node => {
            return node.style.width && node.getBoundingClientRect().width
          })
          const pixels = canvas?.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data
          window.smokePreviewWasDrawn = pixels?.some((value, index) =>
            index % 4 === 0 && value < 240 && pixels[index + 3] > 0)
          const href = document.querySelector('a[download][href^="blob:"]')?.href
          window.smokePreviewAtPrint = originalFetch(href).then(response => response.arrayBuffer())
            .then(bytes => crypto.subtle.digest('SHA-256', bytes))
            .then(hash => Array.from(new Uint8Array(hash)))
        }
        return originalFetch(url, options)
      }
    })
    const [response] = await Promise.all([
      page.waitForResponse(reply => new URL(reply.url()).pathname === '/api/print' && reply.request().method() === 'POST'),
      page.getByText('Even pages (reverse order)', { exact: true }).click()
        .then(() => page.getByRole('button', { name: 'Start printing', exact: true }).click())
    ])
    assert.equal(await page.evaluate(() => window.smokePreviewWasDrawn), true, 'preview rendered before printing')
    const hash = Buffer.from(await page.evaluate(() => window.smokePreviewAtPrint)).toString('hex')
    const pdf = await checkPrintResponse(response, 2, hash)
    await inspectPDF(pdf, async doc => {
      assert.equal(doc.numPages, 2)
      for (const [index, label] of ['Page four', 'Page two'].entries()) {
        const source = await doc.getPage(index + 1)
        const content = await source.getTextContent()
        const text = content.items.find(item => item.str === label)
        assert.ok(text, `page ${index + 1} contains ${label}`)
        assert.ok(Math.abs(text.transform[3] - 10.4) < 0.01, '16 pt text was scaled to 65%')
      }
    })
    console.log('Web Lite submitted the scaled PDF in reverse even-page order, matching the preview.')
  })
}

async function checkInvoiceComposition(context) {
  await withPrintPage(context, 'Web Lite invoice composition', () => {}, async page => {
    await page.evaluate(() => {
      const createObjectURL = URL.createObjectURL.bind(URL)
      URL.createObjectURL = blob => {
        const url = createObjectURL(blob)
        if (blob.type === 'application/pdf') window.smokeComposedPreview = url
        return url
      }
    })
    await page.getByText('Invoice printing', { exact: true }).click()
    const invoices = ['Invoice A', 'Invoice B'].map(label => ({
      name: `${label}.pdf`, mimeType: 'application/pdf', buffer: vectorFixture('Helvetica', [label])
    }))
    await page.locator('input[type=file][multiple]').setInputFiles(invoices)
    await page.getByRole('button', { name: 'Merge preview (2 files)', exact: true }).click()
    const pdf = await printPreview(page, 1, async page => {
      const digest = await page.evaluate(async () => {
        const bytes = await (await fetch(window.smokeComposedPreview)).arrayBuffer()
        return Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', bytes)))
      })
      return Buffer.from(digest).toString('hex')
    })
    await inspectPDF(pdf, async doc => {
      assert.equal(doc.numPages, 1)
      const content = await (await doc.getPage(1)).getTextContent()
      for (const label of ['Invoice A', 'Invoice B']) {
        assert.ok(content.items.some(item => item.str === label), `${label} is searchable in the imposed PDF`)
      }
    })
    console.log('Web Lite imposed two invoices on one sheet and submitted the preview PDF.')
  })
}

async function checkRepair(context, image) {
  const name = image ? 'image-fallback.pdf' : 'vector-repair.pdf'
  let acceptImage = false
  let imagePrompts = 0
  function handleDialog(message) {
    if (image && message === fontWarning) return 'dismiss'
    if (image && message === imageWarning) {
      imagePrompts++
      return acceptImage ? 'accept' : 'dismiss'
    }
  }
  await withPrintPage(context, name, handleDialog, async page => {
    const buffer = vectorFixture(image ? 'UnembeddedSmokeFont' : 'Helvetica')
    await page.locator('input[type=file]').setInputFiles({ name, mimeType: 'application/pdf', buffer })
    const original = await previewHash(page)
    const prepare = page.getByRole('button', { name: 'Prepare PDF for printing', exact: true })
    if (image) {
      await prepare.click()
      await prepare.and(page.locator(':enabled')).waitFor()
      assert.equal(imagePrompts, 1)
      assert.equal(await previewHash(page), original, 'declining the image conversion keeps the original preview')
      acceptImage = true
    }
    await prepare.click()
    await page.getByRole('button', { name: 'Repaired', exact: true }).waitFor()
    if (image) assert.equal(imagePrompts, 2)
    const pdf = await printPreview(page, 1)
    await inspectPDF(pdf, async doc => {
      const source = await doc.getPage(1)
      const content = await source.getTextContent()
      const operations = await source.getOperatorList()
      if (image) {
        assert.equal(content.items.length, 0, 'image-only PDF has no text operations')
        assert.ok(operations.fnArray.includes(OPS.paintImageXObject), 'image-only PDF contains a page image')
      } else {
        assert.ok(content.items.some(item => item.str === 'Vector repair smoke'), 'repair preserves searchable text')
        const hasStroke = operations.fnArray.some((operation, index) => {
          return operation === OPS.stroke ||
            (operation === OPS.constructPath && operations.argsArray[index][0] === OPS.stroke)
        })
        assert.ok(hasStroke, 'repair preserves the vector stroke')
      }
    })
    console.log(`${name}: ${image ? 'decline kept the original and approval produced an image-only PDF' : 'repair preserved searchable text and vectors'}`)
  })
}

const endpoint = process.env.SMOKE_PLAYWRIGHT_ENDPOINT
const browser = endpoint ? await chromium.connect(endpoint) : await chromium.launch()
try {
  const context = await browser.newContext({ baseURL, locale: 'en-US', viewport: { width: 1440, height: 1000 } })
  context.setDefaultTimeout(60_000)
  const login = await context.request.post('/api/login', { data: { username: 'admin', password: 'admin' } })
  assert.ok(login.ok(), `test login returned ${login.status()}`)
  const admin = await context.newPage()
  await admin.goto('/#/print')
  await admin.getByRole('button', { name: ui.administration, exact: true }).click()
  const link = admin.getByRole('link', { name: ui.wasm_link, exact: true })
  const component = await (await context.request.get('/api/admin/document-component')).json()
  // The source picker may default to a GitHub mirror, so accept any published
  // candidate as long as it still points at the component matching this build.
  const href = await link.getAttribute('href')
  assert.ok([component.downloadURL, ...(component.downloadURLs ?? [])].includes(href), `download link ${href} is a published component URL`)
  assert.ok(href.endsWith(`docconvert-${component.sha256}.wasm.br`), 'the download link points at the matching component')
  assert.ok(component.installed)
  const asset = new URL('../../bin/docconvert-' + component.sha256 + '.wasm.br', import.meta.url)
  const [upload] = await Promise.all([
    admin.waitForResponse(reply => new URL(reply.url()).pathname === '/api/admin/document-component/upload'),
    admin.locator('input[accept=".br"]').setInputFiles(fileURLToPath(asset))
  ])
  assert.ok(upload.ok(), 'administrator can upload the matching component')
  await admin.getByText(ui.wasm_ready, { exact: true }).waitFor()
  assert.ok((await (await context.request.get('/api/admin/document-component')).json()).installed)
  await admin.close()
  const kaiLicense = await context.request.get('/docconvert/LICENSE-ARPL-UKai.txt')
  assert.ok(kaiLicense.ok() && (await kaiLicense.text()).includes('ARPHIC PUBLIC LICENSE'), 'Kai font license is served with the browser assets')
  if (variant === 'web') {
    await checkServerFallback(context)
    await checkFixture(context, 'office/hello.ofd', 1)
  } else {
    for (const [file, pages] of fixtures) await checkFixture(context, file, pages)
    await checkLocalPreviewFallback(context)
    await checkPrintAfterPreviewFailure(context)
    await checkRepair(context, false)
    await checkRepair(context, true)
    await checkScaleAndReverse(context)
    await checkInvoiceComposition(context)
  }
} finally {
  await browser.close()
}
