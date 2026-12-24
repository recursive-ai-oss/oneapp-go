// oneapp-glue.js: the page half of recursiveai.org/go/oneapp/browser.
//
// It registers custom elements for components of a Go WebAssembly program, keeps their
// lifecycle (mount on connect, unmount one microtask after a disconnect that was not a move),
// feeds their parameters from attributes and properties, raises events from them and carries
// the host page's fetch. It needs oneui-browser.js (globalThis.oneuiBrowser) and defines
// globalThis.oneappBrowser.
(function (g) {
  'use strict';
  if (g.oneappBrowser) return;
  const O = g.oneuiBrowser;
  if (!O) throw new Error('oneapp-glue.js needs oneui-browser.js to be loaded first');

  // ---- style sheets -----------------------------------------------------------------------
  // Elements that render into a shadow root adopt one constructable sheet per distinct text, shared
  // by every instance. Light-DOM elements take <style> children, so the sheets stay with the element.
  const sheets = new Map();
  const canAdopt = typeof CSSStyleSheet === 'function' && 'adoptedStyleSheets' in Document.prototype;
  function sheetFor(css) {
    let s = sheets.get(css);
    if (!s) { s = new CSSStyleSheet(); s.replaceSync(css); sheets.set(css, s); }
    return s;
  }
  const original = O.Host.prototype.addSheet;
  O.Host.prototype.addSheet = function (key, css) {
    const root = this.root;
    if (root && root.__oneapp === 'shadow' && canAdopt) {
      const keys = root.__keys || (root.__keys = new Set());
      if (keys.has(key)) return;
      keys.add(key);
      root.adoptedStyleSheets = [...root.adoptedStyleSheets, sheetFor(css)];
      return;
    }
    if (root && root.__oneapp === 'light') {
      for (const s of root.querySelectorAll(':scope > style[data-oui-sheet]')) {
        if (s.getAttribute('data-oui-sheet') === key) return;
      }
      const style = this.doc.createElement('style');
      style.setAttribute('data-oui-sheet', key);
      style.textContent = css;
      root.appendChild(style);
      return;
    }
    return original.call(this, key, css);
  };

  // A custom element is inline by default; components are boxes. A page rule on the tag overrides
  // this, because rules of the outer document win over :host rules.
  const hostCSS = ':host { display: block; }';

  // ---- parameters -------------------------------------------------------------------------
  // A parameter value travels as [present, text]: a removed attribute and a property set to null,
  // undefined or false are absent; true is present with no text; anything else is its string form.
  function fromProperty(v) {
    if (v === null || v === undefined || v === false) return [false, ''];
    if (v === true) return [true, ''];
    return [true, String(v)];
  }

  // ---- elements ---------------------------------------------------------------------------
  // define registers tag. params lists [attribute, property] pairs. mount(el, root, initial)
  // returns a handle (-1: refused), unmount(handle) disposes, setParam(handle, attribute,
  // present, text) delivers a later change. It returns '' or the error text.
  function define(tag, shadow, params, mount, unmount, setParam) {
    try {
      const attrs = params.map((p) => p[0]);
      class OneAppElement extends HTMLElement {
        static get observedAttributes() { return attrs; }
        constructor() {
          super();
          this._h = undefined;   // handle of the mounted component
          this._pv = Object.create(null);   // attribute -> [present, text], the latest write
          this._raw = Object.create(null);
          // Properties set on the element before its class existed shadow the accessors; take them.
          for (const [attr, prop] of params) {
            if (Object.prototype.hasOwnProperty.call(this, prop)) {
              const v = this[prop];
              delete this[prop];
              this._raw[prop] = v;
              this._pv[attr] = fromProperty(v);
            }
          }
        }
        _write(attr, pair) {
          this._pv[attr] = pair;
          if (this._h !== undefined) setParam(this._h, attr, pair[0], pair[1]);
        }
        connectedCallback() {
          if (this._h !== undefined) return;   // moved within the document: same component
          let root = this;
          if (shadow) {
            root = this.shadowRoot || this.attachShadow({ mode: 'open' });
            root.__oneapp = 'shadow';
            if (canAdopt && !(root.__keys && root.__keys.has('host'))) {
              (root.__keys || (root.__keys = new Set())).add('host');
              root.adoptedStyleSheets = [...root.adoptedStyleSheets, sheetFor(hostCSS)];
            }
          } else {
            this.__oneapp = 'light';
          }
          const initial = Object.keys(this._pv).map((a) => [a, this._pv[a][0], this._pv[a][1]]);
          const h = mount(this, root, initial);
          if (h >= 0) this._h = h;
        }
        disconnectedCallback() {
          if (this._h === undefined) return;
          // A move is a disconnect followed by a connect in the same task; wait one microtask.
          queueMicrotask(() => {
            if (this.isConnected || this._h === undefined) return;
            const h = this._h;
            this._h = undefined;
            unmount(h);
            if (shadow) {
              const r = this.shadowRoot;
              r.replaceChildren();
              r.adoptedStyleSheets = [];
              r.__keys = undefined;
            } else {
              this.replaceChildren();
            }
          });
        }
        attributeChangedCallback(name, _old, value) {
          this._write(name, [value !== null, value === null ? '' : value]);
        }
      }
      for (const [attr, prop] of params) {
        Object.defineProperty(OneAppElement.prototype, prop, {
          configurable: true,
          enumerable: true,
          get() { return Object.prototype.hasOwnProperty.call(this._raw, prop) ? this._raw[prop] : null; },
          set(v) { this._raw[prop] = v; this._write(attr, fromProperty(v)); },
        });
      }
      customElements.define(tag, OneAppElement);
      return '';
    } catch (e) {
      return String(e && e.message ? e.message : e);
    }
  }

  // emit dispatches a bubbling, composed CustomEvent on el.
  function emit(el, type, detail) {
    el.dispatchEvent(new CustomEvent(type, { bubbles: true, composed: true, detail }));
  }
  function emitJSON(el, type, json) {
    emit(el, type, JSON.parse(json));
  }

  // ---- host fetch -------------------------------------------------------------------------
  // hostFetch sends one request through boot({ fetch }) or the browser's fetch with credentials
  // included, and answers a JSON text {status, statusText, headers, body}; headers have lower-case
  // names. Bodies are text. A rejection carries the error text.
  async function hostFetch(url, method, headersJSON, body) {
    const opts = g.oneappOptions || {};
    const f = typeof opts.fetch === 'function' ? opts.fetch : (u, i) => g.fetch(u, i);
    const init = { method, headers: JSON.parse(headersJSON), credentials: 'include' };
    if (body !== '' && method !== 'GET' && method !== 'HEAD') init.body = body;
    const r = await f(url, init);
    const headers = {};
    r.headers.forEach((v, k) => { headers[k.toLowerCase()] = v; });
    return JSON.stringify({ status: r.status, statusText: r.statusText, headers, body: await r.text() });
  }

  // commit reports one applied change set to boot({ onCommit }).
  function commit(info) {
    const opts = g.oneappOptions;
    if (opts && typeof opts.onCommit === 'function') opts.onCommit(info);
  }
  function wantsCommits() {
    const opts = g.oneappOptions;
    return !!(opts && typeof opts.onCommit === 'function');
  }

  g.oneappBrowser = { define, emit, emitJSON, hostFetch, commit, wantsCommits, version: 1 };
})(globalThis);
