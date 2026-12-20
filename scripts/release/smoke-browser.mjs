import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'

const baseURL = process.argv[2]
assert.ok(baseURL && process.env.SMOKE_PLAYWRIGHT, 'Pass the Lite URL and set SMOKE_PLAYWRIGHT to the Playwright module path')
const { chromium } = createRequire(import.meta.url)(process.env.SMOKE_PLAYWRIGHT)
const corpus = new URL('../../docconvert/testdata/', import.meta.url)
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
const layoutWarning = 'The page layout may change during conversion. Continue with the generated PDF?'

async function checkFixture(context, file, expectedPages) {
  const page = await context.newPage()
  const blocked = []
  const unexpectedDialogs = []
  try {
    await page.route('**/api/**', async route => {
      const request = route.request()
      const path = new URL(request.url()).pathname
      const multipart = request.headers()['content-type']?.startsWith('multipart/form-data')
      if (multipart && path !== '/api/print') {
        blocked.push(path)
        await route.abort()
        return
      }
      await route.continue()
    })
    page.on('dialog', async dialog => {
      if (dialog.type() === 'confirm' && dialog.message() === layoutWarning) {
        await dialog.accept()
      } else {
        unexpectedDialogs.push(dialog.message())
        await dialog.dismiss()
      }
    })
    await page.goto('/#/print')
    await page.locator('input[type=file]').setInputFiles(fileURLToPath(new URL(file, corpus)))
    await page.getByRole('button', { name: 'Convert to PDF', exact: true }).click()

    const preview = page.locator('a[download][href^="blob:"]')
    const previewHash = await preview.evaluate(async link => {
      const bytes = await (await fetch(link.href)).arrayBuffer()
      const hash = await crypto.subtle.digest('SHA-256', bytes)
      return Array.from(new Uint8Array(hash), value => value.toString(16).padStart(2, '0')).join('')
    })
    await page.waitForFunction(() => Array.from(document.querySelectorAll('canvas')).some(canvas => {
      if (!canvas.style.width || !canvas.getBoundingClientRect().width) return false
      const { data } = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height)
      return data.some((value, index) => index % 4 === 0 && value < 240 && data[index + 3] > 0)
    }), undefined, { polling: 200 })

    const [response] = await Promise.all([
      page.waitForResponse(reply => new URL(reply.url()).pathname === '/api/print' && reply.request().method() === 'POST'),
      page.getByRole('button', { name: 'Start printing', exact: true }).click()
    ])
    const request = response.request()
    const form = await new Response(request.postDataBuffer(), {
      headers: { 'content-type': request.headers()['content-type'] }
    }).formData()
    const uploadedFiles = [...form.values()].filter(value => typeof value !== 'string')
    assert.equal(uploadedFiles.length, 1, 'print submits one file')
    assert.equal(form.get('file'), uploadedFiles[0])
    assert.match(uploadedFiles[0].name, /\.pdf$/i)
    const pdf = Buffer.from(await uploadedFiles[0].arrayBuffer())
    assert.equal(pdf.subarray(0, 5).toString(), '%PDF-')
    assert.equal(createHash('sha256').update(pdf).digest('hex'), previewHash, 'print and preview use identical bytes')
    assert.ok(response.ok(), `print returned ${response.status()}: ${await response.text()}`)
    const result = await response.json()
    assert.equal(result.ok, true)
    assert.equal(result.pages, expectedPages)
    assert.match(String(result.jobId).split('/').at(-1), /^\d+$/)
    console.log(`${file}: ${expectedPages} page(s), preview matches printed PDF`)
  } catch (error) {
    throw new Error(`${file}: ${error.message}`, { cause: error })
  } finally {
    await page.close()
    assert.deepEqual(blocked, [], `${file}: attempted an upload outside printing`)
    assert.deepEqual(unexpectedDialogs, [], `${file}: unexpected confirmation`)
  }
}

const browser = await chromium.launch()
try {
  const context = await browser.newContext({ baseURL, locale: 'en-US', viewport: { width: 1440, height: 1000 } })
  context.setDefaultTimeout(60_000)
  const login = await context.request.post('/api/login', { data: { username: 'admin', password: 'admin' } })
  assert.ok(login.ok(), `test login returned ${login.status()}`)
  for (const [file, pages] of fixtures) await checkFixture(context, file, pages)
} finally {
  await browser.close()
}
