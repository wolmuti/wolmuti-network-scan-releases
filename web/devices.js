import { t, label, keys, errText } from './i18n.js';
import { h, fill, icon, deviceIcon, api, guard, menu, field, select, dialog, confirm, date, ipKey, wsURL, toast } from './util.js';
import { app, displayName, iconOf, settings } from './state.js';
import { actionsFor, wake } from './actions.js';
import { refresh, update } from './scanner.js';

let root, body, filter, onlyFav = false, monitor = null, live = new Map(), btn;

// toPNG reduces an image chosen by the user to the size of an icon.
async function toPNG(file) {
  const url = URL.createObjectURL(file), img = new Image();
  try {
    img.src = url;
    try { await img.decode(); } catch { throw new Error('not an image'); }
    const c = document.createElement('canvas'), k = 96 / Math.max(img.naturalWidth || 96, img.naturalHeight || 96), w = (img.naturalWidth || 96) * k, ht = (img.naturalHeight || 96) * k;
    c.width = c.height = 96;
    c.getContext('2d').drawImage(img, (96 - w) / 2, (96 - ht) / 2, w, ht);
    return c.toDataURL('image/png').split(',')[1];
  } finally { URL.revokeObjectURL(url); }
}

export const editDevice = guard(async (d) => {
  if (!d.id) return toast(t('Attendi la fine della scansione per modificare il dispositivo.', 'Wait for the scan to finish before editing the device.'));
  await dialog(t('Modifica dispositivo', 'Edit device'), (close) => {
    const name = h('input', { value: d.customName || '', placeholder: d.name || '', autofocus: true }), tags = h('input', { value: (d.tags || []).join(', '), placeholder: t('ufficio, piano 1', 'office, floor 1') });
    const notes = h('textarea', { rows: 4, value: d.notes || '' }), fav = h('input', { type: 'checkbox', checked: d.favorite });
    let chosen; // undefined: unchanged, '': automatic
    const now = h('span.typei', {}, deviceIcon(iconOf(d), d.type)), all = h('input', { type: 'checkbox', disabled: true, checked: !d.customIcon && !!settings().vendorIcons?.[d.vendor?.trim()] });
    const file = h('input', { type: 'file', accept: 'image/*', hidden: true, onchange: guard(async () => {
      if (!file.files[0]) return;
      chosen = await toPNG(file.files[0]); all.disabled = false; fill(now, h('img.devicon', { src: 'data:image/png;base64,' + chosen, alt: '' }));
    }) });
    const save = guard(async () => {
      const r = await api('PUT', '/api/devices/' + encodeURIComponent(d.id), { customName: name.value, notes: notes.value, tags: tags.value.split(','), favorite: fav.checked });
      app.devices.set(r.id, r);
      if (chosen !== undefined) {
        const i = await api('PUT', '/api/devices/' + encodeURIComponent(d.id) + '/icon', { data: chosen, vendor: all.checked });
        app.devices.set(r.id, i.device); app.state.settings = i.settings;
      }
      close(true);
    });
    return [h('p.mono.muted', {}, [d.ip, d.mac].filter(Boolean).join('  ')), field(t('Nome personalizzato', 'Custom name'), name), field(t('Tag, separati da virgola', 'Tags, separated by commas'), tags), field(t('Note', 'Notes'), notes),
      h('div.row', {}, now, h('span', {}, t('Icona', 'Icon')), h('button.small', { type: 'button', onclick: () => file.click() }, t('Scegli immagine…', 'Choose image…')),
        h('button.small', { type: 'button', onclick: () => { chosen = ''; all.disabled = false; fill(now, deviceIcon(settings().noIcons ? '' : d.icon, d.type)); } }, t('Automatica', 'Automatic')), file),
      d.vendor && h('label.check', {}, all, t('Usa l\'icona per tutti i dispositivi ', 'Use the icon for all devices by ') + d.vendor),
      h('label.check', {}, fav, t('Preferito (compare nel monitoraggio)', 'Favourite (included in monitoring)')),
      h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('Annulla', 'Cancel')), h('button.primary', { onclick: save }, t('Salva', 'Save')))];
  });
  draw(); update();
});

const addDevice = () => dialog(t('Aggiungi dispositivo', 'Add device'), (close) => {
  const name = h('input', { autofocus: true }), ip = h('input.mono', { placeholder: '192.168.1.10' }), mac = h('input.mono', { placeholder: 'AA:BB:CC:DD:EE:FF' });
  const type = select(keys('type').map((k) => [k, label('type', k)]), 'computer');
  const err = h('div');
  return [h('p.muted', {}, t('Utile per i computer spenti da accendere con Wake-on-LAN.', 'Useful for computers that are off and that you want to wake.')), field(t('Nome', 'Name'), name),
    h('div.grid', {}, field(t('Indirizzo IP', 'IP address'), ip), field(t('Indirizzo MAC', 'MAC address'), mac)), field(t('Tipo', 'Type'), type), err,
    h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('Annulla', 'Cancel')), h('button.primary', { onclick: async () => {
      try { const d = await api('POST', '/api/devices', { customName: name.value.trim(), ip: ip.value.trim(), mac: mac.value.trim(), type: type.value, tags: [] }); app.devices.set(d.id, d); draw(); close(); } catch (e) { fill(err, h('div.note.bad', {}, errText(e))); }
    } }, t('Aggiungi', 'Add')))];
});

