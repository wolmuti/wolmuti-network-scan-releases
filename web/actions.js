// What can be done on a device, shared by context menu, detail panel and
// the saved devices list.
import { t, errText } from './i18n.js';
import { h, api, guard, toast, copy, dialog, field, fill } from './util.js';
import { app, displayName } from './state.js';
import { connect } from './sessions.js';

export const openURL = guard((url) => api('POST', '/api/open', { url }));
export const launch = guard(async (program, host, port, user = '') => { await api('POST', '/api/launch', { program, host, port: +port, user }); });
export const wake = guard(async (mac, opt = {}) => {
  const sent = await api('POST', '/api/wake', { mac, ...opt });
  toast(t('Pacchetto di accensione inviato a ', 'Wake-up packet sent to ') + sent.join(', '));
});
const program = (protocol) => app.state.programs.filter((p) => p.protocol === protocol && p.path);

// Actions of a port chip; ports without one are shown as plain text.
export function portAction(x, p) {
  const s = p.service;
  if (p.url) return () => openURL(p.url);
  if (s === 'HTTP' || s === 'HTTPS') return () => openURL(`${s.toLowerCase()}://${x.ip}:${p.port}/`);
  if (s === 'FTP') return () => openURL(`ftp://${x.ip}/`);
  if (s === 'SMB') return () => shares(x);
  if (s === 'SSH') return () => connect('ssh', { host: x.ip, port: p.port, name: displayName(x) });
  if (s === 'Telnet') return () => connect('telnet', { host: x.ip, port: p.port, name: displayName(x) });
  if (s === 'VNC') return () => connect('vnc', { host: x.ip, port: p.port, name: displayName(x) });
  if (s === 'RDP') return () => rdp(x, p.port);
  return null;
}

export async function rdp(x, port = 3389) {
  const p = program('rdp')[0];
  if (p) return launch(p.id, x.ip, port);
  toast(t('Nessun programma per il desktop remoto trovato. Installalo o indicane il percorso in Impostazioni.', 'No remote desktop program found. Install one or set its path in Settings.'), true);
}

export function shares(x) {
  return dialog(t('Cartelle condivise di ', 'Shared folders of ') + x.ip, (close) => {
    const user = h('input', { autocomplete: 'off' }), pass = h('input', { type: 'password', autocomplete: 'off' }), out = h('div');
    const load = async () => {
      fill(out, h('p.muted', {}, t('Lettura in corso…', 'Reading…')));
      try {
        const l = await api('POST', '/api/shares', { host: x.ip, user: user.value.trim(), password: pass.value });
        fill(out, l.length ? h('div', {}, l.map((n) => h('div.row', {}, h('span.tag.mono', {}, n)))) : h('p.muted', {}, t('Nessuna condivisione.', 'No shares.')));
      } catch (e) { fill(out, h('div.note.bad', {}, errText(e))); }
    };
    return [h('p.muted', {}, t('Lascia vuoto per accedere come ospite.', 'Leave empty to connect as guest.')),
      h('div.grid', {}, field(t('Utente', 'User'), user), field('Password', pass)), out,
      h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('Chiudi', 'Close')),
        h('button', { type: 'button', onclick: () => openURL(`smb://${x.ip}/`) }, t('Apri nel gestore file', 'Open in file manager')),
        h('button.primary', { onclick: load }, t('Elenca', 'List')))];
  });
}

export function actionsFor(x, editDevice) {
  const has = (s) => x.ports?.find((p) => p.service === s);
  const web = x.ports?.find((p) => p.url);
  const at = (s, d) => has(s)?.port || d;
  const name = displayName(x);
  const ssh = () => connect('ssh', { host: x.ip, port: at('SSH', 22), name });
  return [
    x.ip && { icon: 'globe', text: t('Apri nel browser', 'Open in browser'), run: () => openURL(web?.url || `http://${x.ip}/`), hot: !!web },
    x.ip && { icon: 'term', text: t('Terminale SSH', 'SSH terminal'), run: ssh, hot: !!has('SSH') },
    x.ip && { icon: 'folder', text: t('File SFTP', 'SFTP files'), run: () => connect('sftp', { host: x.ip, port: at('SSH', 22), name }), hot: !!has('SSH') },
    x.ip && { icon: 'screen', text: t('Schermo VNC', 'VNC screen'), run: () => connect('vnc', { host: x.ip, port: at('VNC', 5900), name }), hot: !!has('VNC') },
    x.ip && { icon: 'computer', text: t('Desktop remoto RDP', 'RDP remote desktop'), run: () => rdp(x, at('RDP', 3389)), hot: !!has('RDP') },
    x.ip && { icon: 'term', text: 'Telnet', run: () => connect('telnet', { host: x.ip, port: at('Telnet', 23), name }), hot: !!has('Telnet') },
    x.ip && { icon: 'folder', text: t('Cartelle condivise', 'Shared folders'), run: () => shares(x), hot: !!has('SMB') },
    '-',
    x.mac && { icon: 'wake', text: t('Accendi (WoL)', 'Wake up (WoL)'), run: () => wake(x.mac), hot: true },
    x.ip && { icon: 'pulse', text: 'Ping', run: () => app.go('tools', { tool: 'ping', host: x.ip }), hot: true },
    x.ip && { icon: 'route', text: 'Traceroute', run: () => app.go('tools', { tool: 'trace', host: x.ip }), hot: true },
    x.ip && { icon: 'ports', text: t('Scansione porte', 'Port scan'), run: () => app.go('tools', { tool: 'ports', host: x.ip }), hot: true },
    '-',
    x.ip && { icon: 'copy', text: t('Copia IP', 'Copy IP'), run: () => copy(x.ip) },
    x.mac && { icon: 'copy', text: t('Copia MAC', 'Copy MAC'), run: () => copy(x.mac) },
    editDevice && { icon: 'edit', text: t('Nome, note e tag', 'Name, notes and tags'), run: editDevice },
  ].filter(Boolean);
}
