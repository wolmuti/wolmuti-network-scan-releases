// New versions: the notice at start, the button that installs them and the
// panel in the settings.
import { t, errText } from './i18n.js';
import { h, fill, icon, api, toast, fail, confirm, guard, size } from './util.js';
import { app } from './state.js';
import { openURL } from './actions.js';
import * as sessions from './sessions.js';

let found = null, bar = null, boxes = [], step = null, busy = false;
const FROM = 'uns-updating';

export async function check() {
  try { found = await api('GET', '/api/update'); } catch { return; /* offline: try again at the next start */ }
  if (found.newer) { bar = h('div.beta-bar.update'); attach(); }
  draw();
}

// attach puts the notice back after the page has been drawn again.
export function attach() { if (bar) document.querySelector('.beta-bar')?.after(bar); draw(); }

const page = () => /^https:/.test(found.pagina) && h('button.link', { onclick: () => openURL(found.pagina) }, t('update.download_it_from_wolmuti_com'));

// draw shows the same state in the notice and in the settings.
function draw() {
  app.status?.(step ? '' : found?.newer ? t('update.new_version_available') : found?.versione ? t('update.up_to_date') : '');
  boxes = boxes.filter((b) => b.isConnected || b.fresh);
  if (bar && found?.newer) {
    fill(bar, step ? h('span', { role: 'status' }, step.text) : h('span', {}, t('update.new_version_available_2', found.versione)),
      step ? step.total && h('progress', { max: step.total, value: step.done }) : found.manual ? page() : h('button.small', { onclick: install }, icon('down'), t('update.update_now')),
      h('div.grow'), !step && h('button.link', { onclick: () => { bar.remove(); bar = null; } }, t('update.later')));
  }
  for (const b of boxes) {
    b.fresh = false;
    fill(b, h('h2', {}, t('update.updates')),
      h('p', { role: 'status' }, step ? step.text : found?.newer ? t('update.available_you_have', found.versione, app.state.version) : found?.versione ? t('update.you_have_the_latest_version', app.state.version) : t('update.installed_version', app.state.version)),
      step?.total && h('progress', { max: step.total, value: step.done, style: { width: '100%', marginBottom: '12px' } }),
      !step && found?.newer && found.manual && h('div.note', {}, errText(found.manual), '. ', page()),
      !step && h('div.row', {}, found?.newer && !found.manual && h('button.primary', { onclick: install }, icon('down'), t('update.update_now')), h('button', { onclick: search }, t('update.check_for_updates'))),
      h('p.muted', { style: { margin: '10px 0 0' } }, t('update.with_one_click_the_program_downloads')));
  }
}

export function panel() {
  const b = h('div.panel');
  b.fresh = true;
  boxes.push(b);
  draw();
  return b;
}

const search = guard(async () => {
  bar?.remove(); bar = null;
  const u = await api('GET', '/api/update');
  found = u; draw();
  if (!u.newer) toast(t('update.the_program_is_up_to_date'));
});

const install = guard(async () => {
  if (busy) return;
  const free = !app.state.site && app.devices.size;
  if ((sessions.count() || free || app.scanning()) && !await confirm(t('update.update_now_2'),
    t('update.the_program_closes_and_opens_again'), t('update.update'), false)) return;
  busy = true;
  step = { text: t('update.downloading') }; draw();
  try { await api('POST', '/api/update', { version: found.versione }); } catch (e) { busy = false; step = null; draw(); throw e; }
});

export function onEvent(event, d) {
  if (event === 'update.progress') step = { text: t('update.downloading_version_of', found?.versione || '', size(d.done), size(d.total)), ...d };
  else if (event === 'update.install') step = { text: t('update.installing_if_the_system_asks_for') };
  else if (event === 'update.error') { busy = false; step = null; fail(d); }
  else if (event === 'update.restart') return restart();
  draw();
}

// restart waits for the new version, which serves this same window.
async function restart() {
  sessionStorage.setItem(FROM, app.state.version);
  const text = h('p', {}, t('update.the_program_opens_again_by_itself'));
  fill(document.getElementById('app'), h('div.empty', { style: { margin: 'auto' }, role: 'status' }, h('h2', {}, t('update.updating')), text));
  let closed = false;
  for (let i = 0; ; i++) {
    await new Promise((r) => setTimeout(r, 700));
    try {
      const r = await fetch('/api/state');
      if (r.ok && (closed || (await r.json()).version !== app.state.version)) return location.replace('/');
    } catch { closed = true; }
    if (i === 130) fill(text, t('update.if_the_program_does_not_open'));
  }
}

// finished tells the result after the restart.
export function finished() {
  const from = sessionStorage.getItem(FROM);
  if (!from) return;
  sessionStorage.removeItem(FROM);
  if (from === app.state.version) toast(t('update.update_failed_the_previous_version_is'), true);
  else toast(t('update.program_updated_to_version', app.state.version));
}