export function view() {
  body = h('div');
  filter = h('input', { type: 'search', placeholder: t('Cerca…', 'Search…'), oninput: draw });
  btn = h('button', { onclick: toggle });
  root = h('section.page.wide', { onrefresh: draw }, h('div.pagehead', {}, h('h1.grow', {}, t('Dispositivi conosciuti', 'Known devices')), filter,
    h('label.check', {}, h('input', { type: 'checkbox', checked: onlyFav, onchange: (e) => { onlyFav = e.target.checked; draw(); } }), t('Solo preferiti', 'Favourites only')),
    btn, h('button', { onclick: addDevice }, icon('plus'), t('Aggiungi', 'Add'))), body);
  draw();
  return root;
}
export const show = () => draw();

// Monitoring checks the favourites, or every device when there are none.
function toggle() {
  if (monitor) { monitor.close(); monitor = null; live.clear(); return draw(); }
  const all = [...app.devices.values()].filter((d) => d.ip), fav = all.filter((d) => d.favorite), l = (fav.length ? fav : all).slice(0, 200);
  if (!l.length) return toast(t('Nessun dispositivo da controllare.', 'No device to monitor.'));
  monitor = new WebSocket(wsURL('/ws/tool/monitor', { hosts: l.map((d) => d.ip).join(','), interval: 10 }));
  monitor.onmessage = (m) => {
    const r = JSON.parse(m.data); if (r.end) return;
    const old = live.get(r.host), d = l.find((x) => x.ip === r.host);
    if (old && old.ok !== r.ok) toast(`${displayName(d) || r.host}: ${r.ok ? t('di nuovo raggiungibile', 'reachable again') : t('non risponde più', 'stopped responding')}`, !r.ok);
    live.set(r.host, { ...r, since: old && old.ok === r.ok ? old.since : new Date() });
    draw();
  };
  monitor.onclose = () => { monitor = null; live.clear(); draw(); };
  draw();
}

function draw() {
  if (!body) return;
  fill(btn, icon(monitor ? 'stop' : 'pulse'), monitor ? t('Ferma monitoraggio', 'Stop monitoring') : t('Monitora', 'Monitor'));
  const q = filter.value.trim().toLowerCase();
  const l = [...app.devices.values()].filter((d) => (!onlyFav || d.favorite) && (!q || [d.ip, d.mac, d.name, d.customName, d.vendor, d.notes, ...(d.tags || [])].some((v) => v?.toLowerCase().includes(q))))
    .sort((a, b) => b.favorite - a.favorite || ipKey(a.ip) - ipKey(b.ip));
  if (!l.length) return fill(body, h('div.empty', {}, h('h2', {}, t('Nessun dispositivo', 'No devices')), h('p', {}, t('Ogni scansione salva qui i dispositivi trovati, con nomi, note e data di ultimo contatto.', 'Every scan saves the devices it finds here, with names, notes and last contact.'))));
  fill(body, h('div.panel', { style: { padding: 0, overflow: 'auto' } }, h('table', {}, h('thead', {}, h('tr', {}, ['', t('Nome', 'Name'), 'IP', 'MAC', t('Produttore', 'Vendor'), monitor ? t('Stato', 'Status') : t('Ultima volta', 'Last seen'), t('Note', 'Notes'), ''].map((x) => h('th', {}, x)))),
    h('tbody', {}, l.map((d) => { const s = live.get(d.ip); return h('tr', { oncontextmenu: (e) => { e.preventDefault(); open(e.clientX, e.clientY, d); } },
      h('td', { title: label('type', d.type) }, h('span.typei', {}, deviceIcon(iconOf(d), d.type))), h('td.nm', {}, d.favorite && '★ ', d.customName || d.name || '–', (d.tags || []).map((g) => [' ', h('span.tag', {}, g)])),
      h('td.mono.nowrap', {}, d.ip || '–'), h('td.mono.nowrap', {}, d.mac || '–'), h('td', {}, d.vendor || '–'),
      h('td.nowrap', {}, monitor ? (s ? h(s.ok ? 'span.ok' : 'span.bad', { title: t('da ', 'since ') + date(s.since) }, s.ok ? t('Attivo', 'Up') + (s.rtt != null ? ` ${s.rtt.toFixed(1)} ms` : '') : t('Non risponde', 'Down')) : '…') : date(d.lastSeen) || '–'),
      h('td', {}, d.notes), h('td.nowrap', {}, h('button.small', { disabled: !d.mac, title: 'Wake-on-LAN', onclick: () => wake(d.mac) }, icon('wake')), ' ',
        h('button.small', { onclick: (e) => { const r = e.currentTarget.getBoundingClientRect(); open(r.left - 160, r.bottom + 4, d); } }, t('Azioni', 'Actions')))); })))));
}
const open = (x, y, d) => menu(x, y, [...actionsFor(d, () => editDevice(d)), { icon: 'trash', text: t('Rimuovi dall\'elenco', 'Remove from the list'), run: guard(async () => {
  if (!await confirm(t('Rimuovere il dispositivo?', 'Remove the device?'), t('Nome, note e tag salvati andranno persi.', 'Its saved name, notes and tags will be lost.'), t('Rimuovi', 'Remove'))) return;
  await api('DELETE', '/api/devices/' + encodeURIComponent(d.id)); app.devices.delete(d.id); draw(); refresh();
}) }]);
