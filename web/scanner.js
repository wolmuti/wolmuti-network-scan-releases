import { t, label, keys, getLang } from './i18n.js';
import { h, fill, icon, deviceIcon, api, guard, menu, select, confirm, ipKey, date, download, num, toast } from './util.js';
import { app, settings, hostID, deviceOf, displayName, iconOf } from './state.js';
import { actionsFor, portAction } from './actions.js';
import { editDevice } from './devices.js';
import { current, fullName, keep, openSite, recognised } from './clients.js';

let el = {}, selected = null, sort = ['ip', 1], timer = 0, offline = true, typeFilter = '', info = { running: false };
let fresh = new Set(), missing = [], foreign = [];

export function restore(last, running) {
  if (running) { info.running = true; return; }
  app.hosts = new Map((last.hosts || []).map((x) => [x.ip, x]));
  fresh = new Set(last.new || []); missing = last.missing || [];
  info = { running: false, targets: last.targets, finished: last.finished, seconds: (new Date(last.finished) - new Date(last.started)) / 1000, stopped: last.stopped };
}

export function onEvent(event, d) {
  if (event === 'scan.start') {
    app.hosts = new Map(); fresh = new Set(); missing = []; selected = null; foreign = []; others();
    info = { running: true, targets: d.targets, done: 0, total: d.total }; where();
    panel();
  } else if (event === 'scan.host') {
    app.hosts.set(d.ip, d);
    if (d.ip === selected) panel();
  } else if (event === 'scan.progress') Object.assign(info, d);
  else if (event === 'scan.foreign') {
    foreign = [...foreign, ...d.hosts.map((x) => ({ ...x, interface: d.interface }))];
    others();
  } else if (event === 'scan.done') {
    app.devices = new Map(d.devices.map((x) => [x.id, x]));
    app.state.clients = d.clients; app.state.last = d.record; app.clientsChanged();
    restore(d.record, false); where();
    panel();
    app.views.devices?.dispatchEvent(new Event('refresh'));
    const n = fresh.size;
    if (n) toast(n === 1 ? t('1 dispositivo mai visto prima', '1 device never seen before') : t(`${n} dispositivi mai visti prima`, `${n} devices never seen before`));
  }
  refresh();
}
// others warns about devices of another IP class, which a scan cannot reach.
function others() {
  if (!el.others) return;
  const n = foreign.length, l = foreign.slice(0, 3).map((x) => x.ip + (x.name ? ` (${x.name})` : '')).join(', ') + (n > 3 ? '…' : '');
  el.others.hidden = !n;
  fill(el.others, h('span.grow', {}, n === 1 ? t('Sulla rete c\'è un dispositivo con un\'altra classe IP: ', 'There is a device with another IP class on the network: ') : t(`Sulla rete ci sono ${n} dispositivi con un'altra classe IP: `, `There are ${n} devices with another IP class on the network: `), l),
    h('button.small', { onclick: () => app.go('tools', { tool: 'listen', host: foreign[0].interface }) }, icon('ear'), t('Mostra', 'Show')));
}
export const show = (arg) => { if (arg?.range && el.range && !info.running) { el.range.value = arg.range; start(); } };
export const update = () => { refresh(); panel(); };
export const refresh = () => { timer ||= setTimeout(() => { timer = 0; if (el.body) draw(); }, 120); };

export const running = () => info.running;

