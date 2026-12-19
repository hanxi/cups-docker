// Font mounting adapted from hanxi/pdf-workbench (MIT). See docconvert/LICENSE-PDF-Workbench.
// docx2pdf-go takes a font path. Expose the packaged font within this Worker.
function mountFont(buffer, name) {
  const bytes = new Uint8Array(buffer);
  const fs = self.fs;
  const descriptors = new Map();
  let next = 3;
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
    const fd = next++;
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


async function loadOfficeFont(mount) {
  const response = await fetch('./docconvert/NotoSansSC.ttf')
  if (!response.ok) throw new Error('Office conversion font is unavailable')
  const font = await response.arrayBuffer()
  if (mount) mountFont(font, "/cups-web-office.ttf")
  return new Uint8Array(font)
}

async function loadOfficeFallbackFont() {
  const response = await fetch('./docconvert/DejaVuSans.ttf')
  if (!response.ok) throw new Error('Office fallback font is unavailable')
  mountFont(await response.arrayBuffer(), "/cups-web-fallback.ttf")
}

self.onmessage = async ({ data }) => {
  try {
    importScripts('./docconvert/wasm_exec.js')
    const runtime = new Go()
    const response = await fetch('./docconvert/docconvert.wasm')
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
      const mount = data.files.some(({ format }) => format === 'docx')
      const font = needsFont ? await loadOfficeFont(mount) : new Uint8Array()
      if (mount) await loadOfficeFallbackFont()
      const files = data.files.map(({ format, bytes, filename }) => ({ format, bytes: new Uint8Array(bytes), filename }))
      result = self.cupsWebComposeDocuments(files, data.mode, data.paper, font)
    } else if (data.task === 'office') {
      const font = await loadOfficeFont(data.format === 'docx')
      if (data.format === 'docx') await loadOfficeFallbackFont()
      result = self.cupsWebConvertOffice(input, data.format, font, data.filename || '')
    } else if (data.task === 'preparePDF') {
      result = data.mode === 'repair-fonts'
        ? self.cupsWebPreparePDF(input, data.mode, await loadOfficeFont(false))
        : self.cupsWebPreparePDF(input, data.mode)
    } else if (data.task === 'scalePDF') {
      result = self.cupsWebScalePDF(input, data.percent)
    } else if (data.task === 'renderPDF') {
      result = self.cupsWebRenderPDFPage(input, data.page)
    } else {
      result = self.cupsWebConvertOFD(input, await loadOfficeFont(false))
    }
    if (result.error) self.postMessage(result)
    else self.postMessage(result, [result.data.buffer])
  } catch (error) {
    self.postMessage({ error: error.message })
  }
}
