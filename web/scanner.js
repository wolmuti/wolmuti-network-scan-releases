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
    if (n) toast(n === 1 ? t('scanner.1_device_never_seen_before') : t('scanner.devices_never_seen_before', n));
  }
  refresh();
}
// others warns about devices of another IP class, which a scan cannot reach.
function others() {
  if (!el.others) return;
  const n = foreign.length, l = foreign.slice(0, 3).map((x) => x.ip + (x.name ? ` (${x.name})` : '')).join(', ') + (n > 3 ? '…' : '');
  el.others.hidden = !n;
  fill(el.others, h('span.grow', {}, n === 1 ? t('scanner.there_is_a_device_with_another') : t('scanner.there_are_devices_with_another_ip', n), l),
    h('button.small', { onclick: () => app.go('tools', { tool: 'listen', host: foreign[0].interface }) }, icon('ear'), t('scanner.show')));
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
  fill(el.where, c ? h('div.where', {}, h('h1', {}, t('app.scan')), icon('building'), h('span.grow', {}, h('b', {}, `${c.client.name} - ${c.site.name}`), c.site.address && h('span', {}, t('scanner.address_for_this_computer'), h('span.mono', {}, c.site.address)), c.site.notes && h('span.muted', {}, '  ' + c.site.notes)),
    h('button.small', { onclick: () => openSite('') }, t('scanner.close_client')))
    : h('div.where', {}, h('h1', {}, t('app.scan')), icon('scan'), h('span.grow', {}, h('b', {}, t('clients.free_scan')), h('span.muted', {}, t('scanner.emptied_when_you_close_the_program'))),
      app.devices.size > 0 && !info.running && h('button.small', { onclick: keep }, icon('building'), t('clients.save_to_a_client'))),
  other && h('div.where.known', {}, icon('building'), h('span.grow', {}, t('scanner.this_looks_like_the_network_of'), h('b', {}, fullName(other))), h('button.small', { onclick: () => openSite(other.site.id) }, t('clients.open_2'))));
}
const recognise = async () => { try { here = (await recognised(el.range.value)).site; where(); } catch { /* the notice is optional */ } };

// check avoids saving the devices of a client among those of another one.
async function check() {
  let r;
  try { r = await recognised(el.range.value); } catch { return true; }
  here = r.site; where();
  if (!app.state.site || !r.local || !here || here.site.id === app.state.site) return true;
  return confirm(t('scanner.network_of_another_client'), t('scanner.this_computer_looks_connected_to_the', fullName(here), fullName(current())), t('scanner.scan_anyway'));
}

const start = guard(async () => {
  if (info.running) return api('POST', '/api/scan/stop');
  if (!await check()) return;
  settings().profile = el.profile.value;
  await api('POST', '/api/scan', { targets: el.range.value, profile: el.profile.value });
});

const columns = () => [
  ['type', '', (x) => x.type], ['name', t('devices.name'), (x) => displayName(x).toLowerCase() || '\uffff'], ['ip', t('devices.ip_address'), (x) => ipKey(x.ip)],
  ['mac', t('devices.mac_address'), (x) => x.mac || '\uffff'], ['vendor', t('devices.vendor'), (x) => x.vendor?.toLowerCase() || '\uffff'],
  ['ports', t('scanner.services'), (x) => -(x.ports?.length || 0)], ['os', t('scanner.system'), (x) => x.os || '\uffff'], ['rtt', 'Ping', (x) => (x.rtt >= 0 ? x.rtt : 1e9)],
];