// where tells which client is open, or that nothing will be saved.
let here = null;
export function where() {
  if (!el.where) return;
  const c = current(), other = here && here.site.id !== app.state.site && here;
  fill(el.where, c ? h('div.where', {}, icon('building'), h('span.grow', {}, h('b', {}, `${c.client.name} - ${c.site.name}`), c.site.address && h('span', {}, t('  Indirizzo per il computer: ', '  Address for this computer: '), h('span.mono', {}, c.site.address)), c.site.notes && h('span.muted', {}, '  ' + c.site.notes)),
    h('button.small', { onclick: () => openSite('') }, t('Chiudi cliente', 'Close client')))
    : h('div.where', {}, icon('scan'), h('span.grow', {}, h('b', {}, t('Scansione libera', 'Free scan')), h('span.muted', {}, t('  Si svuota quando chiudi il programma.', '  Emptied when you close the program.'))),
      app.devices.size > 0 && !info.running && h('button.small', { onclick: keep }, icon('building'), t('Salva in un cliente', 'Save to a client'))),
  other && h('div.where.known', {}, icon('building'), h('span.grow', {}, t('Sembra la rete di ', 'This looks like the network of '), h('b', {}, fullName(other))), h('button.small', { onclick: () => openSite(other.site.id) }, t('Apri', 'Open'))));
}
const recognise = async () => { try { here = (await recognised(el.range.value)).site; where(); } catch { /* the notice is optional */ } };

// check avoids saving the devices of a client among those of another one.
async function check() {
  let r;
  try { r = await recognised(el.range.value); } catch { return true; }
  here = r.site; where();
  if (!app.state.site || !r.local || !here || here.site.id === app.state.site) return true;
  return confirm(t('Rete di un altro cliente', 'Network of another client'), t(`Il computer sembra collegato alla rete di ${fullName(here)}, ma è aperto ${fullName(current())}. I dispositivi trovati verrebbero salvati in quest'ultimo.`, `This computer looks connected to the network of ${fullName(here)}, but ${fullName(current())} is open. The devices found would be saved to the latter.`), t('Scansiona comunque', 'Scan anyway'));
}

const start = guard(async () => {
  if (info.running) return api('POST', '/api/scan/stop');
  if (!await check()) return;
  settings().profile = el.profile.value;
  await api('POST', '/api/scan', { targets: el.range.value, profile: el.profile.value });
});

const columns = () => [
  ['type', '', (x) => x.type], ['name', t('Nome', 'Name'), (x) => displayName(x).toLowerCase() || '\uffff'], ['ip', t('Indirizzo IP', 'IP address'), (x) => ipKey(x.ip)],
  ['mac', t('Indirizzo MAC', 'MAC address'), (x) => x.mac || '\uffff'], ['vendor', t('Produttore', 'Vendor'), (x) => x.vendor?.toLowerCase() || '\uffff'],
  ['ports', t('Servizi', 'Services'), (x) => -(x.ports?.length || 0)], ['os', t('Sistema', 'System'), (x) => x.os || '\uffff'], ['rtt', 'Ping', (x) => (x.rtt >= 0 ? x.rtt : 1e9)],
];

