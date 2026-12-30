// Support and feedback, terms of use, statistics: same behaviour as the other
// wolmuti programs.
import { t, getLang, languages, errText } from './i18n.js';
import { h, fill, icon, api, guard, field, toast, select, dialog } from './util.js';
import { app, settings } from './state.js';
import { language } from './settings.js';
import { openURL } from './actions.js';

const SUPPORT = 'support@wolmuti.com';
export const locale = () => { let region = ''; try { region = new Intl.Locale(navigator.language).region || ''; } catch { /* unknown */ } return { lang: getLang(), region }; };

const installInfo = () => t('support.on_every_installation_or_update_the');
const dailyInfo = () => t('support.one_message_a_day_with_a');

export const betaBar = () => h('div.beta-bar', {}, h('span.beta', {}, 'BETA'), h('span', {}, t('support.free_test_version_it_may_contain')),
  h('button.link', { onclick: () => app.go('support') }, t('support.report_a_problem')));

// terms shows the licence at the first start, and again when it changes.
export function terms(done) {
  const a = h('input', { type: 'checkbox', onchange: () => check() }), b = h('input', { type: 'checkbox', onchange: () => check() }), c = h('input', { type: 'checkbox' }), err = h('div');
  const go = h('button.primary', { disabled: true, onclick: async () => {
    try { await api('POST', '/api/terms', { ...locale(), accept: a.checked, approve: b.checked, daily: c.checked }); done(); } catch (e) { fill(err, h('div.note.bad', {}, errText(e))); }
  } }, t('support.accept_and_continue'));
  const check = () => { go.disabled = !(a.checked && b.checked); };
  return h('div.gate', {}, h('div.panel', {},
    h('div.row', {}, h('img.logo', { src: 'logo.png', alt: '', width: 40 }), h('h1', {}, 'Wolmuti Network Scan'), h('span.beta', {}, 'BETA'), h('div.grow'), h('label', {}, t('app.language'), ' ', select(Object.entries(languages), getLang(), language))),
    h('p', { style: { marginTop: '12px' } }, t('support.this_is_a_free_beta_version')),
    h('div.eula', { tabIndex: 0 }, app.state.terms[getLang()]),
    h('div.note', {}, h('p', {}, t('support.the_program_is_not_digitally_signed')), h('p', {}, installInfo())),
    h('label.check', {}, a, t('support.i_have_read_and_accept_the')),
    h('label.check', {}, b, t('support.i_specifically_approve_under_articles_1341')),
    h('label.check', {}, c, h('span', {}, t('support.optional_also_send_daily_anonymous_usage'), h('span.muted', {}, dailyInfo()))), err,
    h('div.row', {}, go, h('button', { onclick: guard(async () => { await api('POST', '/api/quit'); window.close(); fill(document.getElementById('app'), h('div.empty', { style: { margin: 'auto' } }, t('app.you_can_close_this_window'))); }) }, t('support.decline_and_quit')))));
}

export function view() {
  const f = { kind: 'problema' }, seg = h('div.seg'), what = h('span'), out = h('div'), preview = guard(async () => {
    if (msg.value.trim().length < 5) return msg.focus();
    const r = await api('POST', '/api/feedback/report', get());
    await dialog(t('support.this_is_what_will_be_sent'), (close, d) => { d.classList.add('large'); return [h('div.out', { tabIndex: 0 }, `${r.subject}\n\n${r.text}`), h('div.foot', {}, h('button', { type: 'button', onclick: () => close() }, t('actions.close')))]; });
  });
  const s = settings(), name = h('input', { value: s.userName || '' }), email = h('input', { type: 'email', value: s.userEmail || '', placeholder: t('support.name_company_com') }), msg = h('textarea', { rows: 7, maxLength: 10000, oninput: () => { for (const b of [send, mail, file]) b.disabled = msg.value.trim().length < 5; } });
  const log = h('input', { type: 'checkbox' });
  const kinds = () => { fill(seg, [['problema', t('support.problem_or_bug')], ['feedback', t('support.feedback')], ['idea', t('support.idea_or_request')]].map(([k, n]) => h('button', { 'aria-pressed': String(f.kind === k), onclick: () => { f.kind = k; kinds(); } }, n)));
    what.textContent = f.kind === 'problema' ? t('support.what_happened_what_were_you_doing') : t('support.your_message'); };
  const get = () => ({ kind: f.kind, message: msg.value, name: name.value.trim(), email: email.value.trim(), withLog: log.checked, lang: getLang() });
  const say = (cls, text) => fill(out, h('div.note' + cls, { role: 'status' }, text));
  const send = h('button.primary', { disabled: true, onclick: async () => {
    send.disabled = true; send.textContent = t('support.sending');
    try {
      await api('POST', '/api/feedback/send', get());
      say('.good', t('support.thank_you_your_report_reached_wolmuti'));
      msg.value = '';
      const now = settings(), who = { userName: name.value.trim(), userEmail: email.value.trim() };
      if (now.userName !== who.userName || now.userEmail !== who.userEmail) await api('PUT', '/api/settings', Object.assign(now, who));
    } catch (e) { say('.bad', errText(e) + '. ' + t('support.you_can_send_it_with_your')); }
    send.textContent = t('support.send_to_wolmuti'); send.disabled = mail.disabled = file.disabled = msg.value.trim().length < 5;
  } }, t('support.send_to_wolmuti'));
  const mail = h('button', { disabled: true, onclick: guard(async () => {
    const r = await api('POST', '/api/feedback/report', get()), body = r.text.length > 1800 ? r.text.slice(0, 1800) + '\n[…]' : r.text; // mailto links have a length limit
    await openURL(`mailto:${SUPPORT}?subject=${encodeURIComponent(r.subject)}&body=${encodeURIComponent(body)}`);
  }) }, t('support.send_with_my_email_program'));
  const file = h('button', { disabled: true, onclick: guard(async () => {
    const r = await api('POST', '/api/feedback/report', get()), url = URL.createObjectURL(new Blob([`${r.subject}\n\n${r.text}`], { type: 'text/plain' }));
    h('a', { href: url, download: t('support.network_scan_report_txt') }).click(); setTimeout(() => URL.revokeObjectURL(url), 5000);
    say('', t('support.file_saved_attach_it_to_an', SUPPORT));
  }) }, t('support.save_to_file'));
  kinds();
  return h('section.page', {}, h('div.pagehead', {}, h('h1', {}, t('app.support'))),
    h('p.muted', {}, t('support.the_program_is_in_beta_every'), h('b', {}, SUPPORT), t('support.we_answer_as_soon_as_possible')),
    h('div.panel', { style: { display: 'grid', gap: '13px' } }, h('div', {}, seg), h('div.grid', {}, field(t('support.your_name_optional'), name), field(t('support.email_for_our_reply_optional'), email)),
      h('label.field', {}, what, msg), h('label.check', {}, log, t('support.attach_the_error_log_it_contains')),
      h('p.muted', { style: { margin: 0, fontSize: '12.5px' } }, t('support.together_with_your_message_we_send')), out,
      h('div.row', {}, send, h('button', { onclick: preview }, t('support.see_what_i_am_sending')), mail, file)),
    h('div.panel', {}, h('h2', {}, t('support.security')), h('p', { style: { margin: 0 } }, t('support.have_you_found_a_security_problem'))), about());
}

