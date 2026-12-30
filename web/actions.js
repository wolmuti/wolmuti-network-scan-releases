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
  toast(t('actions.wake_up_packet_sent_to') + sent.join(', '));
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
  toast(t('actions.no_remote_desktop_program_found_install'), true);
}

export function shares(x) {
  return dialog(t('actions.shared_folders_of') + x.ip, (close) => {
    const user = h('input', { autocomplete: 'off' }), pass = h('input', { type: 'password', autocomplete: 'off' }), out = h('div');
    const load = async () => {
      fill(out, h('p.muted', {}, t('actions.reading')));
      try {
        const l = await api('POST', '/api/shares', { host: x.ip, user: user.value.trim(), password: pass.value });
        fill(out, l.length ? h('div', {}, l.map((n) => h('div.row', {}, h('span.tag.mono', {}, n)))) : h('p.muted', {}, t('actions.no_shares')));
      } catch (e) { fill(out, h('div.note.bad', {}, errText(e))); }
    };
    return [h('p.muted', {}, t('actions.leave_empty_to_connect_as_guest')),
      h('div.grid', {}, field(t('actions.user'), user), field(t('actions.password'), pass)), out,
      h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('actions.close')),
        h('button', { type: 'button', onclick: () => openURL(`smb://${x.ip}/`) }, t('actions.open_in_file_manager')),
        h('button.primary', { onclick: load }, t('actions.list')))];
  });
}

export function actionsFor(x, editDevice) {
  const has = (s) => x.ports?.find((p) => p.service === s);
  const web = x.ports?.find((p) => p.url);
  const at = (s, d) => has(s)?.port || d;
  const name = displayName(x);
  const ssh = () => connect('ssh', { host: x.ip, port: at('SSH', 22), name });
  return [
    x.ip && { icon: 'globe', text: t('actions.open_in_browser'), run: () => openURL(web?.url || `http://${x.ip}/`), hot: !!web },
    x.ip && { icon: 'term', text: t('actions.ssh_terminal'), run: ssh, hot: !!has('SSH') },
    x.ip && { icon: 'folder', text: t('actions.sftp_files'), run: () => connect('sftp', { host: x.ip, port: at('SSH', 22), name }), hot: !!has('SSH') },
    x.ip && { icon: 'screen', text: t('actions.vnc_screen'), run: () => connect('vnc', { host: x.ip, port: at('VNC', 5900), name }), hot: !!has('VNC') },
    x.ip && { icon: 'computer', text: t('actions.rdp_remote_desktop'), run: () => rdp(x, at('RDP', 3389)), hot: !!has('RDP') },
    x.ip && { icon: 'term', text: 'Telnet', run: () => connect('telnet', { host: x.ip, port: at('Telnet', 23), name }), hot: !!has('Telnet') },
    x.ip && { icon: 'folder', text: t('actions.shared_folders'), run: () => shares(x), hot: !!has('SMB') },
    '-',
    x.mac && { icon: 'wake', text: t('actions.wake_up_wol'), run: () => wake(x.mac), hot: true },
    x.ip && { icon: 'pulse', text: 'Ping', run: () => app.go('tools', { tool: 'ping', host: x.ip }), hot: true },
    x.ip && { icon: 'route', text: 'Traceroute', run: () => app.go('tools', { tool: 'trace', host: x.ip }), hot: true },
    x.ip && { icon: 'ports', text: t('actions.port_scan'), run: () => app.go('tools', { tool: 'ports', host: x.ip }), hot: true },
    '-',
    x.ip && { icon: 'copy', text: t('actions.copy_ip'), run: () => copy(x.ip) },
    x.mac && { icon: 'copy', text: t('actions.copy_mac'), run: () => copy(x.mac) },
    editDevice && { icon: 'edit', text: t('actions.name_notes_and_tags'), run: editDevice },
  ].filter(Boolean);
}
