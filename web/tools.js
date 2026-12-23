import { t, errText } from './i18n.js';
import { h, fill, icon, api, guard, field, select, wsURL, num, date, toast } from './util.js';
import { app, settings, deviceOf } from './state.js';
import { wake } from './actions.js';

const list = () => [
  ['listen', 'ear', t('Ascolto rete', 'Network listening')],
  ['ping', 'pulse', 'Ping'], ['trace', 'route', 'Traceroute'], ['ports', 'ports', t('Scansione porte', 'Port scan')], ['wake', 'wake', 'Wake-on-LAN'],
  ['dns', 'globe', 'DNS'], ['tls', 'lock', t('Certificato TLS', 'TLS certificate')], ['snmp', 'server', 'SNMP'], ['subnet', 'calc', t('Calcolo sottorete', 'Subnet calculator')], ['vendor', 'tag', t('Produttore da MAC', 'MAC vendor')],
];
let side, area, current, stop = null;

export function view() {
  side = h('div.toollist'); area = h('div');
  const root = h('section.page', {}, h('div.pagehead', {}, h('h1', {}, t('Strumenti di rete', 'Network tools'))), h('div.toolgrid', {}, side, area));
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
  const b = h('button.primary', { onclick: () => { if (stop) return stop(); go(); } }, t('Avvia', 'Start'));
  const go = () => {
    const { url, begin, line, end } = run();
    begin?.();
    const ws = new WebSocket(url);
    const done = (err) => { if (stop !== quit) return; stop = null; b.className = 'primary'; b.textContent = t('Avvia', 'Start'); ws.close(); end?.(err); };
    const quit = () => done(); stop = quit;
    b.className = 'stop'; b.textContent = t('Ferma', 'Stop');
    ws.onmessage = (m) => { const v = JSON.parse(m.data); v.end ? done(v.error) : stop === quit && line(v); };
    ws.onerror = () => done('invalid host');
  };
  return b;
}
const problem = (e) => h('div.note.bad', { style: { marginTop: '12px' } }, errText(e));
const explain = (it, en) => h('p.muted', {}, t(it, en));
const dl = (o) => h('dl', { style: { marginTop: '14px' } }, o.filter((x) => x[1] != null && x[1] !== '').map(([k, v]) => [h('dt', {}, k), h('dd.mono', {}, v)]));

// ask runs a single request and renders its answer.
function ask(get, show) {
  const out = h('div'), b = h('button.primary', { onclick: async () => {
    b.disabled = true; fill(out, h('p.muted', { style: { marginTop: '12px' } }, t('Attendi…', 'Please wait…')));
    try { fill(out, show(await get())); } catch (e) { fill(out, problem(e)); } finally { b.disabled = false; }
  } }, t('Avvia', 'Start'));
  return [b, out];
}
const q = (name, o) => api('GET', `/api/tool/${name}?${new URLSearchParams(o)}`);

// Devices of another class cannot be reached until the computer has an address
// in their network, so the advice is written with the right numbers.
const advice = (net, hosts) => {
  const p = net.split('.').slice(0, 3).join('.'), used = new Set(hosts.map((x) => x.ip));
  const free = [250, 249, 248, 247, 246, 245].map((n) => `${p}.${n}`).find((x) => !used.has(x));
  return t(`Per aprire un dispositivo di un'altra classe dai temporaneamente al computer un indirizzo libero della sua rete, per esempio ${free} con maschera 255.255.255.0, poi scansiona ${net}.`,
    `To open a device of another class, temporarily give this computer a free address on its network, such as ${free} with mask 255.255.255.0, then scan ${net}.`);
};
const commonRanges = '192.168.0.0/24, 192.168.1.0/24, 192.168.2.0/24, 192.168.8.0/24, 192.168.10.0/24, 192.168.50.0/24, 192.168.88.0/24, 192.168.100.0/24, 192.168.178.0/24, 10.0.0.0/24, 10.0.1.0/24, 10.1.1.0/24, 10.10.10.0/24, 172.16.0.0/24';