// log is the page with the errors recorded by the program.
let logBox;
export function log() {
  logBox = h('div.out', { tabIndex: 0, style: { maxHeight: 'none' } });
  return h('section.page', {}, h('div.pagehead', {}, h('h1.grow', {}, t('app.log')), h('button', { onclick: () => log.show() }, icon('scan'), t('support.refresh')), h('button', { onclick: () => app.go('support') }, icon('chat'), t('support.report_a_problem'))),
    h('p.muted', {}, t('support.the_program_records_starts_updates_and')), logBox);
}
log.show = guard(async () => { fill(logBox, await api('GET', '/api/log') || t('support.the_log_is_empty')); });

export function statistics() {
  const box = h('div.panel');
  const draw = () => {
    const s = settings(), set = (o) => guard(async () => { app.state.settings = await api('PUT', '/api/statistics', { install: s.installStats, daily: s.dailyStats, ...o }); draw(); toast(t('settings.settings_saved')); })();
    fill(box, h('h2', {}, t('support.statistics')), h('label.check', {}, h('input', { type: 'checkbox', checked: s.installStats, onchange: (e) => set({ install: e.target.checked }) }), t('support.installations_and_updates')), h('p.muted', {}, installInfo()),
      h('label.check', {}, h('input', { type: 'checkbox', checked: s.dailyStats, onchange: (e) => set({ daily: e.target.checked }) }), t('support.daily_usage_statistics_optional')), h('p.muted', { style: { marginBottom: 0 } }, dailyInfo(), ' ', t('support.turning_them_off_also_asks_us')));
  };
  draw();
  return box;
}

const notices = ['go-modules', 'noVNC', 'xterm.js', 'oui-data', 'inter', 'montserrat'];
export function about() {
  const st = app.state, parts = h('div');
  const load = guard(async () => { if (!parts.firstChild) fill(parts, components(await api('GET', '/licenses/components.json')), h('p', {}, h('button', { onclick: guard(async () => { fill(texts, (await Promise.all(notices.map(async (n) => (await fetch(`/licenses/${n}.txt`)).text()))).join('\n\n')); texts.hidden = false; }) }, t('support.show_the_licence_texts'))), texts); });
  const texts = h('div.out', { hidden: true, tabIndex: 0 });
  return h('div.panel', {}, h('h2', {}, t('support.about')),
    h('p', {}, `Wolmuti Network Scan ${st.version} `, h('span.beta', {}, 'BETA'), h('br'), '© 2026 Fly System di Toto Alex – wolmuti · ', h('button.link', { onclick: () => openURL('https://wolmuti.com') }, 'wolmuti.com'), ` · ${SUPPORT}`),
    h('p.muted', {}, t('support.free_beta_version_provided_without_warranty')),
    h('p.muted', {}, t('support.the_names_of_other_products_are')),
    h('details', {}, h('summary', {}, t('support.read_license_and_beta_terms')), h('div.eula', { tabIndex: 0, style: { marginTop: '10px' } }, st.terms[getLang()])),
    h('details', { style: { marginTop: '10px' }, ontoggle: load }, h('summary', {}, t('support.components_by_other_authors')), parts));
}
const components = (l) => h('div.wide-table', {}, h('table', {}, h('thead', {}, h('tr', {}, [t('devices.name'), t('support.version'), t('support.author'), t('support.licence')].map((x) => h('th', {}, x)))),
  h('tbody', {}, l.map((x) => h('tr', {}, h('td', {}, x.name), h('td.nowrap', {}, x.version), h('td', {}, x.author), h('td', {}, x.licence))))));