export function view() {
  const mine = current()?.site.networks || [], all = mine.map((n) => n.range).join(', ');
  const nets = app.state.interfaces, first = nets[0];
  el = {};
  el.where = h('div');
  el.range = h('input.range', { value: info.targets || all || first?.range || '', spellcheck: false, 'aria-label': t('Intervallo da scansionare', 'Range to scan'),
    placeholder: '192.168.1.1-254, 10.0.0.0/24', onkeydown: (e) => e.key === 'Enter' && start() });
  el.net = select([['', mine.length ? t('Scegli la rete', 'Choose the network') : t('Reti di questo computer', 'Networks of this computer')], ...(mine.length > 1 ? [[all, t('Tutte le reti della sede', 'All networks of the site')]] : []),
    ...mine.map((n) => [n.range, n.name ? `${n.name}: ${n.range}` : n.range]), ...nets.map((n) => [n.range, mine.length ? t('Computer: ', 'Computer: ') + n.network : `${n.network}  (${n.name})`])], '',
    (v) => { if (v) el.range.value = v; el.net.value = ''; }, { 'aria-label': t('Reti di questo computer', 'Networks of this computer'), style: { width: '218px' } });
  el.profile = select(keys('profile').map((k) => [k, label('profile', k)]), settings().profile || 'standard', null, { title: t('Profondità della scansione', 'Scan depth') });
  el.start = h('button.primary', { onclick: start });
  el.filter = h('input', { type: 'search', placeholder: t('Filtra per nome, IP, MAC, porta, tag…', 'Filter by name, IP, MAC, port, tag…'), style: { width: '290px' }, oninput: draw });
  el.type = h('span');
  el.bar = h('i');
  el.head = h('tr'); el.body = h('tbody'); el.none = h('div'); el.foot = h('footer');
  el.aside = h('aside', { hidden: true });
  el.others = h('div.note.warn.row.others', { hidden: true });
  const table = h('table.hosts', {}, h('thead', {}, el.head), el.body);
  const root = h('section', {}, el.where,
    h('div.bar.row', {}, el.range, el.net, el.profile, el.start),
    h('div.bar.sub.row', {}, el.filter, el.type,
      h('label.check', {}, h('input', { type: 'checkbox', checked: offline, onchange: (e) => { offline = e.target.checked; draw(); } }), t('Mostra quelli spenti', 'Show offline ones')),
      h('div.grow'),
      h('button', { title: t('Trova i dispositivi con un indirizzo di un\'altra classe', 'Find devices with an address of another class'), onclick: () => app.go('tools', { tool: 'listen' }) }, icon('ear'), t('Altre classi IP', 'Other IP classes')),
      h('button', { onclick: (e) => { const r = e.currentTarget.getBoundingClientRect(); menu(r.left, r.bottom + 4, ['csv', 'html', 'json'].map((f) => ({ icon: 'file',
        text: { csv: t('CSV per Excel', 'CSV for Excel'), html: t('Report HTML', 'HTML report'), json: 'JSON' }[f], run: () => download(`/api/export?format=${f}&lang=${getLang()}`) }))); } }, icon('down'), t('Esporta', 'Export'))),
    h('div.progress', {}, el.bar), el.others, h('div.split', {}, h('div.scroll', { onkeydown: arrows }, table, el.none), el.aside), el.foot);
  draw(); panel(); others(); where(); recognise();
  return root;
}

function rows() {
  let l = [...app.hosts.values()];
  if (offline && !info.running) l.push(...missing.map((id) => app.devices.get(id)).filter(Boolean).map((d) => ({ ...d, offline: true, ports: [], rtt: -1 })));
  const q = el.filter.value.trim().toLowerCase();
  if (typeFilter) l = l.filter((x) => x.type === typeFilter);
  if (q) l = l.filter((x) => { const d = deviceOf(x); return [x.ip, x.mac, displayName(x), x.name, x.vendor, x.os, x.model, x.group, label('type', x.type), d?.notes, ...(d?.tags || []), ...(x.services || []),
    ...x.ports.flatMap((p) => [String(p.port), p.service, p.banner])].some((v) => v && v.toLowerCase().includes(q)); });
  const get = columns().find((c) => c[0] === sort[0])[2];
  return l.sort((a, b) => { const x = get(a), y = get(b); return (x < y ? -1 : x > y ? 1 : ipKey(a.ip) - ipKey(b.ip)) * sort[1]; });
}

