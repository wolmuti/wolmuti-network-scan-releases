import { setLang, t } from './i18n.js';
import { h, fill, icon, api, toast, fail, confirm, guard } from './util.js';
import { app } from './state.js';
import * as scanner from './scanner.js';
import * as clients from './clients.js';
import * as devices from './devices.js';
import * as tools from './tools.js';
import * as sessions from './sessions.js';
import * as support from './support.js';
import * as updates from './update.js';
import * as settingsView from './settings.js';

const root = document.getElementById('app');
const dark = matchMedia('(prefers-color-scheme: dark)');
export function applyTheme() {
  const s = app.state?.settings.theme;
  document.documentElement.dataset.theme = s || (dark.matches ? 'dark' : 'light');
}
dark.addEventListener('change', applyTheme);

const pages = [
  ['scan', 'scan', () => t('Scansione', 'Scan'), scanner],
  ['clients', 'building', () => t('Clienti', 'Clients'), clients],
  ['devices', 'book', () => t('Dispositivi', 'Devices'), devices],
  ['sessions', 'term', () => t('Sessioni', 'Sessions'), sessions],
  ['tools', 'tool', () => t('Strumenti', 'Tools'), tools],
  ['support', 'chat', () => t('Assistenza', 'Support'), support],
  ['settings', 'gear', () => t('Impostazioni', 'Settings'), settingsView],
  ['help', 'help', () => t('Guida', 'Help'), { view: settingsView.help }],
];
let current = 'scan', nav, main, place, leaving = false;

// Pages are built once and then hidden, so terminals and results survive.
app.go = (id, arg) => {
  current = id;
  const p = pages.find((x) => x[0] === id);
  if (!app.views[id]) main.append(app.views[id] = p[3].view());
  for (const [k, v] of Object.entries(app.views)) v.hidden = k !== id;
  for (const b of nav.querySelectorAll('button[data-id]')) b.dataset.id === id ? b.setAttribute('aria-current', 'page') : b.removeAttribute('aria-current');
  p[3].show?.(arg);
};
app.badge = (id, n) => { const b = nav.querySelector(`[data-id=${id}] .count`); b.textContent = n; b.hidden = !n; };

app.clientsChanged = () => { fill(place, clients.switcher()); clients.draw(); scanner.refresh(); scanner.where(); };
app.scanning = scanner.running;

app.redraw = () => {
  if (app.state.settings.terms < app.state.termsVersion) return void fill(root, support.terms(async () => { await load(); app.redraw(); updates.check(); }));
  // Live sessions keep their nodes when language or theme change.
  const keep = app.views.sessions;
  app.views = {};
  nav = h('nav', { 'aria-label': 'Menu' }, h('div.brand', {}, h('img', { src: 'icon.svg', alt: '' }), h('div', {}, 'Universal Network Scan', h('span.beta', {}, 'BETA'))), place = h('div', {}, clients.switcher()),
    pages.map(([id, ic, name]) => [id === 'settings' && h('div.space'),
      h('button', { 'data-id': id, title: name(), onclick: () => app.go(id) }, icon(ic), h('span', {}, name()), h('b.count', { hidden: true }))]),
    h('button', { title: t('Esci', 'Quit'), onclick: quit }, icon('power'), h('span', {}, t('Esci', 'Quit'))),
    h('div.by', {}, `v${app.state.version}`, h('br'), 'by ', h('b', {}, 'wolmuti')));
  main = h('main');
  fill(root, nav, h('div.col', {}, support.betaBar(), main));
  if (keep) { app.views.sessions = keep; main.append(keep); }
  updates.attach();
  app.go(current);
  sessions.count();
};

const quit = guard(async () => {
  if (sessions.count() && !await confirm(t('Uscire dal programma?', 'Quit the application?'), t('Le sessioni aperte verranno chiuse.', 'Open sessions will be closed.'), t('Esci', 'Quit'))) return;
  await api('POST', '/api/quit');
  fill(root, h('div.empty', { style: { margin: 'auto' } }, h('h2', {}, t('Programma chiuso', 'Application closed')), h('p', {}, t('Puoi chiudere questa finestra.', 'You can close this window.'))));
  window.close();
});

async function load() {
  app.state = await api('GET', '/api/state');
  app.devices = new Map(app.state.devices.map((d) => [d.id, d]));
  scanner.restore(app.state.last, app.state.running);
  setLang(app.state.settings.language);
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
