import { test } from 'node:test'
import assert from 'node:assert/strict'
import { setupComponent } from '../component-fixture.js'
import * as vue from 'vue'

const upstream = 'https://github.com/hanxi/cups-web/releases/download/wasm-components/docconvert-x.wasm.br'
const mirror = 'https://ghproxy.net/' + upstream

const status = extra => ({
  sha256: 'abc', size: 42, downloadURL: upstream, installed: false, automatic: true, offline: false, ...extra
})

// The component runs in its own vm context, so compare serialized values:
// deepStrictEqual rejects objects from another realm.
const options = state => JSON.stringify(vue.unref(state.downloadOptions).map(option => [option.label, option.value]))

test('components/DocumentComponent.vue: mirrors are offered and a manual choice survives a refresh', async () => {
  const { state, scope } = setupComponent('components/DocumentComponent.vue',
    async () => ({ ok: true, json: async () => status({ downloadURLs: [mirror, upstream] }) }))
  try {
    await state.request('status')
    assert.equal(options(state), JSON.stringify([['ghproxy.net', mirror], ['github.com', upstream]]))
    assert.equal(state.selectedURL.value, mirror)
    state.selectedURL.value = upstream
    await state.request('status')
    assert.equal(state.selectedURL.value, upstream, 'refresh must not reset the chosen address')
  } finally { scope.stop() }
})

test('components/DocumentComponent.vue: servers without downloadURLs still offer one address', async () => {
  const { state, scope } = setupComponent('components/DocumentComponent.vue',
    async () => ({ ok: true, json: async () => status() }))
  try {
    await state.request('status')
    assert.equal(options(state), JSON.stringify([['github.com', upstream]]))
    assert.equal(state.selectedURL.value, upstream)
  } finally { scope.stop() }
})
