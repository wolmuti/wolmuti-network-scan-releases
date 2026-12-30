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
  if (app.scanning()) return toast(t('clients.stop_the_running_scan_first'), true);
  if (!keep && !app.state.site && app.devices.size && !await confirm(t('clients.empty_the_free_scan'), t('clients.the_devices_found_are_not_saved'), t('clients.empty_and_continue'))) return;
  if (sessions() && !await confirm(t('clients.close_the_open_sessions'), t('clients.terminals_files_and_screens_of_the'), t('clients.close_and_continue'))) return;
  await api('POST', '/api/site', { id, keep });
});

export const switcher = () => {
  const c = current();
  return h('button.switcher', { title: t('clients.switch_client'), onclick: (e) => {
    const r = e.currentTarget.getBoundingClientRect();
    const recent = list().flatMap((client) => client.sites.map((site) => ({ client, site }))).filter((x) => x.site.id !== app.state.site)
      .sort((a, b) => new Date(b.site.lastScan) - new Date(a.site.lastScan)).slice(0, 10);
    menu(r.left, r.bottom + 4, [{ icon: 'scan', text: t('clients.new_free_scan'), run: () => openSite('') }, recent.length > 0 && '-',
      ...recent.map((x) => ({ icon: 'building', text: fullName(x), run: () => openSite(x.site.id) })), '-',
      { icon: 'book', text: t('clients.all_clients'), run: () => app.go('clients') }]);
  } }, icon(c ? 'building' : 'scan'), h('span', {}, h('b', {}, c ? c.client.name : t('clients.free_scan')), h('small', {}, c ? c.site.name : t('clients.emptied_every_time'))));
};

const emptySite = (name) => ({ name, networks: [{ name: '', range: '' }], address: '', snmp: '', ports: '', notes: '' });

// edit asks for the data of a client and returns it once saved.
export const edit = (c, prepare) => dialog(c ? t('clients.edit_client') : t('clients.new_client'), (close, d) => {
  d.classList.add('large');
  const v = c ? structuredClone(c) : { name: '', contact: '', notes: '', sites: [emptySite(t('clients.main_site'))] };
  prepare?.(v);
  const err = h('div'), sites = h('div');
  const bind = (o, k, props, tag = 'input') => h(tag, { value: o[k] || '', spellcheck: false, oninput: (e) => { o[k] = e.target.value; }, ...props });
  const networks = (s) => {
    const box = h('div');
    const draw = () => fill(box, s.networks.map((n, i) => h('div.row.nowrap.netrow', {}, bind(n, 'name', { placeholder: t('clients.name_such_as_offices'), 'aria-label': t('clients.network_name') }),
      bind(n, 'range', { className: 'mono', placeholder: '192.168.1.0/24', 'aria-label': t('clients.network_addresses') }),
      h('button.plain', { type: 'button', title: t('clients.remove_network'), onclick: () => { s.networks.splice(i, 1); draw(); } }, icon('close')))),
    h('div.row', {}, h('button.small', { type: 'button', onclick: () => { s.networks.push({ name: '', range: '' }); draw(); } }, icon('plus'), t('clients.network')),
      app.state.interfaces.filter((x) => !s.networks.some((n) => n.range === x.network)).slice(0, 3).map((x) => h('button.small', { type: 'button', title: t('clients.network_this_computer_is_connected_to'), onclick: () => { const free = s.networks.find((n) => !n.range); if (free) free.range = x.network; else s.networks.push({ name: '', range: x.network }); draw(); } }, icon('plus'), x.network))));
    draw();
    return box;
  };
  const draw = () => fill(sites, v.sites.map((s, i) => h('fieldset.site', {}, h('div.row.nowrap.end', {}, field(t('clients.site_name'), bind(s, 'name', { placeholder: t('clients.main_office') })),
    v.sites.length > 1 && h('button', { type: 'button', disabled: s.id && s.id === app.state.site, title: s.id === app.state.site && s.id ? t('clients.open_site_close_it_before_deleting') : null, onclick: guard(async () => {
      if (s.devices && !await confirm(t('clients.delete_the_site'), t('clients.when_you_save_its_devices_will', num(s.devices)), t('clients.delete'))) return;
      v.sites.splice(i, 1); draw();
    }) }, icon('trash'), t('clients.delete_site'))),
  h('div.label', {}, t('clients.networks_to_scan')), networks(s),
  h('details', { open: !!(s.address || s.snmp || s.ports || s.notes) }, h('summary', {}, t('clients.more_about_the_site')),
    field(t('clients.address_to_set_on_this_computer'), bind(s, 'address', { placeholder: '192.168.1.250 / 255.255.255.0' }), t('clients.a_reminder_for_networks_without_dhcp')),
    h('div.grid', {}, field(t('clients.snmp_community'), bind(s, 'snmp', { placeholder: t('clients.the_general_one') })), field(t('clients.extra_ports'), bind(s, 'ports', { placeholder: '8100, 9000-9010' }))),
    field(t('clients.site_notes'), bind(s, 'notes', { rows: 2 }, 'textarea'))))));
  draw();
  const save = async () => {
    try {
      const r = await api(c ? 'PUT' : 'POST', '/api/clients' + (c ? '/' + c.id : ''), v);
      app.state.clients = [...list().filter((x) => x.id !== r.id), r].sort((a, b) => a.name.localeCompare(b.name));
      app.clientsChanged(); close(r);
    } catch (e) { fill(err, h('div.note.bad', {}, errText(e))); }
  };
  return [h('div.grid', {}, field(t('clients.client'), bind(v, 'name', { autofocus: true, placeholder: t('clients.client_name') })), field(t('clients.contact_phone_email'), bind(v, 'contact'))),
    field(t('clients.notes'), bind(v, 'notes', { rows: 2 }, 'textarea')), h('p.muted', {}, t('clients.do_not_write_passwords_in_the')), sites,
    h('button', { type: 'button', onclick: () => { v.sites.push(emptySite('')); draw(); sites.lastChild.querySelector('input').focus(); } }, icon('plus'), t('clients.add_site')), err,
    h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('clients.cancel')), h('button.primary', { onclick: save }, t('clients.save')))];
});

