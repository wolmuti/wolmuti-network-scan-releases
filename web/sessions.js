// Integrated SSH, Telnet, VNC and SFTP sessions, one tab each.
import { t, errText } from './i18n.js';
import { h, fill, icon, api, guard, fail, toast, dialog, confirm, prompt, field, size, date, download, menu, wsURL } from './util.js';
import { app } from './state.js';
import { launch } from './actions.js';
import { Terminal } from './vendor/xterm/xterm.mjs';
import { FitAddon } from './vendor/xterm/addon-fit.mjs';

const tabs = []; let active = null, root, bar, area, home;
const defaults = { ssh: 22, sftp: 22, telnet: 23, vnc: 5900 };
const names = { ssh: 'SSH', sftp: 'SFTP', telnet: 'Telnet', vnc: 'VNC' }, icons = { ssh: 'term', telnet: 'term', sftp: 'folder', vnc: 'screen' };

export const count = () => { const n = tabs.filter((x) => x.live).length; app.badge('sessions', n); return n; };

export function view() {
  bar = h('div.tabs'); area = h('div.pane'); home = h('div.page');
  root = h('section', {}, bar, area);
  return root;
}
export function show() { activate(active); }

function drawTabs() {
  fill(home, h('div.empty', {}, h('h2', {}, t('sessions.connect_to_a_device')), h('p', {}, t('sessions.choose_a_session_type_or_open')),
    h('div.row', { style: { justifyContent: 'center' } }, Object.keys(names).map((k) => h('button', { onclick: () => connect(k, {}) }, icon(icons[k]), names[k])))));
  fill(bar, tabs.map((x) => h(`span${x === active ? '.on' : ''}${x.live ? '' : '.dead'}`, {}, h('button', { 'aria-current': x === active ? 'true' : null, onclick: () => activate(x) }, icon(icons[x.kind]), x.title),
    h('button.x', { title: t('actions.close'), 'aria-label': t('actions.close') + ' ' + x.title, onclick: () => closeTab(x) }, '×'))),
  h('button', { title: t('sessions.new_session'), 'aria-label': t('sessions.new_session'), onclick: () => activate(null) }, icon('plus')));
  if (!home.isConnected) area.append(home);
  home.hidden = !!active;
  for (const x of tabs) x.pane.hidden = x !== active;
  count();
}
// The old session loses the focus at once: keys must never reach a hidden one.
function activate(x) { document.activeElement?.blur(); active = x; drawTabs(); x?.fit?.(); x?.focus?.(); }
function addTab(x) { tabs.push(x); area.append(x.pane); activate(x); }
function closeTab(x) { x.close?.(); x.pane.remove(); tabs.splice(tabs.indexOf(x), 1); activate(tabs.at(-1) || null); }
const ended = (x) => { x.live = false; if (tabs.includes(x)) drawTabs(); };

// connect asks for the missing details and opens the session.
export async function connect(kind, target) {
  const ssh = kind === 'ssh' || kind === 'sftp';
  const values = await dialog(names[kind] + (target.name ? ' · ' + target.name : ''), (close) => {
    const host = h('input.mono', { value: target.host || '', placeholder: '192.168.1.10', autofocus: !target.host }), port = h('input.mono', { type: 'number', min: 1, max: 65535, value: target.port || defaults[kind] });
    const user = h('input', { autocomplete: 'off', autofocus: !!target.host, spellcheck: false }), pass = h('input', { type: 'password', autocomplete: 'off' });
    const key = h('textarea.mono', { rows: 3, spellcheck: false, placeholder: '-----BEGIN OPENSSH PRIVATE KEY-----' }), phrase = h('input', { type: 'password', autocomplete: 'off' });
    const file = h('input', { type: 'file', hidden: true, onchange: async () => { if (file.files[0]) key.value = await file.files[0].text(); } });
    const get = () => ({ host: host.value.trim(), port: +port.value || defaults[kind], user: user.value.trim(), password: pass.value, key: key.value.trim() && key.value.trim() + '\n', passphrase: phrase.value, name: target.name });
    const external = app.state.programs.filter((p) => p.path && p.protocol === kind);
    return [h('div.grid', { style: { gridTemplateColumns: '1fr 110px' } }, field(t('sessions.address_or_name'), host), field(t('sessions.port'), port)),
      ssh && h('div.grid', {}, field(t('actions.user'), user), field(t('actions.password'), pass)),
      ssh && h('details', {}, h('summary', {}, t('sessions.sign_in_with_a_private_key')), h('div', { style: { display: 'grid', gap: '10px', marginTop: '10px' } }, key,
        h('div.row.end', {}, h('button', { type: 'button', onclick: () => file.click() }, t('sessions.load_from_file')), file, field(t('sessions.key_passphrase'), phrase)))),
      ssh && h('p.muted', { style: { margin: 0, fontSize: '13px' } }, t('sessions.credentials_stay_in_memory_for_this')),
      kind === 'telnet' && h('div.note.warn', {}, t('sessions.telnet_sends_everything_in_clear_passwords')),
      h('div.foot', {}, external.map((p) => h('button', { type: 'button', onclick: () => { const v = get(); launch(p.id, v.host, v.port, v.user); close(); } }, t('sessions.open_with') + p.name)),
        h('button', { type: 'button', onclick: () => close() }, t('clients.cancel')),
        h('button.primary', { onclick: () => { const v = get(); if (!v.host) host.focus(); else if (ssh && !v.user) user.focus(); else close(v); } }, t('sessions.connect')))];
  });
  if (!values) return;
  app.go('sessions');
  if (kind === 'sftp') return openSFTP(values);
  if (kind === 'vnc') return openVNC(values);
  openTerminal(kind, values);
}

