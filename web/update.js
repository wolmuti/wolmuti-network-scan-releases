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
export function attach() { if (bar) document.querySelector('.beta-bar')?.after(bar); }

const page = () => /^https:/.test(found.pagina) && h('button.link', { onclick: () => openURL(found.pagina) }, t('Scaricala da wolmuti.com', 'Download it from wolmuti.com'));

// draw shows the same state in the notice and in the settings.
function draw() {
  boxes = boxes.filter((b) => b.isConnected || b.fresh);
  if (bar && found?.newer) {
    fill(bar, step ? h('span', { role: 'status' }, step.text) : h('span', {}, t('È disponibile la versione ', 'New version available: '), h('b', {}, found.versione), '.'),
      step ? step.total && h('progress', { max: step.total, value: step.done }) : found.manual ? page() : h('button.small', { onclick: install }, icon('down'), t('Aggiorna ora', 'Update now')),
      h('div.grow'), !step && h('button.link', { onclick: () => { bar.remove(); bar = null; } }, t('Chiudi', 'Close')));
  }
  for (const b of boxes) {
    b.fresh = false;
    fill(b, h('h2', {}, t('Aggiornamenti', 'Updates')),
      h('p', { role: 'status' }, step ? step.text : found?.newer ? [t('È disponibile la versione ', 'Version '), h('b', {}, found.versione), t('. Tu hai la ', ' is available. You have '), app.state.version, '.'] : found?.versione ? t(`Hai la versione più recente (${app.state.version}).`, `You have the latest version (${app.state.version}).`) : t(`Versione installata: ${app.state.version}.`, `Installed version: ${app.state.version}.`)),
      step?.total && h('progress', { max: step.total, value: step.done, style: { width: '100%', marginBottom: '12px' } }),
      !step && found?.newer && found.manual && h('div.note', {}, errText(found.manual), '. ', page()),
      !step && h('div.row', {}, found?.newer && !found.manual && h('button.primary', { onclick: install }, icon('down'), t('Aggiorna ora', 'Update now')), h('button', { onclick: search }, t('Cerca aggiornamenti', 'Check for updates'))),
      h('p.muted', { style: { margin: '10px 0 0' } }, t('Con un clic il programma scarica la nuova versione da wolmuti.com, controlla la firma di wolmuti, la installa e si riapre. Clienti, dispositivi e impostazioni restano.', 'With one click the program downloads the new version from wolmuti.com, checks the wolmuti signature, installs it and opens again. Clients, devices and settings are kept.')));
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
  if (!u.newer) toast(t('Il programma è aggiornato', 'The program is up to date'));
});

const install = guard(async () => {
  if (busy) return;
  const free = !app.state.site && app.devices.size;
  if ((sessions.count() || free || app.scanning()) && !await confirm(t('Aggiornare adesso?', 'Update now?'),
    t('Il programma si chiude e si riapre: le sessioni aperte terminano e la scansione libera non salvata va persa. I dati dei clienti restano.', 'The program closes and opens again: open sessions end and an unsaved free scan is lost. Client data is kept.'), t('Aggiorna', 'Update'), false)) return;
  busy = true;
  step = { text: t('Scaricamento…', 'Downloading…') }; draw();
  try { await api('POST', '/api/update', { version: found.versione }); } catch (e) { busy = false; step = null; draw(); throw e; }
});

export function onEvent(event, d) {
  if (event === 'update.progress') step = { text: t(`Scaricamento della versione ${found?.versione || ''}: ${size(d.done)} di ${size(d.total)}`, `Downloading version ${found?.versione || ''}: ${size(d.done)} of ${size(d.total)}`), ...d };
  else if (event === 'update.install') step = { text: t('Installazione… Se il sistema chiede l\'autorizzazione, conferma.', 'Installing… If the system asks for permission, confirm.') };
  else if (event === 'update.error') { busy = false; step = null; fail(d); }
  else if (event === 'update.restart') return restart();
  draw();
}

// restart waits for the new version, which serves this same window.
async function restart() {
  sessionStorage.setItem(FROM, app.state.version);
  const text = h('p', {}, t('Il programma si riapre da solo tra pochi secondi.', 'The program opens again by itself in a few seconds.'));
  fill(document.getElementById('app'), h('div.empty', { style: { margin: 'auto' }, role: 'status' }, h('h2', {}, t('Aggiornamento in corso', 'Updating')), text));
  let closed = false;
  for (let i = 0; ; i++) {
    await new Promise((r) => setTimeout(r, 700));
    try {
      const r = await fetch('/api/state');
      if (r.ok && (closed || (await r.json()).version !== app.state.version)) return location.replace('/');
    } catch { closed = true; }
    if (i === 130) fill(text, t('Se il programma non si riapre, chiudi questa finestra e avvialo dalla sua icona.', 'If the program does not open again, close this window and start it from its icon.'));
  }
}

// finished tells the result after the restart.
export function finished() {
  const from = sessionStorage.getItem(FROM);
  if (!from) return;
  sessionStorage.removeItem(FROM);
  if (from === app.state.version) toast(t('Aggiornamento non riuscito: è ancora in uso la versione precedente.', 'Update failed: the previous version is still in use.'), true);
  else toast(t(`Programma aggiornato alla versione ${app.state.version}`, `Program updated to version ${app.state.version}`));
}