function draw() {
  const list = rows(), online = app.hosts.size;
  fill(el.start, icon(info.running ? 'stop' : 'play'), info.running ? t('Ferma', 'Stop') : t('Scansiona', 'Scan'));
  el.start.className = info.running ? 'stop' : 'primary';
  el.bar.style.width = info.running && info.total ? (100 * info.done / info.total) + '%' : '0';
  const types = [...new Set([...app.hosts.values()].map((x) => x.type))].sort();
  if (typeFilter && !types.includes(typeFilter)) typeFilter = '';
  fill(el.type, select([['', t('Tutti i tipi', 'All types')], ...types.map((k) => [k, label('type', k)])], typeFilter, (v) => { typeFilter = v; draw(); }, { 'aria-label': t('Tipo', 'Type') }));
  fill(el.head, columns().map(([k, name]) => h('th', { 'aria-sort': sort[0] === k ? (sort[1] > 0 ? 'ascending' : 'descending') : null },
    h('button', { title: k === 'type' ? t('Ordina per tipo', 'Sort by type') : null, onclick: () => { sort = [k, sort[0] === k ? -sort[1] : 1]; draw(); } }, name || t('Tipo', 'Type'), sort[0] === k && (sort[1] > 0 ? '↑' : '↓')))));
  const focus = el.body.contains(document.activeElement);
  fill(el.body, list.map(row));
  if (focus) el.body.querySelector('.sel')?.focus();
  fill(el.none, !list.length && (info.running ? h('div.empty', {}, h('h2', {}, t('Ricerca dei dispositivi…', 'Looking for devices…')))
    : online ? h('div.empty', {}, h('h2', {}, t('Nessun dispositivo corrisponde al filtro', 'No device matches the filter')))
      : h('div.empty', {}, h('h2', {}, t('Scopri chi è collegato alla tua rete', 'See who is connected to your network')),
        h('p', {}, app.state.interfaces.length ? t('L\'intervallo della tua rete è già compilato. Premi Scansiona per iniziare.', 'The range of your network is already filled in. Press Scan to begin.')
          : t('Nessuna rete attiva trovata. Collega il computer alla rete, oppure scrivi un intervallo.', 'No active network found. Connect this computer, or type a range.')))));
  fill(el.foot, h('span', {}, h('b.ok', {}, num(online)), ' online'), !!missing.length && !info.running && h('span', {}, num(missing.length), missing.length === 1 ? t(' spento', ' offline') : t(' spenti', ' offline')),
    !!fresh.size && h('span.warn', {}, num(fresh.size), fresh.size === 1 ? t(' nuovo', ' new') : t(' nuovi', ' new')),
    info.running ? h('span', {}, info.done >= info.total && info.total ? t('Lettura di nomi e servizi…', 'Reading names and services…') : `${num(info.done || 0)} / ${num(info.total || 0)}`)
      : info.targets && h('span', {}, t('Ultima scansione ', 'Last scan '), date(info.finished), ` · ${info.seconds.toFixed(1)} s`, info.stopped && t(' · interrotta', ' · stopped')),
    h('div.grow'), h('span', {}, 'v' + app.state.version));
}

function row(x) {
  const d = deviceOf(x), name = displayName(x), id = hostID(x);
  const extra = [x.self && t('Questo computer', 'This computer'), x.gateway && 'Gateway', x.model, d?.customName && x.name !== d.customName && x.name, x.group].filter(Boolean).join(' · ');
  return h(`tr${x.offline ? '.off' : ''}${selected === x.ip ? '.sel' : ''}`, { tabIndex: selected === x.ip ? 0 : -1, 'data-ip': x.ip,
    onclick: () => pick(x.ip), oncontextmenu: (e) => { e.preventDefault(); pick(x.ip); menu(e.clientX, e.clientY, actionsFor(x, () => editDevice(d || x))); } },
    h('td', { title: label('type', x.type) + (x.offline ? t(', spento', ', offline') : '') }, h('span.typei', {}, deviceIcon(iconOf(x), x.type), h('b'))),
    h('td.nm', {}, name || h('span.muted', {}, x.ports.find((p) => p.url && p.banner)?.banner.split(' · ')[0] || '–'), fresh.has(id) && [' ', h('span.tag.new', {}, t('nuovo', 'new'))], (d?.tags || []).map((g) => [' ', h('span.tag', {}, g)]), extra && h('small', {}, extra)),
    h('td.mono.nowrap', {}, x.ip), h('td.mono.nowrap', {}, x.mac || '–'),
    h('td', {}, x.vendor ? h('span.vendor', { title: x.vendor }, x.vendor) : (x.randomMac ? h('span.muted', {}, t('MAC privato', 'Private MAC')) : '–')),
    h('td', {}, x.ports.slice(0, 8).map((p) => chip(x, p)), x.ports.length > 8 && h('span.port', {}, '+' + (x.ports.length - 8))),
    h('td.nowrap', {}, x.offline ? h('span', {}, date(x.lastSeen) ? t('visto ', 'seen ') + date(x.lastSeen) : t('mai visto', 'never seen')) : x.os || '–'),
    h('td.mono.nowrap', {}, x.rtt >= 0 ? (x.rtt < 10 ? x.rtt.toFixed(1) : Math.round(x.rtt)) + ' ms' : '–'));
}
function chip(x, p) {
  const run = portAction(x, p), text = p.service || String(p.port), title = `${p.port}/tcp${p.banner ? ' · ' + p.banner : ''}`;
  return run ? h('button.port', { title, onclick: (e) => { e.stopPropagation(); run(); } }, text) : h('span.port', { title }, text);
}

