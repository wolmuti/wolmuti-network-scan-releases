import { setLang, languages, getLang, t } from './i18n.js';
import { h, fill, icon, api, toast, fail, confirm, guard, select } from './util.js';
import { app } from './state.js';
import * as scanner from './scanner.js';
import * as clients from './clients.js';
import * as devices from './devices.js';
import * as tools from './tools.js';
import * as sessions from './sessions.js';
import * as support from './support.js';
import * as updates from './update.js';
import * as settingsView from './settings.js';
import { view as help } from './help.js';

const root = document.getElementById('app');
const dark = matchMedia('(prefers-color-scheme: dark)');
export function applyTheme() {
  const s = app.state?.settings.theme;
  const v = document.documentElement.dataset.theme = s || (dark.matches ? 'dark' : 'light');
  for (const i of document.querySelectorAll('img.logo')) i.src = v === 'dark' ? 'logo-dark.png' : 'logo.png';
}
dark.addEventListener('change', applyTheme);

const pages = [
  ['scan', 'scan', () => t('app.scan'), scanner],
  ['clients', 'building', () => t('app.clients_and_sites'), clients],
  ['devices', 'book', () => t('app.devices'), devices],
  ['sessions', 'term', () => t('app.open_sessions'), sessions],
  ['tools', 'tool', () => t('app.tools'), tools],
  null,
  ['log', 'log', () => t('app.log'), { view: support.log, show: support.log.show }],
  ['help', 'video', () => t('app.guide_and_videos'), { view: help }],
  ['settings', 'gear', () => t('app.settings'), settingsView],
  ['support', 'chat', () => t('app.support'), support],
];
let current = 'scan', nav, main, place, status, leaving = false;

// Pages are built once and then hidden, so terminals and results survive.
app.go = (id, arg) => {
  current = id;
  const p = pages.find((x) => x?.[0] === id);
  if (!app.views[id]) main.append(app.views[id] = p[3].view());
  for (const [k, v] of Object.entries(app.views)) v.hidden = k !== id;
  for (const b of nav.querySelectorAll('button[data-id]')) b.dataset.id === id ? b.setAttribute('aria-current', 'page') : b.removeAttribute('aria-current');
  p[3].show?.(arg);
};
app.badge = (id, n) => { const b = nav.querySelector(`[data-id=${id}] .count`); b.textContent = n; b.hidden = !n; };

app.status = (s) => { if (status) status.textContent = s ? ' · ' + s : ''; };
app.clientsChanged = () => { fill(place, clients.switcher()); clients.draw(); scanner.refresh(); scanner.where(); };
app.scanning = scanner.running;

app.redraw = () => {
  if (app.state.settings.terms < app.state.termsVersion) return void fill(root, support.terms(async () => { await load(); app.redraw(); updates.check(); }));
  // Live sessions keep their nodes when language or theme change.
  const keep = app.views.sessions;
  app.views = {};
  nav = h('nav', { 'aria-label': 'Menu' }, h('div.brand', {}, h('img.logo', { src: 'logo.png', alt: '' }), h('b', {}, 'Wolmuti Network Scan')), place = h('div', {}, clients.switcher()),
    pages.map((p) => { if (!p) return h('hr'); const [id, ic, name] = p; return [id === 'support' && h('div.space'),
      h('button', { 'data-id': id, title: name(), 'aria-label': name(), onclick: () => app.go(id) }, icon(ic), h('span', {}, name()), h('b.count', { hidden: true }))]; }));
  main = h('main');
  fill(root, nav, h('div.col', {}, support.betaBar(), main, h('div.pie', {}, h('span.version', {}, t('app.version') + app.state.version, status = h('span')), h('div.grow'),
    h('label', {}, t('app.language'), select(Object.entries(languages), getLang(), settingsView.language, { id: 'language' })), h('button.small', { onclick: quit }, icon('power'), t('app.quit')))));
  applyTheme();
  if (keep) { app.views.sessions = keep; main.append(keep); }
  updates.attach();
  app.go(current);
  sessions.count();
};

const quit = guard(async () => {
  if (sessions.count() && !await confirm(t('app.quit_the_application'), t('app.open_sessions_will_be_closed'), t('app.quit'))) return;
  await api('POST', '/api/quit');
  fill(root, h('div.empty', { style: { margin: 'auto' } }, h('h2', {}, t('app.application_closed')), h('p', {}, t('app.you_can_close_this_window'))));
  window.close();
});

async function load() {
  app.state = await api('GET', '/api/state');
  app.devices = new Map(app.state.devices.map((d) => [d.id, d]));
  scanner.restore(app.state.last, app.state.running);
  await setLang(app.state.settings.language);
  applyTheme();
}

function connect() {
  const ws = new WebSocket(`ws://${location.host}/ws/events`);
  ws.onmessage = (m) => {
    const { event, data } = JSON.parse(m.data);
    if (event === 'site') { leaving = true; location.reload(); return; } // another client is open
    if (event.startsWith('update.')) { if (event === 'update.restart') leaving = true; updates.onEvent(event, data); return; }
    if (event === 'error') fail(data); else scanner.onEvent(event, data);
  };
  ws.onclose = () => setTimeout(async () => {
    if (leaving) return;
    try { await load(); connect(); scanner.refresh(); } catch { /* the application was closed */ }
  }, 1500);
}

load().then(() => { app.redraw(); connect(); api('POST', '/api/session', support.locale()); updates.finished(); updates.check(); }).catch((e) => fill(root, h('div.empty', {}, String(e.message))));
addEventListener('beforeunload', (e) => { if (sessions.count() && !leaving) e.preventDefault(); });
const report = (m) => fetch('/api/log', { method: 'POST', headers: { 'X-UNS': '1' }, body: JSON.stringify({ message: String(m) }) }).catch(() => {});
addEventListener('error', (e) => report(`${e.message} ${e.filename}:${e.lineno}`));
addEventListener('unhandledrejection', (e) => { report(e.reason?.stack || e.reason); toast(String(e.reason?.message || e.reason), true); });