const trust = (key, host) => confirm(key.changed ? t('sessions.warning_the_server_identity_has_changed') : t('sessions.first_connection_to_this_server'),
  (key.changed ? t('sessions.the_key_of_differs_from_the', host)
    : t('sessions.check_that_the_fingerprint_of_is', host)) + `\n${key.keyType}\n${key.fingerprint}`,
  t('sessions.accept_and_connect'), key.changed);

function openTerminal(kind, v) {
  const box = h('div.term'), x = { kind, title: `${v.name || v.host}`, live: true, pane: h('div.pane', {}, box) };
  const term = new Terminal({ fontFamily: 'ui-monospace, "Cascadia Mono", Menlo, Consolas, "DejaVu Sans Mono", monospace', fontSize: 14, scrollback: 10000, cursorBlink: true, theme: { background: '#0B1F3A', foreground: '#E6F2FC', cursor: '#5BB8FF', selectionBackground: '#1C74BD' } });
  const fit = new FitAddon(); term.loadAddon(fit);
  let ws;
  const send = (o) => ws?.readyState === 1 && ws.send(o), enc = new TextEncoder();
  addTab(x); term.open(box); fit.fit();
  // Ctrl+Shift+C / V copy and paste like the usual desktop terminals.
  term.attachCustomKeyEventHandler((e) => {
    if (e.type === 'keydown' && e.ctrlKey && e.shiftKey && e.code === 'KeyC') { navigator.clipboard.writeText(term.getSelection()); e.preventDefault(); return false; }
    return !(e.ctrlKey && e.shiftKey && e.code === 'KeyV');
  });
  term.onData((d) => send(enc.encode(d))); term.onBinary((d) => send(Uint8Array.from(d, (c) => c.charCodeAt(0))));
  term.onResize(({ cols, rows }) => send(JSON.stringify({ cols, rows })));
  const ro = new ResizeObserver(() => { if (box.offsetWidth) fit.fit(); }); ro.observe(box);
  Object.assign(x, { fit: () => fit.fit(), focus: () => term.focus(), close: () => { ro.disconnect(); ws?.close(); term.dispose(); } });
  term.focus();
  const line = (s, c = 33) => term.write(`\r\n\x1b[${c}m${s}\x1b[0m\r\n`);
  const open = (accept) => {
    x.live = true; drawTabs();
    term.write(t('sessions.connecting_to', v.host, v.port) + '\r\n');
    ws = new WebSocket(kind === 'ssh' ? wsURL('/ws/ssh') : wsURL('/ws/telnet', { host: v.host, port: v.port }));
    ws.binaryType = 'arraybuffer';
    let handled = false, asking = false;
    if (kind === 'ssh') ws.onopen = () => ws.send(JSON.stringify({ ...v, accept, cols: term.cols, rows: term.rows }));
    ws.onmessage = async (m) => {
      if (typeof m.data !== 'string') return term.write(new Uint8Array(m.data));
      const c = JSON.parse(m.data);
      if (c.type === 'ready') { v.password = v.key = v.passphrase = ''; send(JSON.stringify({ cols: term.cols, rows: term.rows })); term.focus(); }
      else if (c.type === 'error') { handled = true; line(errText(c.error), 31); }
      else if (c.type === 'hostkey') { handled = asking = true; if (await trust(c.key, v.host)) open(c.key.fingerprint); else { line(t('sessions.connection_cancelled')); ended(x); } }
    };
    ws.onclose = () => { if (!handled) line(t('sessions.session_ended')); if (!asking) ended(x); };
  };
  open('');
}

