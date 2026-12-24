// Font mounting adapted from hanxi/pdf-workbench (MIT). See docconvert/LICENSE-PDF-Workbench.
// docx2pdf-go takes a font path. Expose the packaged font within this Worker.
let nextFontDescriptor = 3;
const revision = self.location.search

function documentAsset(name) {
  return './docconvert/' + name + revision
}

function mountFont(bytes, name) {
  const fs = self.fs;
  const descriptors = new Map();
  const stat = {
    isDirectory: () => false,
    dev: 0, ino: 1, mode: 0o100444, nlink: 1, uid: 0, gid: 0, rdev: 0, size: bytes.length,
    blksize: 4096, blocks: Math.ceil(bytes.length / 512), atimeMs: 0, mtimeMs: 0, ctimeMs: 0,
  };
  function replace(method, resolves, run) {
    const original = fs[method].bind(fs);
    fs[method] = (first, ...args) => {
      if (resolves(first)) run(first, ...args);
      else original(first, ...args);
    };
  }
  replace("stat", (path) => path === name, (_, callback) => callback(null, stat));
  replace("open", (path) => path === name, (_, flags, _mode, callback) => {
    if (flags !== 0) {
      callback(Object.assign(new Error("Read-only font"), { code: "EROFS" }));
      return;
    }
    const fd = nextFontDescriptor++;
    descriptors.set(fd, 0);
    callback(null, fd);
  });
  const fontDescriptor = (fd) => descriptors.has(fd);
  replace("fstat", fontDescriptor, (_, callback) => callback(null, stat));
  replace("read", fontDescriptor, (fd, target, offset, length, position, callback) => {
    const start = position ?? descriptors.get(fd);
    const chunk = bytes.subarray(start, start + length);
    target.set(chunk, offset);
    if (position === null) descriptors.set(fd, start + chunk.length);
    callback(null, chunk.length);
  });
  replace("close", fontDescriptor, (fd, callback) => {
    descriptors.delete(fd);
    callback(null);
  });
}


async function loadOfficeFont() {
  const response = await fetch(documentAsset('NotoSansSC.ttf'))
  if (!response.ok) throw new Error('Office conversion font is unavailable')
  return new Uint8Array(await response.arrayBuffer())
}

// Only the renderer knows whether a bold run actually needs a CJK fallback.
// WASM requests this once per job, including across mixed documents.
self.cupsWebLoadCJKBold = async function (done) {
  if (self.cupsWebMinimalFonts) return done(null)
  let bytes = null
  try {
    const response = await fetch(documentAsset('docx-fonts/NotoSansSC/Bold.ttf.gz'))
    if (response.ok) bytes = new Uint8Array(await response.arrayBuffer())
  } catch {
    // The regular face remains available when this optional asset is offline.
  }
  done(bytes)
}

async function mountDOCXFonts(regular) {
  mountFont(regular, "/cups-web-office.ttf")
  if (self.cupsWebMinimalFonts) return
  const response = await fetch(documentAsset('DejaVuSans.ttf'))
  if (!response.ok) throw new Error('Office fallback font is unavailable')
  const fallback = new Uint8Array(await response.arrayBuffer())
  if (fallback.length < 4 || new DataView(fallback.buffer).getUint32(0) !== 0x00010000) {
    throw new Error('Office fallback font is invalid')
  }
  // 不同构建版本可能不提供可选样式字体接口，不能让它阻断转换。
  const { bold, italic } = typeof self.cupsWebDOCXStyleFonts === 'function'
    ? self.cupsWebDOCXStyleFonts() : {}
  mountFont(fallback, "/cups-web-fallback.ttf")
  if (bold?.length) mountFont(bold, "/cups-web-bold.ttf")
  if (italic?.length) mountFont(italic, "/cups-web-italic.ttf")
}