function pick(ip) { selected = ip; draw(); panel(); el.body.querySelector('.sel')?.focus(); }
function arrows(e) {
  if (!['ArrowDown', 'ArrowUp'].includes(e.key) || !e.target.closest('tr[data-ip]')) return;
  const l = rows(), i = l.findIndex((x) => x.ip === selected), n = l[i + (e.key === 'ArrowDown' ? 1 : -1)];
  if (n) { e.preventDefault(); pick(n.ip); }
}

const methods = { icmp: 'ping', tcp: 'TCP', arp: 'ARP', 'arp-cache': 'ARP (cache)', mdns: 'mDNS', ssdp: 'UPnP', wsd: 'WS-Discovery' };
function panel() {
  if (!el.aside) return;
  const x = app.hosts.get(selected) || missing.map((id) => app.devices.get(id)).find((d) => d?.ip === selected && { ports: [] });
  el.aside.hidden = !x;
  if (!x) return;
  const d = deviceOf(x), acts = actionsFor(x).filter((a) => a !== '-' && a.hot), line = (k, v) => v && [h('dt', {}, k), h('dd', {}, v)];
  fill(el.aside, h('div.row.nowrap', {}, deviceIcon(iconOf(x), x.type), h('h1.grow', { style: { overflowWrap: 'anywhere' } }, displayName(x) || x.ip),
    h('button.plain', { title: t('Chiudi', 'Close'), onclick: () => { selected = null; draw(); panel(); } }, icon('close'))),
  h('div.acts', {}, acts.map((a) => h('button', { onclick: a.run }, icon(a.icon), a.text)),
    d && h('button', { onclick: () => editDevice(d) }, icon('edit'), t('Modifica', 'Edit'))),
  h('dl', {}, line('IP', h('span.mono', {}, x.ip)), line('MAC', x.mac && h('span.mono', {}, x.mac)), line(t('Produttore', 'Vendor'), x.vendor || (x.randomMac && t('MAC privato, casuale', 'Private, random MAC'))),
    line(t('Tipo', 'Type'), label('type', x.type)), line(t('Sistema', 'System'), x.os && x.os + t(' (stima)', ' (estimate)')), line(t('Modello', 'Model'), x.model), line(t('Gruppo', 'Group'), x.group),
    (x.names || []).map((n) => line({ dns: 'DNS', netbios: 'NetBIOS', mdns: 'mDNS', llmnr: 'LLMNR', snmp: 'SNMP', ssdp: 'UPnP' }[n.source], n.value)), line(t('Descrizione', 'Description'), x.snmp),
    line(t('Annuncia', 'Announces'), x.services?.join(', ')), line(t('Trovato con', 'Found by'), x.methods?.map((m) => methods[m]).join(', ')),
    d && [line(t('Prima volta', 'First seen'), date(d.firstSeen)), line(t('Ultima volta', 'Last seen'), date(d.lastSeen)), line(t('Note', 'Notes'), d.notes)]),
  x.ports?.length > 0 && [h('h3', {}, t('Porte aperte', 'Open ports')), h('dl', {}, x.ports.map((p) => [h('dt', {}, chip(x, { ...p, service: p.service || String(p.port) })), h('dd', {}, h('span.mono', {}, p.port), p.banner && h('span.line2', {}, p.banner))]))]);
}