async function openVNC(v) {
  const box = h('div.vnc'), status = h('span.muted.grow', {}, t('sessions.connecting'));
  const x = { kind: 'vnc', title: v.name || v.host, live: true };
  let rfb;
  x.pane = h('div.pane', {}, h('div.strip', {}, status,
    h('label.check', {}, h('input', { type: 'checkbox', onchange: (e) => { rfb.viewOnly = e.target.checked; } }), t('sessions.view_only')),
    h('label.check', {}, h('input', { type: 'checkbox', checked: true, onchange: (e) => { rfb.scaleViewport = e.target.checked; rfb.clipViewport = !e.target.checked; } }), t('sessions.fit_window')),
    h('button.small', { onclick: () => rfb.sendCtrlAltDel() }, t('sessions.ctrl_alt_del')),
    h('button.small', { onclick: guard(async () => rfb.clipboardPasteFrom(await navigator.clipboard.readText())) }, t('sessions.send_clipboard')),
    h('button.small', { onclick: () => box.requestFullscreen() }, t('sessions.full_screen'))), box);
  addTab(x);
  const { default: RFB } = await import('./vendor/novnc/core/rfb.js');
  rfb = new RFB(box, wsURL('/ws/vnc', { host: v.host, port: v.port }), { shared: true });
  rfb.scaleViewport = true; rfb.background = '#0B1F3A';
  let ok = false;
  rfb.addEventListener('connect', () => { ok = true; status.textContent = t('sessions.connected_to') + v.host; rfb.focus(); });
  rfb.addEventListener('desktopname', (e) => { status.textContent = e.detail.name; });
  rfb.addEventListener('clipboard', (e) => navigator.clipboard.writeText(e.detail.text).catch(() => {}));
  rfb.addEventListener('securityfailure', (e) => { status.className = 'bad grow'; status.textContent = t('sessions.access_denied') + (e.detail.reason || ''); });
  rfb.addEventListener('disconnect', () => { if (!status.classList.contains('bad')) status.textContent = ok ? t('sessions.session_ended') : t('sessions.cannot_connect_no_vnc_server_answers'); ended(x); });
  rfb.addEventListener('credentialsrequired', async (e) => {
    const need = e.detail.types, c = await dialog(t('sessions.vnc_sign_in'), (close) => {
      const f = Object.fromEntries(need.filter((k) => k !== 'target').map((k, i) => [k, h('input', { type: k === 'password' ? 'password' : 'text', autofocus: !i, autocomplete: 'off' })]));
      return [Object.entries(f).map(([k, i]) => field(k === 'password' ? t('actions.password') : t('actions.user'), i)), h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('clients.cancel')),
        h('button.primary', { onclick: () => close(Object.fromEntries(Object.entries(f).map(([k, i]) => [k, i.value]))) }, t('sessions.sign_in')))];
    });
    if (c) rfb.sendCredentials(c); else rfb.disconnect();
  });
  x.close = () => rfb.disconnect(); x.focus = () => rfb.focus();
}