// keep saves the free scan to a site chosen by the user.
export const keep = guard(async () => {
  if (app.state.locked && !await dialog(t('clients.protected_clients'), (close) => unlockForm(() => close(true)))) return;
  const targets = app.state.last?.targets || document.querySelector('.range')?.value || '';
  const fresh = (v) => { v.sites.at(-1).networks = [{ name: '', range: targets }]; };
  const choice = list().length ? await dialog(t('clients.save_to_a_client'), (close) => {
    const s = h('select', { autofocus: true }, h('option', { value: 'new' }, t('clients.new_client_2')), list().map((c) => h('optgroup', { label: c.name }, c.sites.map((x) => h('option', { value: x.id }, x.name)), h('option', { value: 'site:' + c.id }, t('clients.new_site')))));
    return [h('p', {}, t('clients.the_devices_found_are_added_to')), field(t('clients.client_and_site'), s),
      h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('clients.cancel')), h('button.primary', { onclick: () => close(s.value) }, t('clients.continue')))];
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
  } }, icon('lock'), t('clients.unlock'));
  return h('form', { onsubmit: (e) => { e.preventDefault(); } }, h('p', {}, t('clients.the_client_list_is_protected_by')), field(t('actions.password'), p), err, h('div.row', { style: { marginTop: '12px' } }, go));
}

export function view() {
  body = h('div');
  filter = h('input', { type: 'search', placeholder: t('clients.search_client_site_network'), oninput: draw });
  root = h('section.page.wide', {}, h('div.pagehead', {}, h('h1.grow', {}, t('app.clients_and_sites')), filter, h('button', { onclick: () => openSite('') }, icon('scan'), t('clients.free_scan')), h('button.primary', { onclick: guard(() => edit()), disabled: app.state.locked }, icon('plus'), t('clients.new_client'))), body);
  draw();
  return root;
}
export const show = () => draw();

