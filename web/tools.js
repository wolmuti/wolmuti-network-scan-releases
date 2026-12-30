import { t, errText } from './i18n.js';
import { h, fill, icon, api, guard, field, select, wsURL, num, date, toast } from './util.js';
import { app, settings, deviceOf } from './state.js';
import { wake } from './actions.js';

const list = () => [
  ['listen', 'ear', t('tools.network_listening')],
  ['ping', 'pulse', 'Ping'], ['trace', 'route', 'Traceroute'], ['ports', 'ports', t('actions.port_scan')], ['wake', 'wake', 'Wake-on-LAN'],
  ['dns', 'globe', 'DNS'], ['tls', 'lock', t('tools.tls_certificate')], ['snmp', 'server', 'SNMP'], ['subnet', 'calc', t('tools.subnet_calculator')], ['vendor', 'tag', t('tools.mac_vendor')],
];
let side, area, current, stop = null;

export function view() {
  side = h('div.toollist'); area = h('div');
  const root = h('section.page', {}, h('div.pagehead', {}, h('h1', {}, t('app.tools'))), h('div.toolgrid', {}, side, area));
  open(current || 'listen');
  return root;
}
export const show = (arg) => arg && (arg.host || arg.tool !== current) && open(arg.tool, arg.host);

function open(id, host) {
  current = id; stop?.(); stop = null;
  fill(side, list().map(([k, ic, name]) => h('button', { 'aria-current': k === id ? 'true' : null, onclick: () => open(k) }, icon(ic), name)));
  const panel = makers[id](host);
  fill(area, h('div.panel', {}, h('h2', {}, list().find((x) => x[0] === id)[2]), panel));
  if (host) area.querySelector('button.primary')?.click();
}

const hostInput = (host, ph = '192.168.1.1') => h('input.mono', { value: host || '', placeholder: ph, spellcheck: false, style: { width: '230px' }, onkeydown: (e) => { if (e.key === 'Enter') e.target.closest('.panel').querySelector('button.primary, button.stop').click(); } });

// stream runs a tool over a WebSocket; its button starts and stops it.
function stream(run) {
  const b = h('button.primary', { onclick: () => { if (stop) return stop(); go(); } }, t('tools.start'));
  const go = () => {
    const { url, begin, line, end } = run();
    begin?.();
    const ws = new WebSocket(url);
    const done = (err) => { if (stop !== quit) return; stop = null; b.className = 'primary'; b.textContent = t('tools.start'); ws.close(); end?.(err); };
    const quit = () => done(); stop = quit;
    b.className = 'stop'; b.textContent = t('scanner.stop');
    ws.onmessage = (m) => { const v = JSON.parse(m.data); v.end ? done(v.error) : stop === quit && line(v); };
    ws.onerror = () => done('invalid host');
  };
  return b;
}
const problem = (e) => h('div.note.bad', { style: { marginTop: '12px' } }, errText(e));
const explain = (s) => h('p.muted', {}, s);
const dl = (o) => h('dl', { style: { marginTop: '14px' } }, o.filter((x) => x[1] != null && x[1] !== '').map(([k, v]) => [h('dt', {}, k), h('dd.mono', {}, v)]));

// ask runs a single request and renders its answer.
function ask(get, show) {
  const out = h('div'), b = h('button.primary', { onclick: async () => {
    b.disabled = true; fill(out, h('p.muted', { style: { marginTop: '12px' } }, t('tools.please_wait')));
    try { fill(out, show(await get())); } catch (e) { fill(out, problem(e)); } finally { b.disabled = false; }
  } }, t('tools.start'));
  return [b, out];
}
const q = (name, o) => api('GET', `/api/tool/${name}?${new URLSearchParams(o)}`);