async function openSFTP(v) {
  let id, dir;
  for (let accept = ''; !id;) {
    try { ({ id, dir } = await api('POST', '/api/sftp', { ...v, accept })); } catch (e) {
      if (!e.data?.hostkey) return fail(e);
      if (!await trust(e.data.hostkey, v.host)) return;
      accept = e.data.hostkey.fingerprint;
    }
  }
  v.password = v.key = v.passphrase = '';
  const url = (op, q = '') => `/api/sftp/${id}/${op}${q}`, enc = encodeURIComponent, join = (n) => (dir === '/' ? '/' : dir + '/') + n;
  const where = h('input.mono.grow', { 'aria-label': t('sessions.folder'), onkeydown: (e) => e.key === 'Enter' && go(where.value) }), list = h('tbody'), note = h('span.muted'), picker = h('input', { type: 'file', multiple: true, hidden: true, onchange: () => { upload([...picker.files]); picker.value = ''; } });
  const scroll = h('div.scroll', {}, h('table', {}, h('thead', {}, h('tr', {}, [t('devices.name'), t('sessions.size'), t('sessions.modified'), t('sessions.permissions'), ''].map((s) => h('th', {}, s)))), list));
  const x = { kind: 'sftp', title: v.name || v.host, live: true, close: () => api('DELETE', `/api/sftp/${id}`).catch(() => {}),
    pane: h('div.pane', {}, h('div.strip', {}, h('button.small', { title: t('sessions.parent_folder'), onclick: () => go(dir.replace(/\/[^/]*$/, '') || '/') }, icon('up')), where,
      h('button.small', { onclick: () => picker.click() }, icon('up'), t('sessions.upload')), picker, h('button.small', { onclick: guard(async () => { const n = await prompt(t('sessions.new_folder')); if (n) { await api('POST', url('mkdir'), { path: join(n) }); go(dir); } }) }, icon('plus'), t('sessions.folder')), note), scroll) };
  const go = guard(async (to) => {
    const l = await api('GET', url('list', `?path=${enc(to)}`));
    dir = to; where.value = to;
    fill(list, l.length ? l.map((f) => {
      const get = () => (f.dir ? go(join(f.name)) : download(url('file', `?path=${enc(join(f.name))}`)));
      const more = (px, py) => menu(px, py, [{ icon: f.dir ? 'folder' : 'down', text: f.dir ? t('clients.open_2') : t('sessions.download'), run: get },
        { icon: 'edit', text: t('sessions.rename'), run: guard(async () => { const n = await prompt(t('sessions.new_name'), f.name); if (n && n !== f.name) { await api('POST', url('rename'), { path: join(f.name), to: join(n) }); go(dir); } }) },
        { icon: 'trash', text: t('clients.delete'), run: guard(async () => { if (await confirm(t('sessions.delete') + f.name + '?', f.dir ? t('sessions.the_folder_is_deleted_only_if') : t('sessions.the_file_will_be_deleted_from'), t('clients.delete'))) { await api('POST', url('remove'), { path: join(f.name) }); go(dir); } }) }]);
      return h('tr', { ondblclick: get, oncontextmenu: (e) => { e.preventDefault(); more(e.clientX, e.clientY); } }, h('td', {}, h('button.plain', { onclick: get, style: { height: '26px' } }, icon(f.dir ? 'folder' : 'file'), f.name)),
        h('td.mono.nowrap', {}, f.dir ? '' : size(f.size)), h('td.nowrap', {}, date(f.mtime)), h('td.mono.nowrap', {}, f.mode), h('td', {}, h('button.small', { onclick: (e) => { const r = e.currentTarget.getBoundingClientRect(); more(r.left - 120, r.bottom + 4); } }, t('devices.actions'))));
    }) : h('tr', {}, h('td.muted', { colSpan: 5 }, t('sessions.empty_folder_drop_files_here_to'))));
  });
  const put = (f, over) => new Promise((ok, no) => {
    const r = new XMLHttpRequest(); r.open('PUT', url('file', `?path=${enc(join(f.name))}${over ? '&overwrite=1' : ''}`)); r.setRequestHeader('X-UNS', '1');
    r.upload.onprogress = (e) => { note.textContent = `${f.name} ${Math.round(100 * e.loaded / (e.total || 1))}%`; };
    r.onload = () => { if (r.status === 200) return ok(); let e; try { e = JSON.parse(r.responseText).error; } catch { e = r.statusText; } no(Object.assign(new Error(e), { status: r.status })); };
    r.onerror = () => no(new Error(t('sessions.transfer_interrupted'))); r.send(f);
  });
  const upload = guard(async (files) => {
    let n = 0;
    try {
      for (const f of files) {
        try { await put(f); } catch (e) {
          if (e.status !== 409) throw e;
          if (!await confirm(t('sessions.replace_the_file'), t('sessions.already_exists_on_the_server', f.name), t('sessions.replace'))) continue;
          await put(f, true);
        }
        n++;
      }
    } finally { note.textContent = ''; go(dir); }
    if (n) toast(n === 1 ? t('sessions.file_uploaded') : t('sessions.files_uploaded', n));
  });
  scroll.addEventListener('dragover', (e) => { e.preventDefault(); scroll.classList.add('drop'); });
  scroll.addEventListener('dragleave', () => scroll.classList.remove('drop'));
  scroll.addEventListener('drop', (e) => { e.preventDefault(); scroll.classList.remove('drop'); upload([...e.dataTransfer.files]); });
  addTab(x); go(dir);
}
