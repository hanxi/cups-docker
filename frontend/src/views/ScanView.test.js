import { test } from 'node:test'
import assert from 'node:assert/strict'
import { setupComponent } from '../component-fixture.js'

function scanner(t) {
  const requests = []
  const jobs = []
  const { state, scope } = setupComponent('views/ScanView.vue', async (url, init) => {
    if (url.startsWith('/api/scan/options')) {
      const pending = Promise.withResolvers()
      requests.push(pending)
      return pending.promise
    }
    if (url === '/api/scan/jobs') {
      jobs.push(JSON.parse(init.body))
      // Stop before polling so each submission can be tested independently.
      return { ok: false, status: 409 }
    }
    return { ok: true, json: async () => ({ healthy: true }) }
  })
  t.after(() => scope.stop())
  const form = state.form.value
  form.format = 'pdf'
  return { state, form, requests, jobs }
}

const ready = () => new Promise(resolve => setImmediate(resolve))
const options = (sources, dpi, formats = ['png']) => ({
  ok: true,
  json: async () => ({ options: {
    source: { type: 'list', values: sources },
    resolution: { type: 'list', values: [dpi] },
    format: { type: 'list', values: formats }
  } })
})

test('only the latest options apply after A → B → A, including late failures', async t => {
  const { state, form, requests, jobs } = scanner(t)
  form.device = 'A'
  form.device = 'B'
  form.device = 'A'
  requests[1].reject(new Error('offline'))
  await ready()
  assert.equal(state.loadingOptions.value, true)
  await state.startScan()
  assert.equal(jobs.length, 0)
  requests[2].resolve(options(['ADF'], '1200'))
  await ready()
  requests[0].resolve(options(['Flatbed'], '150'))
  await ready()
  assert.equal(form.source, 'ADF')
  assert.equal(form.resolution, '1200')
  form.pages = 5
  form.device = 'C'
  requests[3].resolve({ ok: false })
  await ready()
  assert.equal(form.source, '')
  assert.equal(form.resolution, '300')
  assert.equal(form.pages, 1)
  assert.equal(state.deviceResolutionItems.value, null)
  assert.equal(state.loadingOptions.value, false)
})

test('feeder PDF validates page count, flatbed and images ignore hidden values', async t => {
  const { state, form, requests, jobs } = scanner(t)
  form.device = 'A'
  requests[0].resolve(options(['Automatic Document Feeder', 'Flatbed'], '300'))
  await ready()
  assert.equal(state.needsPageCount.value, true)
  form.manualPages = true
  for (const pages of [0, -1, 51, 2.5, '', 1, 3, 50]) {
    form.pages = pages
    await state.startScan()
  }
  form.format = 'jpeg'
  await state.startScan()
  form.format = 'pdf'
  form.source = 'Flatbed'
  await state.startScan()
  assert.deepEqual(jobs.map(j => [j.pages, j.manual]), [[1, false], [3, false], [50, false], [1, false], [1, true]])
})

test('native PDF uses a single backend call and ignores the feeder count', async t => {
  const { state, form, requests, jobs } = scanner(t)
  form.device = 'A'
  requests[0].resolve(options(['ADF'], '300', ['png', 'PDF']))
  await ready()
  assert.equal(state.needsPageCount.value, false)
  form.pages = 10
  await state.startScan()
  assert.equal(jobs[0].pages, 1)
  assert.equal(jobs[0].source, 'ADF')
})
