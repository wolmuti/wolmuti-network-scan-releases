// Clients and their sites. Each site has its own devices and last scan; the
// free scan belongs to nobody and is emptied every time.
import { t, errText } from './i18n.js';
import { h, fill, icon, api, guard, menu, field, dialog, confirm, date, toast, num } from './util.js';
import { app } from './state.js';
import { count as sessions } from './sessions.js';

let root, body, filter;
const list = () => app.state.clients;

// current returns the open client and site, or null during a free scan.
export function current(id = app.state.site) {
  for (const client of list()) for (const site of client.sites) if (site.id === id) return { client, site };
  return null;
}
export const fullName = (x) => (x.client.sites.length > 1 ? `${x.client.name} - ${x.site.name}` : x.client.name);

// openSite opens a site, or a new free scan with an empty id. The server then
// tells every window to reload.
export const openSite = guard(async (id, keep = false) => {
  if (app.scanning()) return toast(t('Ferma prima la scansione in corso.', 'Stop the running scan first.'), true);
  if (!keep && !app.state.site && app.devices.size && !await confirm(t('Svuotare la scansione libera?', 'Empty the free scan?'), t('I dispositivi trovati non sono salvati in nessun cliente. Per conservarli usa «Salva in un cliente».', 'The devices found are not saved to any client. To keep them use "Save to a client".'), t('Svuota e continua', 'Empty and continue'))) return;
  if (sessions() && !await confirm(t('Chiudere le sessioni aperte?', 'Close the open sessions?'), t('Terminali, file e schermi del cliente attuale verranno chiusi.', 'Terminals, files and screens of the current client will be closed.'), t('Chiudi e continua', 'Close and continue'))) return;
  await api('POST', '/api/site', { id, keep });
});

export const switcher = () => {
  const c = current();
  return h('button.switcher', { title: t('Cambia cliente', 'Switch client'), onclick: (e) => {
    const r = e.currentTarget.getBoundingClientRect();
    const recent = list().flatMap((client) => client.sites.map((site) => ({ client, site }))).filter((x) => x.site.id !== app.state.site)
      .sort((a, b) => new Date(b.site.lastScan) - new Date(a.site.lastScan)).slice(0, 10);
    menu(r.left, r.bottom + 4, [{ icon: 'scan', text: t('Nuova scansione libera', 'New free scan'), run: () => openSite('') }, recent.length > 0 && '-',
      ...recent.map((x) => ({ icon: 'building', text: fullName(x), run: () => openSite(x.site.id) })), '-',
      { icon: 'book', text: t('Tutti i clienti', 'All clients'), run: () => app.go('clients') }]);
  } }, icon(c ? 'building' : 'scan'), h('span', {}, h('b', {}, c ? c.client.name : t('Scansione libera', 'Free scan')), h('small', {}, c ? c.site.name : t('si svuota ogni volta', 'emptied every time'))));
};

const emptySite = (name) => ({ name, networks: [{ name: '', range: '' }], address: '', snmp: '', ports: '', notes: '' });

