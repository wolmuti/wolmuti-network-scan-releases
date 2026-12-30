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
  if (!d.id) return toast(t('devices.wait_for_the_scan_to_finish'));
  await dialog(t('devices.edit_device'), (close) => {
    const name = h('input', { value: d.customName || '', placeholder: d.name || '', autofocus: true }), tags = h('input', { value: (d.tags || []).join(', '), placeholder: t('devices.office_floor_1') });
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
    return [h('p.mono.muted', {}, [d.ip, d.mac].filter(Boolean).join('  ')), field(t('devices.custom_name'), name), field(t('devices.tags_separated_by_commas'), tags), field(t('clients.notes'), notes),
      h('div.row', {}, now, h('span', {}, t('devices.icon')), h('button.small', { type: 'button', onclick: () => file.click() }, t('devices.choose_image')),
        h('button.small', { type: 'button', onclick: () => { chosen = ''; all.disabled = false; fill(now, deviceIcon(settings().noIcons ? '' : d.icon, d.type)); } }, t('devices.automatic')), file),
      d.vendor && h('label.check', {}, all, t('devices.use_the_icon_for_all_devices') + d.vendor),
      h('label.check', {}, fav, t('devices.favourite_included_in_monitoring')),
      h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('clients.cancel')), h('button.primary', { onclick: save }, t('clients.save')))];
  });
  draw(); update();
});

const addDevice = () => dialog(t('devices.add_device'), (close) => {
  const name = h('input', { autofocus: true }), ip = h('input.mono', { placeholder: '192.168.1.10' }), mac = h('input.mono', { placeholder: 'AA:BB:CC:DD:EE:FF' });
  const type = select(keys('type').map((k) => [k, label('type', k)]), 'computer');
  const err = h('div');
  return [h('p.muted', {}, t('devices.useful_for_computers_that_are_off')), field(t('devices.name'), name),
    h('div.grid', {}, field(t('devices.ip_address'), ip), field(t('devices.mac_address'), mac)), field(t('devices.type'), type), err,
    h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('clients.cancel')), h('button.primary', { onclick: async () => {
      try { const d = await api('POST', '/api/devices', { customName: name.value.trim(), ip: ip.value.trim(), mac: mac.value.trim(), type: type.value, tags: [] }); app.devices.set(d.id, d); draw(); close(); } catch (e) { fill(err, h('div.note.bad', {}, errText(e))); }
    } }, t('devices.add')))];
});

export function view() {
  body = h('div');
  filter = h('input', { type: 'search', placeholder: t('devices.search'), oninput: draw });
  btn = h('button', { onclick: toggle });
  root = h('section.page.wide', { onrefresh: draw }, h('div.pagehead', {}, h('h1.grow', {}, t('app.devices')), filter,
    h('label.check', {}, h('input', { type: 'checkbox', checked: onlyFav, onchange: (e) => { onlyFav = e.target.checked; draw(); } }), t('devices.favourites_only')),
    btn, h('button', { onclick: addDevice }, icon('plus'), t('devices.add'))), body);
  draw();
  return root;
}
export const show = () => draw();

// Monitoring checks the favourites, or every device when there are none.
function toggle() {
  if (monitor) { monitor.close(); monitor = null; live.clear(); return draw(); }
  const all = [...app.devices.values()].filter((d) => d.ip), fav = all.filter((d) => d.favorite), l = (fav.length ? fav : all).slice(0, 200);
  if (!l.length) return toast(t('devices.no_device_to_monitor'));
  monitor = new WebSocket(wsURL('/ws/tool/monitor', { hosts: l.map((d) => d.ip).join(','), interval: 10 }));
  monitor.onmessage = (m) => {
    const r = JSON.parse(m.data); if (r.end) return;
    const old = live.get(r.host), d = l.find((x) => x.ip === r.host);
    if (old && old.ok !== r.ok) toast(`${displayName(d) || r.host}: ${r.ok ? t('devices.reachable_again') : t('devices.stopped_responding')}`, !r.ok);
    live.set(r.host, { ...r, since: old && old.ok === r.ok ? old.since : new Date() });
    draw();
  };
  monitor.onclose = () => { monitor = null; live.clear(); draw(); };
  draw();
}

function draw() {
  if (!body) return;
  fill(btn, icon(monitor ? 'stop' : 'pulse'), monitor ? t('devices.stop_monitoring') : t('devices.monitor'));
  const q = filter.value.trim().toLowerCase();
  const l = [...app.devices.values()].filter((d) => (!onlyFav || d.favorite) && (!q || [d.ip, d.mac, d.name, d.customName, d.vendor, d.notes, ...(d.tags || [])].some((v) => v?.toLowerCase().includes(q))))
    .sort((a, b) => b.favorite - a.favorite || ipKey(a.ip) - ipKey(b.ip));
  if (!l.length) return fill(body, h('div.empty', {}, h('h2', {}, t('devices.no_devices')), h('p', {}, t('devices.every_scan_saves_the_devices_it'))));
  fill(body, h('div.panel', { style: { padding: 0, overflow: 'auto' } }, h('table', {}, h('thead', {}, h('tr', {}, ['', t('devices.name'), 'IP', 'MAC', t('devices.vendor'), monitor ? t('devices.status') : t('devices.last_seen'), t('clients.notes'), ''].map((x) => h('th', {}, x)))),
    h('tbody', {}, l.map((d) => { const s = live.get(d.ip); return h('tr', { oncontextmenu: (e) => { e.preventDefault(); open(e.clientX, e.clientY, d); } },
      h('td', { title: label('type', d.type) }, h('span.typei', {}, deviceIcon(iconOf(d), d.type))), h('td.nm', {}, d.favorite && '★ ', d.customName || d.name || '–', (d.tags || []).map((g) => [' ', h('span.tag', {}, g)])),
      h('td.mono.nowrap', {}, d.ip || '–'), h('td.mono.nowrap', {}, d.mac || '–'), h('td', {}, d.vendor || '–'),
      h('td.nowrap', {}, monitor ? (s ? h(s.ok ? 'span.ok' : 'span.bad', { title: t('devices.since') + date(s.since) }, s.ok ? t('devices.up') + (s.rtt != null ? ` ${s.rtt.toFixed(1)} ms` : '') : t('devices.down')) : '…') : date(d.lastSeen) || '–'),
      h('td', {}, d.notes), h('td.nowrap', {}, h('button.small', { disabled: !d.mac, title: 'Wake-on-LAN', onclick: () => wake(d.mac) }, icon('wake')), ' ',
        h('button.small', { onclick: (e) => { const r = e.currentTarget.getBoundingClientRect(); open(r.left - 160, r.bottom + 4, d); } }, t('devices.actions')))); })))));
}
const open = (x, y, d) => menu(x, y, [...actionsFor(d, () => editDevice(d)), { icon: 'trash', text: t('devices.remove_from_the_list'), run: guard(async () => {
  if (!await confirm(t('devices.remove_the_device'), t('devices.its_saved_name_notes_and_tags'), t('devices.remove'))) return;
  await api('DELETE', '/api/devices/' + encodeURIComponent(d.id)); app.devices.delete(d.id); draw(); refresh();
}) }]);
