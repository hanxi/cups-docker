import { ref } from 'vue'
import { apiFetch } from './api.js'
import { t } from '../i18n.js'

export const componentLoading = ref(0)

// Only trigger an authenticated download for a task that actually needs
// WASM. Installation has its own server timeout, separate from conversion.
async function ensureComponent(signal) {
  if (import.meta.env.DEV) return
  const timer = setTimeout(() => { visible = true; componentLoading.value++ }, 500)
  let visible = false
  try {
    const response = await apiFetch('/api/document-component/ensure', { method: 'POST', signal })
    if (!response.ok) throw new Error(t(response.status === 409 ? 'ui.wasm_required' : 'ui.wasm_failed'))
  } finally {
    clearTimeout(timer)
    if (visible) componentLoading.value--
  }
}

const mount = import.meta.env.BASE_URL

export async function convertOFDLocally(file, signal) {
  const result = await processDocument(file, { task: 'ofd' }, signal)
  return new Blob([result.data], { type: 'application/pdf' })
}

export function browserOfficeFormat(file, includeLegacy = false) {
  const formats = includeLegacy ? /\.(docx?|xlsx?|pptx?)$/i : /\.(docx|xlsx|pptx)$/i
  return formats.exec(file.name)?.[1].toLowerCase() || ''
}

export async function convertOfficeLocally(file, format, signal, fontFiles = []) {
  const docxFonts = []
  if (format === 'docx') {
    if (fontFiles.reduce((size, font) => size + font.size, 0) > 16 * 1024 * 1024) {
      throw new Error('Local DOCX fonts exceed 16 MiB')
    }
    for (const font of fontFiles) {
      signal.throwIfAborted()
      docxFonts.push(await font.arrayBuffer())
    }
  }
  const result = await processDocument(file, { task: 'office', format, filename: file.name }, signal, docxFonts)
  return { pdf: new Blob([result.data], { type: 'application/pdf' }), layoutChanged: result.layoutChanged === true }
}

export async function preparePDFLocally(file, mode, signal) {
  const result = await processDocument(file, { task: 'preparePDF', mode }, signal)
  return new Blob([result.data], { type: 'application/pdf' })
}

export async function scalePDFLocally(file, percent, signal) {
  const result = await processDocument(file, { task: 'scalePDF', percent }, signal)
  return new Blob([result.data], { type: 'application/pdf' })
}

export async function reverseEvenPDFLocally(file, width, height, signal) {
  const result = await processDocument(file, { task: 'reverseEven', width, height }, signal)
  return new Blob([result.data], { type: 'application/pdf' })
}

export async function watermarkPDFLocally(file, text, signal) {
  const result = await processDocument(file, { task: 'watermark', text }, signal)
  return new Blob([result.data], { type: 'application/pdf' })
}

export async function convertTextLocally(file, width, height, signal) {
  const result = await processDocument(file, { task: 'text', width, height }, signal)
  return new Blob([result.data], { type: 'application/pdf' })
}

export async function convertPhotosLocally(files, options, rotations, signal) {
  signal.throwIfAborted()
  if (files.length < 1 || files.length > 100 || files.reduce((total, file) => total + file.size, 0) > 64 * 1024 * 1024) {
    throw new Error('Photos exceed the browser processing size limit')
  }
  const photos = []
  for (const [index, file] of files.entries()) {
    const bytes = await file.arrayBuffer()
    signal.throwIfAborted()
    photos.push({ bytes, rotation: rotations?.[index] || 0 })
  }
  const result = await runDocumentWorker({ task: 'photos', files: photos, options }, photos.map(photo => photo.bytes), signal)
  return new Blob([result.data], { type: 'application/pdf' })
}

export async function renderPDFPageLocally(file, page, signal) {
  const result = await processDocument(file, { task: 'renderPDF', page }, signal)
  return { image: new Blob([result.data], { type: 'image/png' }), count: result.pages }
}

export async function composeDocumentsLocally(files, mode, paper, includeLegacy, signal) {
  signal.throwIfAborted()
  if (files.length < 1 || files.length > 100 ||
      files.reduce((total, file) => total + file.size, 0) > 64 * 1024 * 1024) {
    throw new Error('Files exceed the browser processing size limit')
  }
  const documents = []
  for (const file of files) {
    const name = file.name.toLowerCase()
    const format = file.type === 'application/pdf' || name.endsWith('.pdf') ? 'pdf'
      : name.endsWith('.ofd') ? 'ofd'
        : browserOfficeFormat(file, includeLegacy) ||
          (file.type.startsWith('image/') || /\.(png|jpe?g|gif|bmp|tiff?|webp)$/.test(name) ? 'image' : '')
    if (!format) throw new Error('Unsupported composition input: ' + file.name)
    const bytes = await file.arrayBuffer()
    signal.throwIfAborted()
    documents.push({ format, bytes, filename: file.name })
  }
  const result = await runDocumentWorker({ task: 'compose', files: documents, mode, paper }, documents.map(doc => doc.bytes), signal)
  return { pdf: new Blob([result.data], { type: 'application/pdf' }), layoutChanged: result.layoutChanged === true }
}

async function processDocument(file, options, signal, docxFonts = []) {
  signal.throwIfAborted()
  if (file.size > 64 * 1024 * 1024) throw new Error('File exceeds the browser processing size limit')
  const bytes = await file.arrayBuffer()
  return runDocumentWorker({ ...options, bytes, docxFonts }, [bytes, ...docxFonts], signal)
}

async function runDocumentWorker(message, transfer, signal) {
  signal.throwIfAborted()
  await ensureComponent(signal)
  signal.throwIfAborted()
  const worker = new Worker(mount + 'docconvert-worker.js' + __CUPS_DOC_ASSET_REVISION__)
  let timeout
  let cancel
  try {
    return await new Promise((resolve, reject) => {
      cancel = () => reject(signal.reason)
      timeout = setTimeout(() => reject(new Error('Browser document processing timed out')), 60_000)
      signal.addEventListener('abort', cancel, { once: true })
      worker.onmessage = ({ data }) => {
        if (data.error) reject(Object.assign(new Error(data.error), { code: data.code }))
        else resolve(data)
      }
      worker.onerror = (event) => {
        reject(new Error(event.message))
      }
      worker.postMessage(message, transfer)
    })
  } finally {
    clearTimeout(timeout)
    signal.removeEventListener('abort', cancel)
    worker.terminate()
  }
}