// edit asks for the data of a client and returns it once saved.
export const edit = (c, prepare) => dialog(c ? t('Modifica cliente', 'Edit client') : t('Nuovo cliente', 'New client'), (close, d) => {
  d.classList.add('large');
  const v = c ? structuredClone(c) : { name: '', contact: '', notes: '', sites: [emptySite(t('Sede principale', 'Main site'))] };
  prepare?.(v);
  const err = h('div'), sites = h('div');
  const bind = (o, k, props, tag = 'input') => h(tag, { value: o[k] || '', spellcheck: false, oninput: (e) => { o[k] = e.target.value; }, ...props });
  const networks = (s) => {
    const box = h('div');
    const draw = () => fill(box, s.networks.map((n, i) => h('div.row.nowrap.netrow', {}, bind(n, 'name', { placeholder: t('Nome, per esempio Uffici', 'Name, such as Offices'), 'aria-label': t('Nome della rete', 'Network name') }),
      bind(n, 'range', { className: 'mono', placeholder: '192.168.1.0/24', 'aria-label': t('Indirizzi della rete', 'Network addresses') }),
      h('button.plain', { type: 'button', title: t('Togli la rete', 'Remove network'), onclick: () => { s.networks.splice(i, 1); draw(); } }, icon('close')))),
    h('div.row', {}, h('button.small', { type: 'button', onclick: () => { s.networks.push({ name: '', range: '' }); draw(); } }, icon('plus'), t('Rete', 'Network')),
      app.state.interfaces.filter((x) => !s.networks.some((n) => n.range === x.network)).slice(0, 3).map((x) => h('button.small', { type: 'button', title: t('Rete a cui è collegato ora il computer', 'Network this computer is connected to now'), onclick: () => { const free = s.networks.find((n) => !n.range); if (free) free.range = x.network; else s.networks.push({ name: '', range: x.network }); draw(); } }, icon('plus'), x.network))));
    draw();
    return box;
  };
  const draw = () => fill(sites, v.sites.map((s, i) => h('fieldset.site', {}, h('div.row.nowrap.end', {}, field(t('Nome della sede', 'Site name'), bind(s, 'name', { placeholder: t('Sede principale', 'Main office') })),
    v.sites.length > 1 && h('button', { type: 'button', disabled: s.id && s.id === app.state.site, title: s.id === app.state.site && s.id ? t('Sede aperta: chiudila prima di eliminarla', 'Open site: close it before deleting it') : null, onclick: guard(async () => {
      if (s.devices && !await confirm(t('Eliminare la sede?', 'Delete the site?'), t(`Quando salvi verranno cancellati anche i suoi ${num(s.devices)} dispositivi.`, `When you save, its ${num(s.devices)} devices will be deleted too.`), t('Elimina', 'Delete'))) return;
      v.sites.splice(i, 1); draw();
    }) }, icon('trash'), t('Elimina sede', 'Delete site'))),
  h('div.label', {}, t('Reti da scansionare', 'Networks to scan')), networks(s),
  h('details', { open: !!(s.address || s.snmp || s.ports || s.notes) }, h('summary', {}, t('Altri dati della sede', 'More about the site')),
    field(t('Indirizzo da dare al computer', 'Address to set on this computer'), bind(s, 'address', { placeholder: '192.168.1.250 / 255.255.255.0' }), t('Un promemoria per le reti senza DHCP: il programma non cambia le impostazioni del computer.', 'A reminder for networks without DHCP: the program does not change the settings of the computer.')),
    h('div.grid', {}, field(t('Community SNMP', 'SNMP community'), bind(s, 'snmp', { placeholder: t('quella generale', 'the general one') })), field(t('Porte aggiuntive', 'Extra ports'), bind(s, 'ports', { placeholder: '8100, 9000-9010' }))),
    field(t('Note della sede', 'Site notes'), bind(s, 'notes', { rows: 2 }, 'textarea'))))));
  draw();
  const save = async () => {
    try {
      const r = await api(c ? 'PUT' : 'POST', '/api/clients' + (c ? '/' + c.id : ''), v);
      app.state.clients = [...list().filter((x) => x.id !== r.id), r].sort((a, b) => a.name.localeCompare(b.name));
      app.clientsChanged(); close(r);
    } catch (e) { fill(err, h('div.note.bad', {}, errText(e))); }
  };
  return [h('div.grid', {}, field(t('Cliente', 'Client'), bind(v, 'name', { autofocus: true, placeholder: t('Nome del cliente', 'Client name') })), field(t('Referente, telefono, email', 'Contact, phone, email'), bind(v, 'contact'))),
    field(t('Note', 'Notes'), bind(v, 'notes', { rows: 2 }, 'textarea')), h('p.muted', {}, t('Non scrivere password nelle note.', 'Do not write passwords in the notes.')), sites,
    h('button', { type: 'button', onclick: () => { v.sites.push(emptySite('')); draw(); sites.lastChild.querySelector('input').focus(); } }, icon('plus'), t('Aggiungi sede', 'Add site')), err,
    h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('Annulla', 'Cancel')), h('button.primary', { onclick: save }, t('Salva', 'Save')))];
});

