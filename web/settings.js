import { t, setLang, languages } from './i18n.js';
import { h, icon, api, guard, field, select, toast, download } from './util.js';
import { app, settings } from './state.js';
import { applyTheme } from './app.js';
import { protection } from './clients.js';
import { statistics } from './support.js';
import { panel as updates } from './update.js';

const now = async (k, v) => { settings()[k] = v; api('PUT', '/api/settings', settings()).catch(() => {}); if (k === 'language') await setLang(v); applyTheme(); app.redraw(); };
export const language = (v) => now('language', v);

export function view() {
  const s = settings(), inputs = {};
  const text = (k, props) => (inputs[k] = h('input', { value: s[k] || '', spellcheck: false, ...props }));
  const save = guard(async () => {
    const v = { ...settings(), programs: { ...s.programs } };
    for (const [k, i] of Object.entries(inputs)) v[k] = i.value.trim();
    v.noIcons = !icons.checked;
    for (const [id, i] of Object.entries(progs)) if (i.value.trim()) v.programs[id] = i.value.trim(); else delete v.programs[id];
    const r = await api('PUT', '/api/settings', v);
    app.state.settings = r.settings; app.state.programs = r.programs;
    toast(t('settings.settings_saved'));
    app.redraw();
  });
  const icons = h('input', { type: 'checkbox', checked: !s.noIcons });
  const progs = Object.fromEntries(app.state.programs.map((p) => [p.id, h('input.mono', { value: s.programs?.[p.id] || '', placeholder: (p.included ? t('settings.included_with_the_program') : p.path) || t('settings.not_found'), spellcheck: false })]));
  return h('section.page', {}, h('div.pagehead', {}, h('h1', {}, t('app.settings'))), updates(),
    h('div.panel', {}, h('h2', {}, t('settings.appearance_and_language')), h('div.grid', {}, field(t('settings.language'), select([['', t('settings.same_as_the_computer')], ...Object.entries(languages)], s.language, (v) => now('language', v))),
      field(t('settings.theme'), select([['', t('settings.same_as_the_computer')], ['light', t('settings.light')], ['dark', t('settings.dark')]], s.theme, (v) => now('theme', v))))),
    h('div.panel', {}, h('h2', {}, t('settings.scanning')), h('div.grid', {}, field(t('clients.extra_ports'), text('ports', { placeholder: '8100, 9000-9010' }), t('settings.checked_on_every_device_on_top')), field(t('clients.snmp_community'), text('snmpCommunity'), t('settings.usually_public'))),
      h('label.check', {}, icons, t('settings.show_the_icon_that_each_device'))),
    h('div.panel', {}, h('h2', {}, t('settings.external_programs')), h('p.muted', {}, t('settings.ssh_sftp_telnet_and_vnc_are')),
      h('div.grid', {}, app.state.programs.map((p) => field(p.name, progs[p.id])))),
    h('div.row', { style: { marginBottom: '16px' } }, h('button.primary', { onclick: save }, t('settings.save_settings')), h('span.muted.mono', { style: { fontSize: '12px' } }, t('settings.data_stored_in') + app.state.dataDir)), protection(), yourData(), statistics());
}

const yourData = () => h('div.panel', {}, h('h2', {}, t('settings.your_data')), h('p.muted', {}, t('settings.clients_devices_notes_and_scans_stay')),
  h('button', { disabled: app.state.locked, onclick: () => download('/api/export/all') }, icon('down'), t('settings.export_all_data')),
  app.state.locked && h('p.muted', { style: { margin: '8px 0 0' } }, t('settings.unlock_the_clients_with_the_password')));