export function view() {
  const mine = current()?.site.networks || [], all = mine.map((n) => n.range).join(', ');
  const nets = app.state.interfaces, first = nets[0];
  el = {};
  el.where = h('div');
  el.range = h('input.range', { value: info.targets || all || first?.range || '', spellcheck: false, 'aria-label': t('scanner.range_to_scan'),
    placeholder: '192.168.1.1-254, 10.0.0.0/24', onkeydown: (e) => e.key === 'Enter' && start() });
  el.net = select([['', mine.length ? t('scanner.choose_the_network') : t('scanner.networks_of_this_computer')], ...(mine.length > 1 ? [[all, t('scanner.all_networks_of_the_site')]] : []),
    ...mine.map((n) => [n.range, n.name ? `${n.name}: ${n.range}` : n.range]), ...nets.map((n) => [n.range, mine.length ? t('scanner.computer') + n.network : `${n.network}  (${n.name})`])], '',
    (v) => { if (v) el.range.value = v; el.net.value = ''; }, { 'aria-label': t('scanner.networks_of_this_computer'), style: { width: '218px' } });
  el.profile = select(keys('profile').map((k) => [k, label('profile', k)]), settings().profile || 'standard', null, { title: t('scanner.scan_depth') });
  el.start = h('button.primary', { onclick: start });
  el.filter = h('input', { type: 'search', placeholder: t('scanner.filter_by_name_ip_mac_port'), style: { width: '290px' }, oninput: draw });
  el.type = h('span');
  el.bar = h('i');
  el.head = h('tr'); el.body = h('tbody'); el.none = h('div'); el.foot = h('footer');
  el.aside = h('aside', { hidden: true });
  el.others = h('div.note.warn.row.others', { hidden: true });
  const table = h('table.hosts', {}, h('thead', {}, el.head), el.body);
  const root = h('section', {}, el.where,
    h('div.bar.row', {}, el.range, el.net, el.profile, el.start),
    h('div.bar.sub.row', {}, el.filter, el.type,
      h('label.check', {}, h('input', { type: 'checkbox', checked: offline, onchange: (e) => { offline = e.target.checked; draw(); } }), t('scanner.show_offline_ones')),
      h('div.grow'),
      h('button', { title: t('scanner.find_devices_with_an_address_of'), onclick: () => app.go('tools', { tool: 'listen' }) }, icon('ear'), t('scanner.other_ip_classes')),
      h('button', { onclick: (e) => { const r = e.currentTarget.getBoundingClientRect(); menu(r.left, r.bottom + 4, ['csv', 'html', 'json'].map((f) => ({ icon: 'file',
        text: { csv: t('scanner.csv_for_excel'), html: t('scanner.html_report'), json: 'JSON' }[f], run: () => download(`/api/export?format=${f}&lang=${getLang()}`) }))); } }, icon('down'), t('scanner.export'))),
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
  fill(el.start, icon(info.running ? 'stop' : 'play'), info.running ? t('scanner.stop') : t('scanner.scan'));
  el.start.className = info.running ? 'stop' : 'primary';
  el.bar.style.width = info.running && info.total ? (100 * info.done / info.total) + '%' : '0';
  const types = [...new Set([...app.hosts.values()].map((x) => x.type))].sort();
  if (typeFilter && !types.includes(typeFilter)) typeFilter = '';
  fill(el.type, select([['', t('scanner.all_types')], ...types.map((k) => [k, label('type', k)])], typeFilter, (v) => { typeFilter = v; draw(); }, { 'aria-label': t('devices.type') }));
  fill(el.head, columns().map(([k, name]) => h('th', { 'aria-sort': sort[0] === k ? (sort[1] > 0 ? 'ascending' : 'descending') : null },
    h('button', { title: k === 'type' ? t('scanner.sort_by_type') : null, onclick: () => { sort = [k, sort[0] === k ? -sort[1] : 1]; draw(); } }, name || t('devices.type'), sort[0] === k && (sort[1] > 0 ? '↑' : '↓')))));
  const focus = el.body.contains(document.activeElement);
  fill(el.body, list.map(row));
  if (focus) el.body.querySelector('.sel')?.focus();
  fill(el.none, !list.length && (info.running ? h('div.empty', {}, h('h2', {}, t('scanner.looking_for_devices')))
    : online ? h('div.empty', {}, h('h2', {}, t('scanner.no_device_matches_the_filter')))
      : h('div.empty', {}, h('h2', {}, t('scanner.see_who_is_connected_to_your')),
        h('p', {}, app.state.interfaces.length ? t('scanner.the_range_of_your_network_is')
          : t('scanner.no_active_network_found_connect_this')))));
  fill(el.foot, h('span', {}, h('b.ok', {}, num(online)), t('scanner.online')), !!missing.length && !info.running && h('span', {}, num(missing.length), missing.length === 1 ? t('scanner.offline') : t('scanner.offline_2')),
    !!fresh.size && h('span.warn', {}, num(fresh.size), fresh.size === 1 ? t('scanner.new') : t('scanner.new_2')),
    info.running ? h('span', {}, info.done >= info.total && info.total ? t('scanner.reading_names_and_services') : `${num(info.done || 0)} / ${num(info.total || 0)}`)
      : info.targets && h('span', {}, t('scanner.last_scan'), date(info.finished), ` · ${info.seconds.toFixed(1)} s`, info.stopped && t('scanner.stopped')),);
}

function row(x) {
  const d = deviceOf(x), name = displayName(x), id = hostID(x);
  const extra = [x.self && t('scanner.this_computer'), x.gateway && t('scanner.gateway'), x.model, d?.customName && x.name !== d.customName && x.name, x.group].filter(Boolean).join(' · ');
  return h(`tr${x.offline ? '.off' : ''}${selected === x.ip ? '.sel' : ''}`, { tabIndex: selected === x.ip ? 0 : -1, 'data-ip': x.ip,
    onclick: () => pick(x.ip), oncontextmenu: (e) => { e.preventDefault(); pick(x.ip); menu(e.clientX, e.clientY, actionsFor(x, () => editDevice(d || x))); } },
    h('td', { title: label('type', x.type) + (x.offline ? t('scanner.offline_3') : '') }, h('span.typei', {}, deviceIcon(iconOf(x), x.type), h('b'))),
    h('td.nm', {}, name || h('span.muted', {}, x.ports.find((p) => p.url && p.banner)?.banner.split(' · ')[0] || '–'), fresh.has(id) && [' ', h('span.tag.new', {}, t('scanner.new_3'))], (d?.tags || []).map((g) => [' ', h('span.tag', {}, g)]), extra && h('small', {}, extra)),
    h('td.mono.nowrap', {}, x.ip), h('td.mono.nowrap', {}, x.mac || '–'),
    h('td', {}, x.vendor ? h('span.vendor', { title: x.vendor }, x.vendor) : (x.randomMac ? h('span.muted', {}, t('scanner.private_mac')) : '–')),
    h('td', {}, x.ports.slice(0, 8).map((p) => chip(x, p)), x.ports.length > 8 && h('span.port', {}, '+' + (x.ports.length - 8))),
    h('td.nowrap', {}, x.offline ? h('span', {}, date(x.lastSeen) ? t('scanner.seen') + date(x.lastSeen) : t('scanner.never_seen')) : x.os || '–'),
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
    h('button.plain', { title: t('actions.close'), onclick: () => { selected = null; draw(); panel(); } }, icon('close'))),
  h('div.acts', {}, acts.map((a) => h('button', { onclick: a.run }, icon(a.icon), a.text)),
    d && h('button', { onclick: () => editDevice(d) }, icon('edit'), t('clients.edit'))),
  h('dl', {}, line('IP', h('span.mono', {}, x.ip)), line('MAC', x.mac && h('span.mono', {}, x.mac)), line(t('devices.vendor'), x.vendor || (x.randomMac && t('scanner.private_random_mac'))),
    line(t('devices.type'), label('type', x.type)), line(t('scanner.system'), x.os && x.os + t('scanner.estimate')), line(t('scanner.model'), x.model), line(t('scanner.group'), x.group),
    (x.names || []).map((n) => line({ dns: 'DNS', netbios: 'NetBIOS', mdns: 'mDNS', llmnr: 'LLMNR', snmp: 'SNMP', ssdp: 'UPnP' }[n.source], n.value)), line(t('scanner.description'), x.snmp),
    line(t('scanner.announces'), x.services?.join(', ')), line(t('scanner.found_by'), x.methods?.map((m) => methods[m]).join(', ')),
    d && [line(t('scanner.first_seen'), date(d.firstSeen)), line(t('devices.last_seen'), date(d.lastSeen)), line(t('clients.notes'), d.notes)]),
  x.ports?.length > 0 && [h('h3', {}, t('scanner.open_ports')), h('dl', {}, x.ports.map((p) => [h('dt', {}, chip(x, { ...p, service: p.service || String(p.port) })), h('dd', {}, h('span.mono', {}, p.port), p.banner && h('span.line2', {}, p.banner))]))]);
}
