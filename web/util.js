import { t, getLang, errText } from './i18n.js';

// h('button.primary', {onclick}, 'Text', child) builds DOM nodes. Strings
// always become text nodes: names and banners come from the network and must
// never be parsed as HTML.
export function h(spec, props, ...kids) {
  const [tag, ...cls] = spec.split('.');
  const el = document.createElement(tag || 'div');
  if (cls.length) el.className = cls.join(' ');
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'style') Object.assign(el.style, v);
    else if (k in el && k !== 'list' && k !== 'form') el[k] = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  add(el, kids);
  return el;
}
export function add(el, kids) {
  for (const k of kids.flat(Infinity)) if (k != null && k !== false) el.append(k.nodeType ? k : String(k));
  return el;
}
export const fill = (el, ...kids) => { el.replaceChildren(); return add(el, kids); };

const paths = {
  scan: 'M4 12a8 8 0 0 1 13.7-5.6M20 12a8 8 0 0 1-13.7 5.6M17 3v4h-4M7 21v-4h4', book: 'M5 4h11a3 3 0 0 1 3 3v13H8a3 3 0 0 1-3-3zM5 17a3 3 0 0 1 3-3h11',
  tool: 'M14.5 6.5a4 4 0 0 1 5-1l-2.6 2.6 1 2 2 1L22 9a4 4 0 0 1-6 4L8 21l-4-4 8-8a4 4 0 0 1 2.500-2.500z', term: 'M4 5h16v14H4zM7.500 9.500l3 2.500-3 2.500M13 15h4',
  chat: 'M4 5h16v11H10l-4 4v-4H4zM8 9h8M8 12h5', gear: 'M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM12 3v3M12 18v3M3 12h3M18 12h3M5.600 5.600l2.100 2.100M16.300 16.300l2.100 2.100M5.600 18.400l2.100-2.100M16.300 7.700l2.100-2.100',
  help: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM9.500 9.500a2.500 2.500 0 1 1 3.500 2.300c-.700.300-1 .800-1 1.700M12 16.500v.1', power: 'M12 4v8M7 6.500a7 7 0 1 0 10 0',
  star: 'm12 4 2.500 5.200 5.500.700-4 3.900 1 5.600-5-2.700-5 2.700 1-5.600-4-3.900 5.500-.700z', play: 'M7 5v14l12-7z', stop: 'M6 6h12v12H6z', down: 'M12 4v11M7 11l5 5 5-5M5 20h14', up: 'M12 20V8M7 12l5-5 5 5M5 4h14',
  router: 'M4 13h16v6H4zM8 16h.1M12 16h.1M12 13V9M8.500 8a5 5 0 0 1 7 0M6 5.500a8.500 8.500 0 0 1 12 0', printer: 'M7 9V4h10v5M7 17H4V9h16v8h-3M7 14h10v6H7z',
  camera: 'M3 8l12-3 2 6-12 3zM17 8l4-1M8 13.500V18H4M4 16v4', nas: 'M5 4h14v7H5zM5 13h14v7H5zM8 7.500h.1M8 16.500h.1M12 7.500h4M12 16.500h4', server: 'M5 4h14v7H5zM5 13h14v7H5zM8 7.500h.1M8 16.500h.1M12 7.500h4M12 16.500h4',
  voip: 'M6 4h4l1.500 4.500L9 10a11 11 0 0 0 5 5l1.500-2.500L20 14v4a2 2 0 0 1-2 2A14 14 0 0 1 4 6a2 2 0 0 1 2-2z', phone: 'M7 3h10v18H7zM11 18h2', media: 'M3 5h18v12H3zM8 21h8', computer: 'M4 5h16v10H4zM2 19h20',
  network: 'M3 9h18v6H3zM7 12h.1M10.500 12h.1M14 12h.1M17.500 12h.1', iot: 'M9 18h6M10 21h4M12 3a6 6 0 0 0-4 10.500c.700.700 1 1.500 1 2.500h6c0-1 .300-1.800 1-2.500A6 6 0 0 0 12 3z', unknown: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM9.500 9.500a2.500 2.500 0 1 1 3.500 2.300c-.700.300-1 .800-1 1.700M12 16.500v.1',
  folder: 'M3 6h6l2 2h10v11H3z', file: 'M6 3h8l4 4v14H6zM14 3v4h4', screen: 'M3 5h18v12H3zM8 21h8M7 9l3 2.500L7 14', globe: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18',
  wake: 'M12 4v5M5 8l3 3M19 8l-3 3M4 16h16M7 16a5 5 0 0 1 10 0M8 20h8', building: 'M4 21V5l8-2v18M12 8h8v13M3 21h18M7 8h2M7 12h2M7 16h2M15 12h2M15 16h2', ear: 'M12 21v-8M8.5 16.5a5 5 0 1 1 7 0M5.6 19.4a9 9 0 1 1 12.8 0M12 13a1 1 0 1 0 0-2 1 1 0 0 0 0 2z', pulse: 'M3 12h4l3-7 4 14 3-7h4', route: 'M6 19a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM18 9a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM8 17h6a3 3 0 0 0 0-6h-4a3 3 0 0 1 0-6h6',
  ports: 'M4 6h16M4 12h16M4 18h16M8 4v4M15 10v4M10 16v4', lock: 'M6 11h12v9H6zM9 11V8a3 3 0 0 1 6 0v3', calc: 'M6 3h12v18H6zM9 7h6M9 12h.1M12 12h.1M15 12h.1M9 16h.1M12 16h.1M15 16h.1', tag: 'M4 4h8l8 8-8 8-8-8zM8 8h.1', plus: 'M12 5v14M5 12h14', close: 'M6 6l12 12M18 6 6 18', trash: 'M5 7h14M9 7V4h6v3M7 7l1 13h8l1-13', copy: 'M8 8h12v12H8zM16 8V4H4v12h4', edit: 'M4 20l1-4L16 5l3 3L8 19z',
};
export function icon(name) {
  const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  s.setAttribute('viewBox', '0 0 24 24'); s.setAttribute('class', 'i'); s.setAttribute('aria-hidden', 'true');
  const p = document.createElementNS('http://www.w3.org/2000/svg', 'path');
  p.setAttribute('d', paths[name] || paths.unknown); s.append(p);
  return s;
}

