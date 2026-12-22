import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { parse, compileScript } from '@vue/compiler-sfc'
import * as vue from 'vue'
import { i18n } from './i18n.js'

export function setupComponent(file, apiFetch = async () => ({ ok: true, json: async () => ({}) })) {
  const { descriptor } = parse(readFileSync(new URL(file, import.meta.url), 'utf8'))
  const script = compileScript(descriptor, { id: file }).content
  const imports = Object.fromEntries([...script.matchAll(/^import (.+?) from .+$/gm)].flatMap(([, names]) => {
    if (names.startsWith('{')) return names.slice(1,-1).split(',').map(s=>[s.trim().split(' as ').at(-1), () => {}])
    return [[names, {}]]
  }))
  const context = {
    ...imports, ...vue,
    useI18n: () => i18n.global,
    useToast: () => ({ add() {}, clear() {} }),
    onMounted() {}, onUnmounted() {}, onBeforeUnmount() {},
    localStorage: { getItem: () => null, setItem() {} },
    window: { innerWidth: 1024 },
    URL, File, Blob, FormData, setTimeout, clearTimeout,
    apiFetch
  }
  const component = runInNewContext(script.replace(/^import .*$/gm, '').replace('export default', 'const component =') + '\ncomponent', context)
  const props = vue.reactive(Object.fromEntries(Object.entries(component.props || {}).map(([k,v]) => [k, typeof v.default === 'function' ? v.default() : v.default])))
  const scope = vue.effectScope()
  const state = scope.run(() => component.setup(props, { expose() {}, emit() {} }))
  return { state, scope }
}