const makers = {
  listen(name) {
    const nets = [...new Map(app.state.interfaces.map((n) => [n.name, n])).values()], windows = app.state.os === 'windows';
    const net = select(nets.map((n) => [n.name, `${n.network}  (${n.name})`]), nets.some((n) => n.name === name) ? name : nets[0]?.name);
    const time = select([['30', t('30 secondi', '30 seconds')], ['60', t('1 minuto', '1 minute')], ['300', t('5 minuti', '5 minutes')], ['0', t('Finché non lo fermo', 'Until I stop it')]], '60');
    const full = h('input', { type: 'checkbox', onchange: () => { more.hidden = !full.checked || windows; } }), arp = h('input', { type: 'checkbox', checked: true, onchange: () => { ranges.disabled = !arp.checked; } });
    const ranges = h('input.mono', { value: commonRanges, spellcheck: false, 'aria-label': t('Reti da interrogare', 'Networks to query'), style: { width: '100%' } });
    const more = h('div', { hidden: true, style: { margin: '10px 0 0 24px' } }, h('label.check', {}, arp, t('Chiedi con ARP chi c\'è in queste reti', 'Ask with ARP who is on these networks')), ranges);
    const only = h('input', { type: 'checkbox', onchange: () => draw() }), state = h('div'), tips = h('div'), body = h('tbody');
    let last = null, busy = false, error = '';
    const save = guard(async (x) => {
      const d = await api('POST', '/api/devices', { customName: x.name, ip: x.ip, mac: x.mac, type: 'unknown', tags: [t('altra rete', 'other network')] });
      app.devices.set(d.id, d); app.views.devices?.dispatchEvent(new Event('refresh')); draw(); toast(t('Salvato in Dispositivi.', 'Saved to Devices.'));
    });
    const draw = () => {
      const l = last?.hosts || [], other = l.filter((x) => x.foreign), shown = only.checked ? other : l, found = [...new Set(other.map((x) => x.range))];
      const text = busy ? (full.checked && !last?.full && !last?.warning ? t('In attesa dell\'autorizzazione di amministratore. Intanto ascolto gli annunci.', 'Waiting for administrator permission. Listening to announcements meanwhile.') : last?.full ? t('Cattura completa in corso.', 'Complete capture running.') : t('Ascolto degli annunci in corso.', 'Listening to announcements.')) : last ? t('Terminato.', 'Done.') : '';
      fill(state, text && h('p.muted', { role: 'status', style: { marginTop: '12px' } }, text, ' ', last && t(`${num(last.packets)} pacchetti utili, ${l.length} dispositivi, ${other.length} con altra classe IP.`, `${num(last.packets)} useful packets, ${l.length} devices, ${other.length} with another IP class.`)),
        last?.warning && h('div.note.warn', {}, t('Cattura completa non disponibile: ', 'Complete capture not available: '), errText(last.warning)), error && problem(error));
      fill(tips, found.length > 0 && h('div.note.good', { style: { marginTop: '14px' } }, h('p', {}, advice(found[0], other)), h('div.row', {}, found.map((r) => h('button.small', { onclick: () => app.go('scan', { range: r }) }, t('Scansiona ', 'Scan ') + r)))));
      fill(body, shown.map((x) => h('tr', { 'data-ip': x.ip }, h('td.mono.nowrap', {}, x.ip || h('span.muted', {}, t('nessuno', 'none')), x.foreign && [' ', h('span.tag.new', {}, t('altra rete', 'other network'))], x.vlan ? [' ', h('span.tag', {}, 'VLAN ' + x.vlan)] : null),
        h('td.mono.nowrap', {}, x.mac || '–'), h('td', {}, x.name || '–', x.info && h('small.line2', {}, x.info)), h('td', {}, x.vendor || '–'), h('td', {}, x.protocols.map((p) => h('span.tag', {}, p))),
        h('td', {}, x.ip && !deviceOf(x) && h('button.small', { onclick: () => save(x) }, t('Salva', 'Save'))))));
    };
    const b = stream(() => ({ url: wsURL('/ws/tool/listen', { interface: net.value, seconds: time.value, full: full.checked ? 1 : 0, ranges: full.checked && arp.checked && !windows ? ranges.value : '' }),
      begin: () => { last = null; error = ''; busy = true; draw(); }, line: (x) => { last = x; draw(); }, end: (e) => { busy = false; error = e || ''; draw(); } }));
    return [explain('Trova i dispositivi collegati alla stessa rete anche se il loro indirizzo IP è di un\'altra classe, ascoltando ciò che trasmettono.', 'Finds the devices connected to the same network even when their IP address belongs to another class, by listening to what they send.'),
      h('div.row.end', {}, field(t('Scheda di rete', 'Network card'), net), field(t('Durata', 'Duration'), time), b),
      h('label.check', { style: { marginTop: '12px' } }, full, t('Cattura completa, come Wireshark (chiede l\'autorizzazione di amministratore)', 'Complete capture, like Wireshark (asks for administrator permission)')), more,
      state, h('label.check', { style: { marginTop: '12px' } }, only, t('Mostra solo le altre classi IP', 'Show other IP classes only')),
      h('div.wide-table', {}, h('table', {}, h('thead', {}, h('tr', {}, [t('Indirizzo IP', 'IP address'), t('Indirizzo MAC', 'MAC address'), t('Nome e modello', 'Name and model'), t('Produttore', 'Vendor'), t('Protocolli', 'Protocols'), ''].map((x) => h('th', {}, x)))), body)), tips];
  },
  ping(host) {
    const i = hostInput(host), out = h('div.out', { hidden: true }), sum = h('div'), ns = 'http://www.w3.org/2000/svg', svg = document.createElementNS(ns, 'svg');
    svg.setAttribute('class', 'spark'); svg.setAttribute('viewBox', '0 0 600 90'); svg.setAttribute('preserveAspectRatio', 'none'); svg.setAttribute('role', 'img'); svg.setAttribute('aria-label', t('Andamento dei tempi di risposta', 'Response time trend'));
    svg.style.display = 'none';
    let r = [];
    const draw = () => {
      const ok = r.filter((x) => x.ok).map((x) => x.rtt), last = r.slice(-60), max = Math.max(1, ...last.filter((x) => x.ok).map((x) => x.rtt)) * 1.15;
      svg.replaceChildren(...last.map((x, n) => { const e = document.createElementNS(ns, 'rect'), ht = x.ok ? Math.max(2, 88 * x.rtt / max) : 88; e.setAttribute('x', n * 10); e.setAttribute('width', 8); e.setAttribute('y', 90 - ht); e.setAttribute('height', ht); e.style.fill = x.ok ? 'var(--accent)' : 'var(--bad-soft)'; return e; }));
      fill(sum, dl([[t('Inviati', 'Sent'), num(r.length)], [t('Persi', 'Lost'), `${r.length - ok.length} (${Math.round(100 * (r.length - ok.length) / r.length)}%)`], ok.length && ['Min / med / max', [Math.min(...ok), ok.reduce((a, b) => a + b) / ok.length, Math.max(...ok)].map((v) => v.toFixed(2)).join(' / ') + ' ms']].filter(Boolean)));
    };
    return [explain('Misura il tempo di risposta e i pacchetti persi, uno al secondo, finché non lo fermi.', 'Measures response time and packet loss, once per second, until you stop it.'),
      h('div.row.end', {}, field(t('Indirizzo o nome', 'Address or name'), i), stream(() => ({ url: wsURL('/ws/tool/ping', { host: i.value.trim() }),
        begin: () => { r = []; out.replaceChildren(); out.hidden = false; svg.style.display = ''; fill(sum); },
        line: (x) => { r.push(x); if (out.childNodes.length > 500) out.firstChild.remove(); out.append(h(x.ok ? 'div' : 'div.bad', {}, x.ok ? `${x.ip}  seq=${x.seq}  ttl=${x.ttl}  ${x.rtt.toFixed(2)} ms` : `${x.ip}  seq=${x.seq}  ${x.error ? errText(x.error) : t('nessuna risposta', 'no answer')}`)); out.scrollTop = 1e9; draw(); },
        end: (e) => e && fill(sum, problem(e)) }))), svg, sum, out];
  },
  trace(host) {
    const i = hostInput(host), body = h('tbody'), end = h('div');
    return [explain('Mostra i router attraversati per raggiungere un indirizzo.', 'Shows the routers crossed to reach an address.'),
      h('div.row.end', {}, field(t('Indirizzo o nome', 'Address or name'), i), stream(() => ({ url: wsURL('/ws/tool/trace', { host: i.value.trim() }), begin: () => { fill(body); fill(end, h('p.muted', { style: { marginTop: '12px' } }, t('Tracciamento in corso…', 'Tracing…'))); },
        line: (x) => body.append(h('tr', {}, h('td.mono', {}, x.hop), h('td.mono', {}, x.ip || '*'), h('td.mono', {}, x.rtt.map((v) => v.toFixed(1) + ' ms').join('   ') || t('nessuna risposta', 'no answer')))),
        end: (e) => fill(end, e ? problem(e) : h('p.muted', { style: { marginTop: '12px' } }, t('Terminato.', 'Done.'))) }))), h('table', { style: { marginTop: '14px' } }, body), end];
  },
  ports(host) {
    const i = hostInput(host), p = h('input.mono', { value: '1-1024', style: { width: '190px' } }), body = h('tbody'), end = h('div');
    const sets = select([['1-1024', t('Principali (1-1024)', 'Main (1-1024)')], ['1-65535', t('Tutte (1-65535)', 'All (1-65535)')], ['80,443,8000-8100,8443,9000', 'Web'], ['1433,1521,3306,5432,6379,9200,27017', 'Database']], '1-1024', (v) => { p.value = v; });
    return [explain('Cerca le porte TCP aperte e identifica il servizio. Usalo solo su dispositivi tuoi o con autorizzazione.', 'Finds open TCP ports and identifies the service. Use it only on devices you own or are authorised to test.'),
      h('div.row.end', {}, field(t('Indirizzo o nome', 'Address or name'), i), field(t('Gruppo', 'Preset'), sets), field(t('Porte', 'Ports'), p), stream(() => ({ url: wsURL('/ws/tool/ports', { host: i.value.trim(), ports: p.value }), begin: () => { fill(body); fill(end); },
        line: (x) => { if (x.port) body.append(h('tr', {}, h('td.mono', {}, x.port.port), h('td', {}, x.port.service || '–'), h('td', {}, x.port.banner || ''))); else fill(end, h('p.muted', { style: { marginTop: '12px' } }, `${num(x.done)} / ${num(x.total)} · ${x.open} ${t('aperte', 'open')}`)); },
        end: (e) => e && fill(end, problem(e)) }))), end, h('table', {}, body)];
  },
  wake() {
    const mac = hostInput('', 'AA:BB:CC:DD:EE:FF'), bc = h('input.mono', { placeholder: t('automatico', 'automatic') }), port = h('input.mono', { type: 'number', value: 9 }), pw = h('input.mono', { placeholder: t('di solito vuota', 'usually empty') });
    return [explain('Accende un computer spento collegato via cavo. Il Wake-on-LAN deve essere attivo nel BIOS e nella scheda di rete.', 'Turns on a powered-off computer connected by cable. Wake-on-LAN must be enabled in its BIOS and network card.'),
      h('div.grid', {}, field(t('Indirizzo MAC', 'MAC address'), mac), field(t('Indirizzo broadcast', 'Broadcast address'), bc), field(t('Porta UDP', 'UDP port'), port), field(t('Password SecureOn', 'SecureOn password'), pw)),
      h('div.row', { style: { marginTop: '14px' } }, h('button.primary', { onclick: () => wake(mac.value.trim(), { broadcast: bc.value.trim(), port: +port.value, password: pw.value.trim() }) }, t('Accendi', 'Wake up')))];
  },
  dns(host) {
    const i = hostInput(host, 'example.com'), k = select(['ALL', 'A', 'AAAA', 'CNAME', 'MX', 'NS', 'TXT'].map((x) => [x, x === 'ALL' ? t('Tutti', 'All') : x]), 'ALL'), s = h('input.mono', { placeholder: t('di sistema', 'system') });
    const [b, out] = ask(() => q('dns', { host: i.value.trim(), type: k.value, server: s.value.trim() }), (l) => (l.length ? h('table', { style: { marginTop: '14px' } }, h('tbody', {}, l.map((x) => h('tr', {}, h('td.mono', { style: { width: '90px' } }, x.type), h('td.mono', {}, x.value))))) : h('p.muted', { style: { marginTop: '12px' } }, t('Nessun risultato.', 'No results.'))));
    return [explain('Interroga il DNS. Scrivi un indirizzo IP per la ricerca inversa.', 'Queries the DNS. Type an IP address for a reverse lookup.'), h('div.row.end', {}, field(t('Nome o indirizzo', 'Name or address'), i), field(t('Tipo', 'Type'), k), field(t('Server DNS', 'DNS server'), s), b), out];
  },
  tls(host) {
    const i = hostInput(host, 'example.com'), p = h('input.mono', { type: 'number', value: 443, style: { width: '100px' } });
    const [b, out] = ask(() => q('tls', { host: i.value.trim(), port: p.value }), (c) => [h(c.trusted ? 'div.note' : 'div.note.warn', { style: { marginTop: '14px' } }, c.trusted ? t('Certificato valido e attendibile.', 'Valid and trusted certificate.') : t('Certificato non attendibile: ', 'Untrusted certificate: ') + c.problem),
      dl([[t('Intestato a', 'Subject'), c.subject], [t('Emesso da', 'Issuer'), c.issuer], [t('Nomi', 'Names'), c.names?.join(', ')], [t('Valido dal', 'Valid from'), date(c.notBefore)], [t('Scade il', 'Expires'), `${date(c.notAfter)} (${c.days} ${t('giorni', 'days')})`], [t('Protocollo', 'Protocol'), `${c.version}, ${c.cipher}`], ['SHA-256', c.fingerprint]])]);
    return [explain('Controlla scadenza e validità del certificato di un servizio HTTPS.', 'Checks expiry and validity of the certificate of an HTTPS service.'), h('div.row.end', {}, field(t('Indirizzo o nome', 'Address or name'), i), field(t('Porta', 'Port'), p), b), out];
  },
  snmp(host) {
    const i = hostInput(host), c = h('input.mono', { value: settings().snmpCommunity || 'public', style: { width: '120px' } }), o = select([['1.3.6.1.2.1.1', t('Sistema', 'System')], ['1.3.6.1.2.1.2.2.1', t('Interfacce', 'Interfaces')], ['1.3.6.1.2.1.4.22.1', t('Tabella ARP', 'ARP table')], ['1.3.6.1.2.1.25.2.3.1', t('Memorie e dischi', 'Memory and disks')], ['1.3.6.1.2.1.43.11.1.1', t('Consumabili stampante', 'Printer supplies')]], '1.3.6.1.2.1.1', (v) => { oid.value = v; }), oid = h('input.mono', { value: '1.3.6.1.2.1.1' });
    const [b, out] = ask(() => q('snmp', { host: i.value.trim(), community: c.value, oid: oid.value }), (l) => (l?.length ? h('table', { style: { marginTop: '14px' } }, h('tbody', {}, l.map((x) => h('tr', {}, h('td.mono', {}, x.oid), h('td.mono', {}, x.value))))) : h('p.muted', { style: { marginTop: '12px' } }, t('Nessun dato in questa sezione.', 'No data in this section.'))));
    return [explain('Legge i dati pubblicati via SNMP v2c da router, switch, stampanti e NAS.', 'Reads the data published over SNMP v2c by routers, switches, printers and NAS.'), h('div.row.end', {}, field(t('Indirizzo o nome', 'Address or name'), i), field('Community', c), field(t('Sezione', 'Section'), o), field('OID', oid), b), out];
  },
  subnet() {
    const i = hostInput('', '192.168.1.20/26');
    const [b, out] = ask(() => q('subnet', { host: i.value }), (r) => dl([[t('Rete', 'Network'), r.network], [t('Maschera', 'Mask'), r.mask], ['Wildcard', r.wildcard], [t('Primo indirizzo', 'First address'), r.first], [t('Ultimo indirizzo', 'Last address'), r.last], ['Broadcast', r.broadcast], [t('Indirizzi utilizzabili', 'Usable addresses'), num(r.usable)], [t('Rete privata', 'Private network'), r.private ? t('sì', 'yes') : 'no']]));
    return [explain('Scrivi un indirizzo con la maschera, per esempio 192.168.1.20/26 oppure 10.0.0.1/255.255.0.0.', 'Type an address with its mask, such as 192.168.1.20/26 or 10.0.0.1/255.255.0.0.'), h('div.row.end', {}, field(t('Indirizzo e maschera', 'Address and mask'), i), b), out];
  },
  vendor() {
    const i = hostInput('', 'AA:BB:CC:DD:EE:FF');
    const [b, out] = ask(() => q('vendor', { host: i.value.trim() }), (r) => h('p', { style: { marginTop: '14px' } }, r.vendor ? h('b', {}, r.vendor) : r.random ? t('MAC privato, generato a caso dal dispositivo: non indica il produttore.', 'Private MAC, randomly generated by the device: it does not reveal the vendor.') : t('Produttore non registrato.', 'Vendor not registered.')));
    return [explain('Trova chi ha prodotto la scheda di rete.', 'Finds who made the network card.'), h('div.row.end', {}, field(t('Indirizzo MAC', 'MAC address'), i), b), out];
  },
};
