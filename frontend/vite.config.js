import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import ui from '@nuxt/ui/vite'

const webLite = process.env.VITE_WEB_LITE === 'true'
const enabled = (name, fallback = true) => {
  const value = process.env[name]
  return value === undefined ? fallback : value === 'true'
}

function documentAssetRevision() {
  const hash = createHash('sha256')
  const docxFonts = ['Carlito', 'Caladea'].flatMap(family =>
    ['Regular', 'Bold', 'Italic', 'BoldItalic'].map(style => `docconvert/docx-fonts/${family}/${style}.ttf`))
  const boldCJK = 'docconvert/docx-fonts/NotoSansSC/Bold.ttf.gz'
  for (const asset of ['docconvert-worker.js', 'docconvert/wasm_exec.js', 'docconvert/docconvert.wasm',
    'docconvert/NotoSansSC.ttf', 'docconvert/DejaVuSans.ttf', ...docxFonts, boldCJK]) {
    try {
      const bytes = readFileSync(new URL(`./public/${asset}`, import.meta.url))
      hash.update(`${asset}:${bytes.length}:`).update(bytes)
    } catch (error) {
      if ((asset === boldCJK || asset === 'docconvert/DejaVuSans.ttf' || docxFonts.includes(asset)) && error.code === 'ENOENT') continue
      // Vite can also start without the generated assets for UI development.
      if (error.code === 'ENOENT') return ''
      throw error
    }
  }
  return `?v=${hash.digest('hex')}`
}

export default defineConfig({
  define: {
    __CUPS_DOC_ASSET_REVISION__: JSON.stringify(documentAssetRevision()),
    __CUPS_WEB_LITE__: webLite,
    __CUPS_GO_OFD__: enabled('VITE_EXPERIMENTAL_GO_OFD'),
    __CUPS_GO_OFFICE__: enabled('VITE_EXPERIMENTAL_GO_OFFICE'),
    __CUPS_GO_LEGACY_OFFICE__: enabled('VITE_EXPERIMENTAL_GO_LEGACY_OFFICE'),
    __CUPS_GO_PDF_REPAIR__: enabled('VITE_EXPERIMENTAL_GO_PDF_REPAIR')
  },
  plugins: [
    vue(),
    ui({
      components: {
        prefix: 'U'
      }
    })
  ],
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes('node_modules/vue') || id.includes('node_modules/vue-router')) {
            return 'vue-vendor'
          }
          if (id.includes('node_modules/@nuxt/ui') || id.includes('node_modules/reka-ui') || id.includes('node_modules/@vueuse')) {
            return 'ui-vendor'
          }
          // lucide 图标全集离线内联（见 main.js），单独成块便于长期缓存——
          // 图标数据几乎不变，与频繁更新的业务代码分离可减少重复下载
          if (id.includes('node_modules/@iconify-json/lucide')) {
            return 'icons-vendor'
          }
          if (id.includes('node_modules/pdfjs-dist')) {
            return 'pdf-vendor'
          }
        }
      }
    }
  },
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://localhost:8090',
        changeOrigin: true
      }
    }
  }
})