// keep saves the free scan to a site chosen by the user.
export const keep = guard(async () => {
  if (app.state.locked && !await dialog(t('Clienti protetti', 'Protected clients'), (close) => unlockForm(() => close(true)))) return;
  const targets = app.state.last?.targets || document.querySelector('.range')?.value || '';
  const fresh = (v) => { v.sites.at(-1).networks = [{ name: '', range: targets }]; };
  const choice = list().length ? await dialog(t('Salva in un cliente', 'Save to a client'), (close) => {
    const s = h('select', { autofocus: true }, h('option', { value: 'new' }, t('Nuovo cliente…', 'New client…')), list().map((c) => h('optgroup', { label: c.name }, c.sites.map((x) => h('option', { value: x.id }, x.name)), h('option', { value: 'site:' + c.id }, t('Nuova sede…', 'New site…')))));
    return [h('p', {}, t('I dispositivi trovati si aggiungono a quelli della sede scelta.', 'The devices found are added to those of the chosen site.')), field(t('Cliente e sede', 'Client and site'), s),
      h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('Annulla', 'Cancel')), h('button.primary', { onclick: () => close(s.value) }, t('Continua', 'Continue')))];
  }) : 'new';
  if (!choice) return;
  let id = choice;
  if (choice === 'new') id = (await edit(null, fresh))?.sites[0].id;
  else if (choice.startsWith('site:')) id = (await edit(list().find((c) => c.id === choice.slice(5)), (v) => { v.sites.push(emptySite('')); fresh(v); }))?.sites.at(-1).id;
  if (id) await openSite(id, true);
});

function unlockForm(done) {
  const p = h('input', { type: 'password', autofocus: true, autocomplete: 'off' }), err = h('div');
  const go = h('button.primary', { onclick: async () => {
    go.disabled = true;
    try { await api('POST', '/api/unlock', { password: p.value }); app.state.clients = (await api('GET', '/api/state')).clients; app.state.locked = false; app.clientsChanged(); done(); } catch (e) { fill(err, h('div.note.bad', {}, errText(e))); p.select(); }
    go.disabled = false;
  } }, icon('lock'), t('Sblocca', 'Unlock'));
  return h('form', { onsubmit: (e) => { e.preventDefault(); } }, h('p', {}, t('L\'elenco dei clienti è protetto da password. La scansione libera funziona anche senza.', 'The client list is protected by a password. The free scan works without it.')), field('Password', p), err, h('div.row', { style: { marginTop: '12px' } }, go));
}

export function view() {
  body = h('div');
  filter = h('input', { type: 'search', placeholder: t('Cerca cliente, sede, rete…', 'Search client, site, network…'), oninput: draw });
  root = h('section.page.wide', {}, h('div.pagehead', {}, h('h1.grow', {}, t('Clienti', 'Clients')), filter, h('button', { onclick: () => openSite('') }, icon('scan'), t('Scansione libera', 'Free scan')), h('button.primary', { onclick: guard(() => edit()), disabled: app.state.locked }, icon('plus'), t('Nuovo cliente', 'New client'))), body);
  draw();
  return root;
}
export const show = () => draw();

export function draw() {
  if (!body) return;
  root.querySelector('button.primary').disabled = app.state.locked;
  if (app.state.locked) return fill(body, h('div.panel', { style: { maxWidth: '460px' } }, h('h2', {}, t('Clienti protetti', 'Protected clients')), unlockForm(() => {})));
  const q = filter.value.trim().toLowerCase(), has = (...l) => l.some((x) => x?.toLowerCase().includes(q));
  const l = list().map((c) => (!q || has(c.name, c.contact, c.notes) ? c : { ...c, sites: c.sites.filter((s) => has(s.name, s.notes, s.address, ...s.networks.flatMap((n) => [n.name, n.range]))) })).filter((c) => c.sites.length);
  if (!l.length) return fill(body, h('div.empty', {}, h('h2', {}, q ? t('Nessun cliente corrisponde alla ricerca', 'No client matches the search') : t('Nessun cliente', 'No clients')), !q && h('p', {}, t('Salva qui i clienti con le loro sedi e le reti da scansionare. Ogni sede ha il suo elenco di dispositivi, anche se gli indirizzi sono uguali a quelli di un\'altra.', 'Save your clients here with their sites and the networks to scan. Each site has its own device list, even when its addresses are the same as another\'s.'))));
  fill(body, l.map((c) => { const whole = list().find((x) => x.id === c.id); return h('div.panel.client', {}, h('div.row.nowrap', {}, h('div.grow', {}, h('h2', {}, c.name), (c.contact || c.notes) && h('p.muted', {}, [c.contact, c.notes].filter(Boolean).join(' · '))),
    h('button.small', { onclick: guard(() => edit(whole)) }, icon('edit'), t('Modifica', 'Edit')), h('button.small', { title: t('Elimina cliente', 'Delete client'), onclick: () => remove(whole) }, icon('trash'))),
  h('table', {}, h('tbody', {}, c.sites.map((s) => h('tr', { 'data-site': s.id }, h('td.nm', {}, s.name, s.id === app.state.site && [' ', h('span.tag.new', {}, t('aperta', 'open'))], s.notes && h('small', {}, s.notes)),
    h('td', {}, s.networks.length ? s.networks.map((n) => h('div', {}, h('span.mono', {}, n.range), n.name && h('span.muted', {}, '  ' + n.name))) : h('span.muted', {}, t('nessuna rete', 'no networks'))),
    h('td.nowrap', {}, s.devices === 1 ? t('1 dispositivo', '1 device') : t(`${num(s.devices)} dispositivi`, `${num(s.devices)} devices`), h('small.line2', {}, date(s.lastScan) || t('mai scansionata', 'never scanned'))),
    h('td.nowrap', { style: { textAlign: 'right' } }, h('button.small.primary', { disabled: s.id === app.state.site, onclick: () => openSite(s.id) }, t('Apri', 'Open')))))))); }));
}

