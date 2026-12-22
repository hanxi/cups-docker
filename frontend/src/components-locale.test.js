import { test } from 'node:test'
import assert from 'node:assert/strict'
import { setupComponent } from './component-fixture.js'
import * as vue from 'vue'
import { setLanguage } from './i18n.js'

const cases = [
  ['views/LoginView.vue', 'BACKEND_MESSAGES'],
  ['views/PrintView.vue', 'printModeItems', 'paperSizeItems'],
  ['views/ScheduledView.vue', 'modeItems', 'endModeItems', 'scheduleTypeItems', 'weekdayItems', 'paperSizeItems', 'orientationItems', 'duplexItems', 'colorItems', 'paperTypeItems', 'scalingItems'],
  ['views/ScanView.vue', 'modeItems', 'formatItems', 'resolutionSelectItems', 'sourceItems'],
  ['views/ApiKeysView.vue', 'expiryOptions'],
  ['views/AdminView.vue', 'roleItems', 'userColumns', 'printColumns'],
  ['views/DriversView.vue', 'detectColumns', 'driverColumns'],
  ['components/print/PrintOptions.vue', 'colorItems', 'duplexItems', 'paperSizeItems', 'paperTypeItems', 'orientationItems', 'scalingItems', 'pageSetItems', 'numberUpItems', 'numberUpLayoutItems', 'mediaSourceItems']
]

for (const [file, ...bindings] of cases) test(`${file}: options and headers react without resetting form state`, async () => {
  setLanguage('en', {})
  const { state, scope } = setupComponent(file)
  try {
    const json = key => JSON.stringify(vue.unref(state[key]))
    const before = Object.fromEntries(bindings.map(key => [key, json(key)]))
    const form = state.form || state.state || state.createForm
    if (form) vue.unref(form).username = 'User 中文 @ {name}'
    setLanguage('zh-CN', {})
    await vue.nextTick()
    for (const key of bindings) assert.notEqual(json(key), before[key], `${file}: ${key} did not update`)
    if (form) assert.equal(vue.unref(form).username, 'User 中文 @ {name}')
    setLanguage('en', {})
    for (const key of bindings) assert.equal(json(key), before[key], `${file}: ${key} did not switch back`)
  } finally { scope.stop() }
})