// deviceIcon shows the image with the given id, or the symbol of the type.
export function deviceIcon(id, type) {
  if (!id) return icon(type);
  return h('img.devicon', { src: 'api/icon/' + id, alt: '', onerror: (e) => e.target.replaceWith(icon(type)) });
}

export async function api(method, url, body) {
  const o = { method, headers: { 'X-UNS': '1' } };
  if (body !== undefined) { o.headers['Content-Type'] = 'application/json'; o.body = JSON.stringify(body); }
  let r;
  try { r = await fetch(url, o); } catch { throw new Error(t('Il programma non risponde. Riavvialo.', 'The application is not responding. Restart it.')); }
  const text = await r.text();
  let v; try { v = JSON.parse(text); } catch { v = { error: text || r.statusText }; }
  if (!r.ok) throw Object.assign(new Error(v.error || r.statusText), { status: r.status, data: v });
  return v;
}

export function toast(msg, bad) {
  let box = document.getElementById('toasts');
  if (!box) document.body.append(box = h('div', { id: 'toasts', role: 'status' }));
  const el = h(bad ? 'div.err' : 'div', {}, msg);
  box.append(el);
  setTimeout(() => el.remove(), bad ? 7000 : 3500);
}
export const fail = (e) => toast(errText(e), true);
export const guard = (fn) => async (...a) => { try { return await fn(...a); } catch (e) { fail(e); } };

// dialog shows a form. build(close) returns its content; it resolves with the
// value given to close, or null.
export function dialog(title, build) {
  return new Promise((done) => {
    let value = null;
    const d = h('dialog', { onclose: () => { d.remove(); done(value); } });
    const close = (v = null) => { value = v; d.close(); };
    d.append(h('form', { onsubmit: (e) => e.preventDefault(), noValidate: true }, h('h1', {}, title), build(close, d)));
    document.body.append(d);
    d.showModal();
  });
}
export const confirm = (title, text, action, danger = true) => dialog(title, (close) => [
  h('p', {}, text),
  h('div.foot', {}, h('button', { type: 'button', onclick: () => close(false) }, t('Annulla', 'Cancel')),
    h(danger ? 'button.stop' : 'button.primary', { onclick: () => close(true) }, action))]);
export const prompt = (title, value = '', action = 'OK') => dialog(title, (close) => {
  const i = h('input', { value, autofocus: true, 'aria-label': title });
  return [i, h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('Annulla', 'Cancel')),
    h('button.primary', { onclick: () => close(i.value.trim()) }, action))];
});

export function menu(x, y, items) {
  document.querySelector('.menu')?.remove();
  const el = h('div.menu', { role: 'menu' }, items.filter(Boolean).map((i) => (i === '-' ? h('hr')
    : h('button', { role: 'menuitem', onclick: () => { close(); i.run(); } }, icon(i.icon), i.text))));
  const close = () => { el.remove(); removeEventListener('pointerdown', out, true); removeEventListener('keydown', key, true); };
  const out = (e) => { if (!el.contains(e.target)) close(); };
  const key = (e) => {
    const b = [...el.querySelectorAll('button')], n = b.indexOf(document.activeElement);
    if (e.key === 'Escape') close();
    else if (e.key === 'ArrowDown') b[(n + 1) % b.length].focus();
    else if (e.key === 'ArrowUp') b[(n - 1 + b.length) % b.length].focus();
    else return;
    e.preventDefault(); e.stopPropagation();
  };
  document.body.append(el);
  el.style.left = Math.max(4, Math.min(x, innerWidth - el.offsetWidth - 6)) + 'px';
  el.style.top = Math.max(4, Math.min(y, innerHeight - el.offsetHeight - 6)) + 'px';
  addEventListener('pointerdown', out, true); addEventListener('keydown', key, true);
  el.querySelector('button')?.focus();
}

export const field = (label, input, hint) => h('label.field', {}, label, input, hint && h('small', {}, hint));
export const select = (options, value, onchange, props) => h('select', { onchange: (e) => onchange?.(e.target.value), ...props },
  options.map(([v, l]) => h('option', { value: v, selected: v === value }, l)));
export const date = (d) => { const x = new Date(d); return x.getFullYear() < 2000 ? '' : x.toLocaleString(getLang() === 'en' ? 'en-GB' : 'it-IT', { dateStyle: 'short', timeStyle: 'short' }); };
export const size = (n) => { let i = 0; while (n >= 1024 && i < 4) { n /= 1024; i++; } return n.toLocaleString(getLang(), { maximumFractionDigits: i ? 1 : 0 }) + ' ' + ['B', 'KB', 'MB', 'GB', 'TB'][i]; };
export const num = (n) => n.toLocaleString(getLang());
export const ipKey = (ip) => { const p = String(ip).split('.'); return p.length === 4 ? p.reduce((a, b) => a * 256 + +b, 0) : 2 ** 33; };
export const copy = guard(async (s) => { await navigator.clipboard.writeText(s); toast(t('Copiato: ', 'Copied: ') + s); });
export function download(url) { const a = h('a', { href: url, download: '' }); document.body.append(a); a.click(); a.remove(); }
export const wsURL = (path, q) => `ws://${location.host}${path}?${new URLSearchParams(q || {})}`;