const remove = guard(async (c) => {
  if (!await confirm(t(`Eliminare ${c.name}?`, `Delete ${c.name}?`), t('Vengono cancellati le sue sedi, i dispositivi salvati, le note e l\'ultima scansione. Non si può annullare.', 'Its sites, saved devices, notes and last scan are deleted. This cannot be undone.'), t('Elimina', 'Delete'))) return;
  await api('DELETE', '/api/clients/' + c.id);
  app.state.clients = list().filter((x) => x.id !== c.id);
  app.clientsChanged();
});

// protection sets, changes or removes the password.
export function protection() {
  const on = app.state.protected, out = h('div');
  const ask = guard(async (removing) => {
    const ok = await dialog(removing ? t('Togli la password', 'Remove password') : on ? t('Cambia password', 'Change password') : t('Imposta password', 'Set password'), (close) => {
      const cur = h('input', { type: 'password', autofocus: on, autocomplete: 'off' }), a = h('input', { type: 'password', autofocus: !on, autocomplete: 'new-password' }), b = h('input', { type: 'password', autocomplete: 'new-password' }), err = h('div');
      const go = h('button.primary', { onclick: async () => {
        if (a.value !== b.value) return fill(err, h('div.note.bad', {}, t('Le due password sono diverse.', 'The two passwords are different.')));
        if (!removing && !a.value) return a.focus();
        go.disabled = true;
        try { await api('PUT', '/api/password', { current: cur.value, new: a.value }); close(true); } catch (e) { fill(err, h('div.note.bad', {}, errText(e))); go.disabled = false; }
      } }, removing ? t('Togli', 'Remove') : t('Salva', 'Save'));
      return [on && field(t('Password attuale', 'Current password'), cur), !removing && [field(t('Nuova password, almeno 8 caratteri', 'New password, at least 8 characters'), a), field(t('Ripeti la nuova password', 'Repeat the new password'), b),
        h('div.note.warn', {}, t('Se la dimentichi, i clienti non si possono recuperare: neanche wolmuti può farlo.', 'If you forget it, the clients cannot be recovered, not even by wolmuti.'))], err,
      h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('Annulla', 'Cancel')), go)];
    });
    if (!ok) return;
    const st = await api('GET', '/api/state');
    app.state.protected = st.protected; app.state.locked = st.locked; app.state.clients = st.clients;
    toast(t('Fatto.', 'Done.')); app.redraw();
  });
  fill(out, h('p.muted', {}, on ? t('I dati dei clienti sono cifrati su questo computer. La password viene chiesta a ogni avvio per aprire i clienti.', 'Client data is encrypted on this computer. The password is asked at each start to open the clients.')
    : t('Con una password i dati dei clienti vengono cifrati su questo computer. È consigliata se lavori per enti pubblici o usi un portatile o una chiavetta.', 'With a password, client data is encrypted on this computer. Recommended if you work for public bodies or use a laptop or a USB stick.')),
  h('div.row', {}, h('button', { onclick: () => ask(false) }, icon('lock'), on ? t('Cambia password', 'Change password') : t('Imposta password', 'Set password')), on && h('button', { onclick: () => ask(true) }, t('Togli la password', 'Remove password'))));
  return h('div.panel', {}, h('h2', {}, t('Protezione dei clienti', 'Client protection')), out);
}

// recognised returns the saved site whose router this computer is using, and
// whether some of the targets are on a network of this computer.
export async function recognised(targets) {
  if (!list().length) return { site: null, local: false };
  const r = await api('GET', '/api/network?' + new URLSearchParams({ targets }));
  return { site: r.site ? current(r.site) : null, local: r.local };
}
