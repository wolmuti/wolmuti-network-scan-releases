import { t, setLang, getLang } from './i18n.js';
import { h, icon, api, guard, field, select, toast, download } from './util.js';
import { app, settings } from './state.js';
import { applyTheme } from './app.js';
import { protection } from './clients.js';
import { statistics, about } from './support.js';
import { panel as updates } from './update.js';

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
    toast(t('Impostazioni salvate', 'Settings saved'));
    app.redraw();
  });
  const icons = h('input', { type: 'checkbox', checked: !s.noIcons });
  const now = (k, v) => { settings()[k] = v; api('PUT', '/api/settings', settings()).catch(() => {}); if (k === 'language') setLang(v); applyTheme(); app.redraw(); };
  const progs = Object.fromEntries(app.state.programs.map((p) => [p.id, h('input.mono', { value: s.programs?.[p.id] || '', placeholder: (p.included ? t('incluso nel programma', 'included with the program') : p.path) || t('non trovato', 'not found'), spellcheck: false })]));
  return h('section.page', {}, h('div.pagehead', {}, h('h1', {}, t('Impostazioni', 'Settings'))), updates(),
    h('div.panel', {}, h('h2', {}, t('Aspetto', 'Appearance')), h('div.grid', {}, field(t('Lingua', 'Language'), select([['', t('Come il sistema', 'Same as system')], ['it', 'Italiano'], ['en', 'English']], s.language, (v) => now('language', v))),
      field(t('Tema', 'Theme'), select([['', t('Come il sistema', 'Same as system')], ['light', t('Chiaro', 'Light')], ['dark', t('Scuro', 'Dark')]], s.theme, (v) => now('theme', v))))),
    h('div.panel', {}, h('h2', {}, t('Scansione', 'Scanning')), h('div.grid', {}, field(t('Porte aggiuntive', 'Extra ports'), text('ports', { placeholder: '8100, 9000-9010' }), t('Controllate su ogni dispositivo, oltre a quelle previste.', 'Checked on every device, on top of the built-in ones.')), field(t('Community SNMP', 'SNMP community'), text('snmpCommunity'), t('Di solito è "public".', 'Usually "public".'))),
      h('label.check', {}, icons, t('Mostra l\'icona pubblicata da ogni dispositivo sulla sua pagina web', 'Show the icon that each device publishes on its web page'))),
    h('div.panel', {}, h('h2', {}, t('Programmi esterni', 'External programs')), h('p.muted', {}, t('SSH, SFTP, Telnet e VNC sono già integrati. Se preferisci un altro programma e non viene trovato da solo, indica qui il suo percorso.', 'SSH, SFTP, Telnet and VNC are built in. If you prefer another program and it is not found automatically, set its path here.')),
      h('div.grid', {}, app.state.programs.map((p) => field(p.name, progs[p.id])))),
    h('div.row', { style: { marginBottom: '16px' } }, h('button.primary', { onclick: save }, t('Salva impostazioni', 'Save settings')), h('span.muted.mono', { style: { fontSize: '12px' } }, t('Dati salvati in ', 'Data stored in ') + app.state.dataDir)), protection(), statistics(), about());
}

export function help() {
  const manual = (l) => `manuals/${l === 'it' ? 'Manuale-Universal-Network-Scan-BETA-ITA.pdf' : 'User-Guide-Universal-Network-Scan-BETA-ENG.pdf'}`;
  const q = (a, b) => [h('h3', {}, a), h('p', {}, b)];
  return h('section.page', {}, h('div.pagehead', {}, h('h1', {}, t('Guida', 'Help'))),
    h('div.panel', {}, h('h2', {}, t('Manuale completo', 'Complete manual')), h('div.row', {}, h('button.primary', { onclick: () => download(manual(getLang())) }, icon('down'), t('Scarica in italiano (PDF)', 'Download in English (PDF)')), h('button', { onclick: () => download(manual(getLang() === 'it' ? 'en' : 'it')) }, t('Versione inglese', 'Italian version')))),
    h('div.panel', {}, h('h2', {}, t('Domande frequenti', 'Frequent questions')),
      q(t('Perché manca il MAC di alcuni dispositivi?', 'Why is the MAC of some devices missing?'), t('Il MAC è visibile solo nella stessa rete locale. Oltre un router o una VPN non arriva.', 'A MAC is visible only inside the same local network. It does not cross routers or VPNs.')),
      q(t('All\'avvio non vedo i dispositivi salvati', 'I do not see the saved devices at start'), t('Il programma parte sempre con una scansione libera e vuota. Apri la sede in Clienti per ritrovare i suoi dispositivi.', 'The program always starts with an empty free scan. Open the site in Clients to find its devices.')),
      q(t('Un dispositivo ha un\'altra classe IP', 'A device has another IP class'), t('Apri Strumenti › Ascolto rete. Con la cattura completa trovi anche i dispositivi che non si annunciano; serve l\'autorizzazione di amministratore.', 'Open Tools › Network listening. The complete capture also finds devices that do not announce themselves; it needs administrator permission.')),
      q(t('Cos\'è un MAC privato?', 'What is a private MAC?'), t('Telefoni e macchine virtuali usano spesso un MAC casuale, che non rivela il produttore. Per iPhone e Android si disattiva nelle opzioni della rete Wi-Fi.', 'Phones and virtual machines often use a random MAC that hides the vendor. On iPhone and Android it can be turned off in the Wi-Fi network options.')),
      q(t('Il Wake-on-LAN non accende il computer', 'Wake-on-LAN does not turn on the computer'), t('Attivalo nel BIOS e nelle proprietà della scheda di rete, usa il cavo e disattiva l\'avvio rapido di Windows.', 'Enable it in the BIOS and in the network card properties, use a cable and turn off Windows fast startup.')),
      q(t('Posso scansionare qualunque rete?', 'Can I scan any network?'), t('Solo reti tue o per cui hai l\'autorizzazione. La scansione non autorizzata può essere vietata dalla legge.', 'Only networks you own or are authorised to test. Unauthorised scanning may be against the law.'))),
    h('p.muted', {}, `Universal Network Scan ${app.state.version} · ${app.state.os}/${app.state.arch}`));
}