// Devices of another class cannot be reached until the computer has an address
// in their network, so the advice is written with the right numbers.
const advice = (net, hosts) => {
  const p = net.split('.').slice(0, 3).join('.'), used = new Set(hosts.map((x) => x.ip));
  const free = [250, 249, 248, 247, 246, 245].map((n) => `${p}.${n}`).find((x) => !used.has(x));
  return t('tools.to_open_a_device_of_another', free, net);
};
const commonRanges = '192.168.0.0/24, 192.168.1.0/24, 192.168.2.0/24, 192.168.8.0/24, 192.168.10.0/24, 192.168.50.0/24, 192.168.88.0/24, 192.168.100.0/24, 192.168.178.0/24, 10.0.0.0/24, 10.0.1.0/24, 10.1.1.0/24, 10.10.10.0/24, 172.16.0.0/24';

const makers = {
  listen(name) {
    const nets = [...new Map(app.state.interfaces.map((n) => [n.name, n])).values()], windows = app.state.os === 'windows';
    const net = select(nets.map((n) => [n.name, `${n.network}  (${n.name})`]), nets.some((n) => n.name === name) ? name : nets[0]?.name);
    const time = select([['30', t('tools.30_seconds')], ['60', t('tools.1_minute')], ['300', t('tools.5_minutes')], ['0', t('tools.until_i_stop_it')]], '60');
    const full = h('input', { type: 'checkbox', onchange: () => { more.hidden = !full.checked || windows; } }), arp = h('input', { type: 'checkbox', checked: true, onchange: () => { ranges.disabled = !arp.checked; } });
    const ranges = h('input.mono', { value: commonRanges, spellcheck: false, 'aria-label': t('tools.networks_to_query'), style: { width: '100%' } });
    const more = h('div', { hidden: true, style: { margin: '10px 0 0 24px' } }, h('label.check', {}, arp, t('tools.ask_with_arp_who_is_on')), ranges);
    const only = h('input', { type: 'checkbox', onchange: () => draw() }), state = h('div'), tips = h('div'), body = h('tbody');
    let last = null, busy = false, error = '';
    const save = guard(async (x) => {
      const d = await api('POST', '/api/devices', { customName: x.name, ip: x.ip, mac: x.mac, type: 'unknown', tags: [t('tools.other_network')] });
      app.devices.set(d.id, d); app.views.devices?.dispatchEvent(new Event('refresh')); draw(); toast(t('tools.saved_to_devices'));
    });
    const draw = () => {
      const l = last?.hosts || [], other = l.filter((x) => x.foreign), shown = only.checked ? other : l, found = [...new Set(other.map((x) => x.range))];
      const text = busy ? (full.checked && !last?.full && !last?.warning ? t('tools.waiting_for_administrator_permission_listening_to') : last?.full ? t('tools.complete_capture_running') : t('tools.listening_to_announcements')) : last ? t('tools.done') : '';
      fill(state, text && h('p.muted', { role: 'status', style: { marginTop: '12px' } }, text, ' ', last && t('tools.useful_packets_devices_with_another_ip', num(last.packets), l.length, other.length)),
        last?.warning && h('div.note.warn', {}, t('tools.complete_capture_not_available'), errText(last.warning)), error && problem(error));
      fill(tips, found.length > 0 && h('div.note.good', { style: { marginTop: '14px' } }, h('p', {}, advice(found[0], other)), h('div.row', {}, found.map((r) => h('button.small', { onclick: () => app.go('scan', { range: r }) }, t('tools.scan') + r)))));
      fill(body, shown.map((x) => h('tr', { 'data-ip': x.ip }, h('td.mono.nowrap', {}, x.ip || h('span.muted', {}, t('tools.none')), x.foreign && [' ', h('span.tag.new', {}, t('tools.other_network'))], x.vlan ? [' ', h('span.tag', {}, 'VLAN ' + x.vlan)] : null),
        h('td.mono.nowrap', {}, x.mac || '–'), h('td', {}, x.name || '–', x.info && h('small.line2', {}, x.info)), h('td', {}, x.vendor || '–'), h('td', {}, x.protocols.map((p) => h('span.tag', {}, p))),
        h('td', {}, x.ip && !deviceOf(x) && h('button.small', { onclick: () => save(x) }, t('clients.save'))))));
    };
    const b = stream(() => ({ url: wsURL('/ws/tool/listen', { interface: net.value, seconds: time.value, full: full.checked ? 1 : 0, ranges: full.checked && arp.checked && !windows ? ranges.value : '' }),
      begin: () => { last = null; error = ''; busy = true; draw(); }, line: (x) => { last = x; draw(); }, end: (e) => { busy = false; error = e || ''; draw(); } }));
    return [explain(t('tools.finds_the_devices_connected_to_the')),
      h('div.row.end', {}, field(t('tools.network_card'), net), field(t('tools.duration'), time), b),
      h('label.check', { style: { marginTop: '12px' } }, full, t('tools.complete_capture_like_wireshark_asks_for')), more,
      state, h('label.check', { style: { marginTop: '12px' } }, only, t('tools.show_other_ip_classes_only')),
      h('div.wide-table', {}, h('table', {}, h('thead', {}, h('tr', {}, [t('devices.ip_address'), t('devices.mac_address'), t('tools.name_and_model'), t('devices.vendor'), t('tools.protocols'), ''].map((x) => h('th', {}, x)))), body)), tips];
  },
  ping(host) {
    const i = hostInput(host), out = h('div.out', { hidden: true }), sum = h('div'), ns = 'http://www.w3.org/2000/svg', svg = document.createElementNS(ns, 'svg');
    svg.setAttribute('class', 'spark'); svg.setAttribute('viewBox', '0 0 600 90'); svg.setAttribute('preserveAspectRatio', 'none'); svg.setAttribute('role', 'img'); svg.setAttribute('aria-label', t('tools.response_time_trend'));
    svg.style.display = 'none';
    let r = [];
    const draw = () => {
      const ok = r.filter((x) => x.ok).map((x) => x.rtt), last = r.slice(-60), max = Math.max(1, ...last.filter((x) => x.ok).map((x) => x.rtt)) * 1.15;
      svg.replaceChildren(...last.map((x, n) => { const e = document.createElementNS(ns, 'rect'), ht = x.ok ? Math.max(2, 88 * x.rtt / max) : 88; e.setAttribute('x', n * 10); e.setAttribute('width', 8); e.setAttribute('y', 90 - ht); e.setAttribute('height', ht); e.style.fill = x.ok ? 'var(--accent)' : 'var(--bad-soft)'; return e; }));
      fill(sum, dl([[t('tools.sent'), num(r.length)], [t('tools.lost'), `${r.length - ok.length} (${Math.round(100 * (r.length - ok.length) / r.length)}%)`], ok.length && [t('tools.min_avg_max'), [Math.min(...ok), ok.reduce((a, b) => a + b) / ok.length, Math.max(...ok)].map((v) => v.toFixed(2)).join(' / ') + ' ms']].filter(Boolean)));
    };
    return [explain(t('tools.measures_response_time_and_packet_loss')),
      h('div.row.end', {}, field(t('sessions.address_or_name'), i), stream(() => ({ url: wsURL('/ws/tool/ping', { host: i.value.trim() }),
        begin: () => { r = []; out.replaceChildren(); out.hidden = false; svg.style.display = ''; fill(sum); },
        line: (x) => { r.push(x); if (out.childNodes.length > 500) out.firstChild.remove(); out.append(h(x.ok ? 'div' : 'div.bad', {}, x.ok ? `${x.ip}  seq=${x.seq}  ttl=${x.ttl}  ${x.rtt.toFixed(2)} ms` : `${x.ip}  seq=${x.seq}  ${x.error ? errText(x.error) : t('tools.no_answer')}`)); out.scrollTop = 1e9; draw(); },
        end: (e) => e && fill(sum, problem(e)) }))), svg, sum, out];
  },
  trace(host) {
    const i = hostInput(host), body = h('tbody'), end = h('div');
    return [explain(t('tools.shows_the_routers_crossed_to_reach')),
      h('div.row.end', {}, field(t('sessions.address_or_name'), i), stream(() => ({ url: wsURL('/ws/tool/trace', { host: i.value.trim() }), begin: () => { fill(body); fill(end, h('p.muted', { style: { marginTop: '12px' } }, t('tools.tracing'))); },
        line: (x) => body.append(h('tr', {}, h('td.mono', {}, x.hop), h('td.mono', {}, x.ip || '*'), h('td.mono', {}, x.rtt.map((v) => v.toFixed(1) + ' ms').join('   ') || t('tools.no_answer')))),
        end: (e) => fill(end, e ? problem(e) : h('p.muted', { style: { marginTop: '12px' } }, t('tools.done'))) }))), h('table', { style: { marginTop: '14px' } }, body), end];
  },
  ports(host) {
    const i = hostInput(host), p = h('input.mono', { value: '1-1024', style: { width: '190px' } }), body = h('tbody'), end = h('div');
    const sets = select([['1-1024', t('tools.main_1_1024')], ['1-65535', t('tools.all_1_65535')], ['80,443,8000-8100,8443,9000', 'Web'], ['1433,1521,3306,5432,6379,9200,27017', 'Database']], '1-1024', (v) => { p.value = v; });
    return [explain(t('tools.finds_open_tcp_ports_and_identifies')),
      h('div.row.end', {}, field(t('sessions.address_or_name'), i), field(t('tools.preset'), sets), field(t('tools.ports'), p), stream(() => ({ url: wsURL('/ws/tool/ports', { host: i.value.trim(), ports: p.value }), begin: () => { fill(body); fill(end); },
        line: (x) => { if (x.port) body.append(h('tr', {}, h('td.mono', {}, x.port.port), h('td', {}, x.port.service || '–'), h('td', {}, x.port.banner || ''))); else fill(end, h('p.muted', { style: { marginTop: '12px' } }, `${num(x.done)} / ${num(x.total)} · ${x.open} ${t('tools.open')}`)); },
        end: (e) => e && fill(end, problem(e)) }))), end, h('table', {}, body)];
  },
  wake() {
    const mac = hostInput('', 'AA:BB:CC:DD:EE:FF'), bc = h('input.mono', { placeholder: t('tools.automatic') }), port = h('input.mono', { type: 'number', value: 9 }), pw = h('input.mono', { placeholder: t('tools.usually_empty') });
    return [explain(t('tools.turns_on_a_powered_off_computer')),
      h('div.grid', {}, field(t('devices.mac_address'), mac), field(t('tools.broadcast_address'), bc), field(t('tools.udp_port'), port), field(t('tools.secureon_password'), pw)),
      h('div.row', { style: { marginTop: '14px' } }, h('button.primary', { onclick: () => wake(mac.value.trim(), { broadcast: bc.value.trim(), port: +port.value, password: pw.value.trim() }) }, t('tools.wake_up')))];
  },
  dns(host) {
    const i = hostInput(host, 'example.com'), k = select(['ALL', 'A', 'AAAA', 'CNAME', 'MX', 'NS', 'TXT'].map((x) => [x, x === 'ALL' ? t('tools.all') : x]), 'ALL'), s = h('input.mono', { placeholder: t('tools.system') });
    const [b, out] = ask(() => q('dns', { host: i.value.trim(), type: k.value, server: s.value.trim() }), (l) => (l.length ? h('table', { style: { marginTop: '14px' } }, h('tbody', {}, l.map((x) => h('tr', {}, h('td.mono', { style: { width: '90px' } }, x.type), h('td.mono', {}, x.value))))) : h('p.muted', { style: { marginTop: '12px' } }, t('tools.no_results'))));
    return [explain(t('tools.queries_the_dns_type_an_ip')), h('div.row.end', {}, field(t('tools.name_or_address'), i), field(t('devices.type'), k), field(t('tools.dns_server'), s), b), out];
  },
  tls(host) {
    const i = hostInput(host, 'example.com'), p = h('input.mono', { type: 'number', value: 443, style: { width: '100px' } });
    const [b, out] = ask(() => q('tls', { host: i.value.trim(), port: p.value }), (c) => [h(c.trusted ? 'div.note' : 'div.note.warn', { style: { marginTop: '14px' } }, c.trusted ? t('tools.valid_and_trusted_certificate') : t('tools.untrusted_certificate') + c.problem),
      dl([[t('tools.subject'), c.subject], [t('tools.issuer'), c.issuer], [t('tools.names'), c.names?.join(', ')], [t('tools.valid_from'), date(c.notBefore)], [t('tools.expires'), `${date(c.notAfter)} (${c.days} ${t('tools.days')})`], [t('tools.protocol'), `${c.version}, ${c.cipher}`], ['SHA-256', c.fingerprint]])]);
    return [explain(t('tools.checks_expiry_and_validity_of_the')), h('div.row.end', {}, field(t('sessions.address_or_name'), i), field(t('sessions.port'), p), b), out];
  },
  snmp(host) {
    const i = hostInput(host), c = h('input.mono', { value: settings().snmpCommunity || 'public', style: { width: '120px' } }), o = select([['1.3.6.1.2.1.1', t('scanner.system')], ['1.3.6.1.2.1.2.2.1', t('tools.interfaces')], ['1.3.6.1.2.1.4.22.1', t('tools.arp_table')], ['1.3.6.1.2.1.25.2.3.1', t('tools.memory_and_disks')], ['1.3.6.1.2.1.43.11.1.1', t('tools.printer_supplies')]], '1.3.6.1.2.1.1', (v) => { oid.value = v; }), oid = h('input.mono', { value: '1.3.6.1.2.1.1' });
    const [b, out] = ask(() => q('snmp', { host: i.value.trim(), community: c.value, oid: oid.value }), (l) => (l?.length ? h('table', { style: { marginTop: '14px' } }, h('tbody', {}, l.map((x) => h('tr', {}, h('td.mono', {}, x.oid), h('td.mono', {}, x.value))))) : h('p.muted', { style: { marginTop: '12px' } }, t('tools.no_data_in_this_section'))));
    return [explain(t('tools.reads_the_data_published_over_snmp')), h('div.row.end', {}, field(t('sessions.address_or_name'), i), field('Community', c), field(t('tools.section'), o), field('OID', oid), b), out];
  },
  subnet() {
    const i = hostInput('', '192.168.1.20/26');
    const [b, out] = ask(() => q('subnet', { host: i.value }), (r) => dl([[t('clients.network'), r.network], [t('tools.mask'), r.mask], ['Wildcard', r.wildcard], [t('tools.first_address'), r.first], [t('tools.last_address'), r.last], ['Broadcast', r.broadcast], [t('tools.usable_addresses'), num(r.usable)], [t('tools.private_network'), r.private ? t('tools.yes') : t('tools.no')]]));
    return [explain(t('tools.type_an_address_with_its_mask')), h('div.row.end', {}, field(t('tools.address_and_mask'), i), b), out];
  },
  vendor() {
    const i = hostInput('', 'AA:BB:CC:DD:EE:FF');
    const [b, out] = ask(() => q('vendor', { host: i.value.trim() }), (r) => h('p', { style: { marginTop: '14px' } }, r.vendor ? h('b', {}, r.vendor) : r.random ? t('tools.private_mac_randomly_generated_by_the') : t('tools.vendor_not_registered')));
    return [explain(t('tools.finds_who_made_the_network_card')), h('div.row.end', {}, field(t('devices.mac_address'), i), b), out];
  },
};