async function loadDocumentFonts(regular, files, localFiles = []) {
  const plans = new Map([
    ['doc', self.cupsWebDOCFontPlan],
    ['docx', self.cupsWebDOCXFontPlan],
    ['ppt', self.cupsWebPPTFontPlan],
    ['pptx', self.cupsWebPPTXFontPlan],
    ['xls', self.cupsWebXLSFontPlan],
    ['xlsx', self.cupsWebXLSXFontPlan],
  ])
  const documents = files.filter(({ format }) => typeof plans.get(format) === 'function')
  if (!documents.length) return
  const hasDOCX = documents.some(({ format }) => format === 'docx')
  if (hasDOCX) await mountDOCXFonts(regular)
  const families = new Set()
  const substitutes = new Set()
  for (const { format, bytes } of documents) {
    const input = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes)
    const plan = plans.get(format)(input)
    if (plan.error) throw new Error(plan.error)
    if (format === 'docx') plan.families.forEach(name => families.add(name))
    plan.substitutes.forEach(name => {
      if (!self.cupsWebMinimalFonts) substitutes.add(name)
      if (format === 'docx') families.add(name.toLowerCase())
    })
  }

  const fonts = (hasDOCX ? localFiles : []).map(bytes => new Uint8Array(bytes))
  const bundled = []
  let available = 24 * 1024 * 1024 - fonts.reduce((total, font) => total + font.byteLength, 0)
  async function appendFont(target, url, expectedSize = available) {
    if (expectedSize > available || available <= 0) return
    const response = await fetch(url)
    if (!response.ok) return
    const data = new Uint8Array(await response.arrayBuffer())
    if (data.length > available || data.length < 4 || new DataView(data.buffer).getUint32(0) !== 0x00010000) return
    target.push(data)
    available -= data.length
  }

  let catalog
  if (families.size) {
    try {
      const response = await fetch('./api/document-fonts', { credentials: 'same-origin' })
      if (response.ok) catalog = await response.json()
    } catch {
      // Local and bundled fonts also work when the shared catalog is unavailable.
    }
  }
  // Reserve space for the same bundled faces as the native converter.
  // A DOCX catalog entry must not change the layout of other documents.
  for (const family of substitutes) {
    for (const style of ['Regular', 'Bold', 'Italic', 'BoldItalic']) {
      await appendFont(bundled, documentAsset('docx-fonts/' + family + '/' + style + '.ttf'))
    }
  }
  for (const entry of Array.isArray(catalog) ? catalog : []) {
    if (Array.isArray(entry.families) && entry.families.some(name => families.has(name))) {
      await appendFont(fonts, './api/document-fonts/' + encodeURIComponent(entry.name), entry.size)
    }
  }
  const result = typeof self.cupsWebRegisterOfficeFonts === 'function'
    ? self.cupsWebRegisterOfficeFonts(fonts, bundled)
    : self.cupsWebRegisterDOCXFonts([...fonts, ...bundled])
  if (result?.error) throw new Error(result.error)
}

self.onmessage = async ({ data }) => {
  try {
    importScripts(documentAsset('wasm_exec.js'))
    const runtime = new Go()
    const response = await fetch(documentAsset('docconvert.wasm'))
    if (!response.ok) throw new Error('Document WASM is unavailable')
    const mime = response.headers.get('Content-Type')?.split(';')[0].trim().toLowerCase()
    const { instance } = mime === 'application/wasm' && WebAssembly.instantiateStreaming
      ? await WebAssembly.instantiateStreaming(response, runtime.importObject)
      : await WebAssembly.instantiate(await response.arrayBuffer(), runtime.importObject)
    runtime.run(instance).catch((error) => self.postMessage({ error: error.message }))
    const input = new Uint8Array(data.bytes)
    let result
    if (data.task === 'compose') {
      const needsFont = data.files.some(({ format }) => /^(ofd|docx?|xlsx?|pptx?)$/.test(format))
      const font = needsFont ? await loadOfficeFont() : new Uint8Array()
      await loadDocumentFonts(font, data.files, data.docxFonts)
      const files = data.files.map(({ format, bytes, filename }) => ({ format, bytes: new Uint8Array(bytes), filename }))
      result = await self.cupsWebComposeDocuments(files, data.mode, data.paper, font)
    } else if (data.task === 'office') {
      const font = await loadOfficeFont()
      await loadDocumentFonts(font, [{ format: data.format, bytes: input }], data.docxFonts)
      result = await self.cupsWebConvertOffice(input, data.format, font, data.filename || '')
    } else if (data.task === 'preparePDF') {
      result = data.mode === 'repair-fonts'
        ? self.cupsWebPreparePDF(input, data.mode, await loadOfficeFont())
        : self.cupsWebPreparePDF(input, data.mode)
    } else if (data.task === 'scalePDF') {
      result = self.cupsWebScalePDF(input, data.percent)
    } else if (data.task === 'photos') {
      const font = data.options.photoDate ? await loadOfficeFont() : new Uint8Array()
      const files = data.files.map(({ bytes, rotation }) => ({ bytes: new Uint8Array(bytes), rotation }))
      result = self.cupsWebConvertPhotos(files, data.options, font)
    } else if (data.task === 'text') {
      result = self.cupsWebConvertText(input, await loadOfficeFont(), data.width, data.height)
    } else if (data.task === 'renderPDF') {
      result = self.cupsWebRenderPDFPage(input, data.page)
    } else if (data.task === 'reverseEven') {
      result = self.cupsWebReverseEvenPDF(input, data.width, data.height)
    } else if (data.task === 'watermark') {
      result = self.cupsWebWatermarkPDF(input, data.text, await loadOfficeFont())
    } else {
      result = self.cupsWebConvertOFD(input, await loadOfficeFont())
    }
    if (result.error) self.postMessage(result)
    else self.postMessage(result, [result.data.buffer])
  } catch (error) {
    self.postMessage({ error: error.message })
  }
}
