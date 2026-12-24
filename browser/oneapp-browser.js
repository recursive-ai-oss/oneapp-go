// oneapp-browser.js: loads a oneapp-go WebAssembly program into the page.
//
//   <script type="module">
//     import { boot } from './oneapp-browser.js';
//     await boot();
//   </script>
//
// The file is a plain ES module with no dependencies. It loads, from the folder it sits in,
// wasm_exec.js (Go's WebAssembly support, from the toolchain that built the program),
// oneui-browser.js and oneapp-glue.js, then starts app.wasm.
const here = new URL('.', import.meta.url);

function loadScript(url) {
  return new Promise((resolve, reject) => {
    const s = document.createElement('script');
    s.src = url;
    s.onload = () => resolve();
    s.onerror = () => reject(new Error('cannot load ' + url));
    document.head.appendChild(s);
  });
}

// boot starts the program and returns when its main has called browser.Run (or has returned).
// options:
//   wasm      URL of the program, default app.wasm beside this module.
//   runtime   URL of wasm_exec.js, default wasm_exec.js beside this module.
//   fetch     a function with fetch's signature that the app's host requests go through; default is
//             the browser's fetch with credentials included.
//   onCommit  called with {host, sequence, ops, bytes, ms} after each change set applied to an element.
// Elements already in the page upgrade as soon as the program defines their tag.
export async function boot(options = {}) {
  globalThis.oneappOptions = options;
  if (typeof globalThis.Go !== 'function') await loadScript(options.runtime || new URL('wasm_exec.js', here).href);
  if (!globalThis.oneuiBrowser) await loadScript(new URL('oneui-browser.js', here).href);
  if (!globalThis.oneappBrowser) await loadScript(new URL('oneapp-glue.js', here).href);
  const go = new Go();
  const url = options.wasm || new URL('app.wasm', here).href;
  let instance;
  try {
    ({ instance } = await WebAssembly.instantiateStreaming(fetch(url), go.importObject));
  } catch (e) {
    // A server that does not send application/wasm: instantiate from bytes.
    const r = await fetch(url);
    if (!r.ok) throw new Error('cannot load ' + url + ': ' + r.status);
    ({ instance } = await WebAssembly.instantiate(await r.arrayBuffer(), go.importObject));
  }
  let ready;
  const started = new Promise((resolve) => { ready = resolve; });
  globalThis.oneappReady = ready;
  const exited = go.run(instance).then(() => { ready(); }, (e) => { ready(); throw e; });
  await started;
  return { exited };
}
