// The texts are in lang/<language>.json, one key for each: t('scanner.stop').
// {0}, {1}… are replaced by the other arguments. All the files hold the same
// keys: TestTranslations checks it, so nothing is published half translated.
export const languages = { it: 'Italiano', en: 'English', fr: 'Français', pt: 'Português', es: 'Español' };
const locales = { it: 'it-IT', en: 'en-GB', fr: 'fr-FR', pt: 'pt-PT', es: 'es-ES' };

let lang = 'en', texts = {};
export const getLang = () => lang;
export const locale = () => locales[lang];

// setLang loads a language; without one it follows the computer, else English.
export async function setLang(l) {
  const own = (navigator.language || '').slice(0, 2).toLowerCase();
  const next = [l, own].find((x) => x in languages) || 'en';
  texts = await (await fetch(`lang/${next}.json`, { cache: 'no-store' })).json();
  lang = next;
  document.documentElement.lang = lang;
}

export const t = (key, ...args) => (texts[key] ?? key).replace(/\{(\d)\}/g, (m, i) => args[i] ?? m);

const tables = {
  type: ['router', 'printer', 'camera', 'nas', 'voip', 'phone', 'media', 'network', 'iot', 'computer', 'server', 'unknown'],
  profile: ['fast', 'standard', 'deep'],
};
export const keys = (table) => tables[table];
export const label = (table, key) => (tables[table].includes(key) ? t(`${table}.${key}`) : key);

// Messages of the backend, in English, and the key of their translation.
// {0} is the part of the message caught by the expression.
const errors = [
  [/^administrator permission denied/, 'administrator_permission_denied'],
  [/^empty range/, 'empty_range'],
  [/^invalid (?:address|network|range) (.*)/, 'invalid_address'],
  [/^invalid address/, 'invalid_address_only'],
  [/range too large \(max (\d+).*/, 'range_too_large_max_d'],
  [/range end precedes start/, 'range_end_precedes_start'],
  [/^cannot resolve (.*)/, 'cannot_resolve'],
  [/^invalid host/, 'invalid_host'],
  [/^invalid port.*/, 'invalid_port'],
  [/^invalid MAC address/, 'invalid_mac_address'],
  [/^scan already running/, 'scan_already_running'],
  [/^device already saved/, 'device_already_saved'],
  [/unable to authenticate.*/, 'unable_to_authenticate'],
  [/^(dial tcp|ssh: dial|read tcp).*(refused|timeout|no route|unreachable).*/s, 'dial_tcp_ssh_dial_read'],
  [/connection refused|actively refused/, 'connection_refused_actively_refused'],
  [/i\/o timeout/, 'i_o_timeout'],
  [/^no SNMP answer/, 'no_snmp_answer'],
  [/no such host/, 'no_such_host'],
  [/^session closed/, 'session_closed'],
  [/^file already exists/, 'file_already_exists'],
  [/permission denied/i, 'permission_denied'],
  [/is not installed/, 'is_not_installed'],
  [/^private key:/, 'private_key'],
  [/^cannot reach wolmuti: .*/s, 'cannot_reach_wolmuti'],
  [/^message too short/, 'message_too_short'],
  [/^invalid mask/, 'invalid_mask'],
  [/^invalid IPv4 address/, 'invalid_ipv4_address'],
  [/^no active network interface/, 'no_active_network_interface'],
  [/^SecureOn password.*/, 'secureon_password'],
  [/^invalid user name/, 'invalid_user_name'],
  [/^client name missing/, 'client_name_missing'],
  [/^site name missing/, 'site_name_missing'],
  [/^a client needs at least one site/, 'a_client_needs_at_least'],
  [/^wrong password/, 'wrong_password'],
  [/^password too short/, 'password_too_short'],
  [/^archive locked/, 'archive_locked'],
  [/^site in use/, 'site_in_use'],
  [/^unknown client/, 'unknown_client'],
  [/^pkexec is missing: .*/, 'pkexec_is_missing'],
  [/^pktmon is missing: .*/, 'pktmon_is_missing'],
  [/^capture stopped:?/, 'capture_stopped'],
  [/^unsupported capture format/, 'unsupported_capture_format'],
  [/^the update is not signed by wolmuti/, 'the_update_is_not_signed'],
  [/^download interrupted:?.*/s, 'download_interrupted'],
  [/^no automatic update for this system/, 'no_automatic_update_for_this'],
  [/^already up to date/, 'already_up_to_date'],
  [/^update already running/, 'update_already_running'],
  [/^the program folder is read-only: /, 'the_program_folder_is_read'],
  [/^move the app to Applications first/, 'move_the_app_to_applications'],
  [/^installation failed: /, 'installation_failed'],
  [/^damaged app: /, 'damaged_app'],
  [/The attempted logon is invalid.*/i, 'the_attempted_logon_is_invalid'],
];
export function errText(e) {
  let s = String(e?.message ?? e);
  for (const [re, key] of errors) if (texts['error.' + key]) s = s.replace(re, (...m) => t('error.' + key, typeof m[1] === 'string' ? m[1] : ''));
  return s;
}