export function draw() {
  if (!body) return;
  root.querySelector('button.primary').disabled = app.state.locked;
  if (app.state.locked) return fill(body, h('div.panel', { style: { maxWidth: '460px' } }, h('h2', {}, t('clients.protected_clients')), unlockForm(() => {})));
  const q = filter.value.trim().toLowerCase(), has = (...l) => l.some((x) => x?.toLowerCase().includes(q));
  const l = list().map((c) => (!q || has(c.name, c.contact, c.notes) ? c : { ...c, sites: c.sites.filter((s) => has(s.name, s.notes, s.address, ...s.networks.flatMap((n) => [n.name, n.range]))) })).filter((c) => c.sites.length);
  if (!l.length) return fill(body, h('div.empty', {}, h('h2', {}, q ? t('clients.no_client_matches_the_search') : t('clients.no_clients')), !q && h('p', {}, t('clients.save_your_clients_here_with_their'))));
  fill(body, l.map((c) => { const whole = list().find((x) => x.id === c.id); return h('div.panel.client', {}, h('div.row.nowrap', {}, h('div.grow', {}, h('h2', {}, c.name), (c.contact || c.notes) && h('p.muted', {}, [c.contact, c.notes].filter(Boolean).join(' · '))),
    h('button.small', { onclick: guard(() => edit(whole)) }, icon('edit'), t('clients.edit')), h('button.small', { title: t('clients.delete_client'), onclick: () => remove(whole) }, icon('trash'))),
  h('table', {}, h('tbody', {}, c.sites.map((s) => h('tr', { 'data-site': s.id }, h('td.nm', {}, s.name, s.id === app.state.site && [' ', h('span.tag.new', {}, t('clients.open'))], s.notes && h('small', {}, s.notes)),
    h('td', {}, s.networks.length ? s.networks.map((n) => h('div', {}, h('span.mono', {}, n.range), n.name && h('span.muted', {}, '  ' + n.name))) : h('span.muted', {}, t('clients.no_networks'))),
    h('td.nowrap', {}, s.devices === 1 ? t('clients.1_device') : t('clients.devices', num(s.devices)), h('small.line2', {}, date(s.lastScan) || t('clients.never_scanned'))),
    h('td.nowrap', { style: { textAlign: 'right' } }, h('button.small', { disabled: s.id === app.state.site, onclick: () => openSite(s.id) }, t('clients.open_2')))))))); }));
}

const remove = guard(async (c) => {
  if (!await confirm(t('clients.delete_2', c.name), t('clients.its_sites_saved_devices_notes_and'), t('clients.delete'))) return;
  await api('DELETE', '/api/clients/' + c.id);
  app.state.clients = list().filter((x) => x.id !== c.id);
  app.clientsChanged();
});

// protection sets, changes or removes the password.
export function protection() {
  const on = app.state.protected, out = h('div');
  const ask = guard(async (removing) => {
    const ok = await dialog(removing ? t('clients.remove_password') : on ? t('clients.change_password') : t('clients.set_password'), (close) => {
      const cur = h('input', { type: 'password', autofocus: on, autocomplete: 'off' }), a = h('input', { type: 'password', autofocus: !on, autocomplete: 'new-password' }), b = h('input', { type: 'password', autocomplete: 'new-password' }), err = h('div');
      const go = h('button.primary', { onclick: async () => {
        if (a.value !== b.value) return fill(err, h('div.note.bad', {}, t('clients.the_two_passwords_are_different')));
        if (!removing && !a.value) return a.focus();
        go.disabled = true;
        try { await api('PUT', '/api/password', { current: cur.value, new: a.value }); close(true); } catch (e) { fill(err, h('div.note.bad', {}, errText(e))); go.disabled = false; }
      } }, removing ? t('clients.remove') : t('clients.save'));
      return [on && field(t('clients.current_password'), cur), !removing && [field(t('clients.new_password_at_least_8_characters'), a), field(t('clients.repeat_the_new_password'), b),
        h('div.note.warn', {}, t('clients.if_you_forget_it_the_clients'))], err,
      h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('clients.cancel')), go)];
    });
    if (!ok) return;
    const st = await api('GET', '/api/state');
    app.state.protected = st.protected; app.state.locked = st.locked; app.state.clients = st.clients;
    toast(t('clients.done')); app.redraw();
  });
  fill(out, h('p.muted', {}, on ? t('clients.client_data_is_encrypted_on_this')
    : t('clients.with_a_password_client_data_is')),
  h('div.row', {}, h('button', { onclick: () => ask(false) }, icon('lock'), on ? t('clients.change_password') : t('clients.set_password')), on && h('button', { onclick: () => ask(true) }, t('clients.remove_password'))));
  return h('div.panel', {}, h('h2', {}, t('clients.client_protection')), out);
}

// recognised returns the saved site whose router this computer is using, and
// whether some of the targets are on a network of this computer.
export async function recognised(targets) {
  if (!list().length) return { site: null, local: false };
  const r = await api('GET', '/api/network?' + new URLSearchParams({ targets }));
  return { site: r.site ? current(r.site) : null, local: r.local };
}
