import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { parse, compileScript } from '@vue/compiler-sfc'
import * as vue from 'vue'
import { i18n, setLanguage } from '../i18n.js'
import { translateError } from '../utils/translate-error.js'

const { descriptor } = parse(readFileSync(new URL('./DriversView.vue', import.meta.url), 'utf8'))
const script = compileScript(descriptor, { id: 'driver-locale-test' }).content

for (const operation of ['install', 'remove']) test(`${operation} driver messages translate app names reactively, not identifiers or logs`, async () => {
  const requests = [], toasts = []
  let finishSubmit
  const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', {
    ...vue, WindowsPrinter: {}, useI18n: () => i18n.global, translateError,
    onMounted() {}, onUnmounted() {},
    useToast: () => ({ add: toast => toasts.push(toast) }),
    AbortSignal, setTimeout: resolve => { resolve(); return 1 }, clearTimeout() {},
    apiFetch: async (url, options = {}) => {
      requests.push({ url, options })
      if (options.method === 'POST') await new Promise(resolve => { finishSubmit = resolve })
      return { ok: true, json: async () => url.includes('/jobs/')
        ? { status: 'succeeded', log: 'RAW Epson 国行驱动' }
        : options.method === 'POST' ? { jobId: 'fixture-job' } : { drivers: [] } }
    }
  })
  const scope = vue.effectScope()
  const state = scope.run(() => component.setup({}, { expose() {}, emit() {} }))
  try {
    setLanguage('en', {})
    state.pendingDriver.value = { name: 'epson-cn', displayName: 'Epson 国行驱动' }
    const done = state[`${operation}Driver`]()
    const enTitle = operation === 'install' ? 'Installing driver Epson China-market driver' : 'Uninstalling driver Epson China-market driver'
    assert.equal(state.jobTitleText.value, enTitle)
    setLanguage('zh-CN', {})
    assert.ok(state.jobTitleText.value.includes('Epson 国行驱动'))
    setLanguage('en', {})
    assert.equal(state.jobTitleText.value, enTitle)
    finishSubmit()
    await done
    assert.equal(toasts[0].description, operation === 'install' ? 'Driver Epson China-market driver installed' : 'Driver Epson China-market driver uninstalled')
    assert.deepEqual(JSON.parse(requests[0].options.body), { name: 'epson-cn' })
    assert.equal(state.jobLog.value, 'RAW Epson 国行驱动')
  } finally { scope.stop(); setLanguage('en', {}) }
})

// 驱动能力由后端按事实推导（driver_capabilities.go）并随列表一起返回；前端按能力
// 渲染整块区域，而不是逐行禁用按钮。旧后端不返回 capabilities 时保持既有行为。
const capabilityCases = [
  ['standalone binary', { install: false, uploadDeb: false, cupsClient: false, reason: 'scripts-missing' }, false, false, true],
  ['container image', { install: true, uploadDeb: true, cupsClient: true }, true, true, false],
  ['host install opt-in', { install: false, uploadDeb: true, cupsClient: true, reason: 'host-install-optin' }, false, true, false],
  ['legacy backend', null, true, true, false]
]
for (const [name, capabilities, canInstall, canUploadDeb, needsCupsClient] of capabilityCases) {
  test(`driver capabilities gate the page: ${name}`, async () => {
    const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', {
      ...vue, WindowsPrinter: {}, useI18n: () => i18n.global, translateError,
      onMounted() {}, onUnmounted() {},
      useToast: () => ({ add() {}, clear() {} }),
      AbortSignal, setTimeout: resolve => { resolve(); return 1 }, clearTimeout() {},
      apiFetch: async () => ({ ok: true, json: async () => ({ drivers: [], capabilities }) })
    })
    const scope = vue.effectScope()
    const state = scope.run(() => component.setup({}, { expose() {}, emit() {} }))
    try {
      await state.loadDrivers()
      assert.equal(state.canInstall.value, canInstall, 'canInstall')
      assert.equal(state.canUploadDeb.value, canUploadDeb, 'canUploadDeb')
      assert.equal(state.needsCupsClient.value, needsCupsClient, 'needsCupsClient')
    } finally { scope.stop() }
  })
}
